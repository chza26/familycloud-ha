// Package store keeps FamilyCloud's catalogue (users, items, albums, uploads).
// Everything is held in memory and written through to a bbolt file. The media
// files themselves live on the NAS, see package storage.
package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
)

var (
	ErrNotFound = errors.New("nicht gefunden")
	ErrExists   = errors.New("gibt es schon")
)

type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Folder       string    `json:"folder"` // stays the same when the user is renamed
	Link         string    `json:"link"`   // random part of the personal link
	PasswordHash string    `json:"passwordHash"`
	Blocked      bool      `json:"blocked"`
	Deleted      bool      `json:"deleted"` // account gone, photos stay
	QuotaBytes   int64     `json:"quotaBytes"`
	CreatedAt    time.Time `json:"createdAt"`
}

const (
	Photo = "photo"
	Video = "video"
)

type Item struct {
	ID          string    `json:"id"`
	Owner       string    `json:"owner"`
	Kind        string    `json:"kind"`
	Path        string    `json:"path"`               // current path below the library folder
	OrigPath    string    `json:"origPath,omitempty"` // path to restore to while in the trash
	Name        string    `json:"name"`               // file name on the uploading device
	Mime        string    `json:"mime"`
	Hash        string    `json:"hash"`                 // SHA-256 of the uploaded bytes
	StoredHash  string    `json:"storedHash,omitempty"` // of the stored file, if converted
	Fingerprint string    `json:"fingerprint"`
	StoredFP    string    `json:"storedFp,omitempty"`
	Size        int64     `json:"size"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	Duration    float64   `json:"duration,omitempty"`
	TakenAt     time.Time `json:"takenAt"`
	UploadedAt  time.Time `json:"uploadedAt"`
	DeletedAt   time.Time `json:"deletedAt"`
}

func (i Item) Trashed() bool { return !i.DeletedAt.IsZero() }

type Album struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Owner     string    `json:"owner"` // "" = created by the admin
	CreatedAt time.Time `json:"createdAt"`
	Items     []string  `json:"items"`
}

type Session struct {
	User     string    `json:"user"`
	LastSeen time.Time `json:"lastSeen"`
}

const (
	UploadReceiving  = "receiving"
	UploadProcessing = "processing"
	UploadDone       = "done"
	UploadDuplicate  = "duplicate"
	UploadError      = "error"
)

type Upload struct {
	ID           string    `json:"id"`
	User         string    `json:"user"`
	Name         string    `json:"name"`
	Size         int64     `json:"size"`
	Fingerprint  string    `json:"fingerprint"`
	LastModified time.Time `json:"lastModified"`
	Album        string    `json:"album"`
	State        string    `json:"state"`
	Error        string    `json:"error"`
	Item         string    `json:"item"`
	Updated      time.Time `json:"updated"`
}

type Event struct {
	At    time.Time `json:"at"`
	User  string    `json:"user"`
	Error string    `json:"error"`
	File  string    `json:"file"`
}

var buckets = []string{"users", "items", "albums", "sessions", "uploads", "meta"}

type Store struct {
	mu       sync.RWMutex
	db       *bolt.DB
	users    map[string]User
	items    map[string]Item
	albums   map[string]Album
	sessions map[string]Session
	uploads  map[string]Upload
	meta     map[string]string
	events   []Event
	sorted   []string // item IDs, newest first; nil = rebuild
}

func Open(dir string) (*Store, error) {
	db, err := bolt.Open(filepath.Join(dir, "familycloud.db"), 0o600, &bolt.Options{Timeout: 5 * time.Second})
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, users: map[string]User{}, items: map[string]Item{}, albums: map[string]Album{},
		sessions: map[string]Session{}, uploads: map[string]Upload{}, meta: map[string]string{}}
	err = db.Update(func(tx *bolt.Tx) error {
		for _, b := range buckets {
			if _, err := tx.CreateBucketIfNotExists([]byte(b)); err != nil {
				return err
			}
		}
		return errors.Join(load(tx, "users", s.users), load(tx, "items", s.items), load(tx, "albums", s.albums),
			load(tx, "sessions", s.sessions), load(tx, "uploads", s.uploads), load(tx, "meta", s.meta))
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	if v := s.meta["events"]; v != "" {
		_ = json.Unmarshal([]byte(v), &s.events)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func load[T any](tx *bolt.Tx, bucket string, into map[string]T) error {
	return tx.Bucket([]byte(bucket)).ForEach(func(k, v []byte) error {
		var t T
		if err := json.Unmarshal(v, &t); err != nil {
			return err
		}
		into[string(k)] = t
		return nil
	})
}

func (s *Store) write(bucket, key string, v any) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(bucket))
		if v == nil {
			return b.Delete([]byte(key))
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return b.Put([]byte(key), raw)
	})
}

// NewID returns a random URL-safe identifier.
func NewID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// ---- meta ----

func (s *Store) Meta(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.meta[key]
}

func (s *Store) SetMeta(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write("meta", key, value); err != nil {
		return err
	}
	s.meta[key] = value
	return nil
}

// ---- users ----

func (s *Store) User(id string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	return u, ok
}

func (s *Store) Users() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (s *Store) FindUser(match func(User) bool) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.users {
		if !u.Deleted && match(u) {
			return u, true
		}
	}
	return User{}, false
}

// AddUser stores a new user; name and folder must be unused. The folder gets
// a number if a former user already had the same one.
func (s *Store) AddUser(u User) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nameTaken(u.Name, "") {
		return u, ErrExists
	}
	base := u.Folder
	for n := 2; ; n++ {
		taken := false
		for _, o := range s.users {
			taken = taken || strings.EqualFold(o.Folder, u.Folder)
		}
		if !taken {
			break
		}
		u.Folder = base + "-" + itoa(n)
	}
	if err := s.write("users", u.ID, u); err != nil {
		return u, err
	}
	s.users[u.ID] = u
	return u, nil
}

func (s *Store) nameTaken(name, except string) bool {
	for _, o := range s.users {
		if !o.Deleted && o.ID != except && strings.EqualFold(o.Name, name) {
			return true
		}
	}
	return false
}

func (s *Store) UpdateUser(id string, change func(*User)) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok || u.Deleted {
		return u, ErrNotFound
	}
	change(&u)
	if s.nameTaken(u.Name, id) {
		return u, ErrExists
	}
	if err := s.write("users", id, u); err != nil {
		return u, err
	}
	s.users[id] = u
	return u, nil
}

// ---- sessions ----

func tokenKey(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

const SessionTTL = 180 * 24 * time.Hour

func (s *Store) NewSession(user string) (string, error) {
	token := NewID() + NewID()
	s.mu.Lock()
	defer s.mu.Unlock()
	se := Session{User: user, LastSeen: time.Now()}
	if err := s.write("sessions", tokenKey(token), se); err != nil {
		return "", err
	}
	s.sessions[tokenKey(token)] = se
	return token, nil
}

// SessionUser returns the active user a session token belongs to.
func (s *Store) SessionUser(token string) (User, bool) {
	k := tokenKey(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	se, ok := s.sessions[k]
	if !ok || time.Since(se.LastSeen) > SessionTTL {
		return User{}, false
	}
	u, ok := s.users[se.User]
	if !ok || u.Deleted || u.Blocked {
		return User{}, false
	}
	if time.Since(se.LastSeen) > 24*time.Hour {
		se.LastSeen = time.Now()
		if s.write("sessions", k, se) == nil {
			s.sessions[k] = se
		}
	}
	return u, true
}

func (s *Store) EndSession(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, tokenKey(token))
	_ = s.write("sessions", tokenKey(token), nil)
}

// EndSessions signs a user out everywhere, except for the given token.
func (s *Store) EndSessions(user, keepToken string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keep := tokenKey(keepToken)
	for k, se := range s.sessions {
		if se.User == user && k != keep {
			delete(s.sessions, k)
			_ = s.write("sessions", k, nil)
		}
	}
}

// ---- items ----

func (s *Store) Item(id string) (Item, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	i, ok := s.items[id]
	return i, ok
}

func (s *Store) PutItem(i Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write("items", i.ID, i); err != nil {
		return err
	}
	s.items[i.ID] = i
	s.sorted = nil
	return nil
}

// RemoveItem forgets an item for good, also in all albums.
func (s *Store) RemoveItem(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.albums {
		if n := slices.Index(a.Items, id); n >= 0 {
			a.Items = slices.Delete(slices.Clone(a.Items), n, n+1)
			if err := s.write("albums", a.ID, a); err != nil {
				return err
			}
			s.albums[a.ID] = a
		}
	}
	if err := s.write("items", id, nil); err != nil {
		return err
	}
	delete(s.items, id)
	s.sorted = nil
	return nil
}

// Items returns the matching items, newest capture date first.
func (s *Store) Items(match func(Item) bool) []Item {
	s.mu.Lock()
	if s.sorted == nil {
		s.sorted = make([]string, 0, len(s.items))
		for id := range s.items {
			s.sorted = append(s.sorted, id)
		}
		sort.Slice(s.sorted, func(a, b int) bool { return Before(s.items[s.sorted[a]], s.items[s.sorted[b]]) })
	}
	defer s.mu.Unlock()
	out := []Item{}
	for _, id := range s.sorted {
		if i := s.items[id]; match(i) {
			out = append(out, i)
		}
	}
	return out
}

// Before is the gallery order: newest first, ID as tie-breaker.
func Before(a, b Item) bool {
	if !a.TakenAt.Equal(b.TakenAt) {
		return a.TakenAt.After(b.TakenAt)
	}
	return a.ID < b.ID
}

// ---- albums ----

func (s *Store) Album(id string) (Album, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.albums[id]
	return a, ok
}

func (s *Store) Albums() []Album {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Album, 0, len(s.albums))
	for _, a := range s.albums {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) PutAlbum(a Album) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write("albums", a.ID, a); err != nil {
		return err
	}
	s.albums[a.ID] = a
	return nil
}

func (s *Store) ChangeAlbum(id string, change func(*Album)) (Album, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.albums[id]
	if !ok {
		return a, ErrNotFound
	}
	a.Items = slices.Clone(a.Items)
	change(&a)
	if err := s.write("albums", id, a); err != nil {
		return a, err
	}
	s.albums[id] = a
	return a, nil
}

func (s *Store) RemoveAlbum(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.albums, id)
	return s.write("albums", id, nil)
}

// ---- uploads ----

func (s *Store) Upload(id string) (Upload, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.uploads[id]
	return u, ok
}

func (s *Store) Uploads() []Upload {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Upload, 0, len(s.uploads))
	for _, u := range s.uploads {
		out = append(out, u)
	}
	return out
}

func (s *Store) PutUpload(u Upload) error {
	u.Updated = time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write("uploads", u.ID, u); err != nil {
		return err
	}
	s.uploads[u.ID] = u
	return nil
}

func (s *Store) RemoveUpload(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.uploads, id)
	_ = s.write("uploads", id, nil)
}

// ---- events (errors shown to the admin) ----

func (s *Store) AddEvent(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append([]Event{e}, s.events...)
	if len(s.events) > 50 {
		s.events = s.events[:50]
	}
	raw, _ := json.Marshal(s.events)
	s.meta["events"] = string(raw)
	_ = s.write("meta", "events", string(raw))
}

func (s *Store) Events() []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.events)
}

func (s *Store) ClearEvents() {
	s.mu.Lock()
	s.events = nil
	s.mu.Unlock()
	_ = s.SetMeta("events", "")
}

// ---- backup ----

type Backup struct {
	Version int     `json:"version"`
	Library string  `json:"library"`
	Users   []User  `json:"users"`
	Items   []Item  `json:"items"`
	Albums  []Album `json:"albums"`
}

func (s *Store) Export() ([]byte, error) {
	b := Backup{Version: 1, Library: s.Meta("library"), Users: s.Users(), Items: s.Items(func(Item) bool { return true }), Albums: s.Albums()}
	return json.Marshal(b)
}

// Empty reports whether nothing would be lost by importing a backup.
func (s *Store) Empty() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users) == 0 && len(s.items) == 0 && len(s.albums) == 0
}

// Import fills an empty store from a backup, all or nothing.
func (s *Store) Import(raw []byte) error {
	var b Backup
	if err := json.Unmarshal(raw, &b); err != nil {
		return err
	}
	if b.Version != 1 {
		return errors.New("unbekannte Version der Sicherung")
	}
	if !s.Empty() {
		return errors.New("es sind schon Daten vorhanden")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.db.Update(func(tx *bolt.Tx) error {
		put := func(bucket, key string, v any) error {
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			return tx.Bucket([]byte(bucket)).Put([]byte(key), raw)
		}
		for _, u := range b.Users {
			if err := put("users", u.ID, u); err != nil {
				return err
			}
		}
		for _, i := range b.Items {
			if err := put("items", i.ID, i); err != nil {
				return err
			}
		}
		for _, a := range b.Albums {
			if err := put("albums", a.ID, a); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, u := range b.Users {
		s.users[u.ID] = u
	}
	for _, i := range b.Items {
		s.items[i.ID] = i
	}
	for _, a := range b.Albums {
		s.albums[a.ID] = a
	}
	s.sorted = nil
	return nil
}

func itoa(n int) string {
	raw, _ := json.Marshal(n)
	return string(raw)
}

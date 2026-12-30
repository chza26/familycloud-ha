package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/chza26/familycloud-ha/internal/media"
	"github.com/chza26/familycloud-ha/internal/storage"
	"github.com/chza26/familycloud-ha/internal/store"
)

const (
	maxChunk     = 16 << 20
	localReserve = 2 << 30 // always keep free on the Home Assistant disk
	fpPart       = 256 << 10
)

// fingerprint identifies a file without reading all of it: size plus three
// samples. The browser computes the same value (web/src/fingerprint.ts), so
// files that are already there need not be sent.
func fingerprint(r io.ReaderAt, size int64) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "%d:", size)
	offsets := []int64{0}
	if size > 3*fpPart {
		offsets = []int64{0, size/2 - size/2%2, size - fpPart}
	}
	for _, off := range offsets {
		n := int64(fpPart)
		if len(offsets) == 1 {
			n = size
		}
		if _, err := io.Copy(h, io.NewSectionReader(r, off, n)); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type uploadOut struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Offset int64  `json:"offset"`
	Error  string `json:"error"`
	Item   string `json:"item"`
	Saved  int64  `json:"saved"` // bytes already on the NAS while processing
}

func (s *Server) stagePath(id string) string { return filepath.Join(s.tmpDir(), id+".upload") }

func (s *Server) uploadOut(u store.Upload) uploadOut {
	o := uploadOut{ID: u.ID, State: u.State, Error: u.Error, Item: u.Item}
	if info, err := os.Stat(s.stagePath(u.ID)); err == nil {
		o.Offset = info.Size()
	}
	if n, ok := s.saved.Load(u.ID); ok {
		o.Saved = n.(int64)
	}
	return o
}

// duplicate looks for the same file and brings back the user's own copy from
// the trash if that is where it is.
func (s *Server) duplicate(user string, same func(store.Item) bool) (store.Item, bool) {
	found := s.st.Items(func(i store.Item) bool { return !i.Trashed() && same(i) })
	if len(found) > 0 {
		return found[0], true
	}
	for _, i := range s.st.Items(func(i store.Item) bool { return i.Trashed() && i.Owner == user && same(i) }) {
		s.itemMu.Lock()
		cur, ok := s.st.Item(i.ID)
		if ok && cur.Trashed() {
			ok = s.restore(cur) == nil
		}
		s.itemMu.Unlock()
		if ok {
			i, _ = s.st.Item(i.ID)
			return i, true
		}
	}
	return store.Item{}, false
}

func (s *Server) addToAlbum(album, item string) {
	if album == "" {
		return
	}
	_, err := s.st.ChangeAlbum(album, func(a *store.Album) {
		if !slices.Contains(a.Items, item) {
			a.Items = append(a.Items, item)
		}
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		log.Printf("Album: %v", err)
	}
}

func (s *Server) used(user string) (bytes int64) {
	s.st.Items(func(i store.Item) bool {
		if i.Owner == user {
			bytes += i.Size
		}
		return false
	})
	return bytes
}

func (s *Server) startUpload(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name         string
		Size         int64
		Fingerprint  string
		LastModified int64
		Album        string
	}
	if !read(w, r, &in) {
		return
	}
	u := who(r).user
	if in.Size <= 0 || len(in.Fingerprint) != 64 {
		fail(w, http.StatusBadRequest, "Die Datei ist leer.")
		return
	}
	if err := s.nas.Ready(); err != nil {
		fail(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	if i, ok := s.duplicate(u.ID, func(i store.Item) bool { return i.Fingerprint == in.Fingerprint || i.StoredFP == in.Fingerprint }); ok {
		s.addToAlbum(in.Album, i.ID)
		reply(w, uploadOut{State: store.UploadDuplicate, Item: i.ID})
		return
	}
	defer s.uploadMu.lock("start|" + u.ID)()
	var pending int64
	for _, old := range s.st.Uploads() {
		if old.User == u.ID && old.Fingerprint == in.Fingerprint && old.Size == in.Size &&
			(old.State == store.UploadReceiving || old.State == store.UploadError || old.State == store.UploadProcessing) {
			if old.State != store.UploadProcessing {
				old.Album, old.State, old.Error = in.Album, store.UploadReceiving, ""
				if err := s.st.PutUpload(old); err != nil {
					failErr(w, err)
					return
				}
			}
			reply(w, s.uploadOut(old)) // continue where it stopped
			return
		}
		// Abandoned uploads must not reserve space for days.
		if old.State == store.UploadProcessing || old.State == store.UploadReceiving && time.Since(old.Updated) < 10*time.Minute {
			pending += old.Size
		}
	}
	if u.QuotaBytes > 0 && s.used(u.ID)+in.Size > u.QuotaBytes {
		s.reject(w, u, in.Name, "Dein Speicherplatz ist voll. Lösche Fotos oder bitte den Admin um mehr Platz.")
		return
	}
	if err := s.nas.Room(in.Size, pending); err != nil {
		s.reject(w, u, in.Name, err.Error())
		return
	}
	if storage.FreeBytes(s.cfg.DataDir) < in.Size+localReserve {
		s.reject(w, u, in.Name, "Der Home-Assistant-Rechner hat zu wenig freien Platz für diese Datei.")
		return
	}
	mod := time.UnixMilli(in.LastModified)
	if in.LastModified <= 0 || mod.After(time.Now()) {
		mod = time.Now()
	}
	up := store.Upload{ID: store.NewID(), User: u.ID, Name: media.CleanName(in.Name), Size: in.Size, Fingerprint: in.Fingerprint,
		LastModified: mod, Album: in.Album, State: store.UploadReceiving}
	f, err := os.OpenFile(s.stagePath(up.ID), os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		f.Close()
		err = s.st.PutUpload(up)
	}
	if err != nil {
		failErr(w, err)
		return
	}
	reply(w, s.uploadOut(up))
}

// reject refuses a file for lack of space and tells the admin about it.
func (s *Server) reject(w http.ResponseWriter, u store.User, file, msg string) {
	s.st.AddEvent(store.Event{At: time.Now(), User: u.Name, File: media.CleanName(file), Error: msg})
	fail(w, http.StatusInsufficientStorage, msg)
}

func (s *Server) myUpload(w http.ResponseWriter, r *http.Request) (store.Upload, bool) {
	u, ok := s.st.Upload(r.PathValue("id"))
	if !ok || u.User != who(r).user.ID {
		fail(w, http.StatusNotFound, "Der Upload ist abgelaufen.")
		return u, false
	}
	return u, true
}

func (s *Server) uploadChunk(w http.ResponseWriter, r *http.Request) {
	defer s.uploadMu.lock(r.PathValue("id"))()
	u, ok := s.myUpload(w, r)
	if !ok {
		return
	}
	if u.State != store.UploadReceiving {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		reply(w, s.uploadOut(u))
		return
	}
	f, err := os.OpenFile(s.stagePath(u.ID), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		failErr(w, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		failErr(w, err)
		return
	}
	if off, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64); err != nil || off != info.Size() {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		reply(w, s.uploadOut(u)) // tells the browser where to continue
		return
	}
	_, err = io.Copy(f, http.MaxBytesReader(w, r.Body, min(maxChunk, u.Size-info.Size())))
	if err != nil { // connection lost: what has arrived is kept
		fail(w, http.StatusBadRequest, "Die Übertragung wurde unterbrochen.")
		return
	}
	_ = s.st.PutUpload(u)
	reply(w, s.uploadOut(u))
}

func (s *Server) uploadState(w http.ResponseWriter, r *http.Request) {
	if u, ok := s.myUpload(w, r); ok {
		reply(w, s.uploadOut(u))
	}
}

func (s *Server) cancelUpload(w http.ResponseWriter, r *http.Request) {
	defer s.uploadMu.lock(r.PathValue("id"))()
	u, ok := s.myUpload(w, r)
	if !ok {
		return
	}
	if u.State != store.UploadProcessing {
		s.dropUpload(u.ID)
	}
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) dropUpload(id string) {
	_ = os.Remove(s.stagePath(id))
	s.st.RemoveUpload(id)
	s.uploadMu.m.Delete(id)
}

// finishUpload starts processing; the browser then polls the state, because
// copying a long video to the NAS can take minutes.
func (s *Server) finishUpload(w http.ResponseWriter, r *http.Request) {
	defer s.uploadMu.lock(r.PathValue("id"))()
	u, ok := s.myUpload(w, r)
	if !ok {
		return
	}
	if u.State == store.UploadReceiving || u.State == store.UploadError {
		if s.uploadOut(u).Offset != u.Size {
			fail(w, http.StatusConflict, "Es fehlen noch Teile der Datei.")
			return
		}
		u.State, u.Error = store.UploadProcessing, ""
		if err := s.st.PutUpload(u); err != nil {
			failErr(w, err)
			return
		}
		go s.ingest(u)
	}
	reply(w, s.uploadOut(u))
}

// Resume continues uploads whose processing was cut off by a restart.
func (s *Server) Resume() {
	for _, u := range s.st.Uploads() {
		if u.State == store.UploadProcessing {
			go s.ingest(u)
		}
	}
}

func (s *Server) ingest(u store.Upload) {
	defer s.saved.Delete(u.ID)
	item, dup, err := s.save(u)
	if err != nil {
		u.State, u.Error = store.UploadError, err.Error()
		name := ""
		if usr, ok := s.st.User(u.User); ok {
			name = usr.Name
		}
		s.st.AddEvent(store.Event{At: time.Now(), User: name, File: u.Name, Error: err.Error()})
		log.Printf("Upload von %s (%s): %v", name, u.Name, err)
		if errors.Is(err, media.ErrUnsupported) {
			_ = os.Remove(s.stagePath(u.ID))
		}
		_ = s.st.PutUpload(u)
		return
	}
	s.addToAlbum(u.Album, item.ID)
	u.State, u.Item = store.UploadDone, item.ID
	if dup {
		u.State = store.UploadDuplicate
	}
	_ = os.Remove(s.stagePath(u.ID))
	_ = s.st.PutUpload(u)
}

func hashFile(path string) (hash, fp string, size int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	if size, err = io.Copy(h, f); err != nil {
		return "", "", 0, err
	}
	fp, err = fingerprint(f, size)
	return hex.EncodeToString(h.Sum(nil)), fp, size, err
}

func (s *Server) save(u store.Upload) (store.Item, bool, error) {
	src := s.stagePath(u.ID)
	hash, fp, size, err := hashFile(src)
	if err != nil {
		return store.Item{}, false, err
	}
	same := func(i store.Item) bool { return i.Hash == hash || i.StoredHash == hash }
	if i, ok := s.duplicate(u.User, same); ok {
		return i, true, nil
	}
	usr, ok := s.st.User(u.User)
	if !ok {
		return store.Item{}, false, store.ErrNotFound
	}

	// One at a time: a 48-megapixel photo needs several hundred MB of memory.
	id := store.NewID()
	converted := filepath.Join(s.tmpDir(), id+".jpg")
	defer os.Remove(converted)
	s.process <- struct{}{}
	info, err := media.Process(context.Background(), src, converted, s.thumbPath(id))
	<-s.process
	if err != nil {
		_ = os.Remove(s.thumbPath(id))
		return store.Item{}, false, err
	}
	if info.Taken.IsZero() {
		info.Taken = u.LastModified
	}
	item := store.Item{ID: id, Owner: u.User, Kind: store.Photo, Name: u.Name, Mime: info.Mime, Hash: hash, Fingerprint: fp, Size: size,
		Width: info.Width, Height: info.Height, Duration: info.Duration, TakenAt: info.Taken.In(time.Local), UploadedAt: time.Now()}
	if info.Video {
		item.Kind = store.Video
	}
	if info.Converted {
		src = converted
		if item.StoredHash, item.StoredFP, item.Size, err = hashFile(src); err != nil {
			return item, false, err
		}
	}
	item.Path, err = s.nas.Store(src, usr.Folder, item.TakenAt, info.Ext, func(n int64) { s.saved.Store(u.ID, n) })
	if err != nil {
		_ = os.Remove(s.thumbPath(id))
		return item, false, err
	}
	s.commitMu.Lock()
	defer s.commitMu.Unlock()
	other, dup := store.Item{}, false
	if found := s.st.Items(func(i store.Item) bool { return !i.Trashed() && same(i) }); len(found) > 0 {
		other, dup = found[0], true // the same photo arrived twice at once
	}
	if !dup {
		if err = s.st.PutItem(item); err == nil {
			return item, false, nil
		}
	}
	_ = os.Remove(s.thumbPath(id))
	_ = s.nas.Remove(item.Path)
	return other, dup, err
}

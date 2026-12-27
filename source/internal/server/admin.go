package server

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/chza26/familycloud-ha/internal/storage"
	"github.com/chza26/familycloud-ha/internal/store"
)

func (s *Server) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/overview", s.signedIn(s.overview))
	mux.HandleFunc("POST /api/admin/users", s.signedIn(s.addUser))
	mux.HandleFunc("PATCH /api/admin/users/{id}", s.signedIn(s.editUser))
	mux.HandleFunc("DELETE /api/admin/users/{id}", s.signedIn(s.deleteUser))
	mux.HandleFunc("POST /api/admin/users/{id}/password", s.signedIn(s.resetPassword))
	mux.HandleFunc("POST /api/admin/users/{id}/link", s.signedIn(s.newLink))
	mux.HandleFunc("GET /api/admin/users/{id}/qr", s.signedIn(s.qrCode))
	mux.HandleFunc("GET /api/admin/folders", s.signedIn(s.folders))
	mux.HandleFunc("POST /api/admin/folder", s.signedIn(s.setFolder))
	mux.HandleFunc("PUT /api/admin/address", s.signedIn(s.setAddress))
	mux.HandleFunc("DELETE /api/admin/events", s.signedIn(func(w http.ResponseWriter, r *http.Request) {
		s.st.ClearEvents()
		reply(w, map[string]bool{"ok": true})
	}))
}

func (s *Server) baseURL() string {
	if u := s.st.Meta("baseURL"); u != "" {
		return u
	}
	if s.cfg.BaseURL != nil {
		return s.cfg.BaseURL()
	}
	return ""
}

type userOut struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Blocked    bool      `json:"blocked"`
	Deleted    bool      `json:"deleted"`
	QuotaGB    int64     `json:"quotaGB"`
	Files      int       `json:"files"`
	Bytes      int64     `json:"bytes"`
	LastUpload time.Time `json:"lastUpload"`
	Link       string    `json:"link"`
}

type batch struct {
	User  string    `json:"user"`
	Files int       `json:"files"`
	At    time.Time `json:"at"`
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL()
	users := []*userOut{}
	byID := map[string]*userOut{}
	for _, u := range s.st.Users() {
		o := &userOut{ID: u.ID, Name: u.Name, Blocked: u.Blocked, Deleted: u.Deleted, QuotaGB: u.QuotaBytes >> 30}
		if base != "" {
			o.Link = base + "/u/" + u.Link
		}
		users = append(users, o)
		byID[u.ID] = o
	}
	all := s.st.Items(func(i store.Item) bool {
		if o := byID[i.Owner]; o != nil {
			o.Files++
			o.Bytes += i.Size
			if i.UploadedAt.After(o.LastUpload) {
				o.LastUpload = i.UploadedAt
			}
		}
		return !i.Trashed()
	})
	users = slices.DeleteFunc(users, func(u *userOut) bool { return u.Deleted && u.Files == 0 })

	// Latest uploads, one line per person and day.
	slices.SortFunc(all, func(a, b store.Item) int { return b.UploadedAt.Compare(a.UploadedAt) })
	recent := []*batch{}
	seen := map[string]*batch{}
	for _, i := range all {
		k := i.Owner + i.UploadedAt.Format("2006-01-02")
		if b := seen[k]; b != nil {
			b.Files++
			continue
		}
		if o := byID[i.Owner]; o != nil && len(recent) < 6 {
			seen[k] = &batch{User: o.Name, Files: 1, At: i.UploadedAt}
			recent = append(recent, seen[k])
		}
	}
	reply(w, map[string]any{"nas": s.nas.Status(), "users": users, "recent": recent, "events": s.st.Events(),
		"baseUrl": base, "baseUrlManual": s.st.Meta("baseURL") != "", "version": s.cfg.Version, "backup": s.st.Meta("backup"), "trashDays": TrashDays})
}

func cleanUserName(name string) (string, string) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 40 {
		return "", "Bitte einen Namen mit höchstens 40 Zeichen eingeben."
	}
	return name, ""
}

var words = strings.Fields("Tanne Fluss Wolke Berg Sonne Insel Garten Kiesel Falke Ahorn Welle Honig Komet Laterne Apfel Birke Drachen Segel Nebel Hafen Kastanie Wiese Muschel Igel Farn Kirsche Lerche Mohn Otter Pinie Quelle Robbe Specht Traube Ufer Veilchen Walnuss Zeder Biber Distel")

func newPassword() string {
	n := func(max int) int { v, _ := rand.Int(rand.Reader, big.NewInt(int64(max))); return int(v.Int64()) }
	return fmt.Sprintf("%s-%s-%d", words[n(len(words))], words[n(len(words))], 1000+n(9000))
}

func (s *Server) addUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string
		Password string
		QuotaGB  int64
	}
	if !read(w, r, &in) {
		return
	}
	name, msg := cleanUserName(in.Name)
	if msg == "" && in.QuotaGB < 0 {
		msg = "Die Obergrenze darf nicht negativ sein."
	}
	pw := in.Password
	if pw == "" {
		pw = newPassword()
	}
	hash := ""
	if msg == "" {
		hash, msg = hashPassword(pw)
	}
	if msg != "" {
		fail(w, http.StatusBadRequest, msg)
		return
	}
	u, err := s.st.AddUser(store.User{ID: store.NewID(), Name: name, Folder: storage.SafeName(name), Link: store.NewID(),
		PasswordHash: hash, QuotaBytes: in.QuotaGB << 30, CreatedAt: time.Now()})
	if errors.Is(err, store.ErrExists) {
		fail(w, http.StatusConflict, "Diesen Namen gibt es schon.")
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	reply(w, map[string]string{"id": u.ID, "password": pw})
}

func (s *Server) editUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name    *string
		Blocked *bool
		QuotaGB *int64
	}
	if !read(w, r, &in) {
		return
	}
	if in.Name != nil {
		name, msg := cleanUserName(*in.Name)
		if msg != "" {
			fail(w, http.StatusBadRequest, msg)
			return
		}
		in.Name = &name
	}
	if in.QuotaGB != nil && *in.QuotaGB < 0 {
		fail(w, http.StatusBadRequest, "Die Obergrenze darf nicht negativ sein.")
		return
	}
	u, err := s.st.UpdateUser(r.PathValue("id"), func(u *store.User) {
		if in.Name != nil {
			u.Name = *in.Name
		}
		if in.Blocked != nil {
			u.Blocked = *in.Blocked
		}
		if in.QuotaGB != nil {
			u.QuotaBytes = *in.QuotaGB << 30
		}
	})
	if errors.Is(err, store.ErrExists) {
		fail(w, http.StatusConflict, "Diesen Namen gibt es schon.")
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	if u.Blocked {
		s.st.EndSessions(u.ID, "")
	}
	reply(w, map[string]bool{"ok": true})
}

// deleteUser closes the account. The photos stay with the family.
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.st.UpdateUser(r.PathValue("id"), func(u *store.User) { u.Deleted, u.PasswordHash, u.Link = true, "", "" })
	if err != nil {
		failErr(w, err)
		return
	}
	s.st.EndSessions(u.ID, "")
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	pw := newPassword()
	hash, _ := hashPassword(pw)
	u, err := s.st.UpdateUser(r.PathValue("id"), func(u *store.User) { u.PasswordHash = hash })
	if err != nil {
		failErr(w, err)
		return
	}
	s.st.EndSessions(u.ID, "")
	reply(w, map[string]string{"password": pw})
}

func (s *Server) newLink(w http.ResponseWriter, r *http.Request) {
	if _, err := s.st.UpdateUser(r.PathValue("id"), func(u *store.User) { u.Link = store.NewID() }); err != nil {
		failErr(w, err)
		return
	}
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) qrCode(w http.ResponseWriter, r *http.Request) {
	u, ok := s.st.User(r.PathValue("id"))
	base := s.baseURL()
	if !ok || u.Deleted || base == "" {
		fail(w, http.StatusNotFound, "Kein Link vorhanden.")
		return
	}
	code, err := qr.Encode(base+"/u/"+u.Link, qr.M)
	if err != nil {
		failErr(w, err)
		return
	}
	var b strings.Builder
	n := code.Size + 8 // quiet zone
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#151630" d="`, n, n, n, n)
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write([]byte(b.String()))
}

func (s *Server) folders(w http.ResponseWriter, _ *http.Request) {
	reply(w, storage.Folders(s.cfg.Bases))
}

// setFolder chooses where the photos live. An existing FamilyCloud is taken
// over if this installation is still empty.
func (s *Server) setFolder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path  string
		Local bool // confirmed: not a network folder
	}
	if !read(w, r, &in) {
		return
	}
	s.folderMu.Lock()
	defer s.folderMu.Unlock()
	known := storage.Folders(s.cfg.Bases)
	at := slices.IndexFunc(known, func(f storage.Folder) bool { return f.Path == filepath.Clean(in.Path) })
	if at < 0 {
		fail(w, http.StatusBadRequest, "Diesen Ordner gibt es nicht.")
		return
	}
	f := known[at]
	if !f.Network && !in.Local {
		fail(w, http.StatusConflict, "Dieser Ordner liegt nicht auf dem NAS, sondern auf dem Home-Assistant-Rechner.")
		return
	}
	id, err := storage.Existing(f.Path)
	if err != nil {
		failErr(w, err)
		return
	}
	mine := s.st.Meta("library")
	imported := false
	switch {
	case id != "" && id == mine: // moved or mounted elsewhere
	case id != "" && s.st.Empty():
		data, err := storage.LatestBackup(f.Path)
		if err == nil {
			err = s.st.Import(data)
			imported = err == nil
		}
		if err != nil {
			fail(w, http.StatusConflict, "In diesem Ordner liegt schon eine FamilyCloud, aber ihre Sicherung lässt sich nicht lesen.")
			return
		}
	case id != "":
		fail(w, http.StatusConflict, "In diesem Ordner liegt schon eine andere FamilyCloud.")
		return
	case len(s.st.Items(func(store.Item) bool { return true })) > 0:
		fail(w, http.StatusConflict, "Es gibt schon Fotos am bisherigen Ort. Verschiebe zuerst den Ordner „FamilyCloud“ dorthin und wähle ihn dann hier aus.")
		return
	default:
		if id = mine; id == "" {
			id = store.NewID()
		}
	}
	root := filepath.Join(f.Path, storage.LibraryDir)
	if existing, _ := storage.Existing(f.Path); existing == "" {
		if _, err := storage.Create(f.Path, id); err != nil {
			fail(w, http.StatusInternalServerError, "In diesen Ordner kann nicht geschrieben werden. Bitte die Rechte des FRITZ!Box-Benutzers prüfen.")
			return
		}
	}
	if err := errors.Join(s.st.SetMeta("library", id), s.st.SetMeta("root", root)); err != nil {
		failErr(w, err)
		return
	}
	s.nas.Set(root, id)
	reply(w, map[string]any{"imported": imported})
}

func (s *Server) setAddress(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL string }
	if !read(w, r, &in) {
		return
	}
	v := strings.TrimRight(strings.TrimSpace(in.URL), "/")
	if v != "" {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
			fail(w, http.StatusBadRequest, "Bitte eine Adresse wie http://192.168.178.20:8090 eingeben.")
			return
		}
	}
	if err := s.st.SetMeta("baseURL", v); err != nil {
		failErr(w, err)
		return
	}
	reply(w, map[string]string{"baseUrl": s.baseURL()})
}

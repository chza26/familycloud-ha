// Package server is FamilyCloud's HTTP API: the family's gallery on the home
// network port and the admin area inside Home Assistant's sidebar (ingress).
package server

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io/fs"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/chza26/familycloud-ha/internal/storage"
	"github.com/chza26/familycloud-ha/internal/store"
)

const (
	cookieName = "familycloud_session"
	TrashDays  = 30
)

type Config struct {
	DataDir string
	Bases   []string // folders in which the NAS may be mounted
	Version string
	BaseURL func() string // address in the home network, asked from Home Assistant
}

type Server struct {
	cfg     Config
	st      *store.Store
	nas     *storage.Storage
	assets  fs.FS
	limiter limiter

	itemMu   sync.Mutex // changes to existing items (trash, restore, purge)
	commitMu sync.Mutex // duplicate check + insert
	uploadMu keyed      // one writer per upload
	saved    sync.Map   // upload ID -> bytes already on the NAS
	process  chan struct{}
	zips     zipTickets
	folderMu sync.Mutex
}

func New(cfg Config, st *store.Store, nas *storage.Storage, assets fs.FS) *Server {
	return &Server{cfg: cfg, st: st, nas: nas, assets: assets, process: make(chan struct{}, 1)}
}

func (s *Server) tmpDir() string   { return filepath.Join(s.cfg.DataDir, "tmp") }
func (s *Server) thumbDir() string { return filepath.Join(s.cfg.DataDir, "thumbs") }

// ---- who is asking ----

type actor struct {
	user  store.User
	admin bool
}

func (a actor) mayDelete(i store.Item) bool { return a.admin || i.Owner == a.user.ID }

type ctxKey int

const (
	actorKey ctxKey = iota
	ingressKey
)

func who(r *http.Request) actor { a, _ := r.Context().Value(actorKey).(actor); return a }

func isIngress(r *http.Request) bool { v, _ := r.Context().Value(ingressKey).(bool); return v }

// signedIn lets signed-in family members through, and the admin in the panel.
func (s *Server) signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a := actor{admin: true}
		if !isIngress(r) {
			c, err := r.Cookie(cookieName)
			if err != nil {
				fail(w, http.StatusUnauthorized, "Bitte anmelden.")
				return
			}
			u, ok := s.st.SessionUser(c.Value)
			if !ok {
				fail(w, http.StatusUnauthorized, "Bitte neu anmelden.")
				return
			}
			a = actor{user: u}
		}
		next(w, r.WithContext(context.WithValue(r.Context(), actorKey, a)))
	}
}

// ---- handlers for the two ports ----

func (s *Server) shared(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/me", s.signedIn(s.me))
	mux.HandleFunc("GET /api/items", s.signedIn(s.listItems))
	mux.HandleFunc("GET /api/items/{id}/thumb", s.signedIn(s.thumb))
	mux.HandleFunc("GET /api/items/{id}/file", s.signedIn(s.file))
	mux.HandleFunc("POST /api/items/trash", s.signedIn(s.trashItems))
	mux.HandleFunc("POST /api/items/restore", s.signedIn(s.restoreItems))
	mux.HandleFunc("POST /api/items/purge", s.signedIn(s.purgeItems))
	mux.HandleFunc("POST /api/zip", s.signedIn(s.zipTicket))
	mux.HandleFunc("GET /api/zip/{ticket}", s.signedIn(s.zip))
	mux.HandleFunc("GET /api/albums", s.signedIn(s.listAlbums))
	mux.HandleFunc("POST /api/albums", s.signedIn(s.addAlbum))
	mux.HandleFunc("PATCH /api/albums/{id}", s.signedIn(s.renameAlbum))
	mux.HandleFunc("DELETE /api/albums/{id}", s.signedIn(s.removeAlbum))
	mux.HandleFunc("POST /api/albums/{id}/items", s.signedIn(s.albumItems))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	files := http.FileServerFS(s.assets)
	mux.Handle("GET /assets/", files)
	mux.Handle("GET /apple-touch-icon.png", files)
	mux.Handle("GET /favicon.png", files)
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /u/{link}", s.index)
}

// Handler serves the family on the home network port.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.shared(mux)
	mux.HandleFunc("GET /api/link/{link}", s.linkName)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("POST /api/password", s.signedIn(s.changePassword))
	mux.HandleFunc("POST /api/uploads", s.signedIn(s.startUpload))
	mux.HandleFunc("PATCH /api/uploads/{id}", s.signedIn(s.uploadChunk))
	mux.HandleFunc("GET /api/uploads/{id}", s.signedIn(s.uploadState))
	mux.HandleFunc("POST /api/uploads/{id}/finish", s.signedIn(s.finishUpload))
	mux.HandleFunc("DELETE /api/uploads/{id}", s.signedIn(s.cancelUpload))
	return headers(localOnly(http.NewCrossOriginProtection().Handler(mux)))
}

// supervisorIP is the only address allowed on the ingress port.
var supervisorIP = "172.30.32.2"

var ingressPathRe = regexp.MustCompile(`^/api/hassio_ingress/[A-Za-z0-9_-]+$`)

// IngressHandler serves the admin area. Home Assistant has already signed the
// administrator in and forwards the requests through the Supervisor.
func (s *Server) IngressHandler() http.Handler {
	mux := http.NewServeMux()
	s.shared(mux)
	s.adminRoutes(mux)
	return headers(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || host != supervisorIP {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ingressKey, true)))
	}))
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

var proxyHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "True-Client-Ip"}

// localOnly refuses requests that did not come directly from the home network.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := true
		for _, h := range proxyHeaders {
			ok = ok && r.Header.Get(h) == ""
		}
		ip := net.ParseIP(clientIP(r))
		if !ok || ip == nil || !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
			http.Error(w, "FamilyCloud ist nur im Heimnetz erreichbar.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	host, _, _ = strings.Cut(host, "%")
	return host
}

// index delivers the app with the path below which the browser sees it.
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	page, err := fs.ReadFile(s.assets, "index.html")
	if err != nil {
		http.Error(w, "Oberfläche fehlt", http.StatusInternalServerError)
		return
	}
	base := "/"
	if p := r.Header.Get("X-Ingress-Path"); isIngress(r) && ingressPathRe.MatchString(p) {
		base = p + "/"
	}
	cfg, _ := json.Marshal(map[string]any{"admin": isIngress(r), "version": s.cfg.Version, "link": r.PathValue("link")})
	inject := `<head><base href="` + html.EscapeString(base) + `"><script>window.__FC__=` + string(cfg) + `</script>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write([]byte(strings.Replace(string(page), "<head>", inject, 1)))
}

// ---- helpers ----

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func failErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, "Nicht gefunden.")
	case errors.Is(err, storage.ErrOffline):
		fail(w, http.StatusServiceUnavailable, err.Error())
	default:
		log.Printf("Fehler: %v", err)
		fail(w, http.StatusInternalServerError, err.Error())
	}
}

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(into); err != nil {
		fail(w, http.StatusBadRequest, "Ungültige Anfrage.")
		return false
	}
	return true
}

// keyed hands out one mutex per key.
type keyed struct{ m sync.Map }

func (k *keyed) lock(key string) func() {
	v, _ := k.m.LoadOrStore(key, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// limiter slows down password guessing.
type limiter struct {
	mu   sync.Mutex
	fail map[string][]time.Time
}

const (
	maxFailures = 8
	failWindow  = 15 * time.Minute
)

func (l *limiter) blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	keep := l.fail[key][:0:0]
	for _, t := range l.fail[key] {
		if time.Since(t) < failWindow {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(l.fail, key)
	} else {
		l.fail[key] = keep
	}
	return len(keep) >= maxFailures
}

func (l *limiter) add(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fail == nil {
		l.fail = map[string][]time.Time{}
	}
	l.fail[key] = append(l.fail[key], time.Now())
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fail, key)
}

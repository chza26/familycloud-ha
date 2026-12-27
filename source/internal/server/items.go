package server

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chza26/familycloud-ha/internal/media"
	"github.com/chza26/familycloud-ha/internal/store"
)

type itemOut struct {
	ID         string    `json:"id"`
	Owner      string    `json:"owner"`
	Kind       string    `json:"kind"`
	TakenAt    time.Time `json:"takenAt"`
	UploadedAt time.Time `json:"uploadedAt"`
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	Duration   float64   `json:"duration"`
	Size       int64     `json:"size"`
	File       string    `json:"file"`
	Mine       bool      `json:"mine"` // may delete
	DaysLeft   int       `json:"daysLeft,omitempty"`
}

func (s *Server) out(a actor, i store.Item) itemOut {
	o := itemOut{ID: i.ID, Owner: i.Owner, Kind: i.Kind, TakenAt: i.TakenAt, UploadedAt: i.UploadedAt, Width: i.Width,
		Height: i.Height, Duration: i.Duration, Size: i.Size, File: fileName(i), Mine: a.mayDelete(i)}
	if i.Trashed() {
		o.DaysLeft = max(0, TrashDays-int(time.Since(i.DeletedAt).Hours()/24))
	}
	return o
}

func fileName(i store.Item) string {
	return i.TakenAt.In(time.Local).Format("2006-01-02_15-04-05") + filepath.Ext(i.Path)
}

const pageSize = 150

func (s *Server) listItems(w http.ResponseWriter, r *http.Request) {
	a, q := who(r), r.URL.Query()
	trash := q.Get("trash") == "1"
	owner := q.Get("owner")
	var album map[string]bool
	if id := q.Get("album"); id != "" {
		al, ok := s.st.Album(id)
		if !ok {
			fail(w, http.StatusNotFound, "Dieses Album gibt es nicht mehr.")
			return
		}
		album = map[string]bool{}
		for _, i := range al.Items {
			album[i] = true
		}
	}
	all := s.st.Items(func(i store.Item) bool {
		return i.Trashed() == trash && (owner == "" || i.Owner == owner) && (album == nil || album[i.ID]) && (!trash || a.mayDelete(i))
	})
	if after := q.Get("after"); after != "" { // <unix nanoseconds>_<id>
		ts, id, _ := strings.Cut(after, "_")
		n, _ := strconv.ParseInt(ts, 10, 64)
		mark := store.Item{ID: id, TakenAt: time.Unix(0, n)}
		at := slices.IndexFunc(all, func(i store.Item) bool { return store.Before(mark, i) })
		if at < 0 {
			at = len(all)
		}
		all = all[at:]
	}
	next := ""
	if len(all) > pageSize {
		all = all[:pageSize]
		last := all[pageSize-1]
		next = strconv.FormatInt(last.TakenAt.UnixNano(), 10) + "_" + last.ID
	}
	list := make([]itemOut, len(all))
	for n, i := range all {
		list[n] = s.out(a, i)
	}
	reply(w, map[string]any{"items": list, "next": next})
}

// visible finds an item; the trash is only open to those who may delete.
func (s *Server) visible(w http.ResponseWriter, r *http.Request) (store.Item, bool) {
	i, ok := s.st.Item(r.PathValue("id"))
	if !ok || (i.Trashed() && !who(r).mayDelete(i)) {
		fail(w, http.StatusNotFound, "Nicht gefunden.")
		return i, false
	}
	return i, true
}

func (s *Server) thumbPath(id string) string { return filepath.Join(s.thumbDir(), id+".jpg") }

func (s *Server) thumb(w http.ResponseWriter, r *http.Request) {
	i, ok := s.visible(w, r)
	if !ok {
		return
	}
	p := s.thumbPath(i.ID)
	if _, err := os.Stat(p); err != nil && !s.rebuildThumb(r.Context(), i) {
		fail(w, http.StatusNotFound, "Keine Vorschau.")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeFile(w, r, p)
}

// rebuildThumb restores a preview that got lost, e.g. after a reinstallation.
func (s *Server) rebuildThumb(ctx context.Context, i store.Item) bool {
	src, err := s.nas.Path(i.Path)
	if err != nil {
		return false
	}
	select {
	case s.process <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	defer func() { <-s.process }()
	tmp := filepath.Join(s.tmpDir(), i.ID+".rebuild")
	defer os.Remove(tmp)
	if _, err := media.Process(ctx, src, tmp, s.thumbPath(i.ID)); err != nil {
		return false
	}
	_, err = os.Stat(s.thumbPath(i.ID))
	return err == nil
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	i, ok := s.visible(w, r)
	if !ok {
		return
	}
	f, err := s.nas.Open(i.Path)
	if os.IsNotExist(err) {
		fail(w, http.StatusNotFound, "Die Datei liegt nicht mehr auf dem NAS.")
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Type", i.Mime)
	kind := "inline"
	if r.URL.Query().Get("download") == "1" {
		kind = "attachment"
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType(kind, map[string]string{"filename": fileName(i)}))
	http.ServeContent(w, r, "", i.UploadedAt, f)
}

type idList struct {
	IDs    []string `json:"ids"`
	Remove bool     `json:"remove"`
}

// each applies fn to all given items the actor may delete.
func (s *Server) each(w http.ResponseWriter, r *http.Request, trashed bool, fn func(store.Item) error) {
	var in idList
	if !read(w, r, &in) {
		return
	}
	s.itemMu.Lock()
	defer s.itemMu.Unlock()
	done, denied := 0, 0
	for _, id := range in.IDs {
		i, ok := s.st.Item(id)
		if !ok || i.Trashed() != trashed {
			continue
		}
		if !who(r).mayDelete(i) {
			denied++
			continue
		}
		if err := fn(i); err != nil {
			failErr(w, err)
			return
		}
		done++
	}
	if done == 0 && denied > 0 {
		fail(w, http.StatusForbidden, "Du kannst nur eigene Fotos löschen.")
		return
	}
	reply(w, map[string]int{"done": done, "denied": denied})
}

func (s *Server) trashItems(w http.ResponseWriter, r *http.Request) {
	s.each(w, r, false, func(i store.Item) error {
		to, err := s.nas.Trash(i.Path, i.ID)
		if os.IsNotExist(err) {
			return s.forget(i) // deleted on the NAS by hand
		}
		if err != nil {
			return err
		}
		i.OrigPath, i.Path, i.DeletedAt = i.Path, to, time.Now()
		return s.st.PutItem(i)
	})
}

func (s *Server) restore(i store.Item) error {
	to, err := s.nas.Move(i.Path, i.OrigPath)
	if err != nil {
		return err
	}
	i.Path, i.OrigPath, i.DeletedAt = to, "", time.Time{}
	return s.st.PutItem(i)
}

func (s *Server) restoreItems(w http.ResponseWriter, r *http.Request) { s.each(w, r, true, s.restore) }

func (s *Server) purgeItems(w http.ResponseWriter, r *http.Request) { s.each(w, r, true, s.purge) }

func (s *Server) purge(i store.Item) error {
	if err := s.nas.Remove(i.Path); err != nil {
		return err
	}
	return s.forget(i)
}

func (s *Server) forget(i store.Item) error {
	_ = os.Remove(s.thumbPath(i.ID))
	return s.st.RemoveItem(i.ID)
}

// Housekeeping empties the trash, drops abandoned uploads and saves the
// catalogue to the NAS. It runs at start and then every hour.
func (s *Server) Housekeeping(now time.Time) {
	for _, u := range s.st.Uploads() {
		if u.State != store.UploadProcessing && now.Sub(u.Updated) > 3*24*time.Hour {
			s.dropUpload(u.ID)
		}
	}
	if s.nas.Ready() != nil {
		return
	}
	s.itemMu.Lock()
	for _, i := range s.st.Items(func(i store.Item) bool {
		return i.Trashed() && now.Sub(i.DeletedAt) > TrashDays*24*time.Hour
	}) {
		if err := s.purge(i); err != nil {
			log.Printf("Papierkorb: %v", err)
			break
		}
	}
	s.itemMu.Unlock()
	if day := now.Format("2006-01-02"); s.st.Meta("backup") != day && !s.st.Empty() {
		data, err := s.st.Export()
		if err == nil {
			err = s.nas.SaveBackup(data, now)
		}
		if err != nil {
			log.Printf("Sicherung: %v", err)
			return
		}
		_ = s.st.SetMeta("backup", day)
	}
}

// ---- several files as ZIP ----

type zipTickets struct {
	mu sync.Mutex
	m  map[string]zipJob
}

type zipJob struct {
	user string
	ids  []string
	at   time.Time
}

func (s *Server) zipTicket(w http.ResponseWriter, r *http.Request) {
	var in idList
	if !read(w, r, &in) {
		return
	}
	s.zips.mu.Lock()
	defer s.zips.mu.Unlock()
	if s.zips.m == nil {
		s.zips.m = map[string]zipJob{}
	}
	for k, j := range s.zips.m {
		if time.Since(j.at) > time.Hour {
			delete(s.zips.m, k)
		}
	}
	id := store.NewID()
	s.zips.m[id] = zipJob{who(r).user.ID, in.IDs, time.Now()}
	reply(w, map[string]string{"ticket": id})
}

func (s *Server) zip(w http.ResponseWriter, r *http.Request) {
	s.zips.mu.Lock()
	job, ok := s.zips.m[r.PathValue("ticket")]
	s.zips.mu.Unlock()
	if !ok || job.user != who(r).user.ID {
		fail(w, http.StatusNotFound, "Der Download ist abgelaufen.")
		return
	}
	if err := s.nas.Ready(); err != nil {
		failErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="FamilyCloud-%s.zip"`, time.Now().Format("2006-01-02")))
	z := zip.NewWriter(w)
	used := map[string]int{}
	for _, id := range job.ids {
		i, ok := s.st.Item(id)
		if !ok || i.Trashed() {
			continue
		}
		f, err := s.nas.Open(i.Path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			panic(http.ErrAbortHandler) // the browser must notice the broken file
		}
		name := fileName(i)
		if used[name]++; used[name] > 1 {
			ext := filepath.Ext(name)
			name = fmt.Sprintf("%s_%d%s", strings.TrimSuffix(name, ext), used[name], ext)
		}
		e, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: i.TakenAt})
		if err == nil {
			_, err = io.Copy(e, f)
		}
		f.Close()
		if err != nil {
			panic(http.ErrAbortHandler)
		}
	}
	_ = z.Close()
}

// ---- albums ----

type albumOut struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Owner     string    `json:"owner"`
	Count     int       `json:"count"`
	Cover     string    `json:"cover"`
	Mine      bool      `json:"mine"` // may rename and delete
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Server) albumOut(a actor, al store.Album) albumOut {
	o := albumOut{ID: al.ID, Name: al.Name, Owner: al.Owner, Mine: a.admin || al.Owner == a.user.ID, CreatedAt: al.CreatedAt}
	var newest store.Item
	for _, id := range al.Items {
		if i, ok := s.st.Item(id); ok && !i.Trashed() {
			o.Count++
			if newest.ID == "" || store.Before(i, newest) {
				newest = i
			}
		}
	}
	o.Cover = newest.ID
	return o
}

func (s *Server) listAlbums(w http.ResponseWriter, r *http.Request) {
	out := []albumOut{}
	for _, al := range s.st.Albums() {
		out = append(out, s.albumOut(who(r), al))
	}
	reply(w, out)
}

func albumName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct{ Name string }
	if !read(w, r, &in) {
		return "", false
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 80 {
		fail(w, http.StatusBadRequest, "Bitte einen Namen mit höchstens 80 Zeichen eingeben.")
		return "", false
	}
	return name, true
}

func (s *Server) addAlbum(w http.ResponseWriter, r *http.Request) {
	name, ok := albumName(w, r)
	if !ok {
		return
	}
	al := store.Album{ID: store.NewID(), Name: name, Owner: who(r).user.ID, CreatedAt: time.Now()}
	if err := s.st.PutAlbum(al); err != nil {
		failErr(w, err)
		return
	}
	reply(w, s.albumOut(who(r), al))
}

func (s *Server) ownAlbum(w http.ResponseWriter, r *http.Request) (store.Album, bool) {
	al, ok := s.st.Album(r.PathValue("id"))
	if !ok {
		fail(w, http.StatusNotFound, "Dieses Album gibt es nicht mehr.")
		return al, false
	}
	if a := who(r); !a.admin && al.Owner != a.user.ID {
		fail(w, http.StatusForbidden, "Nur wer das Album angelegt hat, kann es ändern.")
		return al, false
	}
	return al, true
}

func (s *Server) renameAlbum(w http.ResponseWriter, r *http.Request) {
	al, ok := s.ownAlbum(w, r)
	if !ok {
		return
	}
	name, ok := albumName(w, r)
	if !ok {
		return
	}
	al, err := s.st.ChangeAlbum(al.ID, func(a *store.Album) { a.Name = name })
	if err != nil {
		failErr(w, err)
		return
	}
	reply(w, s.albumOut(who(r), al))
}

func (s *Server) removeAlbum(w http.ResponseWriter, r *http.Request) {
	al, ok := s.ownAlbum(w, r)
	if !ok {
		return
	}
	if err := s.st.RemoveAlbum(al.ID); err != nil {
		failErr(w, err)
		return
	}
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) albumItems(w http.ResponseWriter, r *http.Request) {
	var in idList
	if !read(w, r, &in) {
		return
	}
	in.IDs = slices.DeleteFunc(in.IDs, func(id string) bool { _, ok := s.st.Item(id); return !ok })
	al, err := s.st.ChangeAlbum(r.PathValue("id"), func(a *store.Album) {
		for _, id := range in.IDs {
			at := slices.Index(a.Items, id)
			if in.Remove && at >= 0 {
				a.Items = slices.Delete(a.Items, at, at+1)
			}
			if !in.Remove && at < 0 {
				a.Items = append(a.Items, id)
			}
		}
	})
	if err != nil {
		failErr(w, err)
		return
	}
	reply(w, s.albumOut(who(r), al))
}

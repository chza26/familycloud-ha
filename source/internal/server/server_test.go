package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chza26/familycloud-ha/internal/storage"
	"github.com/chza26/familycloud-ha/internal/store"
)

type env struct {
	t     *testing.T
	s     *Server
	share string
	nas   string // simulated NAS folder below share
}

func init() { bcryptCost = 4 }

func setup(t *testing.T, share string) *env {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"tmp", "thumbs"} {
		os.MkdirAll(filepath.Join(dir, d), 0o700)
	}
	if share == "" {
		share = t.TempDir()
		os.Mkdir(filepath.Join(share, "fritznas"), 0o755)
	}
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := New(Config{DataDir: dir, Bases: []string{share}, BaseURL: func() string { return "http://192.168.178.20:8090" }}, st,
		storage.New("", ""), fstest.MapFS{"index.html": {Data: []byte("<head></head>")}})
	return &env{t, s, share, filepath.Join(share, "fritznas")}
}

func (e *env) do(admin bool, cookie, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rd = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, path, rd)
	h := e.s.Handler()
	r.RemoteAddr = "192.168.178.30:5000"
	if admin {
		h, r.RemoteAddr = e.s.IngressHandler(), supervisorIP+":1"
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func (e *env) json(admin bool, cookie, method, path string, body any, want int) map[string]any {
	e.t.Helper()
	w := e.do(admin, cookie, method, path, body)
	if w.Code != want {
		e.t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func (e *env) chooseNAS() {
	e.t.Helper()
	e.json(true, "", "POST", "/api/admin/folder", map[string]any{"path": e.nas, "local": true}, 200)
}

// user creates an account and signs in.
func (e *env) user(name string, quotaGB int) (id, cookie string) {
	e.t.Helper()
	o := e.json(true, "", "POST", "/api/admin/users", map[string]any{"name": name, "quotaGB": quotaGB}, 200)
	w := e.do(false, "", "POST", "/api/login", map[string]any{"name": strings.ToUpper(name), "password": o["password"]})
	if w.Code != 200 {
		e.t.Fatal(w.Body)
	}
	return o["id"].(string), w.Result().Cookies()[0].Value
}

func sample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../media/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (e *env) start(cookie string, data []byte, album string, want int) map[string]any {
	e.t.Helper()
	fp, _ := fingerprint(bytes.NewReader(data), int64(len(data)))
	return e.json(false, cookie, "POST", "/api/uploads", map[string]any{"name": "IMG_1.HEIC", "size": len(data), "fingerprint": fp,
		"lastModified": time.Date(2026, 5, 1, 12, 0, 0, 0, time.Local).UnixMilli(), "album": album}, want)
}

func (e *env) finish(cookie, id string) map[string]any {
	e.t.Helper()
	e.json(false, cookie, "POST", "/api/uploads/"+id+"/finish", nil, 200)
	for range 500 {
		o := e.json(false, cookie, "GET", "/api/uploads/"+id, nil, 200)
		if o["state"] != "processing" {
			return o
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("processing never ended")
	return nil
}

func (e *env) upload(cookie string, data []byte, album string) map[string]any {
	e.t.Helper()
	o := e.start(cookie, data, album, 200)
	if o["state"] != "receiving" {
		return o
	}
	id := o["id"].(string)
	e.json(false, cookie, "PATCH", fmt.Sprintf("/api/uploads/%s?offset=0", id), data, 200)
	return e.finish(cookie, id)
}

func (e *env) items(admin bool, cookie, query string) []map[string]any {
	e.t.Helper()
	var o struct{ Items []map[string]any }
	w := e.do(admin, cookie, "GET", "/api/items?"+query, nil)
	if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil || w.Code != 200 {
		e.t.Fatal(w.Code, w.Body)
	}
	return o.Items
}

func ids(v ...any) map[string]any { return map[string]any{"ids": v} }

func TestUploadToNAS(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	_, anna := e.user("Anna", 0)
	o := e.upload(anna, sample(t, "foto.heic"), "")
	if o["state"] != "done" {
		t.Fatal(o)
	}
	p := filepath.Join(e.nas, "FamilyCloud/Anna/2026/07/2026-07-14_18-30-12.jpg")
	stored, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	w := e.do(false, anna, "GET", "/api/items/"+o["item"].(string)+"/file?download=1", nil)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), stored) || !strings.Contains(w.Header().Get("Content-Disposition"), "2026-07-14_18-30-12.jpg") {
		t.Fatal(w.Code, w.Header())
	}
	if w := e.do(false, anna, "GET", "/api/items/"+o["item"].(string)+"/thumb", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	// Video with range requests, as Safari needs them.
	v := e.upload(anna, sample(t, "film.mov"), "")
	r := httptest.NewRequest("GET", "/api/items/"+v["item"].(string)+"/file", nil)
	r.RemoteAddr = "192.168.178.30:1"
	r.Header.Set("Range", "bytes=0-1")
	r.AddCookie(&http.Cookie{Name: cookieName, Value: anna})
	rec := httptest.NewRecorder()
	e.s.Handler().ServeHTTP(rec, r)
	if rec.Code != 206 || rec.Body.Len() != 2 || rec.Header().Get("Content-Type") != "video/quicktime" {
		t.Fatal(rec.Code, rec.Header())
	}
	if left, _ := os.ReadDir(e.s.tmpDir()); len(left) != 0 {
		t.Fatal("temporary files left behind", left)
	}
}

func TestDuplicatesAreSkipped(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	_, anna := e.user("Anna", 0)
	_, ben := e.user("Ben", 0)
	first := e.upload(anna, sample(t, "foto.heic"), "")
	al := e.json(false, ben, "POST", "/api/albums", map[string]any{"name": "Urlaub"}, 200)
	again := e.start(ben, sample(t, "foto.heic"), al["id"].(string), 200)
	if again["state"] != "duplicate" || again["item"] != first["item"] {
		t.Fatal(again)
	}
	if n := len(e.items(false, ben, "album="+al["id"].(string))); n != 1 {
		t.Fatal("duplicate must still land in the album", n)
	}
	// The JPEG that FamilyCloud made is recognised as well.
	conv := e.do(false, ben, "GET", "/api/items/"+first["item"].(string)+"/file", nil).Body.Bytes()
	if o := e.start(ben, conv, "", 200); o["state"] != "duplicate" {
		t.Fatal(o)
	}
	// In the trash: uploading it again brings it back.
	e.json(false, anna, "POST", "/api/items/trash", ids(first["item"]), 200)
	if o := e.start(anna, sample(t, "foto.heic"), "", 200); o["state"] != "duplicate" || len(e.items(false, anna, "")) != 1 {
		t.Fatal(o)
	}
}

func TestInterruptedUploadContinues(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	_, anna := e.user("Anna", 0)
	data := sample(t, "film.mov")
	id := e.start(anna, data, "", 200)["id"].(string)
	e.json(false, anna, "PATCH", "/api/uploads/"+id+"?offset=0", data[:50000], 200)
	if o := e.json(false, anna, "PATCH", "/api/uploads/"+id+"?offset=0", data, 409); o["offset"] != 50000.0 {
		t.Fatal(o)
	}
	e.json(false, anna, "POST", "/api/uploads/"+id+"/finish", nil, 409)
	o := e.start(anna, data, "", 200) // page was reloaded
	if o["id"] != id || o["offset"] != 50000.0 {
		t.Fatal(o)
	}
	e.json(false, anna, "PATCH", "/api/uploads/"+id+"?offset=50000", data[50000:], 200)
	if o := e.finish(anna, id); o["state"] != "done" {
		t.Fatal(o)
	}
	got, _ := os.ReadFile(filepath.Join(e.nas, "FamilyCloud", e.s.st.Items(func(store.Item) bool { return true })[0].Path))
	if !bytes.Equal(got, data) {
		t.Fatal("video changed")
	}
}

func TestNothingIsWrittenWithoutNAS(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	_, anna := e.user("Anna", 0)
	e.start(anna, sample(t, "foto.heic"), "", 503)
	e.chooseNAS()
	data := sample(t, "foto.heic")
	id := e.start(anna, data, "", 200)["id"].(string)
	e.json(false, anna, "PATCH", "/api/uploads/"+id+"?offset=0", data, 200)

	// The mount disappears; an empty local folder is left in its place.
	os.Rename(e.nas, e.nas+"-weg")
	os.Mkdir(e.nas, 0o755)
	if o := e.finish(anna, id); o["state"] != "error" || o["error"] != storage.ErrOffline.Error() {
		t.Fatal(o)
	}
	if left, _ := os.ReadDir(e.nas); len(left) != 0 {
		t.Fatal("wrote to the local disk", left)
	}
	e.start(anna, sample(t, "bild.png"), "", 503)

	os.Remove(e.nas)
	os.Rename(e.nas+"-weg", e.nas)
	e.s.nas.Probe()
	if o := e.finish(anna, id); o["state"] != "done" {
		t.Fatal("retry failed", o)
	}
}

func TestRightsAndTrash(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	annaID, anna := e.user("Anna", 0)
	_, ben := e.user("Ben", 0)
	it := e.upload(anna, sample(t, "foto.heic"), "")["item"]
	if l := e.items(false, ben, "owner="+annaID); len(l) != 1 || l[0]["mine"] != false {
		t.Fatal("Ben must see Anna's photo", l)
	}
	e.json(false, ben, "POST", "/api/items/trash", ids(it), 403)
	e.json(false, anna, "POST", "/api/items/trash", ids(it), 200)
	if len(e.items(false, ben, "")) != 0 || len(e.items(false, ben, "trash=1")) != 0 || len(e.items(false, anna, "trash=1")) != 1 {
		t.Fatal("trash visibility")
	}
	if w := e.do(false, ben, "GET", "/api/items/"+it.(string)+"/file", nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
	e.json(false, ben, "POST", "/api/items/purge", ids(it), 403)
	e.json(false, anna, "POST", "/api/items/restore", ids(it), 200)
	if _, err := os.Stat(filepath.Join(e.nas, "FamilyCloud/Anna/2026/07/2026-07-14_18-30-12.jpg")); err != nil {
		t.Fatal(err)
	}
	e.json(true, "", "POST", "/api/items/trash", ids(it), 200) // admin may delete everything
	e.s.Housekeeping(time.Now().Add(29 * 24 * time.Hour))
	if len(e.items(true, "", "trash=1")) != 1 {
		t.Fatal("emptied too early")
	}
	e.s.Housekeeping(time.Now().Add(31 * 24 * time.Hour))
	if len(e.items(true, "", "trash=1")) != 0 {
		t.Fatal("trash not emptied")
	}
	if left, _ := os.ReadDir(filepath.Join(e.nas, "FamilyCloud/Papierkorb")); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestAlbums(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	_, anna := e.user("Anna", 0)
	_, ben := e.user("Ben", 0)
	it := e.upload(anna, sample(t, "foto.heic"), "")["item"]
	al := e.json(false, anna, "POST", "/api/albums", map[string]any{"name": " Garten "}, 200)["id"].(string)
	o := e.json(false, ben, "POST", "/api/albums/"+al+"/items", ids(it, "gibtsnicht", it), 200)
	if o["count"] != 1.0 || o["name"] != "Garten" || o["cover"] != it {
		t.Fatal(o)
	}
	e.json(false, ben, "PATCH", "/api/albums/"+al, map[string]any{"name": "X"}, 403)
	e.json(false, ben, "DELETE", "/api/albums/"+al, nil, 403)
	e.json(false, anna, "DELETE", "/api/albums/"+al, nil, 200)
	if len(e.items(false, anna, "")) != 1 {
		t.Fatal("deleting an album must keep the photos")
	}
}

func TestAccess(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	id, anna := e.user("Anna", 0)
	for _, p := range []string{"/api/items", "/api/me", "/api/albums"} {
		if w := e.do(false, "", "GET", p, nil); w.Code != 401 {
			t.Fatal(p, w.Code)
		}
	}
	if w := e.do(false, anna, "GET", "/api/admin/overview", nil); w.Code != 404 {
		t.Fatal("admin area reachable for the family", w.Code)
	}
	// Admin port from anywhere but the Supervisor, family port from outside.
	r := httptest.NewRequest("GET", "/api/admin/overview", nil)
	r.RemoteAddr = "192.168.178.30:1"
	w := httptest.NewRecorder()
	e.s.IngressHandler().ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
	for _, change := range []func(*http.Request){func(r *http.Request) { r.RemoteAddr = "8.8.8.8:1" }, func(r *http.Request) { r.Header.Set("X-Forwarded-For", "8.8.8.8") }} {
		r = httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "192.168.178.30:1"
		change(r)
		w = httptest.NewRecorder()
		e.s.Handler().ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
	// Foreign websites cannot act on behalf of a signed-in user.
	r = httptest.NewRequest("POST", "/api/albums", strings.NewReader(`{"name":"x"}`))
	r.RemoteAddr = "192.168.178.30:1"
	r.Header.Set("Origin", "http://boese.example")
	r.AddCookie(&http.Cookie{Name: cookieName, Value: anna})
	w = httptest.NewRecorder()
	e.s.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}

	e.json(true, "", "PATCH", "/api/admin/users/"+id, map[string]any{"blocked": true}, 200)
	if w := e.do(false, anna, "GET", "/api/me", nil); w.Code != 401 {
		t.Fatal("blocked user still in", w.Code)
	}
	for range maxFailures {
		e.json(false, "", "POST", "/api/login", map[string]any{"name": "Anna", "password": "falsch"}, 401)
	}
	e.json(false, "", "POST", "/api/login", map[string]any{"name": "Anna", "password": "falsch"}, 429)
}

func TestPasswordAndDelete(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	id, anna := e.user("Anna", 0)
	e.upload(anna, sample(t, "foto.heic"), "")
	e.json(false, anna, "POST", "/api/password", map[string]any{"old": "falsch", "new": "neues-passwort"}, 400)
	pw := e.json(true, "", "POST", "/api/admin/users/"+id+"/password", nil, 200)["password"]
	if w := e.do(false, anna, "GET", "/api/me", nil); w.Code != 401 {
		t.Fatal("old session must end")
	}
	c := e.do(false, "", "POST", "/api/login", map[string]any{"name": "Anna", "password": pw}).Result().Cookies()[0].Value
	e.json(false, c, "POST", "/api/password", map[string]any{"old": pw, "new": "neues-passwort"}, 200)
	e.json(false, c, "GET", "/api/me", nil, 200)

	e.json(true, "", "DELETE", "/api/admin/users/"+id, nil, 200)
	e.json(false, "", "POST", "/api/login", map[string]any{"name": "Anna", "password": "neues-passwort"}, 401)
	if len(e.items(true, "", "")) != 1 {
		t.Fatal("photos must survive the account")
	}
	e.user("Anna", 0) // same name again gets its own folder
	folders := map[string]bool{}
	for _, u := range e.s.st.Users() {
		folders[u.Folder] = true
	}
	if !folders["Anna"] || !folders["Anna-2"] {
		t.Fatal(folders)
	}
}

func TestQuotaAndBadFile(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	id, anna := e.user("Anna", 1)
	fp := strings.Repeat("a", 64)
	e.json(false, anna, "POST", "/api/uploads", map[string]any{"name": "a", "size": 2 << 30, "fingerprint": fp}, 507)
	e.json(true, "", "PATCH", "/api/admin/users/"+id, map[string]any{"quotaGB": 0}, 200)
	if o := e.upload(anna, []byte("<html>kein Foto</html>"), ""); o["state"] != "error" {
		t.Fatal(o)
	}
	if ev := e.json(true, "", "GET", "/api/admin/overview", nil, 200)["events"].([]any); len(ev) != 2 {
		t.Fatal(ev)
	}
}

func TestPagesAndZip(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	id, anna := e.user("Anna", 0)
	same := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	for n := range pageSize*2 + 7 {
		e.s.st.PutItem(store.Item{ID: fmt.Sprintf("%04d", n), Owner: id, TakenAt: same.Add(time.Duration(n/3) * time.Hour), Path: "x.jpg"})
	}
	seen, after := map[string]bool{}, ""
	for page := 0; ; page++ {
		var o struct {
			Items []struct{ ID string }
			Next  string
		}
		json.Unmarshal(e.do(false, anna, "GET", "/api/items?after="+after, nil).Body.Bytes(), &o)
		for _, i := range o.Items {
			if seen[i.ID] {
				t.Fatal("twice", i.ID)
			}
			seen[i.ID] = true
		}
		if after = o.Next; after == "" {
			break
		}
	}
	if len(seen) != pageSize*2+7 {
		t.Fatal(len(seen))
	}
	a, b := e.upload(anna, sample(t, "foto.heic"), "")["item"], e.upload(anna, sample(t, "film.mov"), "")["item"]
	tk := e.json(false, anna, "POST", "/api/zip", ids(a, b), 200)["ticket"].(string)
	body := e.do(false, anna, "GET", "/api/zip/"+tk, nil).Body.Bytes()
	z, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil || len(z.File) != 2 {
		t.Fatal(err)
	}
}

func TestReinstallTakesOverBackup(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	_, anna := e.user("Anna", 0)
	it := e.upload(anna, sample(t, "foto.heic"), "")["item"].(string)
	e.s.Housekeeping(time.Now())

	n := setup(t, e.share)
	if o := n.json(true, "", "POST", "/api/admin/folder", map[string]any{"path": n.nas, "local": true}, 200); o["imported"] != true {
		t.Fatal(o)
	}
	if len(n.s.st.Users()) != 1 || len(n.items(true, "", "")) != 1 {
		t.Fatal("not restored")
	}
	if w := n.do(true, "", "GET", "/api/items/"+it+"/thumb", nil); w.Code != 200 {
		t.Fatal("preview not rebuilt", w.Code)
	}
	// An installation with its own data must not take over a foreign library.
	x := setup(t, e.share)
	x.user("Ben", 0)
	x.json(true, "", "POST", "/api/admin/folder", map[string]any{"path": x.nas, "local": true}, 409)
}

func TestIndexAndQR(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	id, _ := e.user("Anna", 0)
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = supervisorIP + ":1"
	r.Header.Set("X-Ingress-Path", "/api/hassio_ingress/AbC-1")
	w := httptest.NewRecorder()
	e.s.IngressHandler().ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `<base href="/api/hassio_ingress/AbC-1/">`) || !strings.Contains(w.Body.String(), `"admin":true`) {
		t.Fatal(w.Body)
	}
	if w := e.do(true, "", "GET", "/api/admin/users/"+id+"/qr", nil); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "<svg") {
		t.Fatal(w.Code)
	}
}

func TestAbandonedUploadsReserveNothing(t *testing.T) {
	t.Parallel()
	e := setup(t, "")
	e.chooseNAS()
	id, anna := e.user("Anna", 0)
	huge := store.Upload{ID: "alt", User: id, Size: 1 << 50, State: store.UploadReceiving}
	e.s.st.PutUpload(huge)
	e.start(anna, sample(t, "film.mov"), "", 507) // still running: does not fit
	if ev := e.s.st.Events(); len(ev) != 1 || ev[0].User != "Anna" {
		t.Fatal("admin not told", ev)
	}
	huge.State = store.UploadError
	e.s.st.PutUpload(huge)
	if o := e.upload(anna, sample(t, "film.mov"), ""); o["state"] != "done" {
		t.Fatal(o)
	}
}

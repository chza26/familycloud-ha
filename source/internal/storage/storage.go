// Package storage writes media to the library folder on the NAS. The folder is
// recognised by a marker file: if the NAS is not mounted, the marker is missing
// and nothing is written, so uploads never fill the Home Assistant disk.
package storage

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	LibraryDir = "FamilyCloud"
	sysDir     = ".familycloud"
	markerFile = "bibliothek"
	TrashDir   = "Papierkorb"
	probeEvery = 10 * time.Second
	probeLimit = 20 * time.Second // a sleeping USB disk needs time to spin up
	keepBackup = 7

	// Reserve stays free on the NAS, for backups and moving files.
	Reserve = 50 << 20
)

var ErrOffline = errors.New("Das NAS ist gerade nicht erreichbar. Bitte später noch einmal versuchen.")

type Status struct {
	Configured bool   `json:"configured"`
	Online     bool   `json:"online"`
	Root       string `json:"root"`
	Total      int64  `json:"total"`
	Free       int64  `json:"free"`
	Error      string `json:"error"`
	// SpaceUnknown: the NAS reports the size of another disk. A FRITZ!Box
	// answers for its small internal memory even below a USB disk's folder.
	SpaceUnknown bool `json:"spaceUnknown"`
}

type Storage struct {
	mu     sync.RWMutex
	root   string // .../FamilyCloud
	id     string
	status Status
	nameMu sync.Mutex
	busy   atomic.Int64 // files being written
}

func New(root, id string) *Storage {
	s := &Storage{root: root, id: id}
	s.Probe()
	return s
}

// Run keeps the status current.
func (s *Storage) Run() {
	for range time.Tick(probeEvery) {
		s.Probe()
	}
}

func (s *Storage) Set(root, id string) {
	s.mu.Lock()
	s.root, s.id = root, id
	s.mu.Unlock()
	s.Probe()
}

func (s *Storage) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

func (s *Storage) current() (string, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.root, s.id
}

// Probe checks the marker and free space. A hanging network mount counts as
// offline after probeLimit.
func (s *Storage) Probe() Status {
	root, id := s.current()
	st := Status{Configured: root != "", Root: root}
	if root != "" {
		done := make(chan Status, 1)
		go func() {
			r := st
			if err := checkMarker(root, id); err != nil {
				r.Error = err.Error()
			} else if total, free, err := space(root); err != nil {
				r.Error = err.Error()
			} else {
				r.Online, r.Total, r.Free = true, total, free
				r.SpaceUnknown = spaceUnknown(root, total, networkMounts(), space)
			}
			done <- r
		}()
		select {
		case st = <-done:
		case <-time.After(probeLimit):
			// While a long video is being written the NAS answers slowly. That
			// is no outage; a real one makes the writing fail.
			if old := s.Status(); s.busy.Load() > 0 && old.Online {
				return old
			}
			st.Error = "Zeitüberschreitung"
		}
	}
	s.mu.Lock()
	if s.root == root {
		s.status = st
	}
	s.mu.Unlock()
	return st
}

// spaceUnknown reports whether root lies in a subfolder of a network mount
// for which the NAS only repeats the numbers of the mount itself.
func spaceUnknown(root string, total int64, mounts []string, space func(string) (int64, int64, error)) bool {
	parent := filepath.Dir(root)
	for _, m := range mounts {
		if strings.HasPrefix(parent, m+"/") {
			t, _, err := space(m)
			return err == nil && t == total
		}
	}
	return false
}

// Room returns an error if size bytes certainly do not fit on the NAS.
func (s *Storage) Room(size, pending int64) error {
	st := s.Status()
	if st.SpaceUnknown || st.Free >= size+pending+Reserve {
		return nil
	}
	return fmt.Errorf("Auf dem NAS ist nicht genug Platz: Die Datei braucht %s, frei sind noch %s.", mb(size), mb(max(0, st.Free-pending-Reserve)))
}

func mb(n int64) string {
	if n >= 10<<30 {
		return fmt.Sprintf("%d GB", n>>30)
	}
	return fmt.Sprintf("%d MB", (n+1<<20-1)>>20)
}

func space(dir string) (total, free int64, err error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err != nil {
		return 0, 0, err
	}
	return int64(fs.Blocks) * int64(fs.Bsize), int64(fs.Bavail) * int64(fs.Bsize), nil
}

// FreeBytes reports the free space of a local directory.
func FreeBytes(dir string) int64 {
	_, free, _ := space(dir)
	return free
}

func readMarker(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, sysDir, markerFile))
	return strings.TrimSpace(string(raw)), err
}

func checkMarker(root, id string) error {
	got, err := readMarker(root)
	if err != nil {
		return errors.New("Der Ordner ist nicht erreichbar")
	}
	if got != id {
		return errors.New("Der Ordner gehört zu einer anderen FamilyCloud")
	}
	return nil
}

// ready verifies directly before writing that the NAS is really there.
func (s *Storage) ready() (string, error) {
	root, id := s.current()
	if root == "" {
		return "", errors.New("Es ist noch kein NAS-Ordner eingerichtet.")
	}
	if !s.Status().Online || checkMarker(root, id) != nil {
		return "", ErrOffline
	}
	return root, nil
}

func (s *Storage) Ready() error { _, err := s.ready(); return err }

// Existing returns the library ID found below parent, "" if there is none.
func Existing(parent string) (string, error) {
	id, err := readMarker(filepath.Join(parent, LibraryDir))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return id, err
}

// Create prepares a new library below parent and returns its root.
func Create(parent, id string) (string, error) {
	root := filepath.Join(parent, LibraryDir)
	if err := os.MkdirAll(filepath.Join(root, sysDir), 0o775); err != nil {
		return "", err
	}
	return root, os.WriteFile(filepath.Join(root, sysDir, markerFile), []byte(id+"\n"), 0o664)
}

// Folder is a place the admin can choose for the library.
type Folder struct {
	Path    string `json:"path"`
	Network bool   `json:"network"`
	Library bool   `json:"library"` // already contains a FamilyCloud
	Free    int64  `json:"free"`
	Total   int64  `json:"total"`
}

// Folders lists network mounts and their first-level folders below bases,
// then the remaining local folders.
func Folders(bases []string) []Folder {
	mounts := networkMounts()
	seen := map[string]bool{}
	out := []Folder{}
	add := func(p string) {
		if seen[p] {
			return
		}
		seen[p] = true
		f := Folder{Path: p}
		for _, m := range mounts {
			f.Network = f.Network || p == m || strings.HasPrefix(p, m+"/")
		}
		id, _ := Existing(p)
		f.Library = id != ""
		f.Total, f.Free, _ = space(p)
		out = append(out, f)
	}
	sub := func(dir string) []string {
		res := []string{}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != LibraryDir {
				res = append(res, filepath.Join(dir, e.Name()))
			}
		}
		return res
	}
	for _, b := range bases {
		for _, d := range sub(b) {
			add(d)
			if slices.Contains(mounts, d) {
				for _, dd := range sub(d) {
					add(dd)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Network && !out[j].Network })
	return out
}

func networkMounts() []string {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	defer f.Close()
	return parseMounts(f)
}

func parseMounts(r io.Reader) []string {
	out := []string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		left, right, ok := strings.Cut(sc.Text(), " - ")
		l, rr := strings.Fields(left), strings.Fields(right)
		if !ok || len(l) < 5 || len(rr) < 1 {
			continue
		}
		switch rr[0] {
		case "cifs", "smb3", "nfs", "nfs4":
			out = append(out, strings.ReplaceAll(l[4], `\040`, " "))
		}
	}
	return out
}

// Store copies a local file into the library and returns its relative path:
// <folder>/2026/12/2026-12-24_18-30-12.jpg. progress is told the bytes written.
func (s *Storage) Store(src, folder string, taken time.Time, ext string, progress func(int64)) (string, error) {
	s.busy.Add(1)
	defer s.busy.Add(-1)
	root, err := s.ready()
	if err != nil {
		return "", err
	}
	info, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if err := s.Room(info.Size(), 0); err != nil {
		return "", err
	}
	tmpDir := filepath.Join(root, sysDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o775); err != nil {
		return "", s.wrap(err)
	}
	tmp := filepath.Join(tmpDir, filepath.Base(src)+".part")
	defer os.Remove(tmp)
	if err := copyFile(src, tmp, info.Size(), progress); err != nil {
		return "", s.wrap(err)
	}
	_ = os.Chtimes(tmp, taken, taken)
	rel := filepath.Join(folder, taken.Format("2006"), taken.Format("01"), taken.Format("2006-01-02_15-04-05")+ext)
	return s.move(root, tmp, rel)
}

// move renames an absolute path to rel, adding a number if rel is taken.
func (s *Storage) move(root, from, rel string) (string, error) {
	s.nameMu.Lock()
	defer s.nameMu.Unlock()
	ext := filepath.Ext(rel)
	base := strings.TrimSuffix(rel, ext)
	for n := 2; ; n++ {
		_, err := os.Lstat(filepath.Join(root, rel))
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", s.wrap(err)
		}
		rel = fmt.Sprintf("%s_%d%s", base, n, ext)
	}
	to := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(to), 0o775); err != nil {
		return "", s.wrap(err)
	}
	if err := os.Rename(from, to); err != nil {
		return "", s.wrap(err)
	}
	return rel, nil
}

type counter struct {
	w    io.Writer
	n    int64
	tell func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	c.tell(c.n)
	return n, err
}

func copyFile(src, dst string, size int64, progress func(int64)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	n, err := io.CopyBuffer(&counter{w: out, tell: progress}, struct{ io.Reader }{in}, make([]byte, 1<<20))
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	info, err := os.Stat(dst)
	if err != nil {
		return err
	}
	if n != size || info.Size() != size {
		return errors.New("Die Datei kam unvollständig auf dem NAS an.")
	}
	return nil
}

// wrap turns low-level errors into something a family member understands.
func (s *Storage) wrap(err error) error {
	switch {
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return errors.New("Auf dem NAS ist nicht mehr genug Platz.")
	case errors.Is(err, syscall.EFBIG):
		return errors.New("Die Datei ist zu groß für den USB-Speicher (mit FAT32 höchstens 4 GB).")
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.EROFS):
		return errors.New("Auf das NAS darf nicht geschrieben werden. Bitte die Rechte des FRITZ!Box-Benutzers prüfen.")
	}
	if !s.Probe().Online {
		return ErrOffline
	}
	return fmt.Errorf("Fehler beim Schreiben auf das NAS: %w", err)
}

func (s *Storage) Open(rel string) (*os.File, error) {
	root, err := s.ready()
	if err != nil {
		return nil, err
	}
	return os.Open(filepath.Join(root, rel))
}

// Path returns the absolute path for tools such as ffmpeg.
func (s *Storage) Path(rel string) (string, error) {
	root, err := s.ready()
	return filepath.Join(root, rel), err
}

func (s *Storage) Trash(rel, id string) (string, error) {
	return s.Move(rel, filepath.Join(TrashDir, id+filepath.Ext(rel)))
}

func (s *Storage) Move(rel, to string) (string, error) {
	root, err := s.ready()
	if err != nil {
		return "", err
	}
	return s.move(root, filepath.Join(root, rel), to)
}

// Remove deletes a file for good; a file that is already gone is fine.
func (s *Storage) Remove(rel string) error {
	root, err := s.ready()
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(root, rel)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return s.wrap(err)
	}
	return nil
}

// SaveBackup writes the catalogue next to the photos and keeps one per day.
func (s *Storage) SaveBackup(data []byte, now time.Time) error {
	root, err := s.ready()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, sysDir)
	name := filepath.Join(dir, "sicherung-"+now.Format("2006-01-02")+".json")
	if err := os.WriteFile(name+".part", data, 0o600); err != nil {
		return s.wrap(err)
	}
	if err := os.Rename(name+".part", name); err != nil {
		return s.wrap(err)
	}
	old, _ := filepath.Glob(filepath.Join(dir, "sicherung-*.json"))
	sort.Strings(old)
	for len(old) > keepBackup {
		_ = os.Remove(old[0])
		old = old[1:]
	}
	return nil
}

// LatestBackup reads the newest backup below a library's parent folder.
func LatestBackup(parent string) ([]byte, error) {
	all, _ := filepath.Glob(filepath.Join(parent, LibraryDir, sysDir, "sicherung-*.json"))
	if len(all) == 0 {
		return nil, os.ErrNotExist
	}
	sort.Strings(all)
	return os.ReadFile(all[len(all)-1])
}

// SafeName makes a user's name usable as a folder name on SMB shares.
func SafeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`\/:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" || strings.EqualFold(name, TrashDir) {
		name = "Nutzer " + name
	}
	return strings.TrimSpace(name)
}

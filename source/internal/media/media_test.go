package media

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func run(t *testing.T, src string) (Info, string, string) {
	t.Helper()
	d := t.TempDir()
	out, thumb := filepath.Join(d, "o.jpg"), filepath.Join(d, "t.jpg")
	info, err := Process(context.Background(), src, out, thumb)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return info, out, thumb
}

func size(t *testing.T, p string) (int, int, string) {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, format, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	return c.Width, c.Height, format
}

func TestHEICBecomesJPEG(t *testing.T) {
	info, out, thumb := run(t, "testdata/foto.heic")
	if w, h, f := size(t, out); w != 1200 || h != 900 || f != "jpeg" {
		t.Fatalf("out %dx%d %s", w, h, f)
	}
	if got := info.Taken.Format("2006-01-02 15:04:05"); got != "2026-07-14 18:30:12" || !info.Converted || info.Ext != ".jpg" {
		t.Fatalf("%+v", info)
	}
	data, _ := os.ReadFile(out)
	tiff, icc := jpegMeta(data)
	ex := parseTIFF(tiff, false)
	if ex.taken.IsZero() || ex.orientation != 1 {
		t.Fatalf("EXIF lost: %+v", ex)
	}
	if len(icc) == 0 {
		t.Fatal("colour profile lost")
	}
	if w, h, _ := size(t, thumb); w != 560 || h != 420 {
		t.Fatalf("thumb %dx%d", w, h)
	}
}

func TestJPEGStaysAndThumbIsUpright(t *testing.T) {
	info, out, thumb := run(t, "testdata/hochkant.jpg")
	if _, err := os.Stat(out); err == nil || info.Converted {
		t.Fatal("a JPEG must not be re-encoded")
	}
	if info.Width != 900 || info.Height != 1200 {
		t.Fatalf("%+v", info)
	}
	if w, h, _ := size(t, thumb); w != 420 || h != 560 {
		t.Fatalf("thumb %dx%d", w, h)
	}
}

func TestPNG(t *testing.T) {
	info, out, _ := run(t, "testdata/bild.png")
	if _, _, f := size(t, out); f != "jpeg" || !info.Taken.IsZero() {
		t.Fatalf("%s %+v", f, info)
	}
}

func TestVideo(t *testing.T) {
	info, _, thumb := run(t, "testdata/film.mov")
	if !info.Video || info.Ext != ".mov" || info.Duration < 2.9 || info.Duration > 3.1 || info.Width != 640 {
		t.Fatalf("%+v", info)
	}
	if !info.Taken.Equal(time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatal(info.Taken)
	}
	if _, h, _ := size(t, thumb); h != 420 {
		t.Fatal(h)
	}
}

func TestDamagedAndForeignFiles(t *testing.T) {
	d := t.TempDir()
	heic, _ := os.ReadFile("testdata/foto.heic")
	jpg, _ := os.ReadFile("testdata/hochkant.jpg")
	mov, _ := os.ReadFile("testdata/film.mov")
	for name, data := range map[string][]byte{
		"leer": {}, "html": []byte("<html><script>alert(1)</script></html>"), "heic": heic[:len(heic)/2], "heic2": heic[:200],
		"jpg": jpg[:200], "mov": mov[:3000],
	} {
		p := filepath.Join(d, name)
		os.WriteFile(p, data, 0o600)
		if _, err := Process(context.Background(), p, p+".out", p+".thumb"); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestLarge(t *testing.T) {
	dir := os.Getenv("SAMPLES")
	if dir == "" {
		t.Skip("SAMPLES not set")
	}
	all, _ := filepath.Glob(dir + "/*.*")
	for _, p := range all {
		start := time.Now()
		run(t, p)
		t.Logf("%s: %v", filepath.Base(p), time.Since(start).Round(time.Millisecond))
	}
}

func TestCompleteMovie(t *testing.T) {
	if !completeMovie("testdata/film.mov") {
		t.Fatal("whole video not recognised")
	}
	mov, _ := os.ReadFile("testdata/film.mov")
	p := filepath.Join(t.TempDir(), "halb.mov")
	os.WriteFile(p, mov[:len(mov)-500], 0o600)
	if completeMovie(p) {
		t.Fatal("cut off video accepted")
	}
}

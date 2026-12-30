// Package media recognises uploaded files, turns photos into JPEG, reads the
// capture date and makes preview images.
package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/gen2brain/h265/heic"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var ErrUnsupported = errors.New("Dieses Dateiformat wird nicht unterstützt.")

const (
	maxPixels   = 120_000_000
	thumbSide   = 420 // shorter side, sharp on an iPhone's three-column grid
	jpegQuality = 92
)

type Info struct {
	Video     bool
	Ext       string
	Mime      string
	Converted bool // Out holds a new JPEG
	Width     int
	Height    int
	Duration  float64
	Taken     time.Time // zero if the file does not say
}

// kind recognises a file by its first bytes; names and types sent by the
// browser are not trusted.
func kind(head []byte) (format, ext, mime string) {
	switch {
	case bytes.HasPrefix(head, []byte("\xFF\xD8\xFF")):
		return "jpeg", ".jpg", "image/jpeg"
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return "png", ".png", "image/png"
	case bytes.HasPrefix(head, []byte("GIF8")):
		return "gif", ".gif", "image/gif"
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return "webp", ".webp", "image/webp"
	case bytes.HasPrefix(head, []byte("\x1A\x45\xDF\xA3")):
		return "video", ".mkv", "video/x-matroska"
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		switch brand := string(head[8:12]); brand {
		case "heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1":
			return "heic", ".heic", "image/heic"
		case "avif", "avis", "crx ":
			return "", "", ""
		case "qt  ":
			return "video", ".mov", "video/quicktime"
		default:
			return "video", ".mp4", "video/mp4"
		}
	case len(head) >= 8 && (string(head[4:8]) == "moov" || string(head[4:8]) == "wide" || string(head[4:8]) == "mdat"):
		return "video", ".mov", "video/quicktime"
	}
	return "", "", ""
}

// Process inspects src. Photos that are not JPEG (or an animated GIF) are
// written to out as JPEG. A preview is written to thumb if possible.
func Process(ctx context.Context, src, out, thumb string) (info Info, err error) {
	defer func() { // a damaged file must never take the app down
		if r := recover(); r != nil {
			err = fmt.Errorf("Die Datei ist beschädigt.")
		}
	}()
	f, err := os.Open(src)
	if err != nil {
		return info, err
	}
	head := make([]byte, 32)
	n, _ := io.ReadFull(f, head)
	f.Close()
	format, ext, mime := kind(head[:n])
	info.Ext, info.Mime = ext, mime
	switch format {
	case "":
		return info, ErrUnsupported
	case "video":
		info.Video = true
		return info, video(ctx, src, thumb, &info)
	}

	data, err := os.ReadFile(src)
	if err != nil {
		return info, err
	}
	var img image.Image
	var tiff, icc []byte
	orientation := 1
	if format == "heic" {
		cfg, err := heic.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width*cfg.Height > maxPixels {
			return info, errors.New("Das Foto lässt sich nicht lesen.")
		}
		dec, ci, err := heic.DecodeColor(bytes.NewReader(data), heic.Options{AutoRotate: true, FrameSizeLimit: maxPixels})
		if err != nil {
			return info, errors.New("Das Foto lässt sich nicht lesen.")
		}
		img, icc = dec, ci.ICCP
		if raw, err := heic.RawExif(bytes.NewReader(data)); err == nil {
			tiff = bytes.Clone(raw)
			info.Taken = parseTIFF(tiff, true).taken
		}
	} else {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width*cfg.Height > maxPixels {
			return info, errors.New("Das Foto lässt sich nicht lesen.")
		}
		img, _, err = image.Decode(bytes.NewReader(data))
		if err != nil {
			return info, errors.New("Das Foto ist beschädigt oder unvollständig.")
		}
		switch format {
		case "jpeg":
			tiff, icc = jpegMeta(data)
		case "png":
			tiff = pngExif(data)
		}
		ex := parseTIFF(tiff, false)
		info.Taken = ex.taken
		if format == "jpeg" {
			orientation = ex.orientation
		}
	}

	b := img.Bounds()
	info.Width, info.Height = b.Dx(), b.Dy()
	if orientation >= 5 {
		info.Width, info.Height = info.Height, info.Width
	}

	if format != "jpeg" && format != "gif" {
		info.Ext, info.Mime, info.Converted = ".jpg", "image/jpeg", true
		flat := flatten(img)
		img = flat
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return info, err
		}
		if format == "png" {
			parseTIFF(tiff, true)
		}
		if err := os.WriteFile(out, withMeta(buf.Bytes(), tiff, icc), 0o600); err != nil {
			return info, err
		}
	}
	return info, writeThumb(img, orientation, icc, thumb)
}

// flatten puts the image on white: JPEG has no transparency.
func flatten(img image.Image) *image.RGBA {
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Over)
	return dst
}

func writeThumb(img image.Image, orientation int, icc []byte, path string) error {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if s := min(w, h); s > thumbSide {
		w, h = w*thumbSide/s, h*thumbSide/s
	}
	w, h = min(w, thumbSide*3), min(h, thumbSide*3) // extreme panoramas
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(small, small.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.BiLinear.Scale(small, small.Bounds(), img, b, draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, orient(small, orientation), &jpeg.Options{Quality: 80}); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, withMeta(buf.Bytes(), nil, icc), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// orient turns the pixels the way the EXIF orientation asks for.
func orient(src *image.RGBA, o int) image.Image {
	if o <= 1 || o > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			copy(dst.Pix[dst.PixOffset(dx, dy):][:4], src.Pix[src.PixOffset(x, y):][:4])
		}
	}
	return dst
}

func video(ctx context.Context, src, thumb string, info *Info) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries",
		"format=duration:format_tags:stream=codec_type,width,height:stream_side_data=rotation", "-of", "json", src).Output()
	var missing *exec.Error
	if errors.As(err, &missing) {
		return nil // no ffmpeg: store the video without preview
	}
	if err != nil {
		if completeMovie(src) {
			return nil // unknown to ffprobe, but whole: better kept than refused
		}
		return errors.New("Das Video ist beschädigt oder unvollständig.")
	}
	var p struct {
		Format struct {
			Duration string            `json:"duration"`
			Tags     map[string]string `json:"tags"`
		} `json:"format"`
		Streams []struct {
			Type     string `json:"codec_type"`
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			SideData []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	found := false
	for _, s := range p.Streams {
		if s.Type != "video" || found {
			continue
		}
		found = true
		info.Width, info.Height = s.Width, s.Height
		for _, d := range s.SideData {
			if r := int(d.Rotation) % 180; r != 0 {
				info.Width, info.Height = s.Height, s.Width
			}
		}
	}
	if !found {
		return ErrUnsupported
	}
	info.Duration, _ = strconv.ParseFloat(p.Format.Duration, 64)
	for _, k := range []string{"com.apple.quicktime.creationdate", "creation_time"} {
		if info.Taken = parseVideoTime(p.Format.Tags[k]); !info.Taken.IsZero() {
			break
		}
	}
	at := min(1, info.Duration/2)
	scale := fmt.Sprintf("scale='if(lt(iw,ih),%d,-2)':'if(lt(iw,ih),-2,%d)'", thumbSide, thumbSide)
	tmp := thumb + ".tmp"
	defer os.Remove(tmp)
	if err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-y", "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", src,
		"-frames:v", "1", "-vf", scale, "-q:v", "4", "-f", "mjpeg", tmp).Run(); err == nil {
		if st, err := os.Stat(tmp); err == nil && st.Size() > 0 {
			return os.Rename(tmp, thumb)
		}
	}
	return nil // a missing preview is no reason to reject the video
}

// completeMovie checks that an MP4/MOV has its index and that no part is cut off.
func completeMovie(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false
	}
	moov := false
	for at := int64(0); at < info.Size(); {
		var h [16]byte
		n, _ := f.ReadAt(h[:], at)
		if n < 8 {
			return false
		}
		size := int64(binary.BigEndian.Uint32(h[:]))
		switch {
		case size == 1 && n == 16:
			size = int64(binary.BigEndian.Uint64(h[8:]))
		case size == 0:
			size = info.Size() - at
		}
		if size < 8 || size > info.Size()-at {
			return false
		}
		moov = moov || string(h[4:8]) == "moov"
		at += size
	}
	return moov
}

// CleanName strips paths from an uploaded file name.
func CleanName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimSpace(name[strings.LastIndex(name, "/")+1:])
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	return name
}

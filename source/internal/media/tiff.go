package media

import (
	"bytes"
	"encoding/binary"
	"strings"
	"time"
)

type exifInfo struct {
	taken       time.Time
	orientation int
}

// parseTIFF reads the few EXIF tags FamilyCloud needs. If upright is set, the
// orientation tag in raw is set to 1 in place (the pixels are already turned).
func parseTIFF(raw []byte, upright bool) exifInfo {
	info := exifInfo{orientation: 1}
	if len(raw) < 8 {
		return info
	}
	var bo binary.ByteOrder
	switch string(raw[:4]) {
	case "II*\x00":
		bo = binary.LittleEndian
	case "MM\x00*":
		bo = binary.BigEndian
	default:
		return info
	}
	dates := map[uint16]string{}
	var walk func(off uint32, sub bool)
	walk = func(off uint32, sub bool) {
		if int64(off)+2 > int64(len(raw)) {
			return
		}
		n := int(bo.Uint16(raw[off:]))
		for i := range n {
			p := int(off) + 2 + i*12
			if p+12 > len(raw) {
				return
			}
			tag, count, val := bo.Uint16(raw[p:]), bo.Uint32(raw[p+4:]), bo.Uint32(raw[p+8:])
			switch tag {
			case 0x0112:
				if !sub {
					if o := int(bo.Uint16(raw[p+8:])); o >= 1 && o <= 8 {
						info.orientation = o
					}
					if upright {
						bo.PutUint16(raw[p+8:], 1)
					}
				}
			case 0x0132, 0x9003, 0x9004:
				if count >= 19 && int64(val)+19 <= int64(len(raw)) {
					dates[tag] = string(raw[val : val+19])
				}
			case 0x8769:
				if !sub {
					walk(val, true)
				}
			}
		}
	}
	walk(bo.Uint32(raw[4:]), false)
	for _, tag := range []uint16{0x9003, 0x9004, 0x0132} {
		t, err := time.ParseInLocation("2006:01:02 15:04:05", dates[tag], time.Local)
		if err == nil && plausible(t) {
			info.taken = t
			break
		}
	}
	return info
}

func plausible(t time.Time) bool {
	return t.Year() >= 1900 && t.Before(time.Now().Add(48*time.Hour))
}

// jpegMeta finds the EXIF block and the colour profile of a JPEG.
func jpegMeta(data []byte) (tiff, icc []byte) {
	for p := 2; p+4 <= len(data) && data[p] == 0xFF; {
		m := data[p+1]
		if m == 0xFF {
			p++
			continue
		}
		if m == 0xDA || m == 0xD9 {
			break
		}
		n := int(binary.BigEndian.Uint16(data[p+2:]))
		if n < 2 || p+2+n > len(data) {
			break
		}
		seg := data[p+4 : p+2+n]
		if m == 0xE1 && tiff == nil && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			tiff = seg[6:]
		}
		if m == 0xE2 && bytes.HasPrefix(seg, []byte("ICC_PROFILE\x00")) && len(seg) > 14 {
			icc = append(icc, seg[14:]...)
		}
		p += 2 + n
	}
	return tiff, icc
}

// pngExif returns the eXIf chunk of a PNG (iPhone screenshots have one).
func pngExif(data []byte) []byte {
	for p := 8; p+12 <= len(data); {
		n := int64(binary.BigEndian.Uint32(data[p:]))
		if int64(p)+12+n > int64(len(data)) {
			break
		}
		if string(data[p+4:p+8]) == "eXIf" {
			return bytes.Clone(data[p+8 : int64(p)+8+n])
		}
		p += int(12 + n)
	}
	return nil
}

// withMeta inserts EXIF and colour profile after the SOI marker of a JPEG.
func withMeta(jpg, tiff, icc []byte) []byte {
	var b bytes.Buffer
	b.Write(jpg[:2])
	seg := func(marker byte, head string, body []byte) {
		b.Write([]byte{0xFF, marker})
		_ = binary.Write(&b, binary.BigEndian, uint16(2+len(head)+len(body)))
		b.WriteString(head)
		b.Write(body)
	}
	if len(tiff) > 0 && len(tiff) <= 65000 {
		seg(0xE1, "Exif\x00\x00", tiff)
	}
	if len(icc) > 0 {
		const max = 65000
		total := (len(icc) + max - 1) / max
		for i := 0; i < total && total < 256; i++ {
			seg(0xE2, "ICC_PROFILE\x00"+string([]byte{byte(i + 1), byte(total)}), icc[i*max:min(len(icc), (i+1)*max)])
		}
	}
	b.Write(jpg[2:])
	return b.Bytes()
}

func parseVideoTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700", "2006-01-02T15:04:05.000000Z"} {
		if t, err := time.Parse(layout, s); err == nil && t.Year() > 1970 && plausible(t) {
			return t.In(time.Local)
		}
	}
	return time.Time{}
}

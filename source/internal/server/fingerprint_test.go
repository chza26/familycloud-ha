package server

import (
	"bytes"
	"testing"
)

// Same values as web/src/fingerprint.test.ts: browser and server must agree.
func TestFingerprintMatchesBrowser(t *testing.T) {
	for n, want := range map[int]string{
		1000:    "fb9b2f49a2b113ea932168f70e417cb737e11cceb8ba435f35fa4bb8b46a2ffe",
		3000001: "01fbc925785750e299f5c6c2bb4d29054bf9a759e5a6b7a01440b4c6916405fb",
	} {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(i * 7)
		}
		if got, _ := fingerprint(bytes.NewReader(data), int64(n)); got != want {
			t.Errorf("%d: %s", n, got)
		}
	}
}

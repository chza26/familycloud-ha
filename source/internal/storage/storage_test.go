package storage

import (
	"slices"
	"strings"
	"testing"
)

func TestParseMounts(t *testing.T) {
	in := `36 35 98:0 / /data rw,noatime shared:1 - ext4 /dev/sda1 rw
40 35 0:50 / /share/fritz\040nas rw,relatime master:2 - cifs //192.168.178.1/fritz.nas rw,vers=3.0
41 35 0:51 / /media/nfs rw - nfs4 host:/x rw`
	if got := parseMounts(strings.NewReader(in)); !slices.Equal(got, []string{"/share/fritz nas", "/media/nfs"}) {
		t.Fatal(got)
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{"Jörg": "Jörg", "../../etc": "-..-etc", "a/b:c": "a-b-c", "...": "Nutzer", "Papierkorb": "Nutzer Papierkorb"} {
		if got := SafeName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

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

func TestSpaceUnknown(t *testing.T) {
	sizes := map[string]int64{"/share/nas": 352, "/share/big": 1000}
	sp := func(p string) (int64, int64, error) { return sizes[p], 0, nil }
	mounts := []string{"/share/nas", "/share/big"}
	for _, c := range []struct {
		root  string
		total int64
		want  bool
	}{
		{"/share/nas/FamilyCloud", 352, false},     // directly on the internal memory
		{"/share/nas/USB/FamilyCloud", 352, true},  // USB disk, numbers of the internal memory
		{"/share/nas/USB/FamilyCloud", 900, false}, // USB disk, own numbers
		{"/share/lokal/FamilyCloud", 352, false},
	} {
		if got := spaceUnknown(c.root, c.total, mounts, sp); got != c.want {
			t.Errorf("%s %d: %v", c.root, c.total, got)
		}
	}
}

func TestRoom(t *testing.T) {
	s := &Storage{status: Status{Online: true, Total: 352 << 20, Free: 344 << 20}}
	if err := s.Room(100<<20, 0); err != nil {
		t.Fatal(err)
	}
	err := s.Room(800<<20, 0)
	if err == nil || !strings.Contains(err.Error(), "braucht 800 MB, frei sind noch 294 MB") {
		t.Fatal(err)
	}
	s.status.SpaceUnknown = true
	if err := s.Room(800<<20, 0); err != nil {
		t.Fatal(err)
	}
}

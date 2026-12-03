package hpak

import (
	"bytes"
	"crypto/md5"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	blobs := [][]byte{[]byte("WAD3-first"), []byte("WAD3-second-blob")}
	entries := []Entry{
		{Name: "tempdecal.wad", Type: TypeDecal, Flags: 4, MD5: md5.Sum(blobs[0]), Player: 3},
		{Name: "tempdecal.wad", Type: TypeDecal, Flags: 4, MD5: md5.Sum(blobs[1])},
	}
	data := Encode(entries, blobs)
	p, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Entries) != 2 {
		t.Fatalf("got %d entries", len(p.Entries))
	}
	for i, e := range p.Entries {
		if !bytes.Equal(p.Data(e), blobs[i]) || e.MD5 != entries[i].MD5 || e.Type != TypeDecal || e.Name != "tempdecal.wad" {
			t.Fatalf("entry %d mismatch: %+v", i, e)
		}
	}
	if p.Entries[0].Player != 3 {
		t.Fatalf("player not kept")
	}
}

func TestBrokenInput(t *testing.T) {
	data := Encode([]Entry{{Name: "x", Type: TypeDecal}}, [][]byte{[]byte("abc")})
	for cut := range data {
		_, _ = Parse(data[:cut])
	}
	if _, err := Parse([]byte("HPAK\x02\x00\x00\x00")); err == nil {
		t.Fatal("expected error")
	}
}

func TestGameFile(t *testing.T) {
	dir := os.Getenv("HLG_GAME_DIR")
	if dir == "" {
		t.Skip("HLG_GAME_DIR not set")
	}
	data, err := os.ReadFile(filepath.Join(dir, "cstrike", "custom.hpk"))
	if err != nil {
		t.Skip("no custom.hpk")
	}
	p, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range p.Entries {
		if md5.Sum(p.Data(e)) != e.MD5 {
			t.Errorf("md5 mismatch for entry %+v", e)
		}
	}
	t.Logf("%d entries", len(p.Entries))
}

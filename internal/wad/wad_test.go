package wad

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testTex(w, h int, kind Kind) *MipTex {
	m := &MipTex{Name: SprayLumpName, Width: w, Height: h}
	for lvl := range MipLevels {
		px := make([]byte, (w>>lvl)*(h>>lvl))
		for i := range px {
			px[i] = byte(i % 256)
		}
		m.Mips[lvl] = px
	}
	for i := range m.Palette {
		m.Palette[i] = [3]uint8{uint8(i), uint8(255 - i), uint8(i / 2)}
	}
	if kind == KindColor {
		m.Palette[255] = TransparentBlue
	} else {
		m.Palette[255] = [3]uint8{255, 120, 24}
	}
	return m
}

func TestSprayRoundTrip(t *testing.T) {
	for _, size := range [][2]int{{64, 64}, {128, 112}, {256, 256}, {16, 256}} {
		src := testTex(size[0], size[1], KindColor)
		data := EncodeSpray(src)
		got, err := ValidateSpray(data)
		if err != nil {
			t.Fatalf("%v: ValidateSpray: %v", size, err)
		}
		if got.Width != src.Width || got.Height != src.Height || got.Palette != src.Palette {
			t.Fatalf("%v: header or palette mismatch", size)
		}
		for lvl := range MipLevels {
			if string(got.Mips[lvl]) != string(src.Mips[lvl]) {
				t.Fatalf("%v: mip %d mismatch", size, lvl)
			}
		}
		if got.Kind() != KindColor {
			t.Fatalf("expected colour decal")
		}
		if len(data)%4 != 0 {
			t.Fatalf("file size %d is not 4-byte aligned", len(data))
		}
	}
}

func TestSprayLayoutMatchesGame(t *testing.T) {
	// The game's own 64x64 tempdecal.wad is 6296 bytes with a 6252 byte lump.
	data := EncodeSpray(testTex(64, 64, KindGradient))
	if len(data) != 6296 {
		t.Fatalf("size = %d, want 6296", len(data))
	}
	lumps, err := Parse(data)
	if err != nil || len(lumps) != 1 || len(lumps[0].Data) != 6252 || lumps[0].Name != SprayLumpName {
		t.Fatalf("unexpected lumps: %v %+v", err, lumps)
	}
}

func code(err error) string {
	var ve *ValidationError
	if errors.As(err, &ve) {
		return ve.Code
	}
	return ""
}

func TestValidateRejects(t *testing.T) {
	good := EncodeSpray(testTex(64, 64, KindColor))

	two := Encode([]Lump{{Name: "A", Type: TypeMipTex, Data: testTex(16, 16, KindColor).Encode()}, {Name: "B", Type: TypeMipTex, Data: testTex(16, 16, KindColor).Encode()}})
	if c := code(func() error { _, err := ValidateSpray(two); return err }()); c != "lump_count" {
		t.Errorf("two lumps: code %q", c)
	}

	big := EncodeSpray(testTex(272, 16, KindColor))
	if c := code(func() error { _, err := ValidateSpray(big); return err }()); c != "tex_size" {
		t.Errorf("272 wide: code %q", c)
	}

	trailing := append(append([]byte{}, good...), 0, 0, 0, 0)
	if c := code(func() error { _, err := ValidateSpray(trailing); return err }()); c != "bad_directory" {
		t.Errorf("trailing bytes: code %q", c)
	}

	broken := append([]byte{}, good...)
	le.PutUint32(broken[12+24+4:], 999) // second mip offset
	if c := code(func() error { _, err := ValidateSpray(broken); return err }()); c != "mip_offsets" {
		t.Errorf("mip offsets: code %q", c)
	}

	if c := code(func() error { _, err := ValidateSpray([]byte("nope")); return err }()); c != "not_wad3" {
		t.Errorf("garbage: code %q", c)
	}
}

func TestParseNeverPanics(t *testing.T) {
	good := EncodeSpray(testTex(32, 32, KindColor))
	for cut := 0; cut < len(good); cut += 7 {
		_, _ = ValidateSpray(good[:cut])
		_, _ = ReadTextures(good[:cut])
	}
	for i := 0; i < len(good); i += 3 {
		b := append([]byte{}, good...)
		b[i] ^= 0xff
		_, _ = ValidateSpray(b)
		_, _ = ReadTextures(b)
	}
}

func TestImageModes(t *testing.T) {
	c := testTex(16, 16, KindColor)
	c.Mips[0][0] = 255
	c.Mips[0][1] = 3
	img := c.Image(0)
	if img.Pix[3] != 0 {
		t.Errorf("index 255 must be transparent in colour mode")
	}
	if img.Pix[7] != 255 || img.Pix[4] != c.Palette[3][0] {
		t.Errorf("colour pixel wrong: %v", img.Pix[4:8])
	}

	g := testTex(16, 16, KindGradient)
	g.Mips[0][0] = 0
	g.Mips[0][1] = 200
	img = g.Image(0)
	if img.Pix[3] != 0 || img.Pix[7] != 200 || img.Pix[4] != 255 || img.Pix[5] != 120 {
		t.Errorf("gradient pixels wrong: %v", img.Pix[:8])
	}
}

// TestGameFiles reads the real files of an installed game when
// HLG_GAME_DIR points to a Half-Life folder.
func TestGameFiles(t *testing.T) {
	dir := os.Getenv("HLG_GAME_DIR")
	if dir == "" {
		t.Skip("HLG_GAME_DIR not set")
	}
	for _, mod := range []string{"cstrike", "valve"} {
		data, err := os.ReadFile(filepath.Join(dir, mod, "tempdecal.wad"))
		if err != nil {
			continue
		}
		tex, err := ValidateSpray(data)
		if err != nil {
			t.Fatalf("%s/tempdecal.wad: %v", mod, err)
		}
		t.Logf("%s: %dx%d %v", mod, tex.Width, tex.Height, tex.Kind())
	}
	if data, err := os.ReadFile(filepath.Join(dir, "valve", "decals.wad")); err == nil {
		texs, err := ReadTextures(data)
		if err != nil || len(texs) == 0 {
			t.Fatalf("decals.wad: %v (%d textures)", err, len(texs))
		}
		t.Logf("decals.wad: %d textures", len(texs))
	}
}

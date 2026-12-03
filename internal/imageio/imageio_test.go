package imageio

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"

	"hlgraffiti/internal/wad"
)

func encodeTGA(img *image.NRGBA, rle bool) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var buf bytes.Buffer
	hdr := make([]byte, 18)
	hdr[2] = 2
	if rle {
		hdr[2] = 10
	}
	binary.LittleEndian.PutUint16(hdr[12:], uint16(w))
	binary.LittleEndian.PutUint16(hdr[14:], uint16(h))
	hdr[16] = 32
	hdr[17] = 8 // 8 alpha bits, bottom-up
	buf.Write(hdr)
	for y := h - 1; y >= 0; y-- {
		for x := range w {
			c := img.NRGBAAt(x, y)
			px := []byte{c.B, c.G, c.R, c.A}
			if rle {
				buf.WriteByte(0) // raw packet of one pixel
			}
			buf.Write(px)
		}
	}
	return buf.Bytes()
}

func sample() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 7, 5))
	for y := range 5 {
		for x := range 7 {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 30), uint8(y * 50), 99, uint8(100 + x*10)})
		}
	}
	return img
}

func TestTGA(t *testing.T) {
	src := sample()
	for _, rle := range []bool{false, true} {
		s, err := Decode(encodeTGA(src, rle), "logo.tga")
		if err != nil {
			t.Fatalf("rle=%v: %v", rle, err)
		}
		got := s.Frames[0].Image.(*image.NRGBA)
		if !bytes.Equal(got.Pix, src.Pix) {
			t.Fatalf("rle=%v: pixels differ", rle)
		}
	}
}

func TestPNGAndGarbage(t *testing.T) {
	var buf bytes.Buffer
	_ = png.Encode(&buf, sample())
	s, err := Decode(buf.Bytes(), "x.png")
	if err != nil || s.Format != "png" || len(s.Frames) != 1 {
		t.Fatalf("png: %v %+v", err, s)
	}
	if _, err := Decode([]byte("definitely not an image"), "x.png"); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestGIFFrames(t *testing.T) {
	pal := color.Palette{color.NRGBA{0, 0, 0, 0}, color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 255, 0, 255}}
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2 := image.NewPaletted(image.Rect(1, 1, 3, 3), pal)
	for i := range f1.Pix {
		f1.Pix[i] = 1
	}
	for i := range f2.Pix {
		f2.Pix[i] = 2
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{f1, f2}, Delay: []int{10, 10}, Config: image.Config{Width: 4, Height: 4, ColorModel: pal}}); err != nil {
		t.Fatal(err)
	}
	s, err := Decode(buf.Bytes(), "anim.gif")
	if err != nil || len(s.Frames) != 2 {
		t.Fatalf("gif: %v", err)
	}
	second := s.Frames[1].Image.(*image.NRGBA)
	if second.NRGBAAt(0, 0).R != 255 || second.NRGBAAt(1, 1).G != 255 {
		t.Fatalf("frame 2 not composed over frame 1")
	}
}

func TestWADAsSource(t *testing.T) {
	m := &wad.MipTex{Width: 16, Height: 16}
	for l := range wad.MipLevels {
		m.Mips[l] = make([]byte, (16>>l)*(16>>l))
	}
	m.Palette[255] = wad.TransparentBlue
	s, err := Decode(wad.EncodeSpray(m), "tempdecal.wad")
	if err != nil || s.Format != "wad" || len(s.Frames) != 1 {
		t.Fatalf("wad: %v", err)
	}
}

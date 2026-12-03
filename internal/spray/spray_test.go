package spray

import (
	"image"
	"image/color"
	"math"
	"testing"

	"hlgraffiti/internal/wad"
)

func rainbow(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8((x + y) * 127 / (w + h)), 255})
		}
	}
	return img
}

func disc(size int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	r := float64(size) / 2
	for y := range size {
		for x := range size {
			if math.Hypot(float64(x)+0.5-r, float64(y)+0.5-r) < r*0.8 {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

func mustConvert(t *testing.T, img image.Image, o Options) *Result {
	t.Helper()
	res, err := NewConverter(img).Convert(o)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	tex, err := wad.ValidateSpray(res.WAD)
	if err != nil {
		t.Fatalf("invalid spray: %v", err)
	}
	if tex.Width != res.Width || tex.Height != res.Height {
		t.Fatalf("size mismatch")
	}
	return res
}

func TestAutoSize(t *testing.T) {
	cases := []struct {
		w, h, limit, ww, wh int
	}{
		{100, 100, wad.ClassicMaxPixels, 112, 112},
		{200, 100, wad.ClassicMaxPixels, 160, 80},
		{100, 200, wad.ClassicMaxPixels, 80, 160},
		{500, 500, 256 * 256, 256, 256},
		{1000, 10, wad.ClassicMaxPixels, 256, 16},
	}
	for _, c := range cases {
		w, h := AutoSize(c.w, c.h, c.limit)
		if w != c.ww || h != c.wh {
			t.Errorf("AutoSize(%d,%d) = %dx%d, want %dx%d", c.w, c.h, w, h, c.ww, c.wh)
		}
	}
}

func TestClampSize(t *testing.T) {
	for _, s := range [][2]int{{200, 200}, {256, 256}, {10, 10}, {300, 40}, {129, 111}} {
		w, h := ClampSize(s[0], s[1], wad.ClassicMaxPixels)
		if w%16 != 0 || h%16 != 0 || w*h > wad.ClassicMaxPixels || w > 256 || h > 256 || w < 16 || h < 16 {
			t.Errorf("ClampSize(%v) = %dx%d", s, w, h)
		}
	}
}

func TestColorSprayOpaque(t *testing.T) {
	res := mustConvert(t, rainbow(200, 100), DefaultOptions())
	if res.Width != 160 || res.Height != 80 {
		t.Fatalf("size %dx%d", res.Width, res.Height)
	}
	if res.Tex.Palette[255] != wad.TransparentBlue {
		t.Fatalf("palette[255] must be pure blue")
	}
	for _, i := range res.Tex.Mips[0] {
		if i == 255 {
			t.Fatalf("opaque picture must not use the transparent index")
		}
	}
	if res.Colors < 200 || res.Colors > 255 {
		t.Fatalf("colours used: %d", res.Colors)
	}
}

func TestColorCountAndDither(t *testing.T) {
	for _, d := range []string{"none", "floyd", "atkinson", "bayer"} {
		o := DefaultOptions()
		o.Colors = 16
		o.Dither = d
		res := mustConvert(t, rainbow(120, 120), o)
		if res.Tex.UsedColors() > 16 {
			t.Errorf("%s: %d colours used", d, res.Tex.UsedColors())
		}
	}
}

func TestExactColorsKept(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	cols := []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {250, 250, 10, 255}}
	for y := range 64 {
		for x := range 64 {
			img.SetNRGBA(x, y, cols[(x/16+y/16)%4])
		}
	}
	o := DefaultOptions()
	o.Width, o.Height = 64, 64
	res := mustConvert(t, img, o)
	got := res.Tex.Image(0)
	for i := range 64 * 64 {
		if got.Pix[i*4] != img.Pix[i*4] || got.Pix[i*4+1] != img.Pix[i*4+1] || got.Pix[i*4+2] != img.Pix[i*4+2] {
			t.Fatalf("pixel %d changed: %v vs %v", i, got.Pix[i*4:i*4+3], img.Pix[i*4:i*4+3])
		}
	}
}

func TestTransparency(t *testing.T) {
	res := mustConvert(t, disc(200, color.NRGBA{200, 30, 30, 255}), DefaultOptions())
	tex := res.Tex
	if tex.Mips[0][0] != 255 {
		t.Fatalf("corner must be transparent")
	}
	c := tex.Mips[0][(res.Height/2)*res.Width+res.Width/2]
	if c == 255 || tex.Palette[c][0] < 150 {
		t.Fatalf("centre must be red, got index %d", c)
	}
	if res.Transparent < 0.1 {
		t.Fatalf("transparent share %v", res.Transparent)
	}
}

func TestBackgroundRemoval(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := range 100 {
		for x := range 100 {
			c := color.NRGBA{255, 255, 255, 255}
			if x > 30 && x < 70 && y > 30 && y < 70 {
				c = color.NRGBA{0, 0, 0, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	o := DefaultOptions()
	o.RemoveBG = "auto"
	o.Trim = false
	res := mustConvert(t, img, o)
	if res.Tex.Mips[0][0] != 255 {
		t.Fatalf("white background was not removed")
	}
	o.Trim = true
	res = mustConvert(t, img, o)
	if res.Transparent > 0.05 {
		t.Fatalf("trim should remove the empty border, transparent share %v", res.Transparent)
	}
}

func TestGradient(t *testing.T) {
	o := DefaultOptions()
	o.Mode = ModeGradient
	res := mustConvert(t, disc(128, color.NRGBA{0, 0, 0, 255}), o)
	if res.Tex.Kind() != wad.KindGradient {
		t.Fatalf("expected gradient decal")
	}
	if tint, _ := ParseHex(o.Tint); res.Tex.Palette[255] != tint {
		t.Fatalf("tint not applied")
	}
	mid := res.Tex.Mips[0][(res.Height/2)*res.Width+res.Width/2]
	if mid < 250 || res.Tex.Mips[0][0] != 0 {
		t.Fatalf("expected opaque centre and clear corner, got %d / %d", mid, res.Tex.Mips[0][0])
	}

	o.Tint = "#0000ff"
	res = mustConvert(t, disc(64, color.NRGBA{0, 0, 0, 255}), o)
	if res.Tex.Kind() != wad.KindGradient || len(res.Warnings) == 0 {
		t.Fatalf("pure blue tint must be nudged and reported")
	}
}

// With a transparent picture, "auto" keeps the shape of a flat logo and the
// details of a richer picture.
func TestGradientAutoSource(t *testing.T) {
	o := DefaultOptions()
	o.Mode = ModeGradient
	o.Trim = false
	o.Width, o.Height = 128, 112

	flat := disc(128, color.NRGBA{255, 255, 255, 255}) // white logo: alpha decides
	res := mustConvert(t, flat, o)
	if v := res.Tex.Mips[0][56*128+64]; v < 250 {
		t.Errorf("flat logo: centre paint %d, want the full shape", v)
	}

	// A dark badge with a bright mark inside: the mark becomes paint.
	badge := disc(128, color.NRGBA{30, 30, 40, 255})
	for y := 54; y < 74; y++ {
		for x := 44; x < 84; x++ {
			badge.SetNRGBA(x, y, color.NRGBA{255, 200, 60, 255})
		}
	}
	for y := 30; y < 44; y++ {
		for x := 54; x < 74; x++ {
			badge.SetNRGBA(x, y, color.NRGBA{240, 240, 240, 255})
		}
	}
	res = mustConvert(t, badge, o)
	// The spray is 128×112 and the 128×128 picture is fitted into it.
	at := func(x, y int) uint8 {
		sx, sy := x*112/128+(128-112)/2, y*112/128
		return res.Tex.Mips[0][sy*128+sx]
	}
	if mark, body := at(64, 64), at(64, 100); mark < 150 || body > 60 {
		t.Errorf("badge: mark %d, body %d: the bright details should be the paint", mark, body)
	}
}

func TestOrientation(t *testing.T) {
	o := DefaultOptions()
	o.Rotate = 90
	res := mustConvert(t, rainbow(200, 100), o)
	if res.Width != 80 || res.Height != 160 {
		t.Fatalf("rotated size %dx%d", res.Width, res.Height)
	}
}

func TestLargeAndManualSize(t *testing.T) {
	o := DefaultOptions()
	o.SizeLimit = LimitLarge
	res := mustConvert(t, rainbow(512, 512), o)
	if res.Width != 256 || res.Height != 256 || len(res.Warnings) == 0 {
		t.Fatalf("large: %dx%d %v", res.Width, res.Height, res.Warnings)
	}
	o = DefaultOptions()
	o.Width, o.Height, o.Fit = 64, 128, "fill"
	res = mustConvert(t, rainbow(300, 300), o)
	if res.Width != 64 || res.Height != 128 {
		t.Fatalf("manual: %dx%d", res.Width, res.Height)
	}
}

func TestEmpty(t *testing.T) {
	_, err := NewConverter(image.NewNRGBA(image.Rect(0, 0, 50, 50))).Convert(DefaultOptions())
	if err != ErrEmpty {
		t.Fatalf("want ErrEmpty, got %v", err)
	}
}

func BenchmarkConvertClassic(b *testing.B) {
	c := NewConverter(rainbow(800, 600))
	o := DefaultOptions()
	for b.Loop() {
		o.Brightness = float64(b.N % 3)
		if _, err := c.Convert(o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkConvertLarge(b *testing.B) {
	c := NewConverter(rainbow(800, 600))
	o := DefaultOptions()
	o.SizeLimit = LimitLarge
	for b.Loop() {
		if _, err := c.Convert(o); err != nil {
			b.Fatal(err)
		}
	}
}

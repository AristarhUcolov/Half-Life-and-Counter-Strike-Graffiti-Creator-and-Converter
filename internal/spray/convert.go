package spray

import (
	"errors"
	"fmt"
	"image"
	"math"
	"sync"

	"hlgraffiti/internal/wad"
)

// ErrEmpty is returned when nothing visible is left of the picture.
var ErrEmpty = errors.New("spray: the picture is completely transparent")

// Result is a finished spray.
type Result struct {
	Width, Height int
	Mode          string
	Tex           *wad.MipTex
	WAD           []byte   // complete tempdecal.wad
	Colors        int      // colours used (1 for single-colour sprays)
	Transparent   float64  // share of transparent pixels, 0..1
	Warnings      []string // translation keys
}

// Converter turns one source picture into sprays. It keeps a reduced
// working copy and caches the orientation/background step, so that repeated
// conversions with other settings (the live preview) stay fast.
type Converter struct {
	mu   sync.Mutex
	work *image.NRGBA

	prepKey string
	prep    *prepared
}

type prepared struct {
	img         *image.NRGBA
	nativeAlpha bool    // the source itself has transparency
	borderLum   float64 // brightness of the border, 0..255
	lumMean     float64 // brightness of the opaque pixels, 0..255
	lumSpread   float64 // its standard deviation: low for a flat logo
}

// NewConverter prepares a converter for one picture.
func NewConverter(src image.Image) *Converter {
	return &Converter{work: workingCopy(src)}
}

func (c *Converter) prepare(o Options) *prepared {
	key := fmt.Sprint(o.Rotate, o.FlipH, o.FlipV, o.RemoveBG, o.BGColor, o.BGTolerance, o.BGFlood, o.Trim)
	if c.prep != nil && c.prepKey == key {
		return c.prep
	}
	img := orient(c.work, o.Rotate, o.FlipH, o.FlipV)
	p := &prepared{nativeAlpha: hasTransparency(img), borderLum: borderLuminance(img)}
	p.lumMean, p.lumSpread = opaqueLuminance(img)
	switch o.RemoveBG {
	case "auto":
		if bg, ok := autoBackground(img); ok {
			img = removeBackground(img, bg, o.BGTolerance, o.BGFlood)
		}
	case "color":
		bg, _ := ParseHex(o.BGColor)
		img = removeBackground(img, bg, o.BGTolerance, o.BGFlood)
	}
	if o.Trim {
		img = trim(img)
	}
	p.img = img
	c.prep, c.prepKey = p, key
	return p
}

func (c *Converter) size(img *image.NRGBA, o Options) (int, int) {
	limit := MaxPixels(o.SizeLimit)
	if o.Width > 0 && o.Height > 0 {
		return ClampSize(o.Width, o.Height, limit)
	}
	return AutoSize(img.Rect.Dx(), img.Rect.Dy(), limit)
}

// Convert builds a spray with the given options.
func (c *Converter) Convert(o Options) (*Result, error) {
	o = o.Normalize()
	c.mu.Lock()
	defer c.mu.Unlock()

	p := c.prepare(o)
	if p.img.Rect.Empty() {
		return nil, ErrEmpty
	}
	w, h := c.size(p.img, o)
	canvas := place(p.img, w, h, o)
	adjust(canvas, o)

	var res *Result
	var err error
	if o.Mode == ModeGradient {
		res = buildGradient(canvas, o, p)
	} else {
		res, err = buildColor(canvas, o)
	}
	if err != nil {
		return nil, err
	}
	res.Width, res.Height, res.Mode = w, h, o.Mode
	res.WAD = wad.EncodeSpray(res.Tex)
	if _, err := wad.ValidateSpray(res.WAD); err != nil {
		return nil, fmt.Errorf("spray: produced an invalid file: %w", err)
	}
	res.Transparent = res.Tex.TransparentShare()
	if res.Transparent >= 0.999 {
		return nil, ErrEmpty
	}
	if w*h > wad.ClassicMaxPixels {
		res.Warnings = append(res.Warnings, "warn.large")
	}
	return res, nil
}

func buildColor(canvas *image.NRGBA, o Options) (*Result, error) {
	w, h := canvas.Rect.Dx(), canvas.Rect.Dy()
	n := w * h
	opaque := make([]bool, n)
	semi, visible := 0, 0
	for i := range n {
		a := canvas.Pix[i*4+3]
		opaque[i] = int(a) >= o.AlphaThreshold
		if a > 16 {
			visible++
			if a < 240 {
				semi++
			}
		}
	}
	if o.ShrinkEdges > 0 {
		erode(opaque, w, h, o.ShrinkEdges)
	}
	pixels := make([]uint32, 0, n)
	for i := range n {
		if opaque[i] {
			p := canvas.Pix[i*4:]
			pixels = append(pixels, uint32(p[0])<<16|uint32(p[1])<<8|uint32(p[2]))
		}
	}
	if len(pixels) == 0 {
		return nil, ErrEmpty
	}
	pal := buildPalette(pixels, min(o.Colors, 255))
	idx := mapPixels(canvas, opaque, pal, o.Dither, o.DitherAmount)

	tex := &wad.MipTex{Name: wad.SprayLumpName, Width: w, Height: h}
	tex.Mips[0] = idx
	labs := make([]lab, len(pal))
	for i, c := range pal {
		tex.Palette[i] = c
		labs[i] = rgbLab(c[0], c[1], c[2])
	}
	tex.Palette[255] = wad.TransparentBlue
	f := newFinder(labs)
	for lvl := 1; lvl < wad.MipLevels; lvl++ {
		tex.Mips[lvl] = colorMip(canvas, opaque, w, h, lvl, f)
	}

	res := &Result{Tex: tex, Colors: len(pal)}
	if visible > 0 && semi*20 > visible {
		res.Warnings = append(res.Warnings, "warn.semiTransparent")
	}
	return res, nil
}

// erode shrinks the opaque area by r pixels (removes halos around cut-outs).
func erode(opaque []bool, w, h, r int) {
	for range r {
		prev := append([]bool(nil), opaque...)
		for y := range h {
			for x := range w {
				i := y*w + x
				if !prev[i] {
					continue
				}
				if x == 0 || x == w-1 || y == 0 || y == h-1 || !prev[i-1] || !prev[i+1] || !prev[i-w] || !prev[i+w] {
					opaque[i] = false
				}
			}
		}
	}
}

// colorMip averages 2^lvl blocks in linear light; blocks that are mostly
// transparent stay transparent.
func colorMip(img *image.NRGBA, opaque []bool, w, h, lvl int, f *finder) []uint8 {
	s := 1 << lvl
	mw, mh := w>>lvl, h>>lvl
	out := make([]uint8, mw*mh)
	for my := range mh {
		for mx := range mw {
			var r, g, b float32
			cnt := 0
			for y := my * s; y < my*s+s; y++ {
				for x := mx * s; x < mx*s+s; x++ {
					i := y*w + x
					if !opaque[i] {
						continue
					}
					p := img.Pix[i*4:]
					r += srgbLUT[p[0]]
					g += srgbLUT[p[1]]
					b += srgbLUT[p[2]]
					cnt++
				}
			}
			if cnt*2 < s*s {
				out[my*mw+mx] = 255
				continue
			}
			k := float32(cnt)
			out[my*mw+mx] = uint8(f.nearest(linearToLab(r/k, g/k, b/k)))
		}
	}
	return out
}

func buildGradient(canvas *image.NRGBA, o Options, p *prepared) *Result {
	w, h := canvas.Rect.Dx(), canvas.Rect.Dy()
	source := o.GradientSource
	if source == "auto" {
		switch {
		case p.nativeAlpha && p.lumSpread < 40:
			source = "alpha" // a flat logo: its shape is the spray
		case p.nativeAlpha && p.lumMean < 128:
			source = "light" // details on a dark picture
		case p.nativeAlpha:
			source = "dark"
		case p.borderLum >= 128:
			source = "dark"
		default:
			source = "light"
		}
	}
	idx := make([]uint8, w*h)
	for i := range idx {
		px := canvas.Pix[i*4:]
		a := float64(px[3])
		lum := 0.299*float64(px[0]) + 0.587*float64(px[1]) + 0.114*float64(px[2])
		var v float64
		switch source {
		case "alpha":
			v = a
		case "light":
			v = lum * a / 255
		default:
			v = (255 - lum) * a / 255
		}
		idx[i] = uint8(clampF(math.Round(v), 0, 255))
	}

	res := &Result{Colors: 1}
	tint, _ := ParseHex(o.Tint)
	if tint == wad.TransparentBlue {
		// Pure blue would switch the engine to full-colour mode.
		tint[2] = 254
		res.Warnings = append(res.Warnings, "warn.tintBlue")
	}
	tex := &wad.MipTex{Name: wad.SprayLumpName, Width: w, Height: h}
	tex.Mips[0] = idx
	for i := range 255 {
		tex.Palette[i] = [3]uint8{uint8(i), uint8(i), uint8(i)}
	}
	tex.Palette[255] = tint
	for lvl := 1; lvl < wad.MipLevels; lvl++ {
		s := 1 << lvl
		mw, mh := w>>lvl, h>>lvl
		m := make([]uint8, mw*mh)
		for my := range mh {
			for mx := range mw {
				sum := 0
				for y := my * s; y < my*s+s; y++ {
					for x := mx * s; x < mx*s+s; x++ {
						sum += int(idx[y*w+x])
					}
				}
				m[my*mw+mx] = uint8((sum + s*s/2) / (s * s))
			}
		}
		tex.Mips[lvl] = m
	}
	res.Tex = tex
	return res
}

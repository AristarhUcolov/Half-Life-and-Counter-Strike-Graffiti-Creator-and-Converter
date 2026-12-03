package spray

import "image"

type tap struct {
	dx, dy int
	w      float32
}

var (
	floydKernel = []tap{{1, 0, 7.0 / 16}, {-1, 1, 3.0 / 16}, {0, 1, 5.0 / 16}, {1, 1, 1.0 / 16}}
	// Atkinson spreads only 6/8 of the error: crisper, more contrast.
	atkinsonKernel = []tap{{1, 0, 1.0 / 8}, {2, 0, 1.0 / 8}, {-1, 1, 1.0 / 8}, {0, 1, 1.0 / 8}, {1, 1, 1.0 / 8}, {0, 2, 1.0 / 8}}
)

var bayer8 = [64]float32{
	0, 32, 8, 40, 2, 34, 10, 42,
	48, 16, 56, 24, 50, 18, 58, 26,
	12, 44, 4, 36, 14, 46, 6, 38,
	60, 28, 52, 20, 62, 30, 54, 22,
	3, 35, 11, 43, 1, 33, 9, 41,
	51, 19, 59, 27, 49, 17, 57, 25,
	15, 47, 7, 39, 13, 45, 5, 37,
	63, 31, 55, 23, 61, 29, 53, 21,
}

// mapPixels turns every opaque pixel into a palette index (transparent
// pixels get 255) using the chosen dithering method.
func mapPixels(img *image.NRGBA, opaque []bool, pal [][3]uint8, method string, amount float64) []uint8 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	labs := make([]lab, len(pal))
	palF := make([][3]float32, len(pal))
	for i, c := range pal {
		labs[i] = rgbLab(c[0], c[1], c[2])
		palF[i] = [3]float32{float32(c[0]), float32(c[1]), float32(c[2])}
	}
	f := newFinder(labs)
	out := make([]uint8, w*h)
	amt := float32(amount)

	// Nearest-colour answers are cached per 8-bit colour: images (and the
	// dithered colours) repeat a lot.
	cache := make(map[uint32]uint8, 8192)
	lookup := func(r, g, b float32) int {
		ri, gi, bi := uint8(clamp255(r)+0.5), uint8(clamp255(g)+0.5), uint8(clamp255(b)+0.5)
		key := uint32(ri)<<16 | uint32(gi)<<8 | uint32(bi)
		if v, ok := cache[key]; ok {
			return int(v)
		}
		j := f.nearest(rgbLab(ri, gi, bi))
		cache[key] = uint8(j)
		return j
	}

	if method == "none" || amt == 0 || len(pal) == 1 {
		for i := range out {
			if !opaque[i] {
				out[i] = 255
				continue
			}
			p := img.Pix[i*4:]
			out[i] = uint8(lookup(float32(p[0]), float32(p[1]), float32(p[2])))
		}
		return out
	}

	if method == "bayer" {
		spread := 40 * amt
		for y := range h {
			for x := range w {
				i := y*w + x
				if !opaque[i] {
					out[i] = 255
					continue
				}
				t := ((bayer8[(y&7)*8+(x&7)]+0.5)/64 - 0.5) * spread
				p := img.Pix[i*4:]
				out[i] = uint8(lookup(float32(p[0])+t, float32(p[1])+t, float32(p[2])+t))
			}
		}
		return out
	}

	kernel := floydKernel
	if method == "atkinson" {
		kernel = atkinsonKernel
	}
	errs := make([]float32, w*h*3)
	for y := range h {
		ltr := y%2 == 0 // serpentine scan hides directional artefacts
		for xi := range w {
			x := xi
			if !ltr {
				x = w - 1 - xi
			}
			i := y*w + x
			if !opaque[i] {
				out[i] = 255
				continue
			}
			p := img.Pix[i*4:]
			r := clamp255(float32(p[0]) + errs[i*3])
			g := clamp255(float32(p[1]) + errs[i*3+1])
			b := clamp255(float32(p[2]) + errs[i*3+2])
			j := lookup(r, g, b)
			out[i] = uint8(j)
			er, eg, eb := (r-palF[j][0])*amt, (g-palF[j][1])*amt, (b-palF[j][2])*amt
			for _, t := range kernel {
				dx := t.dx
				if !ltr {
					dx = -dx
				}
				nx, ny := x+dx, y+t.dy
				if nx < 0 || nx >= w || ny >= h {
					continue
				}
				ni := ny*w + nx
				if !opaque[ni] {
					continue
				}
				errs[ni*3] += er * t.w
				errs[ni*3+1] += eg * t.w
				errs[ni*3+2] += eb * t.w
			}
		}
	}
	return out
}

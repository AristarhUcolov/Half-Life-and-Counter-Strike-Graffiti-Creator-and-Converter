package spray

import (
	"cmp"
	"math"
	"slices"
)

// Colours are compared in Oklab, a perceptual colour space, so the palette
// and dithering follow what the eye sees rather than raw RGB numbers.

type lab struct{ L, A, B float32 }

var srgbLUT [256]float32

func init() {
	for i := range srgbLUT {
		srgbLUT[i] = float32(toLinear(float64(i) / 255))
	}
}

func toLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func toSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

func cbrt(v float32) float32 { return float32(math.Cbrt(float64(v))) }

func linearToLab(r, g, b float32) lab {
	l := cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return lab{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// rgbLab converts an 8-bit sRGB colour.
func rgbLab(r, g, b uint8) lab { return linearToLab(srgbLUT[r], srgbLUT[g], srgbLUT[b]) }

func labRGB(c lab) [3]uint8 {
	l := c.L + 0.3963377774*c.A + 0.2158037573*c.B
	m := c.L - 0.1055613458*c.A - 0.0638541728*c.B
	s := c.L - 0.0894841775*c.A - 1.2914855480*c.B
	l, m, s = l*l*l, m*m*m, s*s*s
	r := +4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	g := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	b := -0.0041960863*l - 0.7034186147*m + 1.7076147010*s
	conv := func(v float32) uint8 {
		return uint8(math.Round(clampF(toSRGB(clampF(float64(v), 0, 1))*255, 0, 255)))
	}
	return [3]uint8{conv(r), conv(g), conv(b)}
}

func dist2(a, b lab) float32 {
	dl, da, db := a.L-b.L, a.A-b.A, a.B-b.B
	return dl*dl + da*da + db*db
}

func clamp255(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// finder answers nearest-colour queries quickly: the palette is sorted by
// lightness and the search stops as soon as lightness alone is too far.
type finder struct {
	pal   []lab
	order []int32
	keys  []float32
}

func newFinder(pal []lab) *finder {
	f := &finder{pal: pal, order: make([]int32, len(pal)), keys: make([]float32, len(pal))}
	for i := range f.order {
		f.order[i] = int32(i)
	}
	slices.SortFunc(f.order, func(a, b int32) int { return cmp.Compare(pal[a].L, pal[b].L) })
	for i, o := range f.order {
		f.keys[i] = pal[o].L
	}
	return f
}

func (f *finder) nearest(q lab) int {
	n := len(f.keys)
	lo, hi := 0, n
	for lo < hi {
		mid := (lo + hi) / 2
		if f.keys[mid] < q.L {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	up, down := lo, lo-1
	best, bestD := 0, float32(math.MaxFloat32)
	for up < n || down >= 0 {
		if up < n {
			d := f.keys[up] - q.L
			if d*d >= bestD {
				up = n
			} else {
				if dd := dist2(q, f.pal[f.order[up]]); dd < bestD {
					best, bestD = int(f.order[up]), dd
				}
				up++
			}
		}
		if down >= 0 {
			d := q.L - f.keys[down]
			if d*d >= bestD {
				down = -1
			} else {
				if dd := dist2(q, f.pal[f.order[down]]); dd < bestD {
					best, bestD = int(f.order[down]), dd
				}
				down--
			}
		}
	}
	return best
}

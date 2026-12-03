package spray

import (
	"math"

	"hlgraffiti/internal/wad"
)

// Step is the granularity of spray sides. The engine itself only needs
// sides of 1..256, but multiples of 16 keep every mip level exact and are
// what every renderer and old tool expects.
const Step = 16

// MaxPixels returns the pixel budget of a size limit.
func MaxPixels(limit string) int {
	if limit == LimitLarge {
		return wad.MaxSpraySide * wad.MaxSpraySide
	}
	return wad.ClassicMaxPixels
}

// Preset is a ready-made spray size.
type Preset struct {
	W int `json:"w"`
	H int `json:"h"`
}

// Presets lists common sizes for each limit.
var Presets = map[string][]Preset{
	LimitClassic: {
		{64, 64}, {96, 96}, {112, 112}, {128, 112}, {112, 128}, {128, 96}, {96, 128},
		{144, 96}, {96, 144}, {176, 80}, {80, 176}, {224, 64}, {64, 224}, {256, 48}, {48, 256},
	},
	LimitLarge: {
		{128, 128}, {160, 160}, {192, 192}, {224, 224}, {256, 256},
		{256, 192}, {192, 256}, {256, 128}, {128, 256},
	},
}

// AutoSize picks the spray size (multiples of 16) that shows the largest
// part of a cw×ch picture within the pixel budget, preferring less padding.
func AutoSize(cw, ch, maxPixels int) (int, int) {
	if cw <= 0 || ch <= 0 {
		return 64, 64
	}
	aspect := float64(cw) / float64(ch)
	bw, bh, best := Step, Step, -1.0
	for w := Step; w <= wad.MaxSpraySide; w += Step {
		for h := Step; h <= wad.MaxSpraySide; h += Step {
			if w*h > maxPixels {
				continue
			}
			fw, fh := float64(w), float64(h)
			var content float64
			if fw/fh > aspect {
				content = fh * aspect * fh
			} else {
				content = fw * fw / aspect
			}
			if content > best+1e-6 || (math.Abs(content-best) <= 1e-6 && w*h < bw*bh) {
				bw, bh, best = w, h, content
			}
		}
	}
	return bw, bh
}

// ClampSize rounds a requested size to multiples of 16, keeps each side
// within 16..256 and shrinks it (keeping the proportions) to the budget.
func ClampSize(w, h, maxPixels int) (int, int) {
	round := func(v int) int { return clampI((v+Step/2)/Step*Step, Step, wad.MaxSpraySide) }
	w, h = round(w), round(h)
	for w*h > maxPixels {
		if w >= h {
			w -= Step
		} else {
			h -= Step
		}
	}
	return w, h
}

// Package spray converts ordinary pictures into GoldSrc spray decals.
package spray

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Spray types.
const (
	ModeColor    = "color"    // up to 255 colours, index 255 transparent
	ModeGradient = "gradient" // one colour with 256 levels of opacity (classic HL logos)
)

// Size limits.
const (
	LimitClassic = "classic" // at most ClassicMaxPixels pixels, works on every build
	LimitLarge   = "large"   // up to 256×256, current Steam engine
)

// Options control a conversion. The JSON names are shared with the web UI
// and the saved settings.
type Options struct {
	Mode      string  `json:"mode"`
	SizeLimit string  `json:"sizeLimit"`
	Width     int     `json:"width"`  // 0 = automatic
	Height    int     `json:"height"` // 0 = automatic
	Fit       string  `json:"fit"`    // fit | fill | stretch
	Zoom      float64 `json:"zoom"`
	OffsetX   float64 `json:"offsetX"` // -1 (left) .. 1 (right)
	OffsetY   float64 `json:"offsetY"` // -1 (top) .. 1 (bottom)
	Trim      bool    `json:"trim"`    // cut away transparent borders
	Rotate    int     `json:"rotate"`  // 0, 90, 180, 270 (clockwise)
	FlipH     bool    `json:"flipH"`
	FlipV     bool    `json:"flipV"`
	Resample  string  `json:"resample"` // smooth | pixel

	Brightness float64 `json:"brightness"` // -100..100
	Contrast   float64 `json:"contrast"`   // -100..100
	Saturation float64 `json:"saturation"` // -100..100
	Gamma      float64 `json:"gamma"`      // 0.2..5, 1 = unchanged

	RemoveBG    string `json:"removeBg"` // off | auto | color
	BGColor     string `json:"bgColor"`  // #rrggbb, used with "color"
	BGTolerance int    `json:"bgTolerance"`
	BGFlood     bool   `json:"bgFlood"` // only background connected to the edges

	AlphaThreshold int `json:"alphaThreshold"` // colour mode: alpha below this is transparent
	ShrinkEdges    int `json:"shrinkEdges"`    // colour mode: erode the opaque area (px)

	Colors       int     `json:"colors"`       // colour mode: 2..255
	Dither       string  `json:"dither"`       // none | floyd | atkinson | bayer
	DitherAmount float64 `json:"ditherAmount"` // 0..1

	Tint           string `json:"tint"`           // gradient mode: #rrggbb
	GradientSource string `json:"gradientSource"` // auto | dark | light | alpha
}

// DefaultOptions returns the settings used for a new image.
func DefaultOptions() Options {
	return Options{
		Mode:           ModeColor,
		SizeLimit:      LimitClassic,
		Fit:            "fit",
		Zoom:           1,
		Trim:           true,
		Resample:       "smooth",
		Gamma:          1,
		RemoveBG:       "off",
		BGColor:        "#ffffff",
		BGTolerance:    20,
		BGFlood:        true,
		AlphaThreshold: 128,
		Colors:         255,
		Dither:         "floyd",
		DitherAmount:   0.8,
		Tint:           "#ff7818",
		GradientSource: "auto",
	}
}

func oneOf(v string, allowed ...string) string {
	if slices.Contains(allowed, v) {
		return v
	}
	return allowed[0]
}

func clampF(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return math.Max(lo, math.Min(hi, v))
}

func clampI(v, lo, hi int) int { return max(lo, min(hi, v)) }

// Normalize returns a copy with every field inside its valid range.
func (o Options) Normalize() Options {
	d := DefaultOptions()
	o.Mode = oneOf(o.Mode, ModeColor, ModeGradient)
	o.SizeLimit = oneOf(o.SizeLimit, LimitClassic, LimitLarge)
	if o.Width < 0 || o.Height < 0 {
		o.Width, o.Height = 0, 0
	}
	o.Fit = oneOf(o.Fit, "fit", "fill", "stretch")
	if o.Zoom == 0 {
		o.Zoom = 1
	}
	o.Zoom = clampF(o.Zoom, 0.1, 8)
	o.OffsetX = clampF(o.OffsetX, -1, 1)
	o.OffsetY = clampF(o.OffsetY, -1, 1)
	o.Rotate = ((o.Rotate % 360) + 360) % 360 / 90 * 90
	o.Resample = oneOf(o.Resample, "smooth", "pixel")
	o.Brightness = clampF(o.Brightness, -100, 100)
	o.Contrast = clampF(o.Contrast, -100, 100)
	o.Saturation = clampF(o.Saturation, -100, 100)
	if o.Gamma == 0 {
		o.Gamma = 1
	}
	o.Gamma = clampF(o.Gamma, 0.2, 5)
	o.RemoveBG = oneOf(o.RemoveBG, "off", "auto", "color")
	if _, ok := ParseHex(o.BGColor); !ok {
		o.BGColor = d.BGColor
	}
	o.BGTolerance = clampI(o.BGTolerance, 0, 100)
	o.AlphaThreshold = clampI(o.AlphaThreshold, 1, 255)
	o.ShrinkEdges = clampI(o.ShrinkEdges, 0, 3)
	if o.Colors == 0 {
		o.Colors = 255
	}
	o.Colors = clampI(o.Colors, 2, 255)
	o.Dither = oneOf(o.Dither, "floyd", "none", "atkinson", "bayer")
	o.DitherAmount = clampF(o.DitherAmount, 0, 1)
	if _, ok := ParseHex(o.Tint); !ok {
		o.Tint = d.Tint
	}
	o.GradientSource = oneOf(o.GradientSource, "auto", "dark", "light", "alpha")
	return o
}

// ParseHex parses "#rrggbb" (the leading # is optional).
func ParseHex(s string) ([3]uint8, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	var c [3]uint8
	if len(s) != 6 {
		return c, false
	}
	_, err := fmt.Sscanf(s, "%02x%02x%02x", &c[0], &c[1], &c[2])
	return c, err == nil
}

// Hex formats a colour as "#rrggbb".
func Hex(c [3]uint8) string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

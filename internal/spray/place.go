package spray

import (
	"image"
	"math"

	xdraw "golang.org/x/image/draw"
)

// place draws the picture onto a w×h transparent canvas: "fit" shows the
// whole picture, "fill" covers the canvas and crops, "stretch" ignores the
// proportions. Zoom and offsets move the picture inside the canvas.
func place(src *image.NRGBA, w, h int, o Options) *image.NRGBA {
	sw, sh := float64(src.Rect.Dx()), float64(src.Rect.Dy())
	fw, fh := float64(w), float64(h)
	var sx, sy float64
	switch o.Fit {
	case "fill":
		s := math.Max(fw/sw, fh/sh)
		sx, sy = s, s
	case "stretch":
		sx, sy = fw/sw, fh/sh
	default:
		s := math.Min(fw/sw, fh/sh)
		sx, sy = s, s
	}
	sx *= o.Zoom
	sy *= o.Zoom
	dw, dh := math.Max(1, sw*sx), math.Max(1, sh*sy)
	x0 := (fw - dw) * (1 + o.OffsetX) / 2
	y0 := (fh - dh) * (1 + o.OffsetY) / 2
	dr := image.Rect(
		int(math.Round(x0)), int(math.Round(y0)),
		int(math.Round(x0+dw)), int(math.Round(y0+dh)),
	)
	if dr.Dx() < 1 {
		dr.Max.X = dr.Min.X + 1
	}
	if dr.Dy() < 1 {
		dr.Max.Y = dr.Min.Y + 1
	}
	var interp xdraw.Interpolator = xdraw.CatmullRom
	if o.Resample == "pixel" {
		interp = xdraw.NearestNeighbor
	}
	return scaleTo(src, dr, w, h, interp)
}

// adjust applies brightness, contrast, gamma and saturation in place.
func adjust(img *image.NRGBA, o Options) {
	if o.Brightness == 0 && o.Contrast == 0 && o.Saturation == 0 && o.Gamma == 1 {
		return
	}
	c := o.Contrast * 2.55
	cf := (259 * (c + 255)) / (255 * (259 - c))
	var lut [256]float64
	for i := range lut {
		v := float64(i)
		if o.Gamma != 1 {
			v = 255 * math.Pow(v/255, 1/o.Gamma)
		}
		v = cf*(v-128) + 128 + o.Brightness*1.28
		lut[i] = v
	}
	sat := 1 + o.Saturation/100
	to8 := func(v float64) uint8 { return uint8(clampF(math.Round(v), 0, 255)) }
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b := lut[img.Pix[i]], lut[img.Pix[i+1]], lut[img.Pix[i+2]]
		if sat != 1 {
			l := 0.299*r + 0.587*g + 0.114*b
			r, g, b = l+(r-l)*sat, l+(g-l)*sat, l+(b-l)*sat
		}
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = to8(r), to8(g), to8(b)
	}
}

package spray

import (
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
)

// workMaxSide bounds the working copy of the source picture. Sprays are at
// most 256 pixels wide, so 1024 leaves room for zooming in 4×.
const workMaxSide = 1024

// ToNRGBA converts any image to a non-premultiplied RGBA image at the origin.
func ToNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch s := src.(type) {
	case *image.NRGBA:
		for y := range h {
			copy(dst.Pix[y*dst.Stride:y*dst.Stride+w*4], s.Pix[s.PixOffset(b.Min.X, b.Min.Y+y):])
		}
	case *image.RGBA:
		for y := range h {
			row := s.Pix[s.PixOffset(b.Min.X, b.Min.Y+y):]
			for x := range w {
				r, g, bl, a := row[x*4], row[x*4+1], row[x*4+2], row[x*4+3]
				d := dst.Pix[y*dst.Stride+x*4:]
				if a == 0 {
					continue
				}
				if a < 255 {
					r = uint8(min(255, (uint32(r)*255+uint32(a)/2)/uint32(a)))
					g = uint8(min(255, (uint32(g)*255+uint32(a)/2)/uint32(a)))
					bl = uint8(min(255, (uint32(bl)*255+uint32(a)/2)/uint32(a)))
				}
				d[0], d[1], d[2], d[3] = r, g, bl, a
			}
		}
	case *image.Paletted:
		pal := make([]color.NRGBA, len(s.Palette))
		for i, c := range s.Palette {
			pal[i] = color.NRGBAModel.Convert(c).(color.NRGBA)
		}
		for y := range h {
			row := s.Pix[s.PixOffset(b.Min.X, b.Min.Y+y):]
			for x := range w {
				var c color.NRGBA
				if int(row[x]) < len(pal) {
					c = pal[row[x]]
				}
				d := dst.Pix[y*dst.Stride+x*4:]
				d[0], d[1], d[2], d[3] = c.R, c.G, c.B, c.A
			}
		}
	default:
		for y := range h {
			for x := range w {
				c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				d := dst.Pix[y*dst.Stride+x*4:]
				d[0], d[1], d[2], d[3] = c.R, c.G, c.B, c.A
			}
		}
	}
	return dst
}

// scaleTo resizes an image with the given interpolator.
func scaleTo(src *image.NRGBA, dr image.Rectangle, w, h int, interp xdraw.Interpolator) *image.NRGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	interp.Scale(dst, dr, src, src.Bounds(), xdraw.Src, nil)
	return ToNRGBA(dst)
}

// workingCopy returns the source as NRGBA, reduced to workMaxSide.
func workingCopy(src image.Image) *image.NRGBA {
	img := ToNRGBA(src)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= workMaxSide && h <= workMaxSide {
		return img
	}
	s := float64(workMaxSide) / float64(max(w, h))
	nw, nh := max(1, int(float64(w)*s+0.5)), max(1, int(float64(h)*s+0.5))
	return scaleTo(img, image.Rect(0, 0, nw, nh), nw, nh, xdraw.CatmullRom)
}

// orient rotates clockwise by 0/90/180/270 degrees and mirrors.
func orient(src *image.NRGBA, rotate int, flipH, flipV bool) *image.NRGBA {
	if rotate == 0 && !flipH && !flipV {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if rotate == 90 || rotate == 270 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			tx, ty := x, y
			if flipH {
				tx = dw - 1 - tx
			}
			if flipV {
				ty = dh - 1 - ty
			}
			var sx, sy int
			switch rotate {
			case 90:
				sx, sy = ty, h-1-tx
			case 180:
				sx, sy = w-1-tx, h-1-ty
			case 270:
				sx, sy = w-1-ty, tx
			default:
				sx, sy = tx, ty
			}
			copy(dst.Pix[y*dst.Stride+x*4:y*dst.Stride+x*4+4], src.Pix[sy*src.Stride+sx*4:])
		}
	}
	return dst
}

// autoBackground guesses the background colour from the image border.
// ok is false when the border is mostly transparent already.
func autoBackground(img *image.NRGBA) (c [3]uint8, ok bool) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	type bucket struct {
		n       int
		r, g, b int
	}
	buckets := map[uint32]*bucket{}
	total, transparent := 0, 0
	visit := func(x, y int) {
		p := img.Pix[y*img.Stride+x*4:]
		total++
		if p[3] < 128 {
			transparent++
			return
		}
		key := uint32(p[0]>>4)<<8 | uint32(p[1]>>4)<<4 | uint32(p[2]>>4)
		bk := buckets[key]
		if bk == nil {
			bk = &bucket{}
			buckets[key] = bk
		}
		bk.n++
		bk.r += int(p[0])
		bk.g += int(p[1])
		bk.b += int(p[2])
	}
	for x := range w {
		visit(x, 0)
		if h > 1 {
			visit(x, h-1)
		}
	}
	for y := 1; y < h-1; y++ {
		visit(0, y)
		if w > 1 {
			visit(w-1, y)
		}
	}
	if total == 0 || transparent*2 > total {
		return c, false
	}
	var best *bucket
	for _, bk := range buckets {
		if best == nil || bk.n > best.n {
			best = bk
		}
	}
	return [3]uint8{uint8(best.r / best.n), uint8(best.g / best.n), uint8(best.b / best.n)}, true
}

// removeBackground makes pixels close to key transparent. With flood only
// the background connected to the image border is removed, so the same
// colour inside the picture survives.
func removeBackground(src *image.NRGBA, key [3]uint8, tolerance int, flood bool) *image.NRGBA {
	img := image.NewNRGBA(src.Rect)
	copy(img.Pix, src.Pix)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	limit := float64(tolerance) * 2.2
	limit2 := int(limit * limit)
	kr, kg, kb := int(key[0]), int(key[1]), int(key[2])
	isBG := func(i int) bool {
		p := img.Pix[i*4:]
		if p[3] == 0 {
			return true
		}
		dr, dg, db := int(p[0])-kr, int(p[1])-kg, int(p[2])-kb
		return dr*dr+dg*dg+db*db <= limit2
	}
	if !flood {
		for i := 0; i < w*h; i++ {
			if isBG(i) {
				img.Pix[i*4+3] = 0
			}
		}
		return img
	}
	seen := make([]bool, w*h)
	queue := make([]int32, 0, 2*(w+h))
	push := func(x, y int) {
		i := y*w + x
		if !seen[i] && isBG(i) {
			seen[i] = true
			queue = append(queue, int32(i))
		}
	}
	for x := range w {
		push(x, 0)
		push(x, h-1)
	}
	for y := range h {
		push(0, y)
		push(w-1, y)
	}
	for len(queue) > 0 {
		i := int(queue[len(queue)-1])
		queue = queue[:len(queue)-1]
		img.Pix[i*4+3] = 0
		x, y := i%w, i/w
		if x > 0 {
			push(x-1, y)
		}
		if x < w-1 {
			push(x+1, y)
		}
		if y > 0 {
			push(x, y-1)
		}
		if y < h-1 {
			push(x, y+1)
		}
	}
	return img
}

// trim cuts away fully transparent borders.
func trim(img *image.NRGBA) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := range h {
		row := img.Pix[y*img.Stride:]
		for x := range w {
			if row[x*4+3] > 8 {
				minX, maxX = min(minX, x), max(maxX, x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	if maxX < 0 || (minX == 0 && minY == 0 && maxX == w-1 && maxY == h-1) {
		return img
	}
	r := image.Rect(minX, minY, maxX+1, maxY+1)
	return ToNRGBA(img.SubImage(r))
}

// hasTransparency reports whether a noticeable part of the image is not opaque.
func hasTransparency(img *image.NRGBA) bool {
	n, t := 0, 0
	for i := 3; i < len(img.Pix); i += 4 {
		n++
		if img.Pix[i] < 250 {
			t++
		}
	}
	return n > 0 && t*50 > n
}

// borderLuminance is the average brightness (0..255) of the opaque border.
func borderLuminance(img *image.NRGBA) float64 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var sum float64
	n := 0
	add := func(x, y int) {
		p := img.Pix[y*img.Stride+x*4:]
		if p[3] >= 128 {
			sum += 0.299*float64(p[0]) + 0.587*float64(p[1]) + 0.114*float64(p[2])
			n++
		}
	}
	for x := range w {
		add(x, 0)
		add(x, h-1)
	}
	for y := range h {
		add(0, y)
		add(w-1, y)
	}
	if n == 0 {
		return 255
	}
	return sum / float64(n)
}

// opaqueLuminance returns the mean brightness of the opaque pixels and its
// standard deviation.
func opaqueLuminance(img *image.NRGBA) (mean, spread float64) {
	var sum, sum2, n float64
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		row := img.Pix[(y-img.Rect.Min.Y)*img.Stride:]
		for x := range img.Rect.Dx() {
			p := row[x*4:]
			if p[3] < 128 {
				continue
			}
			l := 0.299*float64(p[0]) + 0.587*float64(p[1]) + 0.114*float64(p[2])
			sum += l
			sum2 += l * l
			n++
		}
	}
	if n == 0 {
		return 0, 0
	}
	mean = sum / n
	return mean, math.Sqrt(max(sum2/n-mean*mean, 0))
}

package imageio

import (
	"encoding/binary"
	"errors"
	"image"
)

var errTGA = errors.New("imageio: not a supported TGA file")

// DecodeTGA decodes Truevision TGA images: colour-mapped, true-colour and
// greyscale, raw or RLE compressed, 8/15/16/24/32 bits per pixel.
func DecodeTGA(data []byte) (image.Image, error) {
	if len(data) < 18 {
		return nil, errTGA
	}
	le := binary.LittleEndian
	idLen := int(data[0])
	cmapType := data[1]
	imgType := data[2]
	cmapFirst := int(le.Uint16(data[3:]))
	cmapLen := int(le.Uint16(data[5:]))
	cmapBits := int(data[7])
	w, h := int(le.Uint16(data[12:])), int(le.Uint16(data[14:]))
	bpp := int(data[16])
	desc := data[17]

	base := imgType &^ 8
	rle := imgType&8 != 0
	if cmapType > 1 || (base != 1 && base != 2 && base != 3) || w == 0 || h == 0 || w*h > MaxPixels {
		return nil, errTGA
	}
	if bpp != 8 && bpp != 15 && bpp != 16 && bpp != 24 && bpp != 32 {
		return nil, errTGA
	}
	pos := 18 + idLen
	alphaBits := int(desc & 0x0f)

	toRGBA := func(p []byte, bits int) [4]uint8 {
		switch bits {
		case 15, 16:
			v := le.Uint16(p)
			r, g, b := uint8((v>>10)&31), uint8((v>>5)&31), uint8(v&31)
			a := uint8(255)
			if bits == 16 && alphaBits > 0 && v&0x8000 == 0 {
				a = 0
			}
			return [4]uint8{r<<3 | r>>2, g<<3 | g>>2, b<<3 | b>>2, a}
		case 24:
			return [4]uint8{p[2], p[1], p[0], 255}
		case 32:
			return [4]uint8{p[2], p[1], p[0], p[3]}
		}
		return [4]uint8{p[0], p[0], p[0], 255}
	}

	var cmap [][4]uint8
	if cmapType == 1 {
		eb := (cmapBits + 7) / 8
		if eb < 2 || eb > 4 || pos+cmapLen*eb > len(data) {
			return nil, errTGA
		}
		cmap = make([][4]uint8, cmapLen)
		for i := range cmap {
			cmap[i] = toRGBA(data[pos+i*eb:], cmapBits)
		}
		pos += cmapLen * eb
	}

	pb := (bpp + 7) / 8
	pixel := func(p []byte) [4]uint8 {
		switch base {
		case 1:
			idx := int(p[0])
			if pb == 2 {
				idx = int(le.Uint16(p))
			}
			idx -= cmapFirst
			if idx < 0 || idx >= len(cmap) {
				return [4]uint8{}
			}
			return cmap[idx]
		case 3:
			if pb == 2 { // grey + alpha
				return [4]uint8{p[0], p[0], p[0], p[1]}
			}
			return [4]uint8{p[0], p[0], p[0], 255}
		}
		return toRGBA(p, bpp)
	}

	n := w * h
	raw := make([][4]uint8, 0, n)
	for len(raw) < n {
		if !rle {
			if pos+pb > len(data) {
				return nil, errTGA
			}
			raw = append(raw, pixel(data[pos:]))
			pos += pb
			continue
		}
		if pos >= len(data) {
			return nil, errTGA
		}
		hdr := data[pos]
		pos++
		count := int(hdr&0x7f) + 1
		if hdr&0x80 != 0 {
			if pos+pb > len(data) {
				return nil, errTGA
			}
			c := pixel(data[pos:])
			pos += pb
			for i := 0; i < count && len(raw) < n; i++ {
				raw = append(raw, c)
			}
		} else {
			for i := 0; i < count && len(raw) < n; i++ {
				if pos+pb > len(data) {
					return nil, errTGA
				}
				raw = append(raw, pixel(data[pos:]))
				pos += pb
			}
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	topDown := desc&0x20 != 0
	rightToLeft := desc&0x10 != 0
	anyAlpha := false
	for i, c := range raw {
		x, y := i%w, i/w
		if !topDown {
			y = h - 1 - y
		}
		if rightToLeft {
			x = w - 1 - x
		}
		copy(img.Pix[y*img.Stride+x*4:], c[:])
		if c[3] != 0 {
			anyAlpha = true
		}
	}
	if !anyAlpha {
		// Many writers leave the alpha channel at zero: treat as opaque.
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	return img, nil
}

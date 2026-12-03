package wad

import (
	"errors"
	"fmt"
	"image"
)

// MipLevels is the number of mip levels stored with every texture.
const MipLevels = 4

// MipHeaderSize is the size of the miptex header (name, size, 4 offsets).
const MipHeaderSize = 40

// SprayLumpName is the lump name used for spray decals.
const SprayLumpName = "{LOGO"

// Palette is a 256 colour RGB palette.
type Palette [256][3]uint8

// TransparentBlue is the colour that palette entry 255 must have for the
// engine to draw a decal in full colour with index 255 transparent.
var TransparentBlue = [3]uint8{0, 0, 255}

// Kind tells how the engine draws a decal. The engine decides it only by
// looking at palette entry 255 (see Draw_MiptexTexture in hw.dll).
type Kind int

const (
	// KindColor: palette[255] is pure blue (0,0,255). Pixels use their
	// palette colours and index 255 is fully transparent.
	KindColor Kind = iota
	// KindGradient: any other palette[255]. The whole decal is drawn in the
	// colour palette[255] and the pixel index is its opacity (0..255).
	KindGradient
)

func (k Kind) String() string {
	if k == KindColor {
		return "color"
	}
	return "gradient"
}

// MipTex is an 8-bit paletted texture with four mip levels.
type MipTex struct {
	Name    string
	Width   int
	Height  int
	Mips    [MipLevels][]byte
	Palette Palette
}

// Kind returns how the engine renders this texture as a decal.
func (m *MipTex) Kind() Kind {
	if m.Palette[255] == TransparentBlue {
		return KindColor
	}
	return KindGradient
}

// mipSizes returns the byte size of each mip level exactly the way the
// engine computes it (pixels >> 2*level).
func mipSizes(w, h int) [MipLevels]int {
	pix := w * h
	return [MipLevels]int{pix, pix >> 2, pix >> 4, pix >> 6}
}

// Encode serialises the texture as a miptex lump: header, four mip levels,
// a 256 colour palette and padding to a multiple of 4 bytes.
func (m *MipTex) Encode() []byte {
	sizes := mipSizes(m.Width, m.Height)
	n := MipHeaderSize
	for _, s := range sizes {
		n += s
	}
	palPos := n
	out := make([]byte, align4(n+2+256*3))

	putName(out[0:16], m.Name)
	le.PutUint32(out[16:], uint32(m.Width))
	le.PutUint32(out[20:], uint32(m.Height))
	pos := MipHeaderSize
	for i, s := range sizes {
		le.PutUint32(out[24+4*i:], uint32(pos))
		copy(out[pos:pos+s], m.Mips[i])
		pos += s
	}
	le.PutUint16(out[palPos:], 256)
	for i, c := range m.Palette {
		copy(out[palPos+2+3*i:], c[:])
	}
	return out
}

// ParseMipTex decodes a miptex lump. Missing small mip levels are tolerated.
func ParseMipTex(b []byte) (*MipTex, error) {
	if len(b) < MipHeaderSize {
		return nil, errors.New("wad: texture lump is too short")
	}
	w64, h64 := int64(le.Uint32(b[16:])), int64(le.Uint32(b[20:]))
	if w64 < 1 || h64 < 1 || w64 > 4096 || h64 > 4096 {
		return nil, fmt.Errorf("wad: invalid texture size %dx%d", w64, h64)
	}
	w, h := int(w64), int(h64)
	m := &MipTex{Name: cString(b[0:16]), Width: w, Height: h}

	size := int64(len(b))
	var offs [MipLevels]int64
	for i := range offs {
		offs[i] = int64(le.Uint32(b[24+4*i:]))
	}
	for lvl := range MipLevels {
		n := int64(w>>lvl) * int64(h>>lvl)
		o := offs[lvl]
		if o < MipHeaderSize || o+n > size {
			if lvl == 0 {
				return nil, errors.New("wad: texture pixels are out of bounds")
			}
			break
		}
		m.Mips[lvl] = append([]byte(nil), b[o:o+n]...)
	}
	if err := m.readPalette(b, offs); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *MipTex) readPalette(b []byte, offs [MipLevels]int64) error {
	pix := int64(m.Width) * int64(m.Height)
	engine := pix + pix>>2 + pix>>4 + pix>>6
	candidates := []int64{
		offs[3] + int64(m.Width>>3)*int64(m.Height>>3), // standard layout
		MipHeaderSize + engine,                         // where the engine looks
		offs[0] + engine,
	}
	size := int64(len(b))
	for _, c := range candidates {
		if c < MipHeaderSize || c+2 > size {
			continue
		}
		n := int64(le.Uint16(b[c:]))
		if n < 1 || n > 256 || c+2+3*n > size {
			continue
		}
		for i := range n {
			copy(m.Palette[i][:], b[c+2+3*i:c+5+3*i])
		}
		return nil
	}
	return errors.New("wad: texture has no valid palette")
}

// Image renders a mip level the way the engine draws the decal.
func (m *MipTex) Image(level int) *image.NRGBA {
	if level < 0 || level >= MipLevels || m.Mips[level] == nil || m.Width>>level < 1 || m.Height>>level < 1 {
		level = 0
	}
	w, h := m.Width>>level, m.Height>>level
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	px := m.Mips[level]
	tint := m.Palette[255]
	color := m.Kind() == KindColor
	for i := 0; i < w*h && i < len(px); i++ {
		p := img.Pix[i*4 : i*4+4 : i*4+4]
		idx := px[i]
		if color {
			if idx == 255 {
				continue
			}
			c := m.Palette[idx]
			p[0], p[1], p[2], p[3] = c[0], c[1], c[2], 255
		} else {
			p[0], p[1], p[2], p[3] = tint[0], tint[1], tint[2], idx
		}
	}
	return img
}

// UsedColors counts the distinct opaque palette entries used by mip 0.
// Gradient decals report 1 (they have a single colour).
func (m *MipTex) UsedColors() int {
	if m.Kind() == KindGradient {
		return 1
	}
	var seen [256]bool
	n := 0
	for _, i := range m.Mips[0] {
		if i != 255 && !seen[i] {
			seen[i] = true
			n++
		}
	}
	return n
}

// TransparentShare returns the fraction (0..1) of fully transparent pixels.
func (m *MipTex) TransparentShare() float64 {
	px := m.Mips[0]
	if len(px) == 0 {
		return 0
	}
	var clear byte = 255
	if m.Kind() == KindGradient {
		clear = 0
	}
	n := 0
	for _, i := range px {
		if i == clear {
			n++
		}
	}
	return float64(n) / float64(len(px))
}

// FillMips creates missing mip levels by sampling the previous level, so a
// texture read from any WAD can be written as a complete spray.
func (m *MipTex) FillMips() {
	for lvl := 1; lvl < MipLevels; lvl++ {
		w, h := m.Width>>lvl, m.Height>>lvl
		if len(m.Mips[lvl]) == w*h {
			continue
		}
		pw := m.Width >> (lvl - 1)
		prev := m.Mips[lvl-1]
		px := make([]byte, w*h)
		for y := range h {
			for x := range w {
				if i := (y*2)*pw + x*2; i < len(prev) {
					px[y*w+x] = prev[i]
				}
			}
		}
		m.Mips[lvl] = px
	}
}

// EncodeSpray packs a texture into a single-lump tempdecal.wad.
func EncodeSpray(m *MipTex) []byte {
	t := *m
	t.Name = SprayLumpName
	return Encode([]Lump{{Name: SprayLumpName, Type: TypeMipTex, Data: t.Encode()}})
}

// Texture is a decoded texture lump of a WAD archive.
type Texture struct {
	Name string
	Tex  *MipTex
}

// ReadTextures decodes every texture lump of a WAD archive. Lumps that are
// not textures (fonts, pictures) or are broken are skipped.
func ReadTextures(data []byte) ([]Texture, error) {
	lumps, err := Parse(data)
	if err != nil {
		return nil, err
	}
	var out []Texture
	for _, l := range lumps {
		if l.Compression != 0 || (l.Type != TypeMipTex && l.Type != TypeDecal) {
			continue
		}
		t, err := ParseMipTex(l.Data)
		if err != nil {
			continue
		}
		out = append(out, Texture{Name: l.Name, Tex: t})
	}
	return out, nil
}

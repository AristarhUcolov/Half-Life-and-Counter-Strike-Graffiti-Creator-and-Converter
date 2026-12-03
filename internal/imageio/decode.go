// Package imageio decodes the pictures users bring: common image formats,
// every frame of animated GIFs, TGA, and spray files (WAD3, custom.hpk).
package imageio

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	_ "image/jpeg" // register decoder
	_ "image/png"  // register decoder
	"path/filepath"
	"strings"

	_ "golang.org/x/image/bmp"  // register decoder
	_ "golang.org/x/image/tiff" // register decoder
	_ "golang.org/x/image/webp" // register decoder

	"hlgraffiti/internal/hpak"
	"hlgraffiti/internal/wad"
)

// MaxPixels is the largest picture accepted (protects against huge files).
const MaxPixels = 40_000_000

// maxFramePixels bounds the memory used by animated GIF frames.
const maxFramePixels = 32_000_000

var (
	// ErrUnsupported is returned for unknown or damaged files.
	ErrUnsupported = errors.New("imageio: unsupported or damaged image")
	// ErrTooLarge is returned for pictures above MaxPixels.
	ErrTooLarge = errors.New("imageio: the image is too large")
)

// Frame is one picture of a source: a GIF frame or a texture of a WAD.
type Frame struct {
	Image image.Image
	Label string
}

// Source is a decoded file.
type Source struct {
	Format string
	Frames []Frame
}

// Decode reads a picture. The file name is only used to recognise TGA,
// which has no signature.
func Decode(data []byte, name string) (*Source, error) {
	switch {
	case wad.IsWAD(data):
		return decodeWAD(data)
	case hpak.IsHPAK(data):
		return decodeHPAK(data)
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".tga" || ext == ".targa" || ext == ".icb" || ext == ".vda" || ext == ".vst" {
		img, err := DecodeTGA(data)
		if err != nil {
			return nil, ErrUnsupported
		}
		return single("tga", img), nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		if img, terr := DecodeTGA(data); terr == nil {
			return single("tga", img), nil
		}
		return nil, ErrUnsupported
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrUnsupported
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, ErrTooLarge
	}
	if format == "gif" {
		g, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil || len(g.Image) == 0 {
			return nil, ErrUnsupported
		}
		return &Source{Format: "gif", Frames: gifFrames(g)}, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnsupported
	}
	return single(format, img), nil
}

func single(format string, img image.Image) *Source {
	return &Source{Format: format, Frames: []Frame{{Image: img}}}
}

// gifFrames composes every GIF frame onto the full canvas, honouring the
// disposal methods, so each frame looks like it does in a viewer.
func gifFrames(g *gif.GIF) []Frame {
	w, h := g.Config.Width, g.Config.Height
	if w <= 0 || h <= 0 {
		b := g.Image[0].Bounds()
		w, h = b.Max.X, b.Max.Y
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	var frames []Frame
	for i, fr := range g.Image {
		if (len(frames)+1)*w*h > maxFramePixels && len(frames) > 0 {
			break
		}
		var disposal byte
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		var saved []byte
		if disposal == gif.DisposalPrevious {
			saved = append([]byte(nil), canvas.Pix...)
		}
		pal := make([][4]uint8, len(fr.Palette))
		for j, c := range fr.Palette {
			n := color.NRGBAModel.Convert(c).(color.NRGBA)
			pal[j] = [4]uint8{n.R, n.G, n.B, n.A}
		}
		b := fr.Bounds().Intersect(canvas.Rect)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				idx := int(fr.Pix[fr.PixOffset(x, y)])
				if idx >= len(pal) || pal[idx][3] == 0 {
					continue
				}
				copy(canvas.Pix[canvas.PixOffset(x, y):], pal[idx][:])
			}
		}
		snap := image.NewNRGBA(canvas.Rect)
		copy(snap.Pix, canvas.Pix)
		frames = append(frames, Frame{Image: snap, Label: fmt.Sprint(i + 1)})
		switch disposal {
		case gif.DisposalBackground:
			for y := b.Min.Y; y < b.Max.Y; y++ {
				clear(canvas.Pix[canvas.PixOffset(b.Min.X, y):canvas.PixOffset(b.Max.X, y)])
			}
		case gif.DisposalPrevious:
			copy(canvas.Pix, saved)
		}
	}
	return frames
}

func decodeWAD(data []byte) (*Source, error) {
	texs, err := wad.ReadTextures(data)
	if err != nil || len(texs) == 0 {
		return nil, ErrUnsupported
	}
	s := &Source{Format: "wad"}
	for _, t := range texs {
		s.Frames = append(s.Frames, Frame{Image: t.Tex.Image(0), Label: t.Name})
	}
	return s, nil
}

func decodeHPAK(data []byte) (*Source, error) {
	sprays, err := hpak.Sprays(data)
	if err != nil || len(sprays) == 0 {
		return nil, ErrUnsupported
	}
	s := &Source{Format: "hpk"}
	for _, sp := range sprays {
		s.Frames = append(s.Frames, Frame{Image: sp.Tex.Image(0), Label: sp.ID()})
	}
	return s, nil
}

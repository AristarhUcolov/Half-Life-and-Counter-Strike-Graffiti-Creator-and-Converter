package hpak

import (
	"encoding/hex"
	"slices"

	"hlgraffiti/internal/wad"
)

// Spray is a decal (another player's spray) stored in a pack.
type Spray struct {
	Entry Entry
	Tex   *wad.MipTex
	WAD   []byte // the file as stored, when the game accepts it as a spray
}

// ID is a short name for the spray: the start of its MD5 hash.
func (s Spray) ID() string { return hex.EncodeToString(s.Entry.MD5[:4]) }

// Sprays returns the readable decals of a pack, in the stored order.
func Sprays(data []byte) ([]Spray, error) {
	p, err := Parse(data)
	if err != nil {
		return nil, err
	}
	var out []Spray
	for _, e := range p.Entries {
		if e.Type != TypeDecal {
			continue
		}
		blob := p.Data(e)
		s := Spray{Entry: e}
		if tex, err := wad.ValidateSpray(blob); err == nil {
			s.Tex, s.WAD = tex, slices.Clone(blob)
		} else if texs, err := wad.ReadTextures(blob); err == nil && len(texs) > 0 {
			s.Tex = texs[0].Tex
		} else {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

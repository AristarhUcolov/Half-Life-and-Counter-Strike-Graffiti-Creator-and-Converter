package wad

import (
	"fmt"
)

// MaxSpraySide is the largest width or height the engine accepts.
const MaxSpraySide = 256

// ClassicMaxPixels is the traditional spray budget (e.g. 128×112) that every
// GoldSrc build, including very old ones, accepts.
const ClassicMaxPixels = 14336

// ValidationError describes why the engine would reject a spray file.
type ValidationError struct {
	Code string // stable identifier, used for translations
	Msg  string
}

func (e *ValidationError) Error() string { return e.Msg }

func verr(code, format string, args ...any) error {
	return &ValidationError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// ValidateSpray checks a tempdecal.wad with the same rules as the GoldSrc
// engine (Draw_CustomCacheWadInit and Draw_ValidateCustomLogo in hw.dll of
// the current Steam build) and returns the decoded texture.
//
// The engine requires:
//   - the "WAD3" signature and exactly one lump;
//   - the directory at the very end of the file;
//   - disksize == size, offset >= 12 and the lump before the directory;
//   - 1 <= width, height <= 256;
//   - mip levels stored back to back (offset[i+1] = offset[i] + pixels>>2i);
//   - at most 256 palette entries that fit inside the lump.
func ValidateSpray(data []byte) (*MipTex, error) {
	size := int64(len(data))
	if size < headerSize || !IsWAD(data) {
		return nil, verr("not_wad3", "the file is not a WAD3 archive")
	}
	if n := int32(le.Uint32(data[4:])); n != 1 {
		return nil, verr("lump_count", "a spray must contain exactly one image, found %d", n)
	}
	dir := int64(int32(le.Uint32(data[8:])))
	if dir < 1 || dir+dirEntrySize != size {
		return nil, verr("bad_directory", "the directory must be at the end of the file")
	}
	e := data[dir:]
	pos := int64(int32(le.Uint32(e[0:])))
	disk := int64(int32(le.Uint32(e[4:])))
	lsize := int64(int32(le.Uint32(e[8:])))
	if disk != lsize {
		return nil, verr("lump_size", "lump sizes do not match (%d vs %d)", disk, lsize)
	}
	if disk <= 0 {
		return nil, verr("lump_size", "the image lump is empty")
	}
	if pos < headerSize || pos+disk > dir {
		return nil, verr("lump_bounds", "the image lump is out of bounds")
	}
	lump := data[pos : pos+disk]
	if disk < MipHeaderSize {
		return nil, verr("truncated", "the image lump is truncated")
	}

	w, h := int64(le.Uint32(lump[16:])), int64(le.Uint32(lump[20:]))
	if w < 1 || h < 1 || w > MaxSpraySide || h > MaxSpraySide {
		return nil, verr("tex_size", "the image is %dx%d, the engine allows at most %dx%d", w, h, MaxSpraySide, MaxSpraySide)
	}
	pix := w * h
	mipBytes := pix + pix>>2 + pix>>4 + pix>>6
	if mipBytes+MipHeaderSize >= lsize+32 {
		return nil, verr("truncated", "the image data is truncated")
	}
	var offs [MipLevels]int64
	for i := range offs {
		offs[i] = int64(le.Uint32(lump[24+4*i:]))
	}
	for i := range MipLevels - 1 {
		if offs[i]+(pix>>(2*i)) != offs[i+1] {
			return nil, verr("mip_offsets", "mip levels are not stored back to back")
		}
	}
	if offs[0] != MipHeaderSize {
		return nil, verr("mip_offsets", "image data must follow the header")
	}
	palPos := MipHeaderSize + mipBytes
	if palPos+2 > disk {
		return nil, verr("truncated", "the palette is missing")
	}
	palCount := int64(le.Uint16(lump[palPos:]))
	if palCount > 256 {
		return nil, verr("palette_size", "the palette has %d colours, at most 256 are allowed", palCount)
	}
	if offs[0]+mipBytes+3*palCount+2 > disk {
		return nil, verr("truncated", "the palette is truncated")
	}
	tex, err := ParseMipTex(lump)
	if err != nil {
		return nil, verr("truncated", "%v", err)
	}
	return tex, nil
}

// Lint returns non-fatal remarks about a valid spray, as translation keys.
func Lint(t *MipTex) []string {
	var out []string
	if t.Width%16 != 0 || t.Height%16 != 0 {
		out = append(out, "lint.notMultiple16")
	}
	if t.Width*t.Height > ClassicMaxPixels {
		out = append(out, "lint.overClassic")
	}
	return out
}

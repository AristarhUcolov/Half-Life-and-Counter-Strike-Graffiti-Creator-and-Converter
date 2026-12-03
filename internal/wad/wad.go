// Package wad reads and writes GoldSrc WAD3 archives and the mip-mapped,
// 8-bit paletted textures stored in them. It also knows the exact rules the
// Half-Life engine applies to a custom spray (tempdecal.wad), see validate.go.
package wad

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Lump types found in GoldSrc WAD3 files.
const (
	TypeDecal  byte = 0x40 // used by the game itself when it writes tempdecal.wad
	TypeQPic   byte = 0x42
	TypeMipTex byte = 0x43
	TypeFont   byte = 0x46
)

const (
	headerSize   = 12
	dirEntrySize = 32
	nameSize     = 16
	maxLumps     = 1 << 16
)

var (
	le    = binary.LittleEndian
	magic = []byte("WAD3")

	// ErrNotWAD is returned for data that is not a WAD3 archive.
	ErrNotWAD = errors.New("wad: not a WAD3 file")
)

// Lump is one entry of a WAD archive.
type Lump struct {
	Name        string
	Type        byte
	Compression byte
	Data        []byte
}

// IsWAD reports whether data starts with the WAD3 signature.
func IsWAD(data []byte) bool {
	return len(data) >= 4 && bytes.Equal(data[:4], magic)
}

// Parse reads a WAD3 archive. The returned lumps reference data.
// Data may come from other players (custom.hpk), so malformed input returns
// an error and never panics.
func Parse(data []byte) ([]Lump, error) {
	if len(data) < headerSize || !IsWAD(data) {
		return nil, ErrNotWAD
	}
	size := int64(len(data))
	count := int64(int32(le.Uint32(data[4:])))
	dir := int64(int32(le.Uint32(data[8:])))
	if count < 0 || count > maxLumps {
		return nil, fmt.Errorf("wad: invalid lump count %d", count)
	}
	if dir < headerSize || dir+count*dirEntrySize > size {
		return nil, fmt.Errorf("wad: invalid directory offset %d", dir)
	}
	lumps := make([]Lump, 0, count)
	for i := range count {
		e := data[dir+i*dirEntrySize:]
		pos := int64(int32(le.Uint32(e[0:])))
		disk := int64(int32(le.Uint32(e[4:])))
		name := cString(e[16:32])
		if pos < 0 || disk < 0 || pos+disk > size {
			return nil, fmt.Errorf("wad: lump %q is out of bounds", name)
		}
		lumps = append(lumps, Lump{
			Name:        name,
			Type:        e[12],
			Compression: e[13],
			Data:        data[pos : pos+disk : pos+disk],
		})
	}
	return lumps, nil
}

// Encode builds a WAD3 archive. Lumps are 4-byte aligned and the directory
// is written last, which is the layout the engine requires for sprays.
func Encode(lumps []Lump) []byte {
	size := headerSize
	for _, l := range lumps {
		size += align4(len(l.Data))
	}
	dir := size
	size += len(lumps) * dirEntrySize

	out := make([]byte, size)
	copy(out, magic)
	le.PutUint32(out[4:], uint32(len(lumps)))
	le.PutUint32(out[8:], uint32(dir))
	pos := headerSize
	for i, l := range lumps {
		copy(out[pos:], l.Data)
		e := out[dir+i*dirEntrySize:]
		le.PutUint32(e[0:], uint32(pos))
		le.PutUint32(e[4:], uint32(len(l.Data)))
		le.PutUint32(e[8:], uint32(len(l.Data)))
		e[12] = l.Type
		e[13] = l.Compression
		putName(e[16:32], l.Name)
		pos += align4(len(l.Data))
	}
	return out
}

func align4(n int) int { return (n + 3) &^ 3 }

// cString reads a NUL-terminated name and keeps it printable, because names
// may come from untrusted files.
func cString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	var sb strings.Builder
	for _, c := range b {
		if c >= 0x20 && c < 0x7f {
			sb.WriteByte(c)
		} else {
			sb.WriteByte('?')
		}
	}
	return sb.String()
}

func putName(dst []byte, name string) {
	n := copy(dst[:nameSize-1], name)
	for i := n; i < nameSize; i++ {
		dst[i] = 0
	}
}

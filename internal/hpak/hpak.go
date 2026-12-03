// Package hpak reads GoldSrc "hash pack" files (custom.hpk). The game keeps
// the sprays of other players there, keyed by the MD5 of their WAD file.
package hpak

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// Resource types (resourcetype_t in the engine).
const (
	TypeSound   = 0
	TypeSkin    = 1
	TypeModel   = 2
	TypeDecal   = 3
	TypeGeneric = 4
)

const (
	headerSize   = 12
	entrySize    = 144 // resource_t (136 bytes) + offset + length
	nameSize     = 64
	maxEntries   = 32768
	version      = 1
	resourceSize = 136
)

var (
	le    = binary.LittleEndian
	magic = []byte("HPAK")

	// ErrNotHPAK is returned for data that is not a hash pack.
	ErrNotHPAK = errors.New("hpak: not an HPAK file")
)

// Entry describes one stored resource.
type Entry struct {
	Name         string
	Type         int
	Index        int
	DownloadSize int
	Flags        byte
	MD5          [16]byte
	Player       int
	Offset       int64
	Length       int64
}

// Pack is a parsed hash pack. Data returns the bytes of an entry.
type Pack struct {
	Entries []Entry
	data    []byte
}

// IsHPAK reports whether data starts with the HPAK signature.
func IsHPAK(data []byte) bool { return len(data) >= 4 && bytes.Equal(data[:4], magic) }

// Parse reads a hash pack. Entries pointing outside the file are dropped.
func Parse(data []byte) (*Pack, error) {
	if len(data) < headerSize || !IsHPAK(data) {
		return nil, ErrNotHPAK
	}
	size := int64(len(data))
	if v := int32(le.Uint32(data[4:])); v != version {
		return nil, fmt.Errorf("hpak: unsupported version %d", v)
	}
	dir := int64(int32(le.Uint32(data[8:])))
	if dir < headerSize || dir+4 > size {
		return nil, fmt.Errorf("hpak: invalid directory offset %d", dir)
	}
	n := int64(int32(le.Uint32(data[dir:])))
	if n < 0 || n > maxEntries || dir+4+n*entrySize > size {
		return nil, fmt.Errorf("hpak: invalid entry count %d", n)
	}
	p := &Pack{data: data}
	for i := range n {
		e := data[dir+4+i*entrySize:]
		en := Entry{
			Name:         cString(e[:nameSize]),
			Type:         int(int32(le.Uint32(e[64:]))),
			Index:        int(int32(le.Uint32(e[68:]))),
			DownloadSize: int(int32(le.Uint32(e[72:]))),
			Flags:        e[76],
			Player:       int(e[93]),
			Offset:       int64(int32(le.Uint32(e[136:]))),
			Length:       int64(int32(le.Uint32(e[140:]))),
		}
		copy(en.MD5[:], e[77:93])
		if en.Offset < headerSize || en.Length <= 0 || en.Offset+en.Length > size {
			continue
		}
		p.Entries = append(p.Entries, en)
	}
	return p, nil
}

// Data returns the stored file of an entry.
func (p *Pack) Data(e Entry) []byte {
	return p.data[e.Offset : e.Offset+e.Length : e.Offset+e.Length]
}

// Encode writes a hash pack. It is used by tests and tools.
func Encode(entries []Entry, blobs [][]byte) []byte {
	var buf bytes.Buffer
	buf.Write(magic)
	_ = binary.Write(&buf, le, int32(version))
	_ = binary.Write(&buf, le, int32(0)) // directory offset, patched below
	offsets := make([]int64, len(blobs))
	for i, b := range blobs {
		offsets[i] = int64(buf.Len())
		buf.Write(b)
	}
	dir := buf.Len()
	_ = binary.Write(&buf, le, int32(len(entries)))
	for i, e := range entries {
		rec := make([]byte, entrySize)
		copy(rec[:nameSize-1], e.Name)
		le.PutUint32(rec[64:], uint32(e.Type))
		le.PutUint32(rec[68:], uint32(e.Index))
		le.PutUint32(rec[72:], uint32(e.DownloadSize))
		rec[76] = e.Flags
		copy(rec[77:93], e.MD5[:])
		rec[93] = byte(e.Player)
		le.PutUint32(rec[136:], uint32(offsets[i]))
		le.PutUint32(rec[140:], uint32(len(blobs[i])))
		buf.Write(rec)
	}
	out := buf.Bytes()
	le.PutUint32(out[8:], uint32(dir))
	return out
}

func cString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	out := make([]byte, 0, len(b))
	for _, c := range b {
		if c >= 0x20 && c < 0x7f {
			out = append(out, c)
		} else {
			out = append(out, '?')
		}
	}
	return string(out)
}

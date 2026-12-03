// Command genres writes the Windows resources of the programs (icon,
// manifest and version information) as .syso object files, which the Go
// linker adds to the executables. It needs no other tools.
//
//	go run ./tools/genicon   # draws winres/icon*.png
//	go run ./tools/genres [-version 1.2.3]
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"hlgraffiti/internal/version"
)

// Resource types.
const (
	rtIcon      = 3
	rtVersion   = 16
	rtGroupIcon = 14
	rtManifest  = 24
)

const langEnUS = 0x0409

type resource struct {
	typ, id, lang uint16
	data          []byte
}

type program struct {
	dir, file, internal, description string
}

var programs = []program{
	{"cmd/hlgraffiti", "HLGraffiti.exe", "hlgraffiti", "HL Graffiti"},
	{"cmd/hlgraffiti-cli", "hlgraffiti-cli.exe", "hlgraffiti-cli", "HL Graffiti command line"},
}

var arches = []struct {
	name    string
	machine uint16
	reloc   uint16 // ADDR32NB relocation of the architecture
}{
	{"amd64", 0x8664, 0x3},
	{"386", 0x14c, 0x7},
	{"arm64", 0xaa64, 0x2},
}

func main() {
	ver := flag.String("version", version.Version, "program version, like 1.2.3")
	flag.Parse()

	icons, err := loadIcons("winres")
	if err != nil {
		log.Fatal(err)
	}
	for _, p := range programs {
		res := append(slices.Clone(icons),
			resource{rtManifest, 1, langEnUS, []byte(manifest(p))},
			resource{rtVersion, 1, langEnUS, versionInfo(p, *ver)},
		)
		section, relocs := buildSection(res)
		for _, a := range arches {
			name := filepath.Join(p.dir, "rsrc_windows_"+a.name+".syso")
			if err := os.WriteFile(name, coff(a.machine, a.reloc, section, relocs), 0o644); err != nil {
				log.Fatal(err)
			}
			log.Printf("%s", name)
		}
	}
}

// loadIcons reads winres/icon*.png into an icon group.
func loadIcons(dir string) ([]resource, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "icon*.png"))
	if len(files) == 0 {
		return nil, fmt.Errorf("no icons in %s: run go run ./tools/genicon", dir)
	}
	type img struct {
		size int
		data []byte
	}
	var imgs []img
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != cfg.Height || cfg.Width > 256 {
			return nil, fmt.Errorf("%s: a square PNG up to 256×256 is needed", f)
		}
		imgs = append(imgs, img{cfg.Width, data})
	}
	slices.SortFunc(imgs, func(a, b img) int { return b.size - a.size })

	var res []resource
	group := le16(nil, 0, 1, uint16(len(imgs))) // GRPICONDIR
	for i, im := range imgs {
		id := uint16(i + 1)
		res = append(res, resource{rtIcon, id, langEnUS, im.data})
		group = append(group, byte(im.size%256), byte(im.size%256), 0, 0) // 0 means 256
		group = le16(group, 1, 32)                                        // planes, bits per pixel
		group = le32(group, uint32(len(im.data)))
		group = le16(group, id)
	}
	return append(res, resource{rtGroupIcon, 1, langEnUS, group}), nil
}

func manifest(p program) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="HLGraffiti.` + p.internal + `" version="1.0.0.0" processorArchitecture="*"/>
  <description>` + p.description + `</description>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
      <supportedOS Id="{1f676c76-80e1-4239-95bb-83d0f6d0da78}"/>
      <supportedOS Id="{4a2f28e3-53b9-4441-ba9c-d69d4a4a6e38}"/>
      <supportedOS Id="{35138b9a-5d96-4fbd-8e2d-a2440225f93a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">permonitorv2,permonitor</dpiAwareness>
      <longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware>
    </windowsSettings>
  </application>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
</assembly>
`
}

// versionInfo builds a VS_VERSIONINFO resource.
func versionInfo(p program, ver string) []byte {
	var n [4]uint16
	for i, part := range strings.SplitN(strings.TrimPrefix(ver, "v"), ".", 4) {
		v, _ := strconv.Atoi(strings.TrimFunc(part, func(r rune) bool { return r < '0' || r > '9' }))
		n[i] = uint16(v)
	}
	ms, ls := uint32(n[0])<<16|uint32(n[1]), uint32(n[2])<<16|uint32(n[3])
	fixed := le32(nil,
		0xFEEF04BD, 0x00010000, // signature, structure version
		ms, ls, ms, ls, // file and product version
		0x3F, 0, // flags mask, flags
		0x00040004, 1, 0, // VOS_NT_WINDOWS32, VFT_APP, subtype
		0, 0, // date
	)
	strs := [][2]string{
		{"Comments", "Open source spray maker for Half-Life, Counter-Strike and other GoldSrc games"},
		{"CompanyName", "Aristarh Ucolov"},
		{"FileDescription", p.description},
		{"FileVersion", ver},
		{"InternalName", p.internal},
		{"LegalCopyright", "© 2026 Aristarh Ucolov. MIT License."},
		{"OriginalFilename", p.file},
		{"ProductName", "HL Graffiti"},
		{"ProductVersion", ver},
	}
	var table [][]byte
	for _, s := range strs {
		v := utf16z(s[1])
		table = append(table, block(s[0], 1, v, len(v)/2))
	}
	return block("VS_VERSION_INFO", 0, fixed, len(fixed),
		block("StringFileInfo", 1, nil, 0, block("040904B0", 1, nil, 0, table...)),
		block("VarFileInfo", 1, nil, 0, block("Translation", 0, le16(nil, langEnUS, 1200), 4)),
	)
}

// block is one node of a version resource.
func block(key string, typ uint16, value []byte, valueLen int, children ...[]byte) []byte {
	b := le16(nil, 0, uint16(valueLen), typ)
	b = append(b, utf16z(key)...)
	b = pad4(b)
	b = append(b, value...)
	for _, c := range children {
		b = pad4(b)
		b = append(b, c...)
	}
	binary.LittleEndian.PutUint16(b, uint16(len(b)))
	return b
}

// buildSection lays out a resource directory (type, id, language) with the
// data. It returns the offsets of the data pointers, which need relocations.
func buildSection(res []resource) ([]byte, []uint32) {
	slices.SortFunc(res, func(a, b resource) int {
		if a.typ != b.typ {
			return int(a.typ) - int(b.typ)
		}
		if a.id != b.id {
			return int(a.id) - int(b.id)
		}
		return int(a.lang) - int(b.lang)
	})
	dirSize := func(n int) int { return 16 + 8*n }
	type key struct{ typ, id uint16 }
	var types []uint16
	ids := map[uint16][]uint16{}
	langs := map[key][]int{} // indexes into res
	for i, r := range res {
		if !slices.Contains(types, r.typ) {
			types = append(types, r.typ)
		}
		if !slices.Contains(ids[r.typ], r.id) {
			ids[r.typ] = append(ids[r.typ], r.id)
		}
		k := key{r.typ, r.id}
		langs[k] = append(langs[k], i)
	}

	off := dirSize(len(types))
	typeDir := map[uint16]int{}
	for _, t := range types {
		typeDir[t] = off
		off += dirSize(len(ids[t]))
	}
	idDir := map[key]int{}
	for _, t := range types {
		for _, id := range ids[t] {
			idDir[key{t, id}] = off
			off += dirSize(len(langs[key{t, id}]))
		}
	}
	entry := make([]int, len(res))
	for i := range res {
		entry[i] = off
		off += 16
	}
	dataOff := make([]int, len(res))
	for i, r := range res {
		off = (off + 7) &^ 7
		dataOff[i] = off
		off += len(r.data)
	}
	buf := make([]byte, (off+7)&^7)

	dir := func(at, count int, items func(i int) (name uint32, target uint32)) {
		binary.LittleEndian.PutUint16(buf[at+14:], uint16(count)) // id entries
		for i := range count {
			name, target := items(i)
			binary.LittleEndian.PutUint32(buf[at+16+8*i:], name)
			binary.LittleEndian.PutUint32(buf[at+20+8*i:], target)
		}
	}
	const subdir = 0x80000000
	dir(0, len(types), func(i int) (uint32, uint32) { return uint32(types[i]), subdir | uint32(typeDir[types[i]]) })
	for _, t := range types {
		dir(typeDir[t], len(ids[t]), func(i int) (uint32, uint32) {
			return uint32(ids[t][i]), subdir | uint32(idDir[key{t, ids[t][i]}])
		})
		for _, id := range ids[t] {
			l := langs[key{t, id}]
			dir(idDir[key{t, id}], len(l), func(i int) (uint32, uint32) { return uint32(res[l[i]].lang), uint32(entry[l[i]]) })
		}
	}
	var relocs []uint32
	for i, r := range res {
		binary.LittleEndian.PutUint32(buf[entry[i]:], uint32(dataOff[i])) // relative to the section
		binary.LittleEndian.PutUint32(buf[entry[i]+4:], uint32(len(r.data)))
		copy(buf[dataOff[i]:], r.data)
		relocs = append(relocs, uint32(entry[i]))
	}
	return buf, relocs
}

// coff wraps a resource section into an object file.
func coff(machine, relocType uint16, section []byte, relocs []uint32) []byte {
	const fileHeader, sectionHeader, relocSize = 20, 40, 10
	raw := fileHeader + sectionHeader
	relocAt := raw + len(section)
	symbols := relocAt + relocSize*len(relocs)

	b := le16(nil, machine, 1) // machine, sections
	b = le32(b, 0, uint32(symbols), 1)
	b = le16(b, 0, 0) // optional header size, characteristics

	b = append(b, '.', 'r', 's', 'r', 'c', 0, 0, 0)
	b = le32(b, 0, 0, uint32(len(section)), uint32(raw), uint32(relocAt), 0)
	b = le16(b, uint16(len(relocs)), 0)
	b = le32(b, 0x40000040) // initialized data, readable

	b = append(b, section...)
	for _, r := range relocs {
		b = le32(b, r, 0) // address, symbol 0 (.rsrc)
		b = le16(b, relocType)
	}
	b = append(b, '.', 'r', 's', 'r', 'c', 0, 0, 0)
	b = le32(b, 0)      // value
	b = le16(b, 1, 0)   // section 1, type
	b = append(b, 3, 0) // static, no aux symbols
	return le32(b, 4)   // empty string table
}

func utf16z(s string) []byte {
	return le16(nil, append(utf16.Encode([]rune(s)), 0)...)
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func le16(b []byte, v ...uint16) []byte {
	for _, x := range v {
		b = binary.LittleEndian.AppendUint16(b, x)
	}
	return b
}

func le32(b []byte, v ...uint32) []byte {
	for _, x := range v {
		b = binary.LittleEndian.AppendUint32(b, x)
	}
	return b
}

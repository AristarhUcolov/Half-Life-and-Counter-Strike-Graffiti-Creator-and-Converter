// Package games finds GoldSrc games (Steam and non-Steam) and installs
// sprays into their mod folders.
package games

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Mod is a game folder that has a liblist.gam, e.g. cstrike or valve.
type Mod struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// Install is a game installation folder (the one with hl.exe).
type Install struct {
	Root   string `json:"root"`
	Name   string `json:"name"`
	Source string `json:"source"` // steam | system | custom
	Mods   []Mod  `json:"mods"`
}

var knownMods = map[string]string{
	"cstrike":  "Counter-Strike",
	"valve":    "Half-Life",
	"czero":    "Condition Zero",
	"czeror":   "Condition Zero: Deleted Scenes",
	"dod":      "Day of Defeat",
	"tfc":      "Team Fortress Classic",
	"gearbox":  "Opposing Force",
	"bshift":   "Blue Shift",
	"ricochet": "Ricochet",
	"dmc":      "Deathmatch Classic",
	"svencoop": "Sven Co-op",
}

var modOrder = []string{"cstrike", "valve", "czero", "dod", "tfc", "svencoop", "gearbox", "bshift", "ricochet", "dmc", "czeror"}

// IsMod reports whether dir is a GoldSrc mod folder.
func IsMod(dir string) bool {
	fi, err := os.Stat(filepath.Join(dir, "liblist.gam"))
	return err == nil && !fi.IsDir()
}

// gameTitle reads the "game" line of liblist.gam.
func gameTitle(modPath string) string {
	data, err := os.ReadFile(filepath.Join(modPath, "liblist.gam"))
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		f := tokenize(sc.Text())
		if len(f) >= 2 && strings.EqualFold(f[0], "game") {
			return f[1]
		}
	}
	return ""
}

// ScanRoot lists the mods of a game folder. A mod folder is accepted too
// (its parent is used).
func ScanRoot(root string) (Install, bool) {
	root = filepath.Clean(root)
	if IsMod(root) {
		root = filepath.Dir(root)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return Install{}, false
	}
	inst := Install{Root: root, Name: filepath.Base(root)}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		if !IsMod(p) {
			continue
		}
		dir := strings.ToLower(e.Name())
		name := knownMods[dir]
		if name == "" {
			name = gameTitle(p)
		}
		if name == "" {
			name = e.Name()
		}
		inst.Mods = append(inst.Mods, Mod{Dir: e.Name(), Name: name, Path: p})
	}
	slices.SortStableFunc(inst.Mods, func(a, b Mod) int {
		ia, ib := slices.Index(modOrder, strings.ToLower(a.Dir)), slices.Index(modOrder, strings.ToLower(b.Dir))
		switch {
		case ia >= 0 && ib >= 0:
			return ia - ib
		case ia >= 0:
			return -1
		case ib >= 0:
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return inst, len(inst.Mods) > 0
}

func canonical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	p = filepath.Clean(p)
	if os.PathSeparator == '\\' {
		p = strings.ToLower(p)
	}
	return p
}

// Detect finds Steam libraries, system-registered installs and the folders
// the user added. Duplicates are removed.
func Detect(custom []string) []Install {
	var out []Install
	seen := map[string]bool{}
	add := func(root, source string) {
		inst, ok := ScanRoot(root)
		if !ok {
			return
		}
		key := canonical(inst.Root)
		if seen[key] {
			return
		}
		seen[key] = true
		inst.Source = source
		out = append(out, inst)
	}
	for _, lib := range steamLibraries() {
		entries, err := os.ReadDir(filepath.Join(lib, "steamapps", "common"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				add(filepath.Join(lib, "steamapps", "common", e.Name()), "steam")
			}
		}
	}
	for _, p := range systemInstalls() {
		add(p, "system")
	}
	for _, p := range custom {
		add(p, "custom")
	}
	return out
}

// steamLibraries returns every Steam library folder.
func steamLibraries() []string {
	var libs []string
	seen := map[string]bool{}
	for _, root := range steamRoots() {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		// Paths from libraryfolders.vdf come first: they keep the real
		// letter case, while the registry stores a lower-case path.
		var cands []string
		for _, f := range []string{filepath.Join(root, "steamapps", "libraryfolders.vdf"), filepath.Join(root, "config", "libraryfolders.vdf")} {
			if data, err := os.ReadFile(f); err == nil {
				cands = append(cands, libraryPaths(data)...)
			}
		}
		cands = append(cands, root)
		for _, c := range cands {
			if k := canonical(c); !seen[k] {
				seen[k] = true
				libs = append(libs, c)
			}
		}
	}
	return libs
}

// libraryPaths extracts library folders from libraryfolders.vdf (both the
// current and the old format).
func libraryPaths(data []byte) []string {
	root, err := parseVDF(data)
	if err != nil {
		return nil
	}
	var out []string
	for _, top := range root.children {
		for _, c := range top.children {
			if c.children == nil {
				if isDigits(c.key) && c.value != "" {
					out = append(out, c.value)
				}
				continue
			}
			if p := c.get("path"); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

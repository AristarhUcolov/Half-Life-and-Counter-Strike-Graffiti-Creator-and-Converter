package i18n

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var placeholder = regexp.MustCompile(`\{\d+\}`)

// Every language must have the same keys and placeholders as English.
func TestLocalesComplete(t *testing.T) {
	en := dicts[Default]
	if len(en) == 0 {
		t.Fatal("no English strings")
	}
	for _, l := range Languages() {
		d := dicts[l.Code]
		if l.Name == "" {
			t.Errorf("%s: no _name", l.Code)
		}
		for k, v := range en {
			tr, ok := d[k]
			if !ok {
				t.Errorf("%s: missing %q", l.Code, k)
				continue
			}
			if strings.TrimSpace(tr) == "" {
				t.Errorf("%s: empty %q", l.Code, k)
			}
			a, b := placeholder.FindAllString(v, -1), placeholder.FindAllString(tr, -1)
			slices.Sort(a)
			slices.Sort(b)
			if !slices.Equal(a, b) {
				t.Errorf("%s: %q has placeholders %v, English has %v", l.Code, k, b, a)
			}
		}
		for k := range d {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: unknown key %q", l.Code, k)
			}
		}
	}
}

func TestT(t *testing.T) {
	if got := T("en", "saved", "x.wad"); got != "Saved: x.wad" {
		t.Errorf("T = %q", got)
	}
	if got := T("xx", "saved", "x.wad"); got != "Saved: x.wad" {
		t.Errorf("unknown language: %q", got)
	}
	if got := T("en", "no.such.key"); got != "no.such.key" {
		t.Errorf("missing key: %q", got)
	}
	if Supported("RU") != "ru" || Supported("de") != Default {
		t.Error("Supported")
	}
	if Dict("ru")["tab.create"] == Dict("en")["tab.create"] {
		t.Error("Dict(ru) is not translated")
	}
}

// Every key used by the interface and the Go code must exist.
func TestKeysUsed(t *testing.T) {
	en := dicts[Default]
	check := func(where, key string) {
		if _, ok := en[key]; !ok {
			t.Errorf("%s: unknown key %q", where, key)
		}
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	html := read("../app/web/index.html")
	for _, m := range regexp.MustCompile(`data-i18n(?:-html|-title|-ph)?="([^"]+)"`).FindAllStringSubmatch(html, -1) {
		check("index.html", m[1])
	}
	js := read("../app/web/app.js")
	for _, m := range regexp.MustCompile(`'([a-z]+\.[a-zA-Z.]*[a-zA-Z])'`).FindAllStringSubmatch(js, -1) {
		if !strings.Contains(m[1], ".png") && !strings.Contains(m[1], ".hpk") {
			check("app.js", m[1])
		}
	}

	goKey := regexp.MustCompile(`"((?:err|warn|lint|dlg|games|inst|cli|pv|size|viewer)\.[a-zA-Z.]*[a-zA-Z]|bad_request|saved)"`)
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		for _, m := range goKey.FindAllStringSubmatch(read(p), -1) {
			if !strings.HasSuffix(m[1], ".") {
				check(p, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	cmds, _ := filepath.Glob("../../cmd/*/*.go")
	for _, p := range cmds {
		for _, m := range goKey.FindAllStringSubmatch(read(p), -1) {
			check(p, m[1])
		}
	}

	// Keys built at run time.
	for _, m := range regexp.MustCompile(`verr\("(\w+)"`).FindAllStringSubmatch(read("../wad/validate.go"), -1) {
		check("validate.go", "err.wad."+m[1])
	}
	for _, m := range regexp.MustCompile(`"id": "(\w+)"`).FindAllStringSubmatch(read("../app/api_create.go"), -1) {
		check("tint presets", "color."+m[1])
	}
	for _, src := range []string{"steam", "system", "custom"} {
		check("games", "games.source."+src)
	}
	for _, f := range []string{"custom.hpk", "tempdecal.wad", "tempdecal.wad.bak", "spraypaint.wad", "decals.wad"} {
		check("viewer", "viewer.file."+f)
	}
}

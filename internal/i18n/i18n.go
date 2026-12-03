// Package i18n holds the translations shared by the app window and the
// command line tool. Every language is one JSON file in locales/; adding a
// file adds a language.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

//go:embed locales/*.json
var files embed.FS

// Default is used when a key or a language is missing.
const Default = "en"

// Language is an available translation.
type Language struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

var (
	dicts     = map[string]map[string]string{}
	languages []Language
)

func init() {
	entries, err := files.ReadDir("locales")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		code := strings.TrimSuffix(e.Name(), ".json")
		data, err := files.ReadFile("locales/" + e.Name())
		if err != nil {
			panic(err)
		}
		m, err := parse(data)
		if err != nil {
			panic(fmt.Sprintf("i18n: %s: %v", e.Name(), err))
		}
		dicts[code] = m
		languages = append(languages, Language{Code: code, Name: m["_name"]})
	}
	slices.SortFunc(languages, func(a, b Language) int {
		if a.Code == Default {
			return -1
		}
		if b.Code == Default {
			return 1
		}
		return strings.Compare(a.Code, b.Code)
	})
}

// parse reads a locale file. A value is a string or, for long texts, an
// array of lines.
func parse(data []byte) (map[string]string, error) {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	m := make(map[string]string, len(raw))
	for k, v := range raw {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			m[k] = s
			continue
		}
		var lines []string
		if err := json.Unmarshal(v, &lines); err != nil {
			return nil, fmt.Errorf("%q: a string or an array of strings expected", k)
		}
		m[k] = strings.Join(lines, "\n")
	}
	return m, nil
}

// Languages lists the available translations, English first.
func Languages() []Language { return languages }

// Supported returns code if it is available, otherwise the default.
func Supported(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if _, ok := dicts[code]; ok {
		return code
	}
	return Default
}

// T translates a key. {0}, {1}… are replaced by the arguments.
func T(lang, key string, args ...any) string {
	s, ok := dicts[lang][key]
	if !ok {
		s, ok = dicts[Default][key]
	}
	if !ok {
		s = key
	}
	for i, a := range args {
		s = strings.ReplaceAll(s, "{"+strconv.Itoa(i)+"}", fmt.Sprint(a))
	}
	return s
}

// Dict returns all strings of a language, completed with English.
func Dict(lang string) map[string]string {
	out := make(map[string]string, len(dicts[Default]))
	maps.Copy(out, dicts[Default])
	maps.Copy(out, dicts[Supported(lang)])
	return out
}

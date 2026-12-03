//go:build !windows

package i18n

import (
	"os"
	"strings"
)

// Detect returns the language from the LC_ALL / LC_MESSAGES / LANG variables.
func Detect() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if s := os.Getenv(v); s != "" {
			lang := strings.ToLower(s)
			if len(lang) >= 2 {
				return Supported(lang[:2])
			}
		}
	}
	return Default
}

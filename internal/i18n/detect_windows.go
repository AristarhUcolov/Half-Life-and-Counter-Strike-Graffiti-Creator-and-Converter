//go:build windows

package i18n

import "golang.org/x/sys/windows"

var procUILang = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// Detect returns the language of the Windows user interface.
func Detect() string {
	r, _, _ := procUILang.Call()
	switch r & 0x3ff { // primary language id
	case 0x19, 0x23, 0x3f: // Russian, Belarusian, Kazakh
		return "ru"
	}
	return Default
}

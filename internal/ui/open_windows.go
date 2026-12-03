//go:build windows

package ui

import (
	"runtime"

	"golang.org/x/sys/windows"
)

// OpenURL opens a web page in the default browser.
func OpenURL(url string) error { return shellOpen(url) }

// OpenPath opens a folder in Explorer.
func OpenPath(path string) error { return shellOpen(path) }

func shellOpen(target string) error {
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("open")
	errc := make(chan error, 1)
	go func() {
		// The shell may use COM, which wants a thread of its own.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
			defer windows.CoUninitialize()
		}
		errc <- windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
	}()
	return <-errc
}

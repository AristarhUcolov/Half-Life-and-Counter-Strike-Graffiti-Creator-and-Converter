//go:build !windows

package ui

// WindowAvailable reports whether a native window can be shown. Outside
// Windows the app always opens in the web browser.
func WindowAvailable() bool { return false }

// ActivateRunning reports whether a running window was brought to the front.
func ActivateRunning() bool { return false }

// RunWindow is not available outside Windows.
func RunWindow(WindowOptions) error { return ErrNoWindow }

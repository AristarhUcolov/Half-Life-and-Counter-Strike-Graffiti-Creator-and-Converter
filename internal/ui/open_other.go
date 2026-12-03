//go:build !windows

package ui

import (
	"os/exec"
	"runtime"
)

// OpenURL opens a web page in the default browser.
func OpenURL(url string) error { return open(url) }

// OpenPath opens a folder in the file manager.
func OpenPath(path string) error { return open(path) }

func open(target string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

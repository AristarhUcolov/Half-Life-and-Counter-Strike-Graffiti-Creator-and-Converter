//go:build !windows

package games

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func steamRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	if runtime.GOOS == "darwin" {
		return []string{filepath.Join(home, "Library", "Application Support", "Steam")}
	}
	return []string{
		filepath.Join(home, ".steam", "steam"),
		filepath.Join(home, ".steam", "root"),
		filepath.Join(home, ".local", "share", "Steam"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
		filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"),
	}
}

func systemInstalls() []string { return nil }

// RunningGames returns the names of running GoldSrc game processes.
func RunningGames() []string {
	out, err := exec.Command("ps", "-A", "-o", "comm=").Output()
	if err != nil {
		return nil
	}
	var found []string
	for _, line := range strings.Split(string(out), "\n") {
		name := filepath.Base(strings.TrimSpace(line))
		switch name {
		case "hl_linux", "hl_osx", "svencoop", "hl.exe":
			found = append(found, name)
		}
	}
	return found
}

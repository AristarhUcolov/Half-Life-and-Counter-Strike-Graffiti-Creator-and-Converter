//go:build windows

package games

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func regString(root registry.Key, path, name string, access uint32) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|access)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

func steamRoots() []string {
	var roots []string
	if v := regString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath", 0); v != "" {
		roots = append(roots, filepath.FromSlash(v))
	}
	for _, access := range []uint32{registry.WOW64_32KEY, registry.WOW64_64KEY} {
		if v := regString(registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath", access); v != "" {
			roots = append(roots, v)
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if p := os.Getenv(env); p != "" {
			roots = append(roots, filepath.Join(p, "Steam"))
		}
	}
	return roots
}

// systemInstalls looks at the "Programs and Features" entries for
// non-Steam Half-Life / Counter-Strike builds.
func systemInstalls() []string {
	var out []string
	const uninstall = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	type place struct {
		root   registry.Key
		access uint32
	}
	for _, pl := range []place{
		{registry.LOCAL_MACHINE, registry.WOW64_32KEY},
		{registry.LOCAL_MACHINE, registry.WOW64_64KEY},
		{registry.CURRENT_USER, 0},
	} {
		k, err := registry.OpenKey(pl.root, uninstall, registry.ENUMERATE_SUB_KEYS|pl.access)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			sk, err := registry.OpenKey(pl.root, uninstall+`\`+n, registry.QUERY_VALUE|pl.access)
			if err != nil {
				continue
			}
			display, _, _ := sk.GetStringValue("DisplayName")
			loc, _, _ := sk.GetStringValue("InstallLocation")
			icon, _, _ := sk.GetStringValue("DisplayIcon")
			sk.Close()
			d := strings.ToLower(display)
			if !strings.Contains(d, "counter-strike") && !strings.Contains(d, "counter strike") &&
				!strings.Contains(d, "half-life") && !strings.Contains(d, "cs 1.6") && !strings.Contains(d, "sven") {
				continue
			}
			if loc == "" && icon != "" {
				icon = strings.Trim(strings.SplitN(icon, ",", 2)[0], `"`)
				loc = filepath.Dir(icon)
			}
			if loc != "" {
				out = append(out, strings.Trim(loc, `"`))
			}
		}
	}
	return out
}

var gameProcesses = map[string]bool{
	"hl.exe": true, "cstrike.exe": true, "czero.exe": true, "svencoop.exe": true,
	"dod.exe": true, "tfc.exe": true, "hl_ext.exe": true,
}

// RunningGames returns the names of running GoldSrc game processes.
func RunningGames() []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	var out []string
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		name := windows.UTF16ToString(pe.ExeFile[:])
		if gameProcesses[strings.ToLower(name)] {
			out = append(out, name)
		}
	}
	return out
}

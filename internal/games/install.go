package games

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hlgraffiti/internal/wad"
)

// File names inside a mod folder.
const (
	SprayFile  = "tempdecal.wad"
	BackupFile = "tempdecal.wad.bak"
	HPAKFile   = "custom.hpk"
	ConfigFile = "config.cfg"
)

// ErrNotMod is returned when a folder is not a GoldSrc mod folder.
var ErrNotMod = errors.New("games: not a game folder (liblist.gam is missing)")

// InstallOptions control how a spray is written.
type InstallOptions struct {
	// ReadOnly marks tempdecal.wad read-only, so the game does not replace
	// it when the multiplayer options are applied.
	ReadOnly bool
	// Backup keeps the previous spray as tempdecal.wad.bak.
	Backup bool
}

// InstallSpray writes a spray into a mod folder.
func InstallSpray(modPath string, data []byte, o InstallOptions) error {
	if !IsMod(modPath) {
		return ErrNotMod
	}
	p := filepath.Join(modPath, SprayFile)
	if old, err := os.ReadFile(p); err == nil {
		if err := SetReadOnly(p, false); err != nil {
			return err
		}
		if o.Backup && !bytes.Equal(old, data) {
			b := filepath.Join(modPath, BackupFile)
			_ = SetReadOnly(b, false)
			if err := os.WriteFile(b, old, 0o644); err != nil {
				return err
			}
		}
	}
	if err := writeAtomic(p, data); err != nil {
		return err
	}
	if o.ReadOnly {
		return SetReadOnly(p, true)
	}
	return nil
}

// RestoreBackup swaps tempdecal.wad and tempdecal.wad.bak.
func RestoreBackup(modPath string, readOnly bool) error {
	data, err := os.ReadFile(filepath.Join(modPath, BackupFile))
	if err != nil {
		return err
	}
	return InstallSpray(modPath, data, InstallOptions{ReadOnly: readOnly, Backup: true})
}

func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".hlgraffiti-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp)
		return errors.Join(werr, cerr)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// SetReadOnly sets or clears the read-only flag of a file.
func SetReadOnly(path string, ro bool) error {
	fi, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !ro {
			return nil
		}
		return err
	}
	mode := fi.Mode().Perm()
	if ro {
		mode &^= 0o222
	} else {
		mode |= 0o200
	}
	if mode == fi.Mode().Perm() {
		return nil
	}
	return os.Chmod(path, mode)
}

// IsReadOnly reports whether a file exists and is read-only.
func IsReadOnly(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().Perm()&0o200 == 0
}

// SprayStatus describes the spray currently installed in a mod folder.
type SprayStatus struct {
	Exists    bool      `json:"exists"`
	ReadOnly  bool      `json:"readOnly"`
	Valid     bool      `json:"valid"`
	Error     string    `json:"error,omitempty"`
	ErrorCode string    `json:"errorCode,omitempty"`
	Width     int       `json:"width,omitempty"`
	Height    int       `json:"height,omitempty"`
	Kind      string    `json:"kind,omitempty"`
	Size      int64     `json:"size,omitempty"`
	Modified  time.Time `json:"modified"`
	HasBackup bool      `json:"hasBackup"`
	HPAKSize  int64     `json:"hpakSize"`
}

// ReadSprayStatus inspects tempdecal.wad of a mod folder.
func ReadSprayStatus(modPath string) (SprayStatus, *wad.MipTex) {
	var st SprayStatus
	p := filepath.Join(modPath, SprayFile)
	if fi, err := os.Stat(filepath.Join(modPath, BackupFile)); err == nil && !fi.IsDir() {
		st.HasBackup = true
	}
	if fi, err := os.Stat(filepath.Join(modPath, HPAKFile)); err == nil && !fi.IsDir() {
		st.HPAKSize = fi.Size()
	}
	fi, err := os.Stat(p)
	if err != nil {
		return st, nil
	}
	st.Exists, st.Size, st.Modified = true, fi.Size(), fi.ModTime()
	st.ReadOnly = fi.Mode().Perm()&0o200 == 0
	data, err := os.ReadFile(p)
	if err != nil {
		st.Error = err.Error()
		return st, nil
	}
	tex, err := wad.ValidateSpray(data)
	if err != nil {
		st.Error = err.Error()
		var ve *wad.ValidationError
		if errors.As(err, &ve) {
			st.ErrorCode = ve.Code
		}
		return st, nil
	}
	st.Valid, st.Width, st.Height, st.Kind = true, tex.Width, tex.Height, tex.Kind().String()
	return st, tex
}

// CfgInfo is what config.cfg says about sprays.
type CfgInfo struct {
	Found         bool     `json:"found"`
	AllowUpload   string   `json:"allowUpload"`
	AllowDownload string   `json:"allowDownload"`
	SprayKeys     []string `json:"sprayKeys"`
	LogoFile      string   `json:"logoFile"`
}

// ReadCfg reads the spray-related settings from config.cfg.
func ReadCfg(modPath string) CfgInfo {
	var c CfgInfo
	data, err := os.ReadFile(filepath.Join(modPath, ConfigFile))
	if err != nil {
		return c
	}
	c.Found = true
	for line := range strings.SplitSeq(string(data), "\n") {
		f := tokenize(line)
		if len(f) < 2 {
			continue
		}
		switch strings.ToLower(f[0]) {
		case "bind":
			if len(f) >= 3 && strings.Contains(strings.ToLower(f[2]), "impulse 201") {
				c.SprayKeys = append(c.SprayKeys, strings.ToUpper(f[1]))
			}
		case "cl_allowupload":
			c.AllowUpload = f[1]
		case "cl_allowdownload":
			c.AllowDownload = f[1]
		case "cl_logofile":
			c.LogoFile = f[1]
		}
	}
	return c
}

// SetCvar sets a console variable in config.cfg. The game rewrites this file
// when it exits, so it must not be running.
func SetCvar(modPath, name, value string) error {
	p := filepath.Join(modPath, ConfigFile)
	data, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	nl := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		nl = "\r\n"
	}
	newLine := name + ` "` + value + `"`
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	done := false
	for i, line := range lines {
		if f := tokenize(line); len(f) >= 1 && strings.EqualFold(f[0], name) {
			lines[i] = newLine
			done = true
		}
	}
	if !done {
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = append(lines[:len(lines)-1], newLine, "")
		} else {
			lines = append(lines, newLine)
		}
	}
	return writeAtomic(p, []byte(strings.Join(lines, nl)))
}

package app

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"hlgraffiti/internal/games"
	"hlgraffiti/internal/i18n"
	"hlgraffiti/internal/imageio"
)

// Files that the viewer can open from a mod folder.
var viewableFiles = []string{games.HPAKFile, games.SprayFile, games.BackupFile, "spraypaint.wad", "decals.wad"}

type modJSON struct {
	games.Mod
	Spray games.SprayStatus `json:"spray"`
	Thumb string            `json:"thumb,omitempty"`
	Cfg   games.CfgInfo     `json:"cfg"`
	Files []string          `json:"files"`
}

type installJSON struct {
	Root   string    `json:"root"`
	Name   string    `json:"name"`
	Source string    `json:"source"`
	Mods   []modJSON `json:"mods"`
}

func (s *Server) apiGames(*http.Request) (any, error) {
	s.mu.Lock()
	custom := slices.Clone(s.cfg.CustomRoots)
	s.mu.Unlock()
	out := []installJSON{}
	for _, inst := range games.Detect(custom) {
		ij := installJSON{Root: inst.Root, Name: inst.Name, Source: inst.Source}
		for _, m := range inst.Mods {
			st, tex := games.ReadSprayStatus(m.Path)
			mj := modJSON{Mod: m, Spray: st, Cfg: games.ReadCfg(m.Path), Files: []string{}}
			if tex != nil {
				mj.Thumb = pngURL(tex.Image(0))
			}
			for _, f := range viewableFiles {
				if fi, err := os.Stat(filepath.Join(m.Path, f)); err == nil && !fi.IsDir() && fi.Size() > 0 {
					mj.Files = append(mj.Files, f)
				}
			}
			ij.Mods = append(ij.Mods, mj)
		}
		out = append(out, ij)
	}
	return map[string]any{"installs": out, "running": games.RunningGames()}, nil
}

func (s *Server) apiAddGameDialog(r *http.Request) (any, error) {
	if s.opt.Dialogs == nil {
		return nil, s.fail("err.dialog")
	}
	p, err := s.opt.Dialogs.PickFolder(i18n.T(s.lang(), "dlg.pickGame"))
	if errors.Is(err, ErrCanceled) {
		return map[string]any{"canceled": true}, nil
	}
	if err != nil {
		return nil, s.fail("err.dialog")
	}
	return s.addGame(r, p)
}

func (s *Server) apiAddGamePath(r *http.Request) (any, error) {
	var req struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	p := strings.Trim(strings.TrimSpace(req.Path), `"`)
	if p == "" {
		return nil, s.fail("games.notGame")
	}
	return s.addGame(r, p)
}

func (s *Server) addGame(r *http.Request, p string) (any, error) {
	inst, ok := games.ScanRoot(p)
	if !ok {
		return nil, s.fail("games.notGame")
	}
	s.mu.Lock()
	if !slices.ContainsFunc(s.cfg.CustomRoots, func(c string) bool { return strings.EqualFold(filepath.Clean(c), inst.Root) }) {
		s.cfg.CustomRoots = append(s.cfg.CustomRoots, inst.Root)
	}
	for _, m := range inst.Mods {
		if !slices.Contains(s.cfg.Targets, m.Path) && strings.EqualFold(m.Dir, "cstrike") {
			s.cfg.Targets = append(s.cfg.Targets, m.Path)
		}
	}
	s.scheduleSave()
	s.mu.Unlock()
	return s.apiGames(r)
}

func (s *Server) apiRemoveGame(r *http.Request) (any, error) {
	var req struct {
		Root string `json:"root"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cfg.CustomRoots = slices.DeleteFunc(s.cfg.CustomRoots, func(c string) bool {
		return strings.EqualFold(filepath.Clean(c), filepath.Clean(req.Root))
	})
	s.scheduleSave()
	s.mu.Unlock()
	return s.apiGames(r)
}

func (s *Server) apiModAction(r *http.Request) (any, error) {
	var req struct {
		Path   string `json:"path"`
		Action string `json:"action"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	if !games.IsMod(req.Path) {
		return nil, s.fail("err.notMod")
	}
	sprayPath := filepath.Join(req.Path, games.SprayFile)
	var err error
	switch req.Action {
	case "lock":
		err = games.SetReadOnly(sprayPath, true)
	case "unlock":
		err = games.SetReadOnly(sprayPath, false)
	case "restore":
		s.mu.Lock()
		ro := s.cfg.ReadOnly
		s.mu.Unlock()
		err = games.RestoreBackup(req.Path, ro)
	case "open":
		if s.opt.OpenPath != nil {
			err = s.opt.OpenPath(req.Path)
		}
	case "fix-cfg":
		if running := games.RunningGames(); len(running) > 0 {
			return nil, s.fail("games.closeGame", strings.Join(running, ", "))
		}
		err = games.SetCvar(req.Path, "cl_allowupload", "1")
		if err == nil {
			err = games.SetCvar(req.Path, "cl_allowdownload", "1")
		}
	case "clear-hpak":
		err = os.Remove(filepath.Join(req.Path, games.HPAKFile))
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	case "export":
		data, rerr := os.ReadFile(sprayPath)
		if rerr != nil {
			return nil, rerr
		}
		tex, rerr := wadTextures(data)
		if rerr != nil {
			return nil, rerr
		}
		return s.saveWithDialog("png", filepath.Base(req.Path)+"-spray.png", imageio.EncodePNG(tex.Image(0)))
	default:
		return nil, s.fail("bad_request")
	}
	if err != nil {
		return nil, s.describe(err, req.Path)
	}
	return nil, nil
}

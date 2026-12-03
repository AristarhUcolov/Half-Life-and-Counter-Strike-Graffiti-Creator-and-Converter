package app

import (
	"encoding/base64"
	"errors"
	"image"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"

	"hlgraffiti/internal/games"
	"hlgraffiti/internal/i18n"
	"hlgraffiti/internal/imageio"
	"hlgraffiti/internal/spray"
	"hlgraffiti/internal/wad"
)

// Tint presets for single-colour sprays: the colours of the game's own
// "Spraypaint color" menu plus white and black.
var tintPresets = []map[string]string{
	{"id": "orange", "hex": "#ff7818"},
	{"id": "yellow", "hex": "#e1b418"},
	{"id": "blue", "hex": "#003cff"},
	{"id": "ltblue", "hex": "#00a7ff"},
	{"id": "green", "hex": "#00a700"},
	{"id": "red", "hex": "#ff2b00"},
	{"id": "brown", "hex": "#7b4900"},
	{"id": "ltgray", "hex": "#646464"},
	{"id": "dkgray", "hex": "#242424"},
	{"id": "white", "hex": "#ffffff"},
	{"id": "black", "hex": "#000000"},
}

func (s *Server) apiInit(*http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	opts := spray.DefaultOptions()
	if s.cfg.Options != nil {
		opts = s.cfg.Options.Normalize()
	}
	return map[string]any{
		"version":          s.opt.Version,
		"lang":             s.lang(),
		"languages":        i18n.Languages(),
		"strings":          i18n.Dict(s.lang()),
		"defaults":         spray.DefaultOptions(),
		"options":          opts,
		"presets":          spray.Presets,
		"classicMaxPixels": wad.ClassicMaxPixels,
		"readOnly":         s.cfg.ReadOnly,
		"backup":           s.cfg.Backup,
		"targets":          s.cfg.Targets,
		"browserMode":      s.opt.BrowserMode,
		"links":            Links,
		"tints":            tintPresets,
	}, nil
}

func (s *Server) apiLang(r *http.Request) (any, error) {
	var req struct {
		Lang string `json:"lang"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	l := i18n.Supported(req.Lang)
	s.langV.Store(l)
	s.mu.Lock()
	s.cfg.Language = l
	s.scheduleSave()
	s.mu.Unlock()
	return map[string]any{"lang": l, "strings": i18n.Dict(l)}, nil
}

// apiState returns the loaded picture and the current spray (after a reload).
func (s *Server) apiState(*http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]any{}
	if s.src != nil {
		out["source"] = s.sourceInfo()
	}
	if s.cur != nil {
		out["current"] = s.currentInfo()
	}
	return out, nil
}

func (s *Server) apiLoadImage(r *http.Request) (any, error) {
	name, _ := url.PathUnescape(r.Header.Get("X-Filename"))
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, s.fail("err.tooLarge")
	}
	src, err := imageio.Decode(data, name)
	if err != nil {
		if errors.Is(err, imageio.ErrTooLarge) {
			return nil, s.fail("err.tooLarge")
		}
		return nil, s.fail("err.image")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setSource(src, name)
	return s.sourceInfo(), nil
}

// setSource replaces the picture being edited (caller holds s.mu).
// OpenFile loads a picture given on the command line, so that the window
// starts with it.
func (s *Server) OpenFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	src, err := imageio.Decode(data, path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setSource(src, path)
	return nil
}

func (s *Server) setSource(src *imageio.Source, name string) {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	if name == "" || name == "." || name == "/" {
		name = "image"
	}
	s.src, s.srcName, s.frame = src, name, 0
	s.conv = spray.NewConverter(src.Frames[0].Image)
	s.cur = nil
}

func (s *Server) sourceInfo() map[string]any {
	img := s.src.Frames[s.frame].Image
	b := img.Bounds()
	labels := make([]string, len(s.src.Frames))
	for i, f := range s.src.Frames {
		labels[i] = f.Label
	}
	return map[string]any{
		"name":   s.srcName,
		"format": strings.ToUpper(s.src.Format),
		"width":  b.Dx(),
		"height": b.Dy(),
		"frames": len(s.src.Frames),
		"frame":  s.frame,
		"labels": labels,
		"thumb":  thumbURL(img, 176),
	}
}

func (s *Server) apiConvert(r *http.Request) (any, error) {
	var req struct {
		Options spray.Options `json:"options"`
		Frame   int           `json:"frame"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.src == nil {
		return nil, s.fail("err.noImage")
	}
	if req.Frame != s.frame && req.Frame >= 0 && req.Frame < len(s.src.Frames) {
		s.frame = req.Frame
		s.conv = spray.NewConverter(s.src.Frames[s.frame].Image)
	}
	o := req.Options.Normalize()
	s.cfg.Options = &o
	s.scheduleSave()
	res, err := s.conv.Convert(o)
	if err != nil {
		if errors.Is(err, spray.ErrEmpty) {
			return nil, s.fail("err.empty")
		}
		return nil, err
	}
	s.cur = &current{Name: s.srcName, WAD: res.WAD, Tex: res.Tex, Origin: "creator", Warnings: res.Warnings}
	return s.currentInfo(), nil
}

func (s *Server) currentInfo() map[string]any {
	c := s.cur
	t := c.Tex
	warnings := append([]string{}, c.Warnings...)
	if c.Origin != "creator" {
		warnings = append(warnings, wad.Lint(t)...)
	}
	info := map[string]any{
		"preview":     pngURL(t.Image(0)),
		"width":       t.Width,
		"height":      t.Height,
		"kind":        t.Kind().String(),
		"colors":      t.UsedColors(),
		"transparent": t.TransparentShare(),
		"fileSize":    len(c.WAD),
		"warnings":    warnings,
		"origin":      c.Origin,
		"name":        c.Name,
	}
	if t.Kind() == wad.KindGradient {
		info["tint"] = spray.Hex(t.Palette[255])
	}
	return info
}

func (s *Server) apiSave(r *http.Request) (any, error) {
	var req struct {
		Kind string `json:"kind"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	cur := s.cur
	s.mu.Unlock()
	if cur == nil {
		return nil, s.fail("err.nothing")
	}
	base := strings.TrimSuffix(cur.Name, filepath.Ext(cur.Name))
	if base == "" {
		base = "spray"
	}
	if req.Kind == "png" {
		return s.saveWithDialog("png", base+".png", imageio.EncodePNG(cur.Tex.Image(0)))
	}
	return s.saveWithDialog("wad", games.SprayFile, cur.WAD)
}

// saveWithDialog asks where to save. Without native dialogs the browser
// downloads the file instead.
func (s *Server) saveWithDialog(kind, name string, data []byte) (any, error) {
	l := s.lang()
	title, filter, pattern := i18n.T(l, "dlg.saveWad"), i18n.T(l, "dlg.wadFiles"), "*.wad"
	if kind == "png" {
		title, filter, pattern = i18n.T(l, "dlg.savePng"), i18n.T(l, "dlg.pngFiles"), "*.png"
	}
	if s.opt.Dialogs != nil {
		p, err := s.opt.Dialogs.SaveFile(title, name, filter, pattern)
		switch {
		case errors.Is(err, ErrCanceled):
			return map[string]any{"canceled": true}, nil
		case err == nil:
			if filepath.Ext(p) == "" {
				p += "." + kind
			}
			if err := os.WriteFile(p, data, 0o644); err != nil {
				return nil, s.describe(err, filepath.Dir(p))
			}
			return map[string]any{"path": p}, nil
		}
	}
	return map[string]any{"download": map[string]string{"name": name, "data": base64.StdEncoding.EncodeToString(data)}}, nil
}

func (s *Server) apiInstall(r *http.Request) (any, error) {
	var req struct {
		Targets  []string `json:"targets"`
		ReadOnly bool     `json:"readOnly"`
		Backup   bool     `json:"backup"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	cur := s.cur
	s.cfg.Targets, s.cfg.ReadOnly, s.cfg.Backup = req.Targets, req.ReadOnly, req.Backup
	s.scheduleSave()
	s.mu.Unlock()
	if cur == nil {
		return nil, s.fail("err.nothing")
	}
	var results []map[string]any
	for _, t := range req.Targets {
		err := games.InstallSpray(t, cur.WAD, games.InstallOptions{ReadOnly: req.ReadOnly, Backup: req.Backup})
		res := map[string]any{"path": t, "ok": err == nil}
		if err != nil {
			res["error"] = s.describe(err, t).Error()
		}
		results = append(results, res)
	}
	return map[string]any{"results": results, "running": games.RunningGames()}, nil
}

// describe turns file errors into readable messages.
func (s *Server) describe(err error, path string) error {
	switch {
	case errors.Is(err, games.ErrNotMod):
		return s.fail("err.notMod")
	case errors.Is(err, fs.ErrPermission):
		return s.fail("err.access", path)
	}
	return err
}

func (s *Server) apiOpenURL(r *http.Request) (any, error) {
	var req struct {
		URL string `json:"url"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	u, err := url.Parse(req.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || s.opt.OpenURL == nil {
		return nil, s.fail("err.link")
	}
	return nil, s.opt.OpenURL(u.String())
}

func pngURL(img image.Image) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageio.EncodePNG(img))
}

// thumbURL returns a small preview of a picture.
func thumbURL(img image.Image, maxSide int) string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxSide || h > maxSide {
		sc := float64(maxSide) / float64(max(w, h))
		nw, nh := max(1, int(float64(w)*sc)), max(1, int(float64(h)*sc))
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
		img = dst
	}
	return pngURL(img)
}

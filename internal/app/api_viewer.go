package app

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"hlgraffiti/internal/games"
	"hlgraffiti/internal/hpak"
	"hlgraffiti/internal/imageio"
	"hlgraffiti/internal/spray"
	"hlgraffiti/internal/wad"
)

// viewerItem is a spray shown on the viewer tab.
type viewerItem struct {
	Name string
	Tex  *wad.MipTex
	WAD  []byte // the exact file when it already is a valid spray
	MD5  string
}

// spray returns an installable tempdecal.wad for the item.
func (it *viewerItem) spray() ([]byte, error) {
	if it.WAD != nil {
		return it.WAD, nil
	}
	t := *it.Tex
	t.FillMips()
	data := wad.EncodeSpray(&t)
	if _, err := wad.ValidateSpray(data); err != nil {
		return nil, err
	}
	return data, nil
}

func wadTextures(data []byte) (*wad.MipTex, error) {
	texs, err := wad.ReadTextures(data)
	if err != nil {
		return nil, err
	}
	if len(texs) == 0 {
		return nil, wad.ErrNotWAD
	}
	return texs[0].Tex, nil
}

func (s *Server) apiViewerOpenFile(r *http.Request) (any, error) {
	name, _ := url.PathUnescape(r.Header.Get("X-Filename"))
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, s.fail("err.tooLarge")
	}
	return s.loadViewer(data, filepath.Base(strings.ReplaceAll(name, `\`, "/")))
}

func (s *Server) apiViewerOpenMod(r *http.Request) (any, error) {
	var req struct {
		Path string `json:"path"`
		File string `json:"file"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	if !games.IsMod(req.Path) || !slices.Contains(viewableFiles, req.File) {
		return nil, s.fail("err.notMod")
	}
	data, err := os.ReadFile(filepath.Join(req.Path, req.File))
	if err != nil {
		return nil, err
	}
	return s.loadViewer(data, filepath.Base(req.Path)+"/"+req.File)
}

func (s *Server) loadViewer(data []byte, title string) (any, error) {
	var items []*viewerItem
	switch {
	case hpak.IsHPAK(data):
		sprays, err := hpak.Sprays(data)
		if err != nil {
			return nil, s.fail("err.viewerFile")
		}
		for _, sp := range sprays {
			items = append(items, &viewerItem{Name: sp.ID(), Tex: sp.Tex, WAD: sp.WAD, MD5: hex.EncodeToString(sp.Entry.MD5[:])})
		}
	case wad.IsWAD(data):
		if tex, err := wad.ValidateSpray(data); err == nil {
			items = append(items, &viewerItem{Name: title, Tex: tex, WAD: slices.Clone(data)})
			break
		}
		texs, err := wad.ReadTextures(data)
		if err != nil {
			return nil, s.fail("err.viewerFile")
		}
		for _, t := range texs {
			items = append(items, &viewerItem{Name: t.Name, Tex: t.Tex})
		}
	default:
		return nil, s.fail("err.viewerFile")
	}

	s.mu.Lock()
	s.items = map[string]*viewerItem{}
	list := make([]map[string]any, 0, len(items))
	for i, it := range items {
		id := fmt.Sprintf("v%d", i+1)
		s.items[id] = it
		m := map[string]any{
			"id":     id,
			"name":   it.Name,
			"width":  it.Tex.Width,
			"height": it.Tex.Height,
			"kind":   it.Tex.Kind().String(),
			"colors": it.Tex.UsedColors(),
			"valid":  it.WAD != nil,
			"thumb":  pngURL(it.Tex.Image(0)),
			"md5":    it.MD5,
		}
		if it.Tex.Kind() == wad.KindGradient {
			m["tint"] = spray.Hex(it.Tex.Palette[255])
		}
		list = append(list, m)
	}
	s.mu.Unlock()
	return map[string]any{"title": title, "items": list}, nil
}

func (s *Server) viewerItem(r *http.Request) (*viewerItem, string, error) {
	var req struct {
		ID   string `json:"id"`
		Mode string `json:"mode"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, "", err
	}
	s.mu.Lock()
	it := s.items[req.ID]
	s.mu.Unlock()
	if it == nil {
		return nil, "", s.fail("err.nothing")
	}
	return it, req.Mode, nil
}

func (s *Server) apiViewerUse(r *http.Request) (any, error) {
	it, mode, err := s.viewerItem(r)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode == "edit" {
		src := &imageio.Source{Format: "wad", Frames: []imageio.Frame{{Image: it.Tex.Image(0), Label: it.Name}}}
		s.setSource(src, it.Name+".png")
		return map[string]any{"source": s.sourceInfo()}, nil
	}
	data, err := it.spray()
	if err != nil {
		var ve *wad.ValidationError
		if errors.As(err, &ve) {
			return nil, s.fail("err.wad." + ve.Code)
		}
		return nil, err
	}
	s.cur = &current{Name: it.Name, WAD: data, Tex: it.Tex, Origin: "viewer"}
	return map[string]any{"current": s.currentInfo()}, nil
}

func (s *Server) apiViewerSave(r *http.Request) (any, error) {
	it, kind, err := s.viewerItem(r)
	if err != nil {
		return nil, err
	}
	name := strings.NewReplacer("/", "_", `\`, "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_").Replace(it.Name)
	if kind == "png" {
		return s.saveWithDialog("png", strings.TrimSuffix(name, ".wad")+".png", imageio.EncodePNG(it.Tex.Image(0)))
	}
	data, err := it.spray()
	if err != nil {
		return nil, err
	}
	return s.saveWithDialog("wad", games.SprayFile, data)
}

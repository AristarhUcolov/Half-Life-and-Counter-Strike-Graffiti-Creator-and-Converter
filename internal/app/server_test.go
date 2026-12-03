package app

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hlgraffiti/internal/config"
	"hlgraffiti/internal/games"
	"hlgraffiti/internal/hpak"
	"hlgraffiti/internal/imageio"
	"hlgraffiti/internal/wad"
)

type client struct {
	t    *testing.T
	s    *Server
	base string
}

func newTestServer(t *testing.T) *client {
	t.Helper()
	cfg := config.LoadFrom(filepath.Join(t.TempDir(), "config.json"))
	cfg.Language = "en"
	s, err := New(Options{Config: cfg, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	t.Cleanup(s.Shutdown)
	return &client{t: t, s: s, base: "http://" + s.ln.Addr().String()}
}

// call posts to the API and decodes the JSON answer.
func (c *client) call(path string, body any, wantStatus int, hdr ...string) map[string]any {
	c.t.Helper()
	var rd io.Reader
	ct := "application/json"
	switch b := body.(type) {
	case []byte:
		rd, ct = bytes.NewReader(b), "application/octet-stream"
	default:
		data, _ := json.Marshal(b)
		rd = bytes.NewReader(data)
	}
	req, _ := http.NewRequest("POST", c.base+"/api/"+path, rd)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("X-Token", c.s.token)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != wantStatus {
		c.t.Fatalf("%s: status %d, want %d: %v", path, resp.StatusCode, wantStatus, out)
	}
	return out
}

func testPNG(t *testing.T) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := range 100 {
		for x := range 200 {
			if (x-100)*(x-100)+(y-50)*(y-50) < 40*40 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(x), 40, 200, 255})
			}
		}
	}
	return imageio.EncodePNG(img)
}

func fakeMod(t *testing.T) (root, mod string) {
	root = t.TempDir()
	mod = filepath.Join(root, "cstrike")
	if err := os.MkdirAll(mod, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mod, "liblist.gam"), []byte(`game "Counter-Strike"`), 0o644); err != nil {
		t.Fatal(err)
	}
	// Read-only files cannot be removed by the clean-up on Windows.
	t.Cleanup(func() { _ = games.SetReadOnly(filepath.Join(mod, games.SprayFile), false) })
	return root, mod
}

func TestSecurity(t *testing.T) {
	c := newTestServer(t)

	resp, err := http.Post(c.base+"/api/init", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("no token: status %d", resp.StatusCode)
	}

	// A web page reaching the server through another host name (DNS
	// rebinding) must be refused even with the token.
	req, _ := http.NewRequest("POST", c.base+"/api/init", strings.NewReader("{}"))
	req.Host = "evil.example:80"
	req.Header.Set("X-Token", c.s.token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("foreign host: status %d", resp.StatusCode)
	}

	resp, err = http.Get(c.base + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "app.js") || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src 'self'") {
		t.Errorf("index: %d %q", resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
	}
	for _, p := range []string{"/app.js", "/style.css", "/icon.png"} {
		resp, err := http.Get(c.base + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("%s: %d", p, resp.StatusCode)
		}
	}
	resp, _ = http.Get(c.base + "/../go.mod")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("traversal: %d", resp.StatusCode)
	}

	c.call("open-url", map[string]string{"url": "file:///C:/Windows/win.ini"}, http.StatusBadRequest)
}

func TestCreateAndInstall(t *testing.T) {
	c := newTestServer(t)
	ini := c.call("init", nil, 200)
	if ini["version"] != "test" || len(ini["languages"].([]any)) < 2 {
		t.Fatalf("init: %v", ini)
	}

	// Errors are translated into the chosen language.
	ru := c.call("lang", map[string]string{"lang": "ru"}, 200)
	if ru["strings"].(map[string]any)["tab.create"] != "Создать" {
		t.Error("lang ru")
	}
	e := c.call("convert", map[string]any{}, http.StatusBadRequest)
	if e["code"] != "err.noImage" || !strings.Contains(e["error"].(string), "картинку") {
		t.Errorf("translated error: %v", e)
	}
	c.call("lang", map[string]string{"lang": "en"}, 200)

	src := c.call("load-image", testPNG(t), 200, "X-Filename", url.PathEscape("круг.png"))
	if src["name"] != "круг.png" || src["width"].(float64) != 200 {
		t.Fatalf("load-image: %v", src)
	}
	cur := c.call("convert", map[string]any{"options": ini["defaults"]}, 200)
	w, h := cur["width"].(float64), cur["height"].(float64)
	if w*h > wad.ClassicMaxPixels || cur["kind"] != "color" || !strings.HasPrefix(cur["preview"].(string), "data:image/png;base64,") {
		t.Fatalf("convert: %v", cur)
	}

	// Without native dialogs the file comes back to the page.
	saved := c.call("save", map[string]string{"kind": "wad"}, 200)
	data, err := base64.StdEncoding.DecodeString(saved["download"].(map[string]any)["data"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wad.ValidateSpray(data); err != nil {
		t.Fatalf("saved spray: %v", err)
	}

	root, mod := fakeMod(t)
	added := c.call("games/add-path", map[string]string{"path": root}, 200)
	if !strings.Contains(mustJSON(added), "cstrike") {
		t.Fatalf("add game: %v", added)
	}
	res := c.call("install", map[string]any{"targets": []string{mod}, "readOnly": true, "backup": true}, 200)
	if r := res["results"].([]any)[0].(map[string]any); r["ok"] != true {
		t.Fatalf("install: %v", res)
	}
	installed, err := os.ReadFile(filepath.Join(mod, "tempdecal.wad"))
	if err != nil || !bytes.Equal(installed, data) {
		t.Fatal("installed file differs")
	}
	c.call("mod-action", map[string]string{"path": mod, "action": "unlock"}, 200)
	c.call("mod-action", map[string]string{"path": mod, "action": "lock"}, 200)
	c.call("mod-action", map[string]string{"path": root, "action": "lock"}, http.StatusBadRequest) // not a mod
	c.call("mod-action", map[string]string{"path": mod, "action": "format-c"}, http.StatusBadRequest)

	// The state survives a reload of the page.
	st := c.call("state", nil, 200)
	if st["source"] == nil || st["current"] == nil {
		t.Errorf("state: %v", st)
	}
}

func TestViewer(t *testing.T) {
	c := newTestServer(t)
	c.call("load-image", testPNG(t), 200, "X-Filename", "a.png")
	c.call("convert", map[string]any{"options": map[string]any{"mode": "gradient", "tint": "#00ff00"}}, 200)
	c.s.mu.Lock()
	spray := c.s.cur.WAD
	c.s.mu.Unlock()

	sum := md5.Sum(spray)
	pack := hpak.Encode([]hpak.Entry{{Name: "!MD5" + string(sum[:4]), Type: hpak.TypeDecal, MD5: sum, DownloadSize: len(spray)}}, [][]byte{spray})
	v := c.call("viewer/open-file", pack, 200, "X-Filename", "custom.hpk")
	items := v["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("viewer: %v", v)
	}
	it := items[0].(map[string]any)
	if it["valid"] != true || it["kind"] != "gradient" || it["tint"] != "#00ff00" {
		t.Errorf("item: %v", it)
	}
	use := c.call("viewer/use", map[string]string{"id": it["id"].(string), "mode": "install"}, 200)
	if cur := use["current"].(map[string]any); cur["origin"] != "viewer" {
		t.Errorf("use: %v", use)
	}
	c.s.mu.Lock()
	same := bytes.Equal(c.s.cur.WAD, spray)
	c.s.mu.Unlock()
	if !same {
		t.Error("a valid spray must be installed byte for byte")
	}
	edit := c.call("viewer/use", map[string]string{"id": it["id"].(string), "mode": "edit"}, 200)
	if edit["source"] == nil {
		t.Errorf("edit: %v", edit)
	}
	png := c.call("viewer/save", map[string]string{"id": it["id"].(string), "mode": "png"}, 200)
	if png["download"] == nil {
		t.Errorf("png: %v", png)
	}
	c.call("viewer/use", map[string]string{"id": "v99"}, http.StatusBadRequest)
	c.call("viewer/open-file", []byte("not a pack"), http.StatusBadRequest, "X-Filename", "x.hpk")
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

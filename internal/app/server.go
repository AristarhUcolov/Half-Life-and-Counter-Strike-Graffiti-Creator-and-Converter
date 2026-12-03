// Package app is the local web server behind the app window. It serves the
// interface (web/) and a small JSON API to convert, preview and install
// sprays. It listens on 127.0.0.1 only and every API call must carry a
// random per-run token, so web pages cannot talk to it.
package app

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"hlgraffiti/internal/config"
	"hlgraffiti/internal/i18n"
	"hlgraffiti/internal/imageio"
	"hlgraffiti/internal/spray"
	"hlgraffiti/internal/wad"
)

//go:embed web
var webFS embed.FS

// Project is the home page of HL Graffiti: new versions and the source code.
const Project = "https://github.com/AristarhUcolov/Half-Life-and-Counter-Strike-Graffiti-Creator-and-Converter"

// Links opened from the interface: the project page and ways to support it.
var Links = map[string]string{
	"github": Project,
	"kofi":   "https://ko-fi.com/AristarhUcolov",
	"bmc":    "https://buymeacoffee.com/Aristarh.Ucolov",
	"da":     "https://donationalerts.com/c/aristarh_ucolov",
}

// Dialogs shows native file dialogs.
type Dialogs interface {
	PickFolder(title string) (string, error)
	SaveFile(title, filename, filterName, pattern string) (string, error)
}

// ErrCanceled is returned by Dialogs when the user closes a dialog.
var ErrCanceled = errors.New("canceled")

// Options configure the server.
type Options struct {
	Config      *config.Config
	Dialogs     Dialogs
	BrowserMode bool               // the UI runs in a normal browser tab
	Addr        string             // listen address, default 127.0.0.1:0
	OpenURL     func(string) error // opens a link in the system browser
	OpenPath    func(string) error // shows a folder in the file manager
	Version     string
}

// Server is the app backend.
type Server struct {
	opt   Options
	token string
	ln    net.Listener
	http  *http.Server

	done     chan struct{}
	doneOnce sync.Once
	lastPing atomic.Int64
	byeAt    atomic.Int64
	langV    atomic.Value // string: the interface language

	mu      sync.Mutex
	cfg     *config.Config
	srcName string
	src     *imageio.Source
	frame   int
	conv    *spray.Converter
	cur     *current
	items   map[string]*viewerItem
	saveT   *time.Timer
}

// current is the spray that "Install" and "Save" use.
type current struct {
	Name     string
	WAD      []byte
	Tex      *wad.MipTex
	Origin   string // creator | viewer
	Warnings []string
}

const maxBody = 96 << 20

// New creates the server and starts listening.
func New(opt Options) (*Server, error) {
	if opt.Addr == "" {
		opt.Addr = "127.0.0.1:0"
	}
	if opt.Config == nil {
		opt.Config = config.Load()
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", opt.Addr)
	if err != nil {
		return nil, err
	}
	s := &Server{opt: opt, cfg: opt.Config, token: hex.EncodeToString(buf), ln: ln, done: make(chan struct{})}
	if s.cfg.Language == "" {
		s.cfg.Language = i18n.Detect()
	}
	s.cfg.Language = i18n.Supported(s.cfg.Language)
	s.langV.Store(s.cfg.Language)
	s.http = &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	return s, nil
}

// URL is the address to open in the window or browser.
func (s *Server) URL() string {
	return "http://" + s.ln.Addr().String() + "/?t=" + s.token
}

// Serve runs the HTTP server until Shutdown.
func (s *Server) Serve() error {
	if s.opt.BrowserMode {
		go s.watchdog()
	}
	err := s.http.Serve(s.ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Done is closed when the app should exit (Quit button, closed browser tab).
func (s *Server) Done() <-chan struct{} { return s.done }

// Shutdown stops the server and saves the settings.
func (s *Server) Shutdown() {
	s.doneOnce.Do(func() {
		s.mu.Lock()
		if s.saveT != nil {
			s.saveT.Stop()
		}
		_ = s.cfg.Save()
		s.mu.Unlock()
		close(s.done)
		go s.http.Close()
	})
}

// Lang returns the interface language.
func (s *Server) Lang() string { return s.lang() }

func (s *Server) lang() string {
	if v, ok := s.langV.Load().(string); ok {
		return v
	}
	return i18n.Default
}

// scheduleSave writes the settings a moment later (caller holds s.mu).
func (s *Server) scheduleSave() {
	if s.saveT != nil {
		s.saveT.Stop()
	}
	s.saveT = time.AfterFunc(time.Second, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = s.cfg.Save()
	})
}

// watchdog ends a browser-mode session when its tab is gone.
func (s *Server) watchdog() {
	start := time.Now()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
		}
		last, bye := s.lastPing.Load(), s.byeAt.Load()
		switch {
		case last == 0 && time.Since(start) > 5*time.Minute:
			s.Shutdown()
		case bye > last && time.Since(time.Unix(0, bye)) > 15*time.Second:
			s.Shutdown()
		case last != 0 && time.Since(time.Unix(0, last)) > 4*time.Minute:
			s.Shutdown()
		}
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.serveStatic)
	api := func(name string, h func(*http.Request) (any, error)) {
		mux.HandleFunc("POST /api/"+name, s.wrap(h))
	}
	api("init", s.apiInit)
	api("lang", s.apiLang)
	api("state", s.apiState)
	api("load-image", s.apiLoadImage)
	api("convert", s.apiConvert)
	api("save", s.apiSave)
	api("install", s.apiInstall)
	api("games", s.apiGames)
	api("games/add-dialog", s.apiAddGameDialog)
	api("games/add-path", s.apiAddGamePath)
	api("games/remove", s.apiRemoveGame)
	api("mod-action", s.apiModAction)
	api("viewer/open-file", s.apiViewerOpenFile)
	api("viewer/open-mod", s.apiViewerOpenMod)
	api("viewer/use", s.apiViewerUse)
	api("viewer/save", s.apiViewerSave)
	api("open-url", s.apiOpenURL)
	api("ping", func(*http.Request) (any, error) {
		s.lastPing.Store(time.Now().UnixNano())
		return nil, nil
	})
	api("quit", func(*http.Request) (any, error) {
		time.AfterFunc(200*time.Millisecond, s.Shutdown)
		return nil, nil
	})
	// sendBeacon cannot set headers, so this one takes the token in the URL.
	mux.HandleFunc("POST /api/bye", func(w http.ResponseWriter, r *http.Request) {
		if s.sameHost(r) && subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(s.token)) == 1 {
			s.byeAt.Store(time.Now().UnixNano())
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

func (s *Server) sameHost(r *http.Request) bool {
	_, port, _ := net.SplitHostPort(s.ln.Addr().String())
	return r.Host == "127.0.0.1:"+port || r.Host == "localhost:"+port
}

func (s *Server) authorized(r *http.Request) bool {
	return s.sameHost(r) && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(s.token)) == 1
}

func securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
}

var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".png":  "image/png",
	".svg":  "image/svg+xml",
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	if !s.sameHost(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	p := path.Clean("/" + r.URL.Path)[1:]
	if p == "" {
		p = "index.html"
	}
	data, err := webFS.ReadFile("web/" + p)
	ct := contentTypes[path.Ext(p)]
	if err != nil || ct == "" {
		http.NotFound(w, r)
		return
	}
	securityHeaders(w)
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; "+
			"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// apiError is an error shown to the user.
type apiError struct {
	Status int
	Code   string
	Msg    string
}

func (e *apiError) Error() string { return e.Msg }

// fail builds a translated error for the user.
func (s *Server) fail(key string, args ...any) error {
	return &apiError{Status: http.StatusBadRequest, Code: key, Msg: i18n.T(s.lang(), key, args...)}
}

func (s *Server) wrap(h func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		securityHeaders(w)
		if !s.authorized(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		v, err := h(r)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err != nil {
			var ae *apiError
			if !errors.As(err, &ae) {
				ae = &apiError{Status: http.StatusInternalServerError, Code: "error", Msg: err.Error()}
			}
			w.WriteHeader(ae.Status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": ae.Msg, "code": ae.Code})
			return
		}
		if v == nil {
			v = map[string]bool{"ok": true}
		}
		_ = json.NewEncoder(w).Encode(v)
	}
}

func readJSON(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return &apiError{Status: http.StatusBadRequest, Code: "bad_request", Msg: "bad request: " + err.Error()}
	}
	return nil
}

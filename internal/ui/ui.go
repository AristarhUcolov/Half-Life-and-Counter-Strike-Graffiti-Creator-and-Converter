// Package ui shows the app: a native window with WebView2 on Windows, the
// web browser elsewhere. It also provides the native file dialogs and opens
// links and folders.
package ui

import (
	"errors"
	"sync/atomic"

	"github.com/ncruces/zenity"

	"hlgraffiti/internal/app"
)

// Title is the window title, also used to find a running copy.
const Title = "HL Graffiti"

// ErrNoWindow means that a native window cannot be shown here.
var ErrNoWindow = errors.New("ui: no native window available")

// WindowOptions configures the app window.
type WindowOptions struct {
	URL     string
	Debug   bool            // developer tools and context menu
	Done    <-chan struct{} // closes the window when closed
	Dialogs *Dialogs        // gets the window as the owner of its dialogs
}

// Dialogs shows native file dialogs. It implements app.Dialogs.
type Dialogs struct {
	owner atomic.Uintptr
}

var _ app.Dialogs = (*Dialogs)(nil)

func (d *Dialogs) options(title string) []zenity.Option {
	opts := []zenity.Option{zenity.Title(title)}
	if h := d.owner.Load(); h != 0 {
		opts = append(opts, zenity.Attach(h))
	}
	return opts
}

// PickFolder asks for a folder.
func (d *Dialogs) PickFolder(title string) (string, error) {
	p, err := zenity.SelectFile(append(d.options(title), zenity.Directory())...)
	return p, dialogErr(err)
}

// SaveFile asks where to save a file.
func (d *Dialogs) SaveFile(title, filename, filterName, pattern string) (string, error) {
	opts := append(d.options(title),
		zenity.Filename(filename),
		zenity.ConfirmOverwrite(),
		zenity.FileFilter{Name: filterName, Patterns: []string{pattern}, CaseFold: true},
	)
	p, err := zenity.SelectFileSave(opts...)
	return p, dialogErr(err)
}

func dialogErr(err error) error {
	if errors.Is(err, zenity.ErrCanceled) {
		return app.ErrCanceled
	}
	return err
}

// ShowError reports a fatal error when there is no console to print it to.
func ShowError(msg string) {
	_ = zenity.Error(msg, zenity.Title(Title), zenity.ErrorIcon)
}

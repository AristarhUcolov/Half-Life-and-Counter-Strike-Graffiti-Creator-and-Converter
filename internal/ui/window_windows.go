//go:build windows

package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var (
	user32                     = windows.NewLazySystemDLL("user32.dll")
	procSetDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForSystem        = user32.NewProc("GetDpiForSystem")
	procSystemParametersInfo   = user32.NewProc("SystemParametersInfoW")
	procFindWindow             = user32.NewProc("FindWindowW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procShowWindow             = user32.NewProc("ShowWindow")
	procIsIconic               = user32.NewProc("IsIconic")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
)

const (
	windowClass    = "webview" // set by go-webview2
	spiGetWorkArea = 0x30
	swRestore      = 9
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
	dpiPerMonitorV2 = ^uintptr(3)
)

func init() {
	// The window lives on the main thread, which main runs on.
	runtime.LockOSThread()
}

// WindowAvailable reports whether the WebView2 runtime is installed.
func WindowAvailable() bool {
	v, err := webviewloader.GetInstalledVersion()
	return err == nil && v != ""
}

var instanceMutex windows.Handle

// ActivateRunning brings an already running window to the front and reports
// whether there was one.
func ActivateRunning() bool {
	name, _ := windows.UTF16PtrFromString(`Local\HLGraffiti.Window`)
	h, err := windows.CreateMutex(nil, false, name)
	if err != windows.ERROR_ALREADY_EXISTS {
		instanceMutex = h // keep it for the lifetime of the process
		return false
	}
	if h != 0 {
		windows.CloseHandle(h)
	}
	hwnd := findWindow()
	if hwnd == 0 {
		return false
	}
	if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	procSetForegroundWindow.Call(hwnd)
	return true
}

func findWindow() uintptr {
	class, _ := windows.UTF16PtrFromString(windowClass)
	title, _ := windows.UTF16PtrFromString(Title)
	h, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	return h
}

// RunWindow shows the app in a window and returns when it is closed. It must
// be called from main. ErrNoWindow means that WebView2 is not available and
// the browser should be used instead.
func RunWindow(o WindowOptions) error {
	if !WindowAvailable() {
		return ErrNoWindow
	}
	if procSetDpiAwarenessContext.Find() == nil {
		procSetDpiAwarenessContext.Call(dpiPerMonitorV2) // fails harmlessly when the manifest did it
	}

	scale := 1.0
	if procGetDpiForSystem.Find() == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi > 0 {
			scale = float64(dpi) / 96
		}
	}
	w, h := int(1340*scale), int(880*scale)
	var area windows.Rect
	if r, _, _ := procSystemParametersInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&area)), 0); r != 0 {
		w = min(w, int(float64(area.Right-area.Left)*0.94))
		h = min(h, int(float64(area.Bottom-area.Top)*0.94))
	}

	// A dark background avoids a white flash before the page is drawn.
	os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "FF111216")
	dataPath := ""
	if dir, err := os.UserCacheDir(); err == nil {
		dataPath = filepath.Join(dir, "HLGraffiti", "WebView2")
	}

	wv := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     o.Debug,
		DataPath:  dataPath,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  Title,
			Width:  uint(w),
			Height: uint(h),
			IconId: 1, // the icon in the resources of the executable
			Center: true,
		},
	})
	if wv == nil {
		// The window may already exist without a browser in it.
		if hwnd := findWindow(); hwnd != 0 {
			procDestroyWindow.Call(hwnd)
		}
		return ErrNoWindow
	}
	if o.Dialogs != nil {
		o.Dialogs.owner.Store(uintptr(wv.Window()))
	}
	wv.SetSize(int(900*scale), int(620*scale), webview2.HintMin)
	wv.Navigate(o.URL)
	if o.Done != nil {
		go func() {
			<-o.Done
			wv.Dispatch(wv.Destroy)
		}()
	}
	wv.Run()
	return nil
}

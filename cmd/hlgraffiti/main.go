// Command hlgraffiti is the HL Graffiti app. It makes sprays for Half-Life,
// Counter-Strike and other GoldSrc games and installs them.
//
// On Windows it opens a window (Microsoft Edge WebView2); elsewhere, or with
// --browser, the interface opens in the web browser. A picture given as an
// argument is loaded at start, so files can be dropped onto the program.
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"

	"hlgraffiti/internal/app"
	"hlgraffiti/internal/config"
	"hlgraffiti/internal/ui"
	"hlgraffiti/internal/version"
)

func main() {
	browser := flag.Bool("browser", false, "open the interface in the web browser instead of a window")
	port := flag.Int("port", 0, "port of the local web server (default: any free port)")
	noOpen := flag.Bool("no-open", false, "open nothing, only print the address of the interface")
	debug := flag.Bool("debug", false, "allow the developer tools in the window")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.String())
		return
	}
	if err := run(*browser, *noOpen, *debug, *port, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "hlgraffiti:", err)
		if !*noOpen {
			ui.ShowError(err.Error())
		}
		os.Exit(1)
	}
}

func run(browser, noOpen, debug bool, port int, file string) error {
	window := !browser && !noOpen && ui.WindowAvailable()
	if window && file == "" && ui.ActivateRunning() {
		return nil
	}
	cfg := config.Load()
	dialogs := &ui.Dialogs{}
	start := func(browserMode bool) (*app.Server, error) {
		srv, err := app.New(app.Options{
			Config:      cfg,
			Dialogs:     dialogs,
			BrowserMode: browserMode,
			Addr:        net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
			OpenURL:     ui.OpenURL,
			OpenPath:    ui.OpenPath,
			Version:     version.String(),
		})
		if err != nil {
			return nil, err
		}
		if file != "" {
			_ = srv.OpenFile(file) // the interface starts empty if it cannot be read
		}
		go srv.Serve()
		return srv, nil
	}

	if window {
		srv, err := start(false)
		if err != nil {
			return err
		}
		err = ui.RunWindow(ui.WindowOptions{URL: srv.URL(), Debug: debug, Done: srv.Done(), Dialogs: dialogs})
		srv.Shutdown()
		if err == nil {
			return nil
		}
		port = 0 // WebView2 failed: go on in the browser
	}

	srv, err := start(true)
	if err != nil {
		return err
	}
	if noOpen || ui.OpenURL(srv.URL()) != nil {
		fmt.Println(srv.URL())
	}
	<-srv.Done()
	srv.Shutdown()
	return nil
}

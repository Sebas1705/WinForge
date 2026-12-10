package main

import (
	"context"
	"embed"
	"errors"
	"log"
	"net"
	"os"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Sebas1705/WinForge/internal/hub"
	"github.com/Sebas1705/WinForge/internal/sched"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is stamped at release time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	// The scheduled task starts this program as `WinForge.exe updates --scheduled ...` when
	// winforge-cli.exe is not installed next to it. That is a headless run: no window, same code.
	if sched.IsUpdatesCommand(os.Args) {
		os.Exit(sched.RunCLI(os.Args[2:], os.Stdout, os.Stderr, sched.Deps{}))
	}
	if len(os.Args) > 1 && os.Args[1] == "hub" {
		if err := runHub(os.Args[2:]); err != nil {
			log.Printf("winforge: hub: %v", err)
			os.Exit(1)
		}
		return
	}
	if err := runMain(); err != nil {
		log.Printf("winforge: %v", err)
	}
}

func runMain() error {
	listener, err := hub.ListenPipe("main")
	if err != nil && launchTargetFrom(os.Args[1:]) == "launcher" {
		if err := hub.SendPipe("main", "show"); !errors.Is(err, hub.ErrPipeUnavailable) {
			return err
		}
	}
	show := make(chan struct{}, 1)
	if listener != nil {
		defer listener.Close()
		go serveWindow(listener, func() { signalWindow(show) }, nil)
	}
	app := NewApp()
	opts := windowOptions(app)
	if listener != nil {
		stop, cancel := context.WithCancel(context.Background())
		defer cancel()
		var ready sync.Once
		opts.OnDomReady = func(ctx context.Context) {
			ready.Do(func() { go app.runMainWindow(stop, ctx, show) })
		}
	}
	return wails.Run(opts)
}

func (a *App) runMainWindow(stop, ctx context.Context, show <-chan struct{}) {
	for {
		select {
		case <-stop.Done():
			return
		case <-show:
			a.mu.Lock()
			a.launcherRequested = true
			a.mu.Unlock()
			runtime.WindowShow(ctx)
			runtime.EventsEmit(ctx, "app:launch-target", "launcher")
		}
	}
}

func windowOptions(app *App) *options.App {
	return &options.App{
		Title:     "WinForge",
		Width:     1180,
		Height:    780,
		MinWidth:  980,
		MinHeight: 620,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 24, G: 26, B: 31, A: 1},
		OnStartup:        app.startup,
		Bind:             []interface{}{app},
	}
}

func serveWindow(listener net.Listener, show, quit func()) {
	err := hub.Serve(listener, func(cmd string) {
		switch cmd {
		case "show":
			show()
		case "quit":
			if quit != nil {
				quit()
			}
		}
	})
	if !errors.Is(err, net.ErrClosed) {
		log.Printf("winforge: window pipe: %v", err)
	}
}

func signalWindow(request chan<- struct{}) {
	select {
	case request <- struct{}{}:
	default:
	}
}

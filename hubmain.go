package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Sebas1705/WinForge/internal/hub"
)

const hubTitle = "WinForge Hub"

func runHub(args []string) error {
	if len(args) == 1 && args[0] == "--quit" {
		return hub.StopResident()
	}
	if len(args) != 0 {
		return errors.New("usage: WinForge hub [--quit]")
	}
	unlock, err := hub.LockResident()
	if err != nil {
		return err
	}
	if unlock == nil {
		return hub.SendPipe("hub", "show")
	}
	defer unlock()

	listener, err := hub.ListenPipe("hub")
	if err != nil {
		return err
	}
	defer listener.Close()
	show, quit := make(chan struct{}, 1), make(chan struct{}, 1)
	go serveWindow(listener, func() { signalWindow(show) }, func() { signalWindow(quit) })

	cache, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("locate launcher WebView2 data folder: %w", err)
	}
	stop, cancel := context.WithCancel(context.Background())
	defer cancel()

	app := NewApp()
	app.hubMode = true
	mods, key := app.configuredHotkey()
	go app.listenHotkey(stop, mods, key, func() { signalWindow(show) })
	opts := windowOptions(app)
	opts.Title = hubTitle
	opts.Width, opts.Height = 640, 480
	opts.MinWidth, opts.MinHeight = 0, 0
	opts.StartHidden = true
	opts.Frameless = true
	opts.AlwaysOnTop = true
	opts.DisableResize = true
	opts.HideWindowOnClose = true
	opts.Windows = &windows.Options{WebviewUserDataPath: filepath.Join(cache, "WinForge", "HubWebView2")}
	var ready sync.Once
	opts.OnDomReady = func(ctx context.Context) {
		runtime.WindowExecJS(ctx, `
			window.addEventListener("blur", () => window.go.main.App.HubHide());
			window.addEventListener("keydown", (event) => {
				if (event.key === "Escape") {
					event.preventDefault();
					window.go.main.App.HubHide();
				}
			});
		`)
		ready.Do(func() { go app.runHubWindow(stop, ctx, show, quit) })
	}
	return wails.Run(opts)
}

func (a *App) configuredHotkey() (uint32, uint32) {
	var saved string
	if a.config != nil {
		cfg, err := a.config.Load()
		if err == nil {
			saved = cfg.Hub.Hotkey
		}
	}
	mods, key, err := hub.ResolveHotkey(saved)
	if err != nil {
		a.hubProblem = "hotkey-invalid"
	}
	return mods, key
}

func (a *App) listenHotkey(ctx context.Context, mods, key uint32, show func()) {
	if err := hub.Listen(ctx, mods, key, show); err != nil {
		log.Printf("winforge: hub hotkey: %v", err)
		a.mu.Lock()
		defer a.mu.Unlock()
		if errors.Is(err, hub.ErrHotkeyTaken) {
			a.hubProblem = "hotkey-taken"
		} else {
			a.hubProblem = "hotkey-unavailable"
		}
	}
}

func (a *App) runHubWindow(stop, ctx context.Context, show, quit <-chan struct{}) {
	for {
		select {
		case <-stop.Done():
			return
		case <-quit:
			runtime.Quit(ctx)
			return
		case <-show:
			hub.CenterWindow(hubTitle)
			runtime.WindowShow(ctx)
			runtime.EventsEmit(ctx, "hub:show")
			go a.refreshHub()
		}
	}
}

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

	"github.com/Sebas1705/WinForge/internal/appconfig"
	"github.com/Sebas1705/WinForge/internal/hub"
	"github.com/Sebas1705/WinForge/internal/widgets"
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

	app := NewApp()
	app.hubMode = true
	stop, cancel := context.WithCancel(context.Background())
	defer cancel()
	sources := widgets.SystemSources()
	go widgets.Run(stop, app.currentProfilesDir, widgets.FindRainmeter, sources, widgets.Interval)
	go widgets.WatchActions(stop, app.currentProfilesDir, widgets.FindRainmeter, sources)

	// Without the launcher there is no window to load: only the cards are fed.
	if !app.HubSettings().Enabled {
		<-quit
		return nil
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("locate launcher WebView2 data folder: %w", err)
	}
	go app.listenHotkey(stop, func() { signalWindow(show) })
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

func (a *App) listenHotkey(ctx context.Context, show func()) {
	saved := a.HubSettings().Hotkey
	mods, key, err := hub.ResolveHotkey(saved)
	problem := ""
	if err != nil {
		problem = "hotkey-invalid"
	}
	report := func(problem string) {
		if a.config != nil {
			err := a.config.UpdateHub(func(settings *appconfig.HubSettings) {
				settings.Problem = problem
			})
			if err != nil {
				log.Printf("winforge: save hub hotkey status: %v", err)
			}
		}
	}
	if err := hub.Listen(ctx, mods, key, func() { report(problem) }, show); err != nil {
		log.Printf("winforge: hub hotkey: %v", err)
		report(hub.HotkeyProblem(err))
	}
}

func (a *App) runHubWindow(stop, ctx context.Context, show, quit <-chan struct{}) {
	unwatch := func() {}
	defer func() { unwatch() }()
	for {
		select {
		case <-stop.Done():
			return
		case <-quit:
			runtime.Quit(ctx)
			return
		case <-show:
			hub.PlaceWindow(hubTitle, a.HubSettings().Layout.Window)
			runtime.WindowShow(ctx)
			runtime.EventsEmit(ctx, "hub:show")
			unwatch()
			watchCtx, cancel := context.WithCancel(stop)
			unwatch = cancel
			go hub.WatchFocus(watchCtx, hubTitle, a.HubHide)
			go a.refreshHub()
		}
	}
}

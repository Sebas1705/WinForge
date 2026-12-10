package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Sebas1705/WinForge/internal/appconfig"
	"github.com/Sebas1705/WinForge/internal/hub"
)

func (a *App) hubService() *hub.Service {
	a.hubOnce.Do(func() {
		a.hub = hub.NewLocalService(a.cat, func() string {
			if store := a.profileStore(); store != nil {
				return filepath.Join(store.Dir, "hub", "apps.json")
			}
			return ""
		})
	})
	return a.hub
}

func (a *App) HubView() hub.View { return a.hubService().View() }

func (a *App) HubEditView() hub.EditView { return a.hubService().EditView() }

func (a *App) HubRefresh() error { return a.hubService().Refresh() }

func (a *App) refreshHub() {
	if !a.hubRefresh.TryLock() {
		return
	}
	defer a.hubRefresh.Unlock()
	if err := a.HubRefresh(); err != nil {
		log.Printf("winforge: hub refresh: %v", err)
	}
}

func (a *App) HubLaunch(id string) error {
	if err := a.hubService().Launch(id); err != nil {
		return err
	}
	a.HubHide()
	return nil
}

func (a *App) HubHide() {
	if a.hubMode && a.ctx != nil {
		runtime.WindowHide(a.ctx)
	}
}

func (a *App) HubOpenMain() error {
	err := hub.SendPipe("main", "show")
	if errors.Is(err, hub.ErrPipeUnavailable) {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		cmd := exec.Command(exe, hub.LauncherURL)
		if err := cmd.Start(); err != nil {
			return err
		}
		hub.AllowForeground(uint32(cmd.Process.Pid))
		_ = cmd.Process.Release()
	} else if err != nil {
		return err
	}
	a.HubHide()
	return nil
}

// HubProblem gives the interface a code to localize, or an empty string when the hotkey works.
func (a *App) HubProblem() string {
	return a.HubSettings().Problem
}

func (a *App) HubSettings() appconfig.HubSettings {
	var settings appconfig.HubSettings
	if a.config != nil {
		cfg, err := a.config.Load()
		settings = cfg.Hub
		if err != nil {
			settings.Problem = "config-unavailable"
		}
	} else {
		settings.Problem = "config-unavailable"
	}
	if settings.Hotkey == "" {
		settings.Hotkey = hub.DefaultHotkey
	}
	if settings.Language == "" {
		settings.Language = "auto"
	}
	if settings.Theme == "" {
		settings.Theme = "system"
	}
	settings.Layout = settings.Layout.Normalized()
	return settings
}

// HubSetLayout saves how the launcher window looks; it applies the next time the window opens.
func (a *App) HubSetLayout(layout appconfig.LayoutSettings) error {
	if a.config == nil {
		return errStorageUnavailable
	}
	return a.config.UpdateHub(func(settings *appconfig.HubSettings) {
		settings.Layout = layout.Normalized()
	})
}

func (a *App) HubSetPreferences(language, theme string) error {
	if a.config == nil {
		return errStorageUnavailable
	}
	return a.config.UpdateHub(func(settings *appconfig.HubSettings) {
		settings.Language, settings.Theme = language, theme
	})
}

var hubSettingsMu sync.Mutex

func (a *App) changeResident(change func(hub.ResidentSettings) error) error {
	hubSettingsMu.Lock()
	defer hubSettingsMu.Unlock()
	if a.config == nil {
		return errStorageUnavailable
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return change(hub.ResidentSettings{
		Store: a.config, Exe: exe, Autostart: hub.LoginAutostart{},
		Running: hub.ResidentRunning, Start: hub.StartResident, Stop: hub.StopResident, Check: hub.CheckHotkey,
	})
}

func (a *App) HubSetEnabled(enabled bool) error {
	return a.changeResident(func(s hub.ResidentSettings) error { return s.SetEnabled(enabled) })
}

func (a *App) HubSetHotkey(value string) error {
	return a.changeResident(func(s hub.ResidentSettings) error { return s.SetHotkey(value) })
}

func (a *App) HubSave(entries map[string]hub.Entry, groups []string) error {
	return a.hubService().SaveEntries(entries, groups)
}

func (a *App) HubIcon(id string) string { return a.hubService().Icon(id) }

func (a *App) HubImportAvailable() bool { return a.hubService().ImportAvailable() }

func (a *App) HubImport() error { return a.hubService().Import() }

func (a *App) Mode() string {
	if a.hubMode {
		return "hub"
	}
	return "main"
}

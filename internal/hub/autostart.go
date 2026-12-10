package hub

import (
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/Sebas1705/WinForge/internal/appconfig"
)

type Autostart interface {
	Set(exe string) error
	Remove() error
}

// ResidentSettings coordinates settings, sign-in registration and the resident process.
type ResidentSettings struct {
	Store     *appconfig.Store
	Autostart Autostart
	Exe       string
	Running   func() (bool, error)
	Start     func(string) error
	Stop      func() error
	Check     func(uint32, uint32) error
}

func StartResident(exe string) error {
	cmd := exec.Command(exe, "hub")
	if err := cmd.Start(); err != nil {
		return err
	}
	// A settings change immediately after starting must be able to find the process.
	deadline := time.Now().Add(2 * time.Second)
	for {
		running, err := ResidentRunning()
		if running {
			_ = cmd.Process.Release()
			return nil
		}
		if err != nil || time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return errors.Join(errors.New("WinForge Hub did not start"), err)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (s ResidentSettings) SetEnabled(enabled bool) error {
	cfg, err := s.Store.Load()
	if err != nil {
		return err
	}
	running, err := s.Running()
	if err != nil {
		return err
	}
	if !enabled && cfg.Hub.Widgets {
		// The cards still need the process: restart it without the shortcut.
		if err := s.saveEnabled(false, ""); err != nil {
			return err
		}
		return s.restart(running)
	}
	stoppedForCards := enabled && !cfg.Hub.Enabled && running
	if stoppedForCards {
		// It runs only for the cards and holds no shortcut yet.
		if err := s.Stop(); err != nil {
			return err
		}
		running = false
	}
	if !enabled {
		if err := s.Stop(); err != nil {
			return err
		}
		if err := s.Autostart.Remove(); err != nil {
			return errors.Join(err, s.restartIf(running))
		}
		if err := s.saveEnabled(false, ""); err != nil {
			if cfg.Hub.Enabled {
				err = errors.Join(err, s.Autostart.Set(s.Exe))
			}
			return errors.Join(err, s.restartIf(running))
		}
		return nil
	}
	if err := s.Autostart.Set(s.Exe); err != nil {
		return errors.Join(err, s.restartIf(stoppedForCards))
	}
	problem := cfg.Hub.Problem
	if !running {
		problem = ""
		mods, key, err := ResolveHotkey(cfg.Hub.Hotkey)
		if err != nil {
			problem = "hotkey-invalid"
		}
		if err := s.Check(mods, key); err != nil {
			problem = HotkeyProblem(err)
		}
	}
	if err := s.Store.UpdateHub(func(settings *appconfig.HubSettings) {
		settings.Enabled = true
		if !running {
			settings.Problem = problem
		}
	}); err != nil {
		return errors.Join(err, s.undoAutostart(cfg.Hub.Enabled || cfg.Hub.Widgets), s.restartIf(stoppedForCards))
	}
	if err := s.restartIf(!running); err != nil {
		return errors.Join(err, s.undoAutostart(cfg.Hub.Enabled || cfg.Hub.Widgets), s.saveEnabled(cfg.Hub.Enabled, cfg.Hub.Problem))
	}
	return nil
}

// SetWidgets keeps the resident process for the desktop cards, restarting it so that they are
// read at once, or lets it go when neither they nor the launcher need it.
func (s ResidentSettings) SetWidgets(on bool) error {
	cfg, err := s.Store.Load()
	if err != nil {
		return err
	}
	running, err := s.Running()
	if err != nil {
		return err
	}
	if !on && !cfg.Hub.Widgets {
		return nil
	}
	if on {
		if err := s.Autostart.Set(s.Exe); err != nil {
			return err
		}
	}
	if err := s.Store.UpdateHub(func(settings *appconfig.HubSettings) { settings.Widgets = on }); err != nil {
		return err
	}
	if on || cfg.Hub.Enabled {
		return s.restart(running)
	}
	if err := s.Stop(); err != nil {
		return err
	}
	return s.Autostart.Remove()
}

func (s ResidentSettings) restart(running bool) error {
	if running {
		if err := s.Stop(); err != nil {
			return err
		}
	}
	return s.Start(s.Exe)
}

func (s ResidentSettings) SetHotkey(value string) error {
	cfg, err := s.Store.Load()
	if err != nil {
		return err
	}
	value = strings.TrimSpace(value)
	mods, key, err := ParseHotkey(value)
	if err != nil {
		return errors.New("hotkey-invalid")
	}
	current := cfg.Hub
	oldMods, oldKey, _ := ResolveHotkey(current.Hotkey)
	if value == current.Hotkey {
		return nil
	}
	running, err := s.Running()
	if err != nil {
		return err
	}
	stopped := running && mods == oldMods && key == oldKey
	if stopped {
		if err := s.Stop(); err != nil {
			return err
		}
	}
	if err := s.Check(mods, key); err != nil {
		return errors.Join(errors.New(HotkeyProblem(err)), s.restartIf(stopped))
	}
	if running && !stopped {
		if err := s.Stop(); err != nil {
			return err
		}
	}
	if err := s.saveHotkey(value, ""); err != nil {
		return errors.Join(err, s.restartIf(running))
	}
	if err := s.restartIf(running); err != nil {
		return errors.Join(err, s.saveHotkey(current.Hotkey, current.Problem), s.restartIf(running))
	}
	return nil
}

func (s ResidentSettings) restartIf(running bool) error {
	if running {
		return s.Start(s.Exe)
	}
	return nil
}

func (s ResidentSettings) undoAutostart(wasEnabled bool) error {
	if !wasEnabled {
		return s.Autostart.Remove()
	}
	return nil
}

func (s ResidentSettings) saveEnabled(enabled bool, problem string) error {
	return s.Store.UpdateHub(func(settings *appconfig.HubSettings) {
		settings.Enabled, settings.Problem = enabled, problem
	})
}

func (s ResidentSettings) saveHotkey(hotkey, problem string) error {
	return s.Store.UpdateHub(func(settings *appconfig.HubSettings) {
		settings.Hotkey, settings.Problem = hotkey, problem
	})
}

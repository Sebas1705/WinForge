package hub

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/appconfig"
)

type fakeAutostart struct {
	calls *[]string
}

func (a fakeAutostart) Set(exe string) error {
	*a.calls = append(*a.calls, "register "+exe)
	return nil
}

func (a fakeAutostart) Remove() error {
	*a.calls = append(*a.calls, "remove")
	return nil
}

func TestResidentSettingsEnableDisableAndValidateHotkey(t *testing.T) {
	store := &appconfig.Store{Path: filepath.Join(t.TempDir(), "config.json")}
	if err := store.Save(appconfig.Config{ProfilesDir: "profiles", Hub: appconfig.HubSettings{Language: "es", Theme: "dark"}}); err != nil {
		t.Fatal(err)
	}
	var calls []string
	var running, taken bool
	var startedHotkey string
	settings := ResidentSettings{
		Store: store, Autostart: fakeAutostart{&calls}, Exe: "WinForge fake.exe",
		Running: func() (bool, error) { return running, nil },
		Start: func(exe string) error {
			calls = append(calls, "start "+exe)
			current, err := store.Load()
			startedHotkey = current.Hub.Hotkey
			running = true
			return err
		},
		Stop: func() error {
			calls = append(calls, "quit")
			running = false
			return nil
		},
		Check: func(uint32, uint32) error {
			calls = append(calls, "check")
			if taken {
				return ErrHotkeyTaken
			}
			return nil
		},
	}
	expectCalls := func(want ...string) {
		t.Helper()
		if !slices.Equal(calls, want) {
			t.Fatalf("calls = %v, want %v", calls, want)
		}
		calls = nil
	}
	if err := settings.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	expectCalls("register WinForge fake.exe", "check", "start WinForge fake.exe")

	taken = true
	if err := settings.SetHotkey("Alt+F8"); err == nil || err.Error() != "hotkey-taken" {
		t.Fatalf("SetHotkey = %v, want hotkey-taken", err)
	}
	rejected, err := store.Load()
	if err != nil || rejected.Hub.Hotkey != "" {
		t.Fatalf("rejected settings = %+v, %v", rejected, err)
	}
	expectCalls("check")

	taken = false
	if err := settings.SetHotkey("Alt+F8"); err != nil {
		t.Fatal(err)
	}
	expectCalls("check", "quit", "start WinForge fake.exe")
	if startedHotkey != "Alt+F8" {
		t.Fatalf("launcher started with %q", startedHotkey)
	}
	if err := settings.SetHotkey("Alt+F8"); err != nil {
		t.Fatal(err)
	}
	expectCalls()

	if err := settings.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	expectCalls("quit", "remove")
	cfg, err := store.Load()
	if err != nil || cfg.ProfilesDir != "profiles" || cfg.Hub != (appconfig.HubSettings{Hotkey: "Alt+F8", Language: "es", Theme: "dark"}) {
		t.Fatalf("final config = %+v, %v", cfg, err)
	}
}

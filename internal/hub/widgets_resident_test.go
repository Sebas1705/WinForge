package hub

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/appconfig"
)

func TestTheProcessStaysWhileTheLauncherOrACardNeedsIt(t *testing.T) {
	store := &appconfig.Store{Path: filepath.Join(t.TempDir(), "config.json")}
	var calls []string
	var running bool
	s := ResidentSettings{
		Store: store, Autostart: fakeAutostart{&calls}, Exe: "w.exe",
		Running: func() (bool, error) { return running, nil },
		Start:   func(string) error { calls, running = append(calls, "start"), true; return nil },
		Stop:    func() error { calls, running = append(calls, "quit"), false; return nil },
		Check:   func(uint32, uint32) error { return nil },
	}
	step := func(err error, want ...string) {
		t.Helper()
		if err != nil || !slices.Equal(calls, want) {
			t.Fatalf("calls = %v, %v, want %v", calls, err, want)
		}
		calls = nil
	}
	step(s.SetWidgets(false)) // nothing was on
	step(s.SetWidgets(true), "register w.exe", "start")
	step(s.SetEnabled(true), "quit", "register w.exe", "start") // restarts to take the shortcut
	step(s.SetEnabled(false), "quit", "start")                  // cards keep it
	step(s.SetEnabled(true), "quit", "register w.exe", "start")
	step(s.SetWidgets(false), "quit", "start") // the launcher keeps it
	step(s.SetEnabled(false), "quit", "remove")
	step(s.SetWidgets(true), "register w.exe", "start")
	step(s.SetWidgets(false), "quit", "remove")
}

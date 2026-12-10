package appconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigBeforeHubSettings(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	if err := os.WriteFile(s.Path, []byte(`{"profilesDir":"C:\\profiles"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || got != (Config{ProfilesDir: `C:\profiles`}) {
		t.Fatalf("Load() = %+v, %v", got, err)
	}
}

func TestHubSettingsSurviveClearingProfilesDir(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	settings := HubSettings{Enabled: true, Hotkey: "Ctrl+Shift+Space", Language: "es", Theme: "dark"}
	if err := s.Save(Config{ProfilesDir: `C:\profiles`, Hub: settings}); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.ProfilesDir = ""
	if err := s.Save(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || got != (Config{Hub: settings}) {
		t.Fatalf("Load() = %+v, %v", got, err)
	}
}

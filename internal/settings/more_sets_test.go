package settings_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Sebas1705/WinForge/internal/settings"
)

func TestAndroidStudioTwinkleTrayEverythingAndRainmeterAreDetected(t *testing.T) {
	r := settings.Roots{
		settings.RootAppData: t.TempDir(), settings.RootLocalAppData: t.TempDir(),
		settings.RootDocuments: t.TempDir(), settings.RootHome: t.TempDir(),
	}
	for _, f := range []string{
		filepath.Join(r[settings.RootAppData], "Google", "AndroidStudio2026.2.1", "options", "editor.xml"),
		filepath.Join(r[settings.RootAppData], "Google", "AndroidStudio2026.1.3", "keymaps", "mine.xml"),
		filepath.Join(r[settings.RootAppData], "Google", "Chrome", "options", "not-ours.xml"),
		filepath.Join(r[settings.RootAppData], "twinkle-tray", "settings.json"),
		filepath.Join(r[settings.RootAppData], "Everything", "Everything.ini"),
		filepath.Join(r[settings.RootAppData], "Rainmeter", "Rainmeter.ini"),
		filepath.Join(r[settings.RootDocuments], "Rainmeter", "Skins", "Mine", "mine.ini"),
	} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]int{}
	for _, f := range settings.Detect(r, nil) {
		got[f.ID] = f.Files
	}
	for id, files := range map[string]int{"androidstudio": 2, "twinkletray": 1, "everything": 1, "rainmeter": 2} {
		if got[id] != files {
			t.Errorf("%s: %d files, want %d", id, got[id], files)
		}
	}
}

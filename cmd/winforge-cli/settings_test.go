package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/appconfig"
	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/exitcode"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
)

func TestSettingsProblems(t *testing.T) {
	dir := t.TempDir()
	cfg := &appconfig.Store{Path: filepath.Join(dir, "config.json")}
	recipes := filepath.Join(dir, "recipes")
	src := localrecipes.Sources{Approvals: recipes, Dirs: []string{recipes}}
	check := func() string { return strings.Join(settingsProblems(cfg, src, nil), "\n") }

	if got := check(); got != "" {
		t.Fatalf("no settings file is no problem, got %q", got)
	}
	// A Windows path typed by hand, backslashes not escaped.
	writeFile(t, cfg.Path, `{"profilesDir":"G:\My Drive\WinForge"}`)
	if got := check(); !strings.Contains(got, cfg.Path) || !strings.Contains(got, "damaged") {
		t.Errorf("damaged settings: got %q", got)
	}
	gone := filepath.Join(dir, "not-mounted")
	if err := cfg.Save(appconfig.Config{ProfilesDir: gone}); err != nil {
		t.Fatal(err)
	}
	if got := check(); !strings.Contains(got, gone) || !strings.Contains(got, "not available") {
		t.Errorf("missing folder: got %q", got)
	}
	if err := cfg.Save(appconfig.Config{ProfilesDir: dir}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(recipes, "approved.json"), "{broken")
	if got := check(); !strings.Contains(got, "approved.json") {
		t.Errorf("damaged approvals: got %q", got)
	}
}

func TestSettingsProblemsAreShownByTheCommands(t *testing.T) {
	r, _, _ := userRig(t)
	r.d.settings = func(*catalog.Catalog) []string { return []string{"the settings file is damaged"} }
	code, _, errw := r.run("plan", "nobody")
	if code != exitcode.Usage || !strings.Contains(errw, "the settings file is damaged") {
		t.Errorf("code %d, stderr %q", code, errw)
	}
}

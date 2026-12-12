package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/pccopy"
	"github.com/Sebas1705/WinForge/internal/settings"
	"github.com/Sebas1705/WinForge/internal/system"
)

// backupApp is an app whose backups read only folders and fakes of the test.
func backupApp(t *testing.T) (*App, string) {
	t.Helper()
	a, home, config := testApp(t), t.TempDir(), t.TempDir()
	out := filepath.Join(t.TempDir(), "copy.zip")
	a.installed = map[string]system.Installed{"git": {Version: "2.0"}}
	a.backupSys = &backupSystem{
		roots: settings.Roots{settings.RootHome: home},
		sources: func(string) pccopy.Sources {
			return pccopy.Sources{Env: func() (map[string]pccopy.EnvValue, error) {
				return map[string]pccopy.EnvValue{"EDITOR": {Value: "vim"}}, nil
			}}
		},
		configDir: config,
		recipes:   localrecipes.Sources{Dirs: []string{filepath.Join(config, "recipes")}},
		savePath:  func() (string, error) { return out, nil },
	}
	for path, body := range map[string]string{
		filepath.Join(home, ".gitconfig"):                 "[user]\n",
		filepath.Join(config, "config.json"):              "{}",
		filepath.Join(config, "recipes", "a.yml"):         "id: local-a\n",
		filepath.Join(config, "recipes", "approved.json"): "{}",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return a, out
}

func TestAFullBackupHoldsProfileInventoryAndOwnFiles(t *testing.T) {
	a, out := backupApp(t)
	req := BackupRequest{Sets: []string{"git"}, Full: true}

	cov, err := a.PrepareBackup(req)
	if err != nil {
		t.Fatal(err)
	}
	if cov.Counts["apps"] != 1 || cov.Counts["env"] != 1 || cov.Counts["recipes"] != 1 || len(cov.Gaps) == 0 {
		t.Fatalf("coverage: %+v", cov)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("preparing a backup wrote a file")
	}

	res, err := a.CreateBackup(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != out || !res.Verified || res.Apps != 1 {
		t.Fatalf("result: %+v", res)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	for _, want := range []string{"profile.json", "inventory.json", "recipes/a.yml", "winforge/config.json", "git/home/.gitconfig"} {
		if !slices.Contains(names, want) {
			t.Errorf("%s is not in %v", want, names)
		}
	}
	if slices.Contains(names, "recipes/approved.json") {
		t.Error("approvals were copied")
	}
}

func TestAFailedCopyLeavesNoFile(t *testing.T) {
	a, out := backupApp(t)
	// An earlier copy of the same name stays as it was when the new one fails.
	if err := os.WriteFile(out, []byte("earlier"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := a.CreateBackup(BackupRequest{Full: true, Folders: []string{filepath.Join(t.TempDir(), "missing")}})
	wantErr(t, err, "is not a folder")
	entries, err := os.ReadDir(filepath.Dir(out))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); len(entries) != 1 || string(b) != "earlier" {
		t.Fatalf("left behind: %v %q", entries, b)
	}
}

func TestFullBackupReportsSkippedSettingsBeforeAndAfterSaving(t *testing.T) {
	a, _ := backupApp(t)
	if err := os.Truncate(filepath.Join(a.backupSys.roots[settings.RootHome], ".gitconfig"), (8<<20)+1); err != nil {
		t.Fatal(err)
	}
	req := BackupRequest{Sets: []string{"git"}, Full: true}
	cov, err := a.PrepareBackup(req)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(cov.Gaps, func(g pccopy.Gap) bool {
		return g.Source == "git/home/.gitconfig" && g.Reason != ""
	}) {
		t.Fatalf("missing settings gap: %+v", cov.Gaps)
	}
	res, err := a.CreateBackup(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped != 1 || res.Files != 0 {
		t.Fatalf("result: %+v", res)
	}
}

func TestFullBackupReviewsAndExcludesRecipes(t *testing.T) {
	a, out := backupApp(t)
	if err := os.WriteFile(filepath.Join(a.backupSys.recipes.Dirs[0], "suspect.yml"), []byte("script: https://example.test/?sig=example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := BackupRequest{Full: true}
	cov, err := a.PrepareBackup(req)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cov.Recipes, []string{"recipes/a.yml", "recipes/suspect.yml"}) ||
		!slices.Equal(cov.Suspects, []string{"recipes/suspect.yml"}) {
		t.Fatalf("coverage: %+v", cov)
	}

	req.ExcludeRecipes = []string{"recipes/suspect.yml", "inventory.json"}
	if _, err := a.CreateBackup(req); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if !slices.Contains(names, "recipes/a.yml") || !slices.Contains(names, "inventory.json") ||
		slices.Contains(names, "recipes/suspect.yml") {
		t.Fatalf("copy entries: %q", names)
	}
}

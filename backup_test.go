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
			return pccopy.Sources{Env: func() (map[string]string, error) { return map[string]string{"EDITOR": "vim"}, nil }}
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

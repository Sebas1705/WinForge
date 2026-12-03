package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/exitcode"
	appsettings "github.com/Sebas1705/WinForge/internal/settings"
)

func backupRig(t *testing.T) (*rig, string) {
	t.Helper()
	r, home := newRig(t), t.TempDir()
	r.d.backup = func() (appsettings.Roots, appsettings.Runner) {
		return appsettings.Roots{appsettings.RootHome: home}, nil
	}
	return r, home
}

func TestBackupWritesTheListedSettingsOnly(t *testing.T) {
	r, home := backupRig(t)
	for name, body := range map[string]string{".gitconfig": "[user]\n", ".netrc": "password nobody-should-read-this\n"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "settings.zip")

	code, stdout, errw := r.run("backup", out, "--json")
	if code != exitcode.OK {
		t.Fatalf("exit %d: %s", code, errw)
	}
	var doc backupDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Path != out || len(doc.Sets) != 1 || doc.Sets[0].ID != "git" || doc.Files != 1 {
		t.Fatalf("document: %+v", doc)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.Contains(f.Name, "netrc") {
			t.Fatalf("a file that is not on the list was copied: %s", f.Name)
		}
	}

	// An existing file is never replaced.
	before, _ := os.ReadFile(out)
	code, _, errw = r.run("backup", out)
	after, _ := os.ReadFile(out)
	if code != exitcode.Usage || !strings.Contains(errw, "already exists") || string(before) != string(after) {
		t.Fatalf("exit %d: %s", code, errw)
	}
}

func TestBackupWithNothingToSaveLeavesNoFile(t *testing.T) {
	r, _ := backupRig(t)
	out := filepath.Join(t.TempDir(), "settings.zip")
	code, _, errw := r.run("backup", out)
	if code != exitcode.Failures || !strings.Contains(errw, "nothing to back up") {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a file was left behind: %v", err)
	}
	if code, _, _ := r.run("backup"); code != exitcode.Usage {
		t.Fatalf("without a path: exit %d", code)
	}
}

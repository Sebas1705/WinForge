package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/exitcode"
	"github.com/Sebas1705/WinForge/internal/pccopy"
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

func TestAFullBackupSaysWhatItCouldNotRead(t *testing.T) {
	r, _ := backupRig(t)
	repos := t.TempDir()
	var asked string
	r.d.full = func(repoRoot string) (pccopy.Full, error) {
		asked = repoRoot
		return pccopy.Full{Sources: pccopy.Sources{
			Env: func() (map[string]pccopy.EnvValue, error) { return nil, errors.New("registry closed") },
		}, ConfigDir: t.TempDir()}, nil
	}
	out := filepath.Join(t.TempDir(), "copy.zip")

	code, stdout, errw := r.run("backup", "--full", "--repos", repos, out, "--json")
	if code != exitcode.OK {
		t.Fatalf("exit %d: %s", code, errw)
	}
	var doc backupDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if asked != repos || !slices.ContainsFunc(doc.Gaps, func(g pccopy.Gap) bool { return g.Source == "env" }) || !strings.Contains(stdout, `"gaps"`) {
		t.Fatalf("asked %q, document %s", asked, stdout)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if !slices.ContainsFunc(zr.File, func(f *zip.File) bool { return f.Name == "inventory.json" }) {
		t.Fatal("no inventory in the copy")
	}
	if code, _, _ := r.run("backup", "--repos", repos, out+"2"); code != exitcode.Usage {
		t.Fatalf("--repos without --full: exit %d", code)
	}
}

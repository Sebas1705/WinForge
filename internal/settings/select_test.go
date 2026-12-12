package settings_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/settings"
)

func TestRunsCodeTable(t *testing.T) {
	for _, c := range []struct {
		set, rel string
		code     bool
	}{
		{"powershell", "PowerShell/Microsoft.PowerShell_profile.ps1", true},
		{"shell", ".bashrc", true},
		{"shell", ".config/starship.toml", true}, // the whole set runs in a shell
		{"git", ".gitconfig", true},
		{"ssh", ".ssh/config", true},
		{"wezterm", ".wezterm.lua", true},
		{"autohotkey", "AutoHotkey/keys.ahk", true},
		{"rainmeter", "Rainmeter/Rainmeter.ini", true},
		{"mpv", "mpv/scripts/x.lua", true},
		{"vscode", "Code/User/settings.json", false},
		{"vscode", "Code/User/snippets/go.json", false},
		{"everything", "Everything/Everything.ini", false},
		{"terminal", "Packages/x/LocalState/settings.json", false},
	} {
		if got := settings.RunsCode(c.set, c.rel); got != c.code {
			t.Errorf("RunsCode(%q, %q) = %v", c.set, c.rel, got)
		}
	}
}

func TestRestoreSkipsCodeFilesUnlessSelected(t *testing.T) {
	src, dst := roots(t), roots(t)
	write(t, filepath.Join(src["home"], ".gitconfig"), "[alias]\n x = !calc\n")
	z, _ := makeBackup(t, settings.Options{IDs: []string{"git"}, Roots: src})
	res, err := settings.Restore(bytes.NewReader(z), int64(len(z)), []string{"git"}, dst, nil)
	if err != nil || res.Restored != 0 || len(res.Skipped) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	if _, err := os.Stat(filepath.Join(dst["home"], ".gitconfig")); err == nil {
		t.Fatal("a code file was written without being picked")
	}
	// Picked one by one, it is written.
	sel := settings.Selection{Files: map[string]bool{"git/home/.gitconfig": true}}
	res, err = settings.RestoreSelected(bytes.NewReader(z), int64(len(z)), sel, dst, nil)
	if err != nil || res.Restored != 1 {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestRestoreSelectedWritesOnlyWhatWasPicked(t *testing.T) {
	src, dst := roots(t), roots(t)
	write(t, filepath.Join(src["appdata"], "Code/User/settings.json"), `{"a":1}`)
	write(t, filepath.Join(src["appdata"], "Code/User/keybindings.json"), `[]`)
	write(t, filepath.Join(src["appdata"], "Code/User/snippets/go.json"), `{}`)
	z, _ := makeBackup(t, settings.Options{IDs: []string{"vscode"}, Roots: src, Run: &fakeRun{}})
	existing := filepath.Join(dst["appdata"], "Code/User/settings.json")
	write(t, existing, "mine")

	run := &fakeRun{}
	sel := settings.Selection{Files: map[string]bool{
		"vscode/appdata/Code/User/settings.json":     true,
		"vscode/appdata/Code/User/keybindings.json":  true,
		"vscode/appdata/Code/User/nothing-here.json": true, // not in the archive
		"unknown-set/appdata/x":                      true,
	}}
	res, err := settings.RestoreSelected(bytes.NewReader(z), int64(len(z)), sel, dst, run)
	if err != nil {
		t.Fatal(err)
	}
	if res.Restored != 2 || res.BackedUp != 1 || res.Extensions != 0 || len(run.calls) != 0 {
		t.Fatalf("%+v calls=%v", res, run.calls)
	}
	if _, err := os.Stat(filepath.Join(dst["appdata"], "Code/User/snippets/go.json")); err == nil {
		t.Error("a file that was not picked was written")
	}
	if b, _ := os.ReadFile(existing + settings.BackupSuffix); string(b) != "mine" {
		t.Errorf("the replaced file was not kept: %q", b)
	}

	// Extensions are picked apart from files, and only through their own entry.
	res, err = settings.RestoreSelected(bytes.NewReader(z), int64(len(z)), settings.Selection{
		Extensions: map[string]bool{settings.ExtensionsEntry("vscode"): true},
	}, dst, run)
	if err != nil || res.Extensions != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	for _, c := range run.calls {
		if strings.Contains(c, "calc") || strings.Contains(c, ";") {
			t.Errorf("a hostile id reached a command: %q", c)
		}
	}
}

func TestRestoreSelectedSkipsAChangedEntry(t *testing.T) {
	src, dst := roots(t), roots(t)
	write(t, filepath.Join(src["appdata"], "Code/User/settings.json"), "good")
	z, _ := makeBackup(t, settings.Options{IDs: []string{"vscode"}, Roots: src})
	edited := rewrite(t, z, "vscode/appdata/Code/User/settings.json", "evil")
	sel := settings.Selection{Files: map[string]bool{"vscode/appdata/Code/User/settings.json": true}}
	res, _ := settings.RestoreSelected(bytes.NewReader(edited), int64(len(edited)), sel, dst, nil)
	if res.Restored != 0 || len(res.Skipped) != 1 {
		t.Fatalf("%+v", res)
	}
}

func TestExtensionIDsKeepsOnlyPublisherNames(t *testing.T) {
	src := roots(t)
	write(t, filepath.Join(src["appdata"], "Code/User/settings.json"), "{}")
	z, _ := makeBackup(t, settings.Options{IDs: []string{"vscode"}, Roots: src, Run: &fakeRun{}})
	ids, exe, err := settings.ExtensionIDs(bytes.NewReader(z), int64(len(z)), "vscode")
	if err != nil || exe != "code" || strings.Join(ids, ",") != "ms-python.python,rust-lang.rust-analyzer" {
		t.Fatalf("%v %q %v", err, exe, ids)
	}
	if ids, _, _ := settings.ExtensionIDs(bytes.NewReader(z), int64(len(z)), "git"); len(ids) != 0 {
		t.Error("a set without extensions listed some")
	}
}

package restore

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/settings"
)

type listRunner struct{}

func (listRunner) Run(name string, args ...string) ([]byte, error) {
	if len(args) > 0 && args[0] == "--list-extensions" {
		return []byte("ms-python.python\nrust-lang.rust-analyzer\nnot an id; calc.exe\n"), nil
	}
	return nil, nil
}

func testRoots(t *testing.T) settings.Roots {
	t.Helper()
	d := t.TempDir()
	r := settings.Roots{}
	for _, k := range []string{"appdata", "localappdata", "home", "documents"} {
		r[k] = filepath.Join(d, k)
		os.MkdirAll(r[k], 0o755)
	}
	return r
}

func put(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// openOptions makes a copy from backup options and opens it.
func openOptions(t *testing.T, o settings.Options) *Copy {
	t.Helper()
	var buf bytes.Buffer
	if _, err := settings.Create(&buf, o); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "copy.zip")
	os.WriteFile(src, buf.Bytes(), 0o644)
	c, err := Open(src, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func settingsCopy(t *testing.T) (*Copy, settings.Roots) {
	src, dst := testRoots(t), testRoots(t)
	put(t, filepath.Join(src["appdata"], "Code/User/settings.json"), `{"a":1}`)
	put(t, filepath.Join(src["appdata"], "Code/User/keybindings.json"), `[]`)
	put(t, filepath.Join(src["home"], ".gitconfig"), "[alias]\n x = !calc\n")
	notes := filepath.Join(t.TempDir(), "notes")
	put(t, filepath.Join(notes, "a.txt"), "hi")
	c := openOptions(t, settings.Options{IDs: []string{"vscode", "git"}, Roots: src, Run: listRunner{}, Folders: []string{notes}})
	return c, dst
}

func byID(entries []Entry) map[string]Entry {
	m := map[string]Entry{}
	for _, e := range entries {
		m[e.ID] = e
	}
	return m
}

func TestCodeFilesAndExtensionsAreUntickedAndMarked(t *testing.T) {
	c, dst := settingsCopy(t)
	m := &fakeMachine{}
	step := NewSettingsStep(c, Env{Run: m.run, Find: m.env().Find, Dirs: Dirs{Roots: dst}})
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	by := byID(entries)
	if e := by["vscode/appdata/Code/User/settings.json"]; !e.Ticked || e.Risk != "" || e.Detail != "new" {
		t.Errorf("plain file: %+v", e)
	}
	if e := by["git/home/.gitconfig"]; e.Ticked || e.Risk != "code" || !strings.Contains(e.Detail, "runs as code") {
		t.Errorf("code file: %+v", e)
	}
	ext := by[settings.ExtensionsEntry("vscode")]
	if ext.Ticked || ext.Risk != "code" || ext.Blocked != "install code first" || strings.Contains(ext.Detail, "calc") ||
		!strings.Contains(ext.Detail, "ms-python.python") {
		t.Errorf("extensions without the editor: %+v", ext)
	}
	if f := by["folder/notes"]; f.Blocked != "choose a folder to restore into" || !f.Ticked {
		t.Errorf("folder without a destination: %+v", f)
	}
	step.Dest = t.TempDir()
	entries, _ = step.Preview(context.Background())
	if f := byID(entries)["folder/notes"]; f.Blocked != "" {
		t.Errorf("folder with a destination: %+v", f)
	}
}

func TestSettingsApplyWritesOnlyWhatWasPicked(t *testing.T) {
	c, dst := settingsCopy(t)
	m := &fakeMachine{}
	dest := t.TempDir()
	step := NewSettingsStep(c, Env{Run: m.run, Find: m.env("code").Find, Dirs: Dirs{Roots: dst}})
	step.Dest = dest
	put(t, filepath.Join(dst["appdata"], "Code/User/keybindings.json"), "mine")

	ids := []string{
		"vscode/appdata/Code/User/settings.json", "vscode/appdata/Code/User/keybindings.json",
		settings.ExtensionsEntry("vscode"), "folder/notes", "vscode/appdata/Code/User/not-there.json",
	}
	got := map[string]Outcome{}
	var order []Status
	if err := step.Apply(context.Background(), ids, func(o Outcome) {
		got[o.ID] = o
		order = append(order, o.Status)
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids[:4] {
		if got[id].Status != Done {
			t.Errorf("%s: %+v", id, got[id])
		}
	}
	if got[ids[4]].Status != Failed {
		t.Errorf("an entry that is not in the copy: %+v", got[ids[4]])
	}
	if !strings.Contains(got[ids[1]].Detail, "replaced") {
		t.Errorf("replacing must be said: %+v", got[ids[1]])
	}
	if _, err := os.Stat(filepath.Join(dst["home"], ".gitconfig")); err == nil {
		t.Error("the code file was written without being picked")
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "notes", "a.txt")); string(b) != "hi" {
		t.Errorf("folder = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dst["appdata"], "Code/User/keybindings.json") + settings.BackupSuffix); string(b) != "mine" {
		t.Errorf("old file not kept: %q", b)
	}
	var installs []string
	for _, c := range m.calls {
		if strings.Contains(c, "--install-extension") {
			installs = append(installs, c)
		}
	}
	if len(installs) != 2 || !strings.HasPrefix(installs[0], "code.exe --install-extension ms-python.python") {
		t.Errorf("installs = %v", installs)
	}
	if order[0] != Pending {
		t.Errorf("an entry must be recorded as started: %v", order)
	}
}

func TestSettingsStepCodeFileNeedsAnExplicitPick(t *testing.T) {
	c, dst := settingsCopy(t)
	step := NewSettingsStep(c, Env{Run: (&fakeMachine{}).run, Find: (&fakeMachine{}).env().Find, Dirs: Dirs{Roots: dst}})
	var o Outcome
	step.Apply(context.Background(), []string{"git/home/.gitconfig"}, func(x Outcome) { o = x })
	if o.Status != Done {
		t.Fatalf("a picked code file is written: %+v", o)
	}
	// Preview now says it is done, and unticked.
	entries, _ := step.Preview(context.Background())
	if e := byID(entries)["git/home/.gitconfig"]; !e.Done || e.Ticked {
		t.Errorf("after: %+v", e)
	}
}

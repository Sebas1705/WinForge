package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/pccopy"
	"github.com/Sebas1705/WinForge/internal/privacy"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/restore"
	"github.com/Sebas1705/WinForge/internal/settings"
)

type fakeUserReg struct{ vals map[string]string }

func (r *fakeUserReg) Get(name string) (string, bool, bool, error) {
	v, ok := r.vals[name]
	return v, false, ok, nil
}
func (r *fakeUserReg) Set(name, value string, _ bool) error { r.vals[name] = value; return nil }

// noPrefs is a PC without any preference set. Writing to it stops the test.
type noPrefs struct{ privacy.System }

func (noPrefs) Get(string, string) (privacy.Value, error) { return privacy.Value{}, nil }

// restoreApp is an App whose restore wizard works on a temporary PC.
func restoreApp(t *testing.T) (*App, *fakeUserReg, *[]string) {
	t.Helper()
	a := testApp(t)
	dir := t.TempDir()
	reg := &fakeUserReg{vals: map[string]string{}}
	var events []string
	a.emitter = func(name string, _ any) { events = append(events, name) }
	recipes := filepath.Join(dir, "recipes")
	a.restoreSys = &restoreSystem{
		env: restore.Env{
			Run:  func(context.Context, string, ...string) ([]byte, error) { return nil, nil },
			Find: func(string) (string, bool) { return "", false },
			Dirs: restore.Dirs{Config: filepath.Join(dir, "config"), Profiles: filepath.Join(dir, "profiles"), Recipes: recipes},
		},
		reg:        reg,
		features:   func() (map[string]int, error) { return map[string]int{}, nil },
		recipes:    localrecipes.Sources{Approvals: recipes, Dirs: []string{recipes}},
		prefs:      noPrefs{},
		privateDir: filepath.Join(dir, "private"),
	}
	return a, reg, &events
}

func writeCopy(t *testing.T, apps []string, inv pccopy.Inventory) string {
	t.Helper()
	prof, err := profile.Export(catalog.Profile{ID: "pc", Name: "PC", Kind: "custom", Apps: appRefs(apps)})
	if err != nil {
		t.Fatal(err)
	}
	inv.Version = 1
	invJSON, _ := json.Marshal(inv)
	var buf bytes.Buffer
	if _, err := settings.Create(&buf, settings.Options{Profile: prof, Apps: len(apps), Host: "OLD-PC", Extra: map[string][]byte{"inventory.json": invJSON}}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "copy.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func appRefs(ids []string) []catalog.ProfileApp {
	var out []catalog.ProfileApp
	for _, id := range ids {
		out = append(out, catalog.ProfileApp{ID: id})
	}
	return out
}

func TestBindingsRefuseBeforeOpen(t *testing.T) {
	a, _, _ := restoreApp(t)
	_, err := a.RestorePreview("apps")
	wantErr(t, err, "choose a copy first")
	_, err = a.RestoreApply("apps", nil)
	wantErr(t, err, "choose a copy first")
	wantErr(t, a.RestoreRecord("apps", "git", "done", ""), "choose a copy first")
	wantErr(t, a.RestoreSetDest("repos", t.TempDir()), "choose a copy first")
}

func TestRestoreOpenVerifiesTheCopy(t *testing.T) {
	a, _, _ := restoreApp(t)
	good := writeCopy(t, []string{"git"}, pccopy.Inventory{Env: []pccopy.Variable{{Name: "EDITOR", Value: "vim"}}})
	raw, _ := os.ReadFile(good)
	zr, _ := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == "inventory.json" {
			b = []byte(`{"version":1,"env":[{"name":"X","value":"edited"}]}`)
		}
		w, _ := zw.Create(f.Name)
		w.Write(b)
	}
	zw.Close()
	bad := filepath.Join(t.TempDir(), "bad.zip")
	os.WriteFile(bad, out.Bytes(), 0o644)
	_, err := a.RestoreOpen(bad)
	wantErr(t, err, "inventory.json")
	if _, err := a.RestorePreview("apps"); err == nil {
		t.Error("a damaged copy left a wizard open")
	}
	sum, err := a.RestoreOpen(good)
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Verified || sum.Host != "OLD-PC" || len(sum.Steps) != 11 || sum.Steps[0].ID != "apps" || sum.Steps[10].ID != "manual" || sum.Steps[5].Count != 1 {
		t.Errorf("summary = %+v", sum)
	}
}

func TestSecondOpenReplacesTheFirst(t *testing.T) {
	a, _, _ := restoreApp(t)
	one := writeCopy(t, []string{"git"}, pccopy.Inventory{})
	two := writeCopy(t, []string{"vlc"}, pccopy.Inventory{})
	s1, err := a.RestoreOpen(one)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.RestoreRecord("apps", "git", "done", ""); err != nil {
		t.Fatal(err)
	}
	s2, err := a.RestoreOpen(two)
	if err != nil {
		t.Fatal(err)
	}
	if s1.SHA == s2.SHA {
		t.Fatal("two copies with one hash")
	}
	entries, _ := a.RestorePreview("apps")
	if len(entries) != 1 || entries[0].ID != "vlc" {
		t.Errorf("entries = %+v", entries)
	}
	// Progress belongs to the copy: going back to the first one finds it.
	s1b, _ := a.RestoreOpen(one)
	if s1b.Steps[0].Done != 1 {
		t.Errorf("progress of the first copy: %+v", s1b.Steps[0])
	}
}

func TestRestoreApplyHandsOnTheAppsAndWritesTheEnvironment(t *testing.T) {
	a, reg, events := restoreApp(t)
	p := writeCopy(t, []string{"git", "vlc"}, pccopy.Inventory{Env: []pccopy.Variable{{Name: "EDITOR", Value: "vim"}, {Name: "API_TOKEN", Secret: true}}})
	if _, err := a.RestoreOpen(p); err != nil {
		t.Fatal(err)
	}
	res, err := a.RestoreApply("apps", []string{"vlc"})
	if err != nil || res.Profile == nil || len(res.Profile.Apps) != 1 || res.Profile.Apps[0].ID != "vlc" || res.Profile.Recipes != nil {
		t.Fatalf("%v %+v", err, res)
	}
	if err := a.RestoreRecord("apps", "vlc", "done", "installed"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, a.RestoreRecord("apps", "vlc", "banana", ""), "unknown status")

	res, err = a.RestoreApply("env", []string{"var/EDITOR"})
	if err != nil || len(res.Outcomes) != 2 || res.Outcomes[1].Status != restore.Done || reg.vals["EDITOR"] != "vim" {
		t.Fatalf("%v %+v %v", err, res, reg.vals)
	}
	if len(*events) != 2 || (*events)[0] != "restore:outcome" {
		t.Errorf("events = %v", *events)
	}
	// A secret, or an id nobody offered, is refused.
	_, err = a.RestoreApply("env", []string{"var/API_TOKEN"})
	wantErr(t, err, "not offered")
	_, err = a.RestoreApply("nonsense", nil)
	wantErr(t, err, "unknown step")
	// Features need administrator rights: the call says so and runs nothing.
	res, err = a.RestoreApply("features", nil)
	if err != nil || !res.NeedsAdmin {
		t.Errorf("%v %+v", err, res)
	}
	// The apps step now shows vlc done.
	entries, _ := a.RestorePreview("apps")
	for _, e := range entries {
		if e.ID == "vlc" && !e.Done {
			t.Errorf("recorded app is not done: %+v", e)
		}
	}
}

func TestRestoreOffersTheCopiedPreferences(t *testing.T) {
	a, _, _ := restoreApp(t)
	sum, err := a.RestoreOpen(writeCopy(t, []string{"git"}, pccopy.Inventory{Preferences: []pccopy.Preference{{ID: "transparency", Value: "0"}}}))
	if err != nil {
		t.Fatal(err)
	}
	if s := sum.Steps[7]; s.ID != "preferences" || s.Count != 1 || sum.Steps[6].ID != "features" || sum.Steps[8].ID != "tools" {
		t.Errorf("steps = %+v", sum.Steps)
	}
	entries, err := a.RestorePreview("preferences")
	if err != nil || len(entries) != 1 || !entries[0].Ticked {
		t.Errorf("entries = %+v, %v", entries, err)
	}
}

func TestRestoreSetDestChecksTheFolder(t *testing.T) {
	a, _, _ := restoreApp(t)
	if _, err := a.RestoreOpen(writeCopy(t, []string{"git"}, pccopy.Inventory{})); err != nil {
		t.Fatal(err)
	}
	wantErr(t, a.RestoreSetDest("repos", filepath.Join(t.TempDir(), "missing")), "existing folder")
	wantErr(t, a.RestoreSetDest("repos", "relative"), "existing folder")
	wantErr(t, a.RestoreSetDest("other", t.TempDir()), "unknown destination")
	if err := a.RestoreSetDest("repos", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := a.RestoreSetDest("folders", t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

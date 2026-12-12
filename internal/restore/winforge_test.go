package restore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/settings"
)

func profileFile(t *testing.T, id string) string {
	b, err := profile.Export(catalog.Profile{ID: id, Name: id, Kind: "custom"})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func ownEnv(t *testing.T) (Env, string, string) {
	config, profiles := filepath.Join(t.TempDir(), "config"), filepath.Join(t.TempDir(), "profiles")
	return Env{Dirs: Dirs{Config: config, Profiles: profiles}}, config, profiles
}

func TestWinforgeFilesGoToTheirFolders(t *testing.T) {
	env, config, profiles := ownEnv(t)
	put(t, filepath.Join(profiles, "same.json"), profileFile(t, "same"))
	put(t, filepath.Join(profiles, "changed.json"), profileFile(t, "old-one"))
	c := openWith(t, nil, map[string][]byte{
		"winforge/config.json":           []byte(`{"theme":"dark"}`),
		"winforge/widgets.json":          []byte(`{"cards":[]}`),
		"winforge/hub/apps.json":         []byte(`[]`),
		"winforge/profiles/new-one.json": []byte(profileFile(t, "new-one")),
		"winforge/profiles/same.json":    []byte(profileFile(t, "same")),
		"winforge/profiles/changed.json": []byte(profileFile(t, "changed")),
	})
	step := NewWinforgeStep(c, env, testCatalog(t))
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	by := byID(entries)
	if len(by) != 6 {
		t.Fatalf("entries = %+v", entries)
	}
	if e := by["winforge/profiles/new-one.json"]; e.Detail != "new" || !e.Ticked || e.Blocked != "" {
		t.Errorf("new: %+v", e)
	}
	if e := by["winforge/profiles/same.json"]; !e.Done || e.Ticked || e.Detail != "same" {
		t.Errorf("same: %+v", e)
	}
	if e := by["winforge/profiles/changed.json"]; e.Done || e.Ticked || !strings.HasPrefix(e.Detail, "changed") {
		t.Errorf("changed: %+v", e)
	}
	var all []string
	for id := range by {
		all = append(all, id)
	}
	outcomes := map[string]Outcome{}
	if err := step.Apply(context.Background(), all, func(o Outcome) { outcomes[o.ID] = o }); err != nil {
		t.Fatal(err)
	}
	for id, o := range outcomes {
		if o.Status != Done {
			t.Errorf("%s: %+v", id, o)
		}
	}
	for path, want := range map[string]string{
		filepath.Join(config, "config.json"):        `{"theme":"dark"}`,
		filepath.Join(profiles, "widgets.json"):     `{"cards":[]}`,
		filepath.Join(profiles, "hub", "apps.json"): `[]`,
		filepath.Join(profiles, "new-one.json"):     profileFile(t, "new-one"),
		filepath.Join(profiles, "changed.json"):     profileFile(t, "changed"),
	} {
		if b, _ := os.ReadFile(path); string(b) != want {
			t.Errorf("%s = %q", path, b)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(profiles, "changed.json") + settings.BackupSuffix); string(b) != profileFile(t, "old-one") {
		t.Errorf("the old profile was not kept: %q", b)
	}
	// A second look shows everything done.
	entries, _ = step.Preview(context.Background())
	for _, e := range entries {
		if !e.Done {
			t.Errorf("not done after applying: %+v", e)
		}
	}
}

func TestWinforgeRefusals(t *testing.T) {
	env, config, profiles := ownEnv(t)
	c := &Copy{Extra: map[string][]byte{
		"winforge/../x":                  []byte(`{}`),
		"winforge/profiles/..\\x.json":   []byte(profileFile(t, "x")),
		"winforge/profiles/a/b.json":     []byte(profileFile(t, "b")),
		"winforge/profiles/widgets.json": []byte(`{}`),
		"winforge/profiles/CON.json":     []byte(profileFile(t, "con")),
		"winforge/profiles/x.txt":        []byte(`{}`),
		"winforge/other.json":            []byte(`{}`),
		"winforge/hub/other.json":        []byte(`{}`),
		"winforge/config.json":           []byte(`{not json`),
		"winforge/profiles/bad.json":     []byte(`{"winforge":1,"profile":{"id":"BAD ID","name":"x"}}`),
		"winforge/profiles/hostile.json": []byte(`{"winforge":1,"profile":{"id":"h","name":"h","apps":[{"id":"git","version":"1; calc"}]}}`),
		"recipes/not-here.yml":           []byte(`x`),
	}}
	step := NewWinforgeStep(c, env, testCatalog(t))
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 11 {
		t.Fatalf("entries = %+v", entries)
	}
	var ids []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Blocked, "refused: ") || e.Ticked {
			t.Errorf("%s was not refused: %+v", e.ID, e)
		}
		ids = append(ids, e.ID)
	}
	if e := byID(entries)["winforge/config.json"]; e.Blocked != "refused: not valid JSON" {
		t.Errorf("bad JSON: %+v", e)
	}
	// Naming them directly does not get them through either.
	step.Apply(context.Background(), ids, func(o Outcome) {
		if o.Status != Failed {
			t.Errorf("%+v", o)
		}
	})
	for _, dir := range []string{config, profiles} {
		if _, err := os.Stat(dir); err == nil {
			t.Errorf("%s was created", dir)
		}
	}
}

func TestWinforgeConfigWithAProfilesFolderIsNotTickedWhenItChanges(t *testing.T) {
	env, config, _ := ownEnv(t)
	put(t, filepath.Join(config, "config.json"), `{"profilesDir":"D:\\mine"}`)
	c := openWith(t, nil, map[string][]byte{"winforge/config.json": []byte(`{"profilesDir":"E:\\theirs"}`)})
	entries, _ := NewWinforgeStep(c, env, testCatalog(t)).Preview(context.Background())
	e := entries[0]
	if e.Ticked || !strings.Contains(e.Detail, "profiles folder path") {
		t.Errorf("entry = %+v", e)
	}
}

func TestWinforgeMissingFolderIsRefused(t *testing.T) {
	c := openWith(t, nil, map[string][]byte{"winforge/widgets.json": []byte(`{}`)})
	entries, _ := NewWinforgeStep(c, Env{}, testCatalog(t)).Preview(context.Background())
	if len(entries) != 1 || entries[0].Blocked != "refused: this PC has no folder for it" {
		t.Errorf("entries = %+v", entries)
	}
}

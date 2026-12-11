package pccopy_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/pccopy"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/widgets"
)

func TestProfileKeepsTheRecipesOfTheLastPCProfile(t *testing.T) {
	previous := []catalog.Profile{
		{ID: "empty", Name: "Newest, no recipes"},
		{ID: "mine", Name: "Mine", Recipes: []string{"jdk", "local-tools"}},
		{ID: "old", Name: "Old", Recipes: []string{"wsl"}},
	}
	cards := &widgets.Config{Version: 1, Language: "es", Cards: map[string]widgets.Card{}}
	b, err := pccopy.Profile(map[string]string{"git": "2.0", "7zip": "24"}, "Büro PC", previous, cards)
	if err != nil {
		t.Fatal(err)
	}
	var f profile.File
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	p := f.Profile
	if p.ID != "backup" || p.Name != "Backup Büro PC" || len(p.Apps) != 2 || p.Apps[0].Version != "" {
		t.Fatalf("profile = %+v", p)
	}
	if !slices.Equal(p.Recipes, []string{"jdk", "local-tools"}) {
		t.Fatalf("recipes = %v", p.Recipes)
	}
	if p.Widgets == nil || p.Widgets.Language != "es" {
		t.Fatalf("widgets = %+v", p.Widgets)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestOwnFilesNeverIncludeApprovals(t *testing.T) {
	config, profiles, extra := t.TempDir(), t.TempDir(), t.TempDir()
	recipes := filepath.Join(config, "recipes")
	for path, content := range map[string]string{
		filepath.Join(config, "config.json"):          `{}`,
		filepath.Join(profiles, "widgets.json"):       `{"version":1}`,
		filepath.Join(config, "approved.json"):        `{}`,
		filepath.Join(config, "history.json"):         `[]`,
		filepath.Join(config, "config.lock"):          ``,
		filepath.Join(profiles, "work.json"):          `{"winforge":1,"profile":{"id":"work","name":"Work"}}`,
		filepath.Join(profiles, "unrelated.json"):     `{"token":"x"}`,
		filepath.Join(profiles, "notes.txt"):          `n`,
		filepath.Join(recipes, "local-a.yml"):         `a`,
		filepath.Join(recipes, "LOCAL-B.YML"):         `b`,
		filepath.Join(recipes, "approved.json"):       `{}`,
		filepath.Join(recipes, "local-a.lock"):        ``,
		filepath.Join(extra, "local-a.yml"):           `another a`,
		filepath.Join(extra, "local-c.yml"):           `c`,
		filepath.Join(extra, "sub", "local-deep.yml"): `d`,
	} {
		write(t, path, content)
	}
	files, gaps, err := pccopy.OwnFiles(config, profiles, localrecipes.Sources{
		Approvals: filepath.Join(config, "approved.json"),
		Dirs:      []string{recipes, extra, filepath.Join(config, "missing")},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"recipes/LOCAL-B.yml", "recipes/local-a.yml", "recipes/local-c.yml",
		"winforge/config.json", "winforge/profiles/work.json", "winforge/widgets.json",
	}
	if got := names(files); !slices.Equal(got, want) {
		t.Fatalf("files = %v", got)
	}
	if string(files["recipes/local-a.yml"]) != "a" {
		t.Fatalf("the first folder wins, got %q", files["recipes/local-a.yml"])
	}
	if len(gaps) != 1 || !strings.Contains(gaps[0].Source, "local-a.yml") {
		t.Fatalf("gaps = %+v", gaps)
	}
}

func TestAnOversizedFileBecomesAGap(t *testing.T) {
	config := t.TempDir()
	write(t, filepath.Join(config, "profiles", "widgets.json"), strings.Repeat("x", 9<<20))
	write(t, filepath.Join(config, "config.json"), `{}`)
	files, gaps, err := pccopy.OwnFiles(config, filepath.Join(config, "profiles"), localrecipes.Sources{})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(files); !slices.Equal(got, []string{"winforge/config.json"}) {
		t.Fatalf("files = %v", got)
	}
	if len(gaps) != 1 || gaps[0].Source != "winforge/widgets.json" {
		t.Fatalf("gaps = %+v", gaps)
	}
}

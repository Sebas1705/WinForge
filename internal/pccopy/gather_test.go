package pccopy_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/pccopy"
	"github.com/Sebas1705/WinForge/internal/privacy"
	"github.com/Sebas1705/WinForge/internal/profile"
)

func TestGatherPutsTogetherWhatAFullCopyAdds(t *testing.T) {
	config, profiles := t.TempDir(), t.TempDir()
	cat := &catalog.Catalog{
		Apps:    map[string]*catalog.App{"git": {ID: "git", Name: "Git", Winget: "Git.Git"}},
		Recipes: map[string]*catalog.Recipe{"tweak-old": {ID: "tweak-old"}, "tweak-new": {ID: "tweak-new"}},
	}
	store := &profile.Store{Dir: profiles}
	for i, p := range []catalog.Profile{
		{ID: "z-old", Name: "A first by name", Kind: "custom", Recipes: []string{"tweak-old"}},
		{ID: "a-new", Name: "Z last by name", Kind: "custom", Recipes: []string{"tweak-new"}},
	} {
		if err := store.Save(p); err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(filepath.Join(profiles, p.ID+".json"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(config, "config.json"), "{}")

	b, err := pccopy.Gather(context.Background(), pccopy.Full{
		Sources: pccopy.Sources{Env: func() (map[string]pccopy.EnvValue, error) {
			return map[string]pccopy.EnvValue{"EDITOR": {Value: "vim"}}, nil
		}, Registry: func(_, name string) (privacy.Value, error) {
			if name != "HideFileExt" {
				return privacy.Value{}, nil
			}
			return privacy.Value{Exists: true, Type: privacy.TypeDWord, Data: []byte{0, 0, 0, 0}}, nil
		}},
		Catalog:     cat,
		Installed:   map[string]string{"git": "2.0"},
		Host:        "pc",
		ConfigDir:   config,
		ProfilesDir: profiles,
		Recipes:     localrecipes.Sources{},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"apps", "packages", "programs", "games", "env", "features", "npm", "go", "ollama", "repos", "preferences", "recipes", "profiles"} {
		if _, ok := b.Counts[kind]; !ok {
			t.Errorf("no count of %s", kind)
		}
	}
	if b.Counts["preferences"] != 1 {
		t.Errorf("preferences: %d", b.Counts["preferences"])
	}
	if b.Apps != 1 {
		t.Fatalf("apps: %d", b.Apps)
	}
	imp, err := profile.Import(b.Profile, cat)
	if err != nil || !slices.Equal(imp.Profile.Recipes, []string{"tweak-new"}) {
		t.Fatalf("recipes of the newest profile: %+v %v", imp, err)
	}
	var inv pccopy.Inventory
	if err := json.Unmarshal(b.Extra["inventory.json"], &inv); err != nil {
		t.Fatal(err)
	}
	if len(inv.Env) != 1 || b.Extra["winforge/config.json"] == nil || b.Extra["winforge/profiles/a-new.json"] == nil {
		t.Fatalf("entries: %v %+v", b.Extra, inv)
	}
	// Anything left out is said, in the inventory too.
	if !slices.ContainsFunc(inv.Gaps, func(g pccopy.Gap) bool { return g.Source == "repos" }) {
		t.Fatalf("no repository folder was chosen and nothing says so: %+v", inv.Gaps)
	}
}

func TestOnlyHereKeepsTheRepositoriesThatWouldLoseWork(t *testing.T) {
	got := pccopy.OnlyHere([]pccopy.Repo{
		{Path: "safe", Remote: "https://example.com/a.git"},
		{Path: "dirty", Remote: "https://example.com/b.git", Dirty: 1},
		{Path: "ahead", Remote: "https://example.com/c.git", Unpushed: 2},
		{Path: "stashed", Remote: "https://example.com/d.git", Stashes: 1},
		{Path: "local"},
	})
	var paths []string
	for _, r := range got {
		paths = append(paths, r.Path)
	}
	if !slices.Equal(paths, []string{"dirty", "ahead", "stashed", "local"}) {
		t.Fatalf("only here: %v", paths)
	}
}

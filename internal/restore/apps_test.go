package restore

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"bytes"
	"github.com/Sebas1705/WinForge/catalogdata"
	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/settings"
)

// openWith makes a copy holding a profile and extra entries, and opens it.
func openWith(t *testing.T, prof []byte, extra map[string][]byte) *Copy {
	t.Helper()
	var buf bytes.Buffer
	if _, err := settings.Create(&buf, settings.Options{Profile: prof, Apps: 1, Extra: extra}); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "copy.zip")
	if err := os.WriteFile(src, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Open(src, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func testCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Load(catalogdata.FS)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func TestAppsStepKeepsRecipesAside(t *testing.T) {
	cat := testCatalog(t)
	prof, err := profile.Export(catalog.Profile{
		ID: "pc", Name: "PC", Kind: "custom",
		Apps:    []catalog.ProfileApp{{ID: "git"}, {ID: "vscode", Version: "1.2.3"}, {ID: "not-an-app"}},
		Recipes: []string{"local-mine", "no-such-recipe"},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := openWith(t, prof, nil)
	step := NewAppsStep(c, cat, func() map[string]string { return map[string]string{"git": "2.0"} })
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Entry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	if len(byID) != 3 || !byID["git"].Done || byID["git"].Ticked || byID["vscode"].Done || !byID["vscode"].Ticked || byID["vscode"].Detail != "1.2.3" {
		t.Fatalf("entries = %+v", entries)
	}
	if e := byID["unknown/not-an-app"]; e.Blocked == "" {
		t.Errorf("an app the catalog does not have must be blocked: %+v", e)
	}
	var got *catalog.Profile
	step.OnProfile = func(p catalog.Profile) { got = &p }
	if err := step.Apply(context.Background(), []string{"vscode"}, func(Outcome) {}); err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Recipes != nil || len(got.Apps) != 1 || got.Apps[0].ID != "vscode" {
		t.Fatalf("profile handed on = %+v", got)
	}
	if want := []string{"local-mine", "no-such-recipe"}; !slices.Equal(step.AsideRecipes(), want) {
		t.Errorf("AsideRecipes = %v", step.AsideRecipes())
	}
}

func TestAppsStepWithoutAProfileOffersNothing(t *testing.T) {
	c := openWith(t, nil, map[string][]byte{"inventory.json": []byte(`{"version":1}`)})
	step := NewAppsStep(c, testCatalog(t), func() map[string]string { return nil })
	if entries, err := step.Preview(context.Background()); err != nil || len(entries) != 0 {
		t.Errorf("entries = %v, err = %v", entries, err)
	}
	if len(step.AsideRecipes()) != 0 {
		t.Error("recipes without a profile")
	}
}

func TestAppsStepRefusesAHostileProfile(t *testing.T) {
	c := openWith(t, []byte(`{"winforge":1,"profile":{"id":"x","name":"x","apps":[{"id":"git","version":"1; calc"}]}}`), nil)
	step := NewAppsStep(c, testCatalog(t), func() map[string]string { return nil })
	if _, err := step.Preview(context.Background()); err == nil {
		t.Error("a profile with a hostile version was accepted")
	}
}

package restore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/profile"
)

const recipeYAML = `- id: local-hello
  description: Says hello
  powershell: Write-Output hello
`

func sha(b string) string {
	s := sha256.Sum256([]byte(b))
	return hex.EncodeToString(s[:])
}

func recipeEnv(t *testing.T) (Env, localrecipes.Sources, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "recipes")
	return Env{Dirs: Dirs{Recipes: dir}}, localrecipes.Sources{Approvals: dir, Dirs: []string{dir}}, dir
}

func entryByID(entries []Entry, id string) (Entry, bool) {
	for _, e := range entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

func TestRecipeIsShownNotWrittenUntilTicked(t *testing.T) {
	env, src, dir := recipeEnv(t)
	c := openWith(t, nil, map[string][]byte{"recipes/hello.yml": []byte(recipeYAML)})
	step := NewRecipesStep(c, env, src, testCatalog(t))
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	e, ok := entryByID(entries, "local-hello")
	if !ok || e.Risk != "code" || e.Ticked || e.Body != recipeYAML || !strings.Contains(e.Detail, sha(recipeYAML)) || e.Blocked != "" {
		t.Fatalf("entry = %+v", entries)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("Preview wrote to the recipes folder")
	}
	var outcomes []Outcome
	if err := step.Apply(context.Background(), []string{"local-hello"}, func(o Outcome) { outcomes = append(outcomes, o) }); err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 2 || outcomes[0].Status != Pending || outcomes[1].Status != Done {
		t.Fatalf("outcomes = %+v", outcomes)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "hello.yml")); string(b) != recipeYAML {
		t.Errorf("file = %q", b)
	}
	approvals, _ := os.ReadFile(filepath.Join(dir, "approved.json"))
	if !strings.Contains(string(approvals), sha(recipeYAML)) || strings.Count(string(approvals), "local-") != 1 {
		t.Errorf("approved.json = %s", approvals)
	}
	// A second look shows it done, and the entry is still the only file.
	entries, _ = step.Preview(context.Background())
	if e, _ := entryByID(entries, "local-hello"); !e.Done {
		t.Errorf("after applying: %+v", e)
	}
	if names, _ := os.ReadDir(dir); len(names) != 2 {
		t.Errorf("recipes folder holds %d entries", len(names))
	}
}

func TestARecipeWithOtherContentIsNotOverwritten(t *testing.T) {
	env, src, dir := recipeEnv(t)
	os.MkdirAll(dir, 0o755)
	mine := "- id: local-hello\n  description: Mine\n  powershell: Write-Output mine\n"
	os.WriteFile(filepath.Join(dir, "hello.yml"), []byte(mine), 0o644)
	c := openWith(t, nil, map[string][]byte{"recipes/hello.yml": []byte(recipeYAML)})
	step := NewRecipesStep(c, env, src, testCatalog(t))
	entries, _ := step.Preview(context.Background())
	e, _ := entryByID(entries, "local-hello")
	if e.Blocked != "a different file with this name exists" || e.Previous != sha(mine) {
		t.Fatalf("entry = %+v", e)
	}
	step.Apply(context.Background(), []string{"local-hello"}, func(o Outcome) {
		if o.Status == Done {
			t.Errorf("overwrote the file: %+v", o)
		}
	})
	if b, _ := os.ReadFile(filepath.Join(dir, "hello.yml")); string(b) != mine {
		t.Error("the file on this PC changed")
	}
	if _, err := os.Stat(filepath.Join(dir, "approved.json")); err == nil {
		t.Error("something was approved")
	}
}

func TestARecipeIdAlreadyInAnotherFileIsBlocked(t *testing.T) {
	env, src, dir := recipeEnv(t)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "other-name.yml"), []byte(recipeYAML), 0o644)
	c := openWith(t, nil, map[string][]byte{"recipes/hello.yml": []byte(recipeYAML)})
	entries, _ := NewRecipesStep(c, env, src, testCatalog(t)).Preview(context.Background())
	if e, _ := entryByID(entries, "local-hello"); !strings.Contains(e.Blocked, "another file") {
		t.Errorf("entry = %+v", e)
	}
}

func TestRecipeRefusals(t *testing.T) {
	env, src, dir := recipeEnv(t)
	big := "- id: local-big\n  description: x\n  powershell: |\n" + strings.Repeat("    # filler filler filler\n", 12000)
	c := openWith(t, nil, map[string][]byte{
		"recipes/no-prefix.yml": []byte("- id: git-setup\n  description: x\n  powershell: x\n"),
		"recipes/catalog.yml":   []byte("- id: " + firstCatalogRecipe(t) + "\n  description: x\n  powershell: x\n"),
		"recipes/two-a.yml":     []byte("- id: local-same\n  description: a\n  powershell: a\n"),
		"recipes/two-b.yml":     []byte("- id: local-same\n  description: b\n  powershell: b\n"),
		"recipes/big.yml":       []byte(big),
		"recipes/two.yml":       []byte("- id: local-one\n  description: a\n  powershell: a\n- id: local-two\n  description: b\n  powershell: b\n"),
		"recipes/nonsense.yml":  []byte("not: [a recipe"),
		"recipes/CON.yml":       []byte(recipeYAML),
		"recipes/ok.yml":        []byte("- id: local-ok\n  description: fine\n  powershell: Write-Output ok\n"),
	})
	step := NewRecipesStep(c, env, src, testCatalog(t))
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	blocked, offered := 0, []string{}
	for _, e := range entries {
		switch {
		case e.Blocked != "":
			blocked++
			if !strings.HasPrefix(e.Blocked, "refused:") {
				t.Errorf("%s: %q", e.ID, e.Blocked)
			}
		default:
			offered = append(offered, e.ID)
		}
	}
	if !slices.Equal(offered, []string{"local-ok"}) || blocked != 8 {
		t.Fatalf("offered = %v, blocked = %d: %+v", offered, blocked, entries)
	}
	// Apply refuses what Preview refused, even when named directly.
	for _, id := range []string{"local-same", "git-setup", "local-one", "file/two-a.yml", "local-big"} {
		step.Apply(context.Background(), []string{id}, func(o Outcome) {
			if o.Status == Done {
				t.Errorf("applied %s", id)
			}
		})
	}
	if names, _ := os.ReadDir(dir); len(names) != 0 {
		t.Errorf("refused recipes were written: %v", names)
	}
}

func firstCatalogRecipe(t *testing.T) string {
	t.Helper()
	cat := testCatalog(t)
	for id := range cat.Recipes {
		return id
	}
	t.Fatal("empty catalog")
	return ""
}

func TestUnknownRecipeIdsInTheProfileAreReported(t *testing.T) {
	env, src, _ := recipeEnv(t)
	prof, _ := profile.Export(catalog.Profile{ID: "pc", Name: "PC", Recipes: []string{"local-hello", "local-gone"}})
	c := openWith(t, prof, map[string][]byte{"recipes/hello.yml": []byte(recipeYAML)})
	step := NewRecipesStep(c, env, src, testCatalog(t))
	entries, _ := step.Preview(context.Background())
	if e, ok := entryByID(entries, "missing/local-gone"); !ok || e.Blocked != "the copy has no file for this recipe" {
		t.Errorf("entries = %+v", entries)
	}
	if got := step.Missing(); !slices.Equal(got, []string{"local-gone"}) {
		t.Errorf("Missing = %v", got)
	}
}

func TestApprovalsInsideTheCopyAreNeverUsed(t *testing.T) {
	// An approval file added to a copy by hand is not in the manifest's sums, so
	// the copy is refused as edited.
	src := makeCopy(t, map[string][]byte{"recipes/hello.yml": []byte(recipeYAML)})
	hand := rewrite(t, src, nil, map[string]string{"approved.json": `{"local-hello":"` + sha(recipeYAML) + `"}`})
	if _, err := Open(hand, t.TempDir()); err == nil || !strings.Contains(err.Error(), "approved.json") {
		t.Fatalf("a copy carrying approvals was opened: %v", err)
	}
}

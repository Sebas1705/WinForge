package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/catalogdata"
	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/exitcode"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/profile"
)

const localRecipeYAML = `- id: local-hello
  description: Say hello.
  powershell: |
    'hello'
`

// userRig is a rig whose catalog also loads approved local recipes, with its own folders for them.
func userRig(t *testing.T) (*rig, string, string) {
	t.Helper()
	r := newRig(t)
	recipes := filepath.Join(t.TempDir(), "recipes")
	profiles := filepath.Join(t.TempDir(), "profiles")
	r.d.catalog = func() (*catalog.Catalog, error) {
		cat, err := catalog.Load(catalogdata.FS)
		if err != nil {
			return nil, err
		}
		_, _ = localrecipes.Attach(cat, recipes)
		return cat, nil
	}
	r.d.recipes = func() (localrecipes.Sources, error) {
		return localrecipes.Sources{Approvals: recipes, Dirs: []string{recipes}}, nil
	}
	r.d.profileStore = func() (*profile.Store, error) { return &profile.Store{Dir: profiles}, nil }
	return r, recipes, profiles
}

func writeFile(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const myProfileJSON = `{"winforge":1,"profile":{"id":"my-pc","name":"My PC","apps":[{"id":"git"}],"recipes":["git-defaults","local-hello"]}}`

func planSteps(t *testing.T, out string) []string {
	t.Helper()
	var doc struct {
		Steps []struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		} `json:"steps"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var ids []string
	for _, s := range doc.Steps {
		ids = append(ids, s.Kind+":"+s.ID)
	}
	return ids
}

func TestPlanReadsAProfileFile(t *testing.T) {
	r, _, _ := userRig(t)
	f := writeFile(t, filepath.Join(t.TempDir(), "p.json"), myProfileJSON)
	for _, args := range [][]string{
		{"plan", "--file", f, "--json"},
		{"plan", "--json", "--file", f},
		{"plan", "--file=" + f, "--json"},
	} {
		code, out, errw := r.run(args...)
		if code != exitcode.OK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, out, errw)
		}
		got := strings.Join(planSteps(t, out), ",")
		if got != "app:git,recipe:git-defaults" {
			t.Errorf("%v: steps %q (local-hello is not approved, so it must be left out)", args, got)
		}
		if !strings.Contains(errw, "local recipe local-hello is not approved") {
			t.Errorf("%v: the dropped local recipe was not explained on stderr: %q", args, errw)
		}
	}
}

func TestFileProblemsAreReported(t *testing.T) {
	r, _, _ := userRig(t)
	dir := t.TempDir()
	good := writeFile(t, filepath.Join(dir, "good.json"), myProfileJSON)
	bad := writeFile(t, filepath.Join(dir, "bad.json"), `{"winforge":1,"profile":{"id":"x","name":"X","run":"calc"}}`)

	for name, tc := range map[string]struct {
		args []string
		want int
	}{
		"missing file":     {[]string{"plan", "--file", filepath.Join(dir, "none.json")}, exitcode.Data},
		"invalid file":     {[]string{"plan", "--file", bad}, exitcode.Data},
		"file and id":      {[]string{"plan", "git", "--file", good}, exitcode.Usage},
		"no value":         {[]string{"plan", "--file"}, exitcode.Usage},
		"empty value":      {[]string{"plan", "--file="}, exitcode.Usage},
		"twice":            {[]string{"plan", "--file", good, "--file", good}, exitcode.Usage},
		"unknown id":       {[]string{"plan", "no-such-profile"}, exitcode.Usage},
		"file on scan":     {[]string{"scan", "--file", good}, exitcode.Usage},
		"file on profiles": {[]string{"profiles", "--file", good}, exitcode.Usage},
	} {
		if code, _, _ := r.run(tc.args...); code != tc.want {
			t.Errorf("%s: exit %d, want %d", name, code, tc.want)
		}
	}
}

func TestAProfileMadeInTheAppWorksByID(t *testing.T) {
	r, _, profiles := userRig(t)
	p := catalog.Profile{ID: "my-pc", Name: "My PC", Kind: "custom", Apps: []catalog.ProfileApp{{ID: "git"}}, Recipes: []string{"git-defaults"}}
	if err := (&profile.Store{Dir: profiles}).Save(p); err != nil {
		t.Fatal(err)
	}
	code, out, errw := r.run("plan", "my-pc", "--json")
	if code != exitcode.OK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errw)
	}
	if got := strings.Join(planSteps(t, out), ","); got != "app:git,recipe:git-defaults" {
		t.Errorf("steps %q", got)
	}
	// configure uses the same resolution and names the profile's own name.
	if code, out, _ := r.run("configure", "my-pc"); code != exitcode.OK || !strings.Contains(out, "Git.Git") {
		t.Errorf("configure: exit %d\n%s", code, out)
	}
}

func TestACatalogProfileIsNeverShadowedByAStoredOne(t *testing.T) {
	r, _, profiles := userRig(t)
	var id string
	for k := range r.cat.Profiles {
		id = k
		break
	}
	fake := catalog.Profile{ID: id, Name: "Imposter", Kind: "custom", Apps: []catalog.ProfileApp{{ID: "git"}}}
	_ = (&profile.Store{Dir: profiles}).Save(fake)
	code, out, _ := r.run("configure", id, "--json")
	if code != exitcode.OK {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(out, "Imposter") {
		t.Error("a profile in the profiles folder replaced a catalog profile of the same id")
	}
}

func TestLocalRecipesNeedAnApprovalOfTheExactFile(t *testing.T) {
	r, recipes, _ := userRig(t)
	file := writeFile(t, filepath.Join(recipes, "hello.yml"), localRecipeYAML)
	prof := writeFile(t, filepath.Join(t.TempDir(), "p.json"), myProfileJSON)

	var list struct {
		Recipes []struct {
			ID     string `json:"id"`
			State  string `json:"state"`
			SHA256 string `json:"sha256"`
		} `json:"recipes"`
	}
	code, out, _ := r.run("recipes", "--json")
	if code != exitcode.OK || json.Unmarshal([]byte(out), &list) != nil || len(list.Recipes) != 1 || list.Recipes[0].State != "unapproved" {
		t.Fatalf("list: exit %d\n%s", code, out)
	}
	sha := list.Recipes[0].SHA256
	if code, out, _ := r.run("recipes", "show", "local-hello"); code != exitcode.OK || !strings.Contains(out, sha) || !strings.Contains(out, "'hello'") {
		t.Fatalf("show must print the script and the hash:\n%s", out)
	}

	// a wrong hash is refused and nothing is approved
	if code, _, _ := r.run("recipes", "approve", "local-hello", strings.Repeat("0", 64)); code != exitcode.Failures {
		t.Errorf("approve with a wrong hash: exit %d", code)
	}
	if _, out, _ := r.run("plan", "--file", prof, "--json"); strings.Contains(out, "local-hello") {
		t.Error("an unapproved recipe is in the plan")
	}

	if code, out, errw := r.run("recipes", "approve", "local-hello", sha); code != exitcode.OK {
		t.Fatalf("approve: exit %d\n%s\n%s", code, out, errw)
	}
	_, out, errw := r.run("plan", "--file", prof, "--json")
	if got := strings.Join(planSteps(t, out), ","); got != "app:git,recipe:git-defaults,recipe:local-hello" {
		t.Errorf("after approval the plan is %q\n%s", got, errw)
	}

	// editing the file revokes it
	writeFile(t, file, strings.Replace(localRecipeYAML, "'hello'", "'bye'", 1))
	_, out, _ = r.run("plan", "--file", prof, "--json")
	if strings.Contains(out, "local-hello") {
		t.Error("a changed recipe still runs")
	}
	if _, out, _ := r.run("recipes", "--json"); !strings.Contains(out, `"changed"`) {
		t.Errorf("the list should say the recipe changed:\n%s", out)
	}

	// revoke
	writeFile(t, file, localRecipeYAML)
	_ = sha
	_, _, _ = r.run("recipes", "approve", "local-hello", sha)
	if code, _, _ := r.run("recipes", "revoke", "local-hello"); code != exitcode.OK {
		t.Fatal("revoke failed")
	}
	if _, out, _ := r.run("plan", "--file", prof, "--json"); strings.Contains(out, "local-hello") {
		t.Error("a revoked recipe is in the plan")
	}
}

func TestRecipesUsageMistakes(t *testing.T) {
	r, _, _ := userRig(t)
	for _, args := range [][]string{
		{"recipes", "bogus"}, {"recipes", "show"}, {"recipes", "approve", "local-x"}, {"recipes", "revoke"}, {"recipes", "list", "x"},
	} {
		if code, _, _ := r.run(args...); code != exitcode.Usage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
	if code, _, _ := r.run("recipes", "show", "local-none"); code != exitcode.Usage {
		t.Errorf("show of an unknown id: exit %d", code)
	}
	if code, out, _ := r.run("recipes"); code != exitcode.OK || !strings.Contains(out, "no local recipes") {
		t.Errorf("an empty folder is not an error: exit %d\n%s", code, out)
	}
}

// winget-pkgs removes packages, so a saved profile can name an app the catalog no longer has.
func TestASavedProfileNamesTheAppThatLeftTheCatalog(t *testing.T) {
	r, _, profiles := userRig(t)
	p := catalog.Profile{ID: "my-pc", Name: "My PC", Kind: "custom", Apps: []catalog.ProfileApp{{ID: "git"}, {ID: "gone-app"}}}
	if err := (&profile.Store{Dir: profiles}).Save(p); err != nil {
		t.Fatal(err)
	}
	code, out, errw := r.run("plan", "my-pc", "--json")
	if code != exitcode.OK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errw)
	}
	if got := strings.Join(planSteps(t, out), ","); !strings.Contains(got, "app:git") || strings.Contains(got, "gone-app") {
		t.Errorf("steps %q", got)
	}
	if !strings.Contains(errw, "not in this catalog") || !strings.Contains(errw, "gone-app") {
		t.Errorf("the skipped app was not named: %q", errw)
	}
}

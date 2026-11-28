package localrecipes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/catalogdata"
	"github.com/Sebas1705/WinForge/internal/catalog"
)

const goodRecipe = `- id: local-hello
  description: Say hello.
  after: [git]
  check: |
    exit 1
  powershell: |
    'hello'
`

func newCat(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Load(catalogdata.FS)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMissingFolderIsNoRecipes(t *testing.T) {
	got, err := Scan(filepath.Join(t.TempDir(), "nope"), newCat(t))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestARecipeIsNotUsedUntilItsHashIsApproved(t *testing.T) {
	dir, cat := t.TempDir(), newCat(t)
	write(t, dir, "hello.yml", goodRecipe)

	entries, err := Attach(cat, dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("%v %v", entries, err)
	}
	e := entries[0]
	if e.Problem != "" || e.Approved || len(e.SHA256) != 64 {
		t.Fatalf("a fresh recipe must be valid but unapproved: %+v", e)
	}
	if cat.Recipes["local-hello"] != nil {
		t.Fatal("an unapproved recipe joined the catalog")
	}

	if err := Approve(dir, "local-hello", e.SHA256, cat); err != nil {
		t.Fatal(err)
	}
	cat = newCat(t)
	if _, err := Attach(cat, dir); err != nil {
		t.Fatal(err)
	}
	r := cat.Recipes["local-hello"]
	if r == nil || !r.Local {
		t.Fatalf("approved recipe missing or not marked local: %+v", r)
	}
	if errs := cat.Validate(); len(errs) > 0 {
		t.Fatalf("a catalog with an approved local recipe must still validate: %v", errs)
	}
}

func TestChangingTheFileRevokesTheApproval(t *testing.T) {
	dir, cat := t.TempDir(), newCat(t)
	p := write(t, dir, "hello.yml", goodRecipe)
	e, _ := Scan(dir, cat)
	if err := Approve(dir, "local-hello", e[0].SHA256, cat); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(goodRecipe, "'hello'", "'hello, world'", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	e, _ = Scan(dir, cat)
	if e[0].Approved || !e[0].Stale {
		t.Fatalf("an edited recipe must be stale, not approved: %+v", e[0])
	}
	cat2 := newCat(t)
	_, _ = Attach(cat2, dir)
	if cat2.Recipes["local-hello"] != nil {
		t.Fatal("a stale recipe joined the catalog")
	}
}

func TestApproveNeedsTheCurrentHash(t *testing.T) {
	dir, cat := t.TempDir(), newCat(t)
	write(t, dir, "hello.yml", goodRecipe)
	for _, bad := range []string{"", "abc", strings.Repeat("0", 64), strings.Repeat("g", 64)} {
		if err := Approve(dir, "local-hello", bad, cat); err == nil {
			t.Errorf("hash %q was accepted", bad)
		}
	}
	if err := Approve(dir, "local-missing", strings.Repeat("0", 64), cat); err == nil {
		t.Error("approving an id that has no file succeeded")
	}
	if _, err := os.Stat(filepath.Join(dir, approvalsFile)); err == nil {
		t.Error("a refused approval wrote approved.json")
	}
}

func TestRevoke(t *testing.T) {
	dir, cat := t.TempDir(), newCat(t)
	write(t, dir, "hello.yml", goodRecipe)
	e, _ := Scan(dir, cat)
	_ = Approve(dir, "local-hello", e[0].SHA256, cat)
	if err := Revoke(dir, "local-hello"); err != nil {
		t.Fatal(err)
	}
	e, _ = Scan(dir, cat)
	if e[0].Approved || e[0].Stale {
		t.Fatalf("a revoked recipe is unapproved and not stale: %+v", e[0])
	}
	if err := Revoke(dir, "local-never"); err != nil {
		t.Fatalf("revoking an id with no approval is not an error: %v", err)
	}
}

func TestBadFilesAreReportedAndNeverUsed(t *testing.T) {
	cat := newCat(t)
	cases := map[string]string{
		"two.yml":       goodRecipe + "\n- id: local-two\n  description: d\n  powershell: x\n",
		"prefix.yml":    "- id: hello\n  description: d\n  powershell: x\n",
		"clash.yml":     "- id: git-defaults\n  description: d\n  powershell: x\n",
		"empty.yml":     "- id: local-empty\n  description: d\n  powershell: ''\n",
		"unknown.yml":   "- id: local-unknown\n  description: d\n  powershell: x\n  run: y\n",
		"badafter.yml":  "- id: local-badafter\n  description: d\n  powershell: x\n  after: [no-such-app]\n",
		"notlist.yml":   "id: local-notlist\n",
		"upper.yml":     "- id: local-Upper\n  description: d\n  powershell: x\n",
		"selflocal.yml": "- id: local-selflocal\n  description: d\n  powershell: x\n  local: true\n",
	}
	dir := t.TempDir()
	for name, body := range cases {
		write(t, dir, name, body)
	}
	write(t, dir, "notes.txt", "ignored")
	entries, err := Scan(dir, cat)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(cases) {
		t.Fatalf("expected %d entries, got %d", len(cases), len(entries))
	}
	for _, e := range entries {
		if e.Problem == "" {
			t.Errorf("%s: a bad recipe file had no problem", filepath.Base(e.File))
		}
		if e.Approved {
			t.Errorf("%s: a bad recipe file is approved", filepath.Base(e.File))
		}
	}
}

func TestTwoFilesWithOneIDAreBothRefused(t *testing.T) {
	dir, cat := t.TempDir(), newCat(t)
	write(t, dir, "a.yml", goodRecipe)
	write(t, dir, "b.yml", goodRecipe)
	for _, e := range mustScan(t, dir, cat) {
		if e.Problem == "" {
			t.Errorf("%s was usable although its id is used twice", filepath.Base(e.File))
		}
	}
}

func TestADamagedApprovalFileApprovesNothing(t *testing.T) {
	dir, cat := t.TempDir(), newCat(t)
	write(t, dir, "hello.yml", goodRecipe)
	write(t, dir, approvalsFile, "{not json")
	if _, err := Scan(dir, cat); err == nil {
		t.Fatal("a damaged approved.json must be an error, not silence")
	}
}

func TestOversizeFileIsRefused(t *testing.T) {
	dir, cat := t.TempDir(), newCat(t)
	write(t, dir, "big.yml", "- id: local-big\n  description: d\n  powershell: |\n    "+strings.Repeat("x", maxFile))
	e := mustScan(t, dir, cat)
	if len(e) != 1 || e[0].Problem == "" {
		t.Fatalf("%+v", e)
	}
}

func mustScan(t *testing.T, dir string, cat *catalog.Catalog) []Entry {
	t.Helper()
	e, err := Scan(dir, cat)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestTheCatalogReservesThePrefix(t *testing.T) {
	cat := newCat(t)
	cat.Recipes["local-x"] = &catalog.Recipe{ID: "local-x", Description: "d", PowerShell: "x"}
	found := false
	for _, err := range cat.Validate() {
		if strings.Contains(err.Error(), "reserved") {
			found = true
		}
	}
	if !found {
		t.Fatal("a non-local recipe with the local- prefix must be rejected by Validate")
	}
}

// Recipes may live in a synced folder, but an approval is this PC's: approving writes next to this PC's
// folder, never into the synced one, and a synced approved.json is never read.
func TestSyncedRecipesAreApprovedOnThisPCOnly(t *testing.T) {
	pc, synced, cat := t.TempDir(), filepath.Join(t.TempDir(), "recipes"), newCat(t)
	write(t, synced, "hello.yml", goodRecipe)
	src := Sources{Approvals: pc, Dirs: []string{pc, synced}}

	entries, err := src.Scan(cat)
	if err != nil || len(entries) != 1 || entries[0].Approved {
		t.Fatalf("a synced recipe must be found but unapproved: %v %v", entries, err)
	}
	// An approved.json that arrived with the synced folder must not approve anything.
	write(t, synced, approvalsFile, `{"local-hello": "`+entries[0].SHA256+`"}`)
	if entries, _ = src.Scan(cat); entries[0].Approved {
		t.Fatal("an approvals file inside the synced folder approved a recipe")
	}

	if err := src.Approve("local-hello", entries[0].SHA256, cat); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(pc, approvalsFile)); err != nil {
		t.Fatalf("the approval was not kept on this PC: %v", err)
	}
	cat = newCat(t)
	if _, err := src.Attach(cat); err != nil || cat.Recipes["local-hello"] == nil {
		t.Fatalf("approved synced recipe did not join the catalog: %v", err)
	}

	// The same id in both folders is ambiguous: neither is used.
	write(t, pc, "hello-again.yml", goodRecipe)
	cat = newCat(t)
	if _, err := src.Attach(cat); err != nil || cat.Recipes["local-hello"] != nil {
		t.Fatalf("a duplicated id was used: %v", err)
	}
}

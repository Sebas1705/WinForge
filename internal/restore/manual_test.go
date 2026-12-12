package restore

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

func TestManualListCollectsEverythingLeftOut(t *testing.T) {
	c := inventoryCopy(t, pccopy.Inventory{
		Env:      []pccopy.Variable{{Name: "API_TOKEN", Secret: true}, {Name: "EDITOR", Value: "vim"}},
		Programs: []string{"Git", "Some Old Program"},
		Games:    []pccopy.Game{{Store: "steam", ID: "10", Name: "Game A"}, {Store: "gog", ID: "x", Name: "Game B"}},
		Packages: []pccopy.Package{{ID: "Good.Tool", Source: "winget"}, {ID: "9NBLGGH4NNS1", Source: "msstore"}},
		Repos:    []pccopy.Repo{{Path: "Org/Local"}, {Path: "Org/Cloned", Remote: "https://host.example/Org/Cloned.git"}},
	})
	w, err := NewWizard(c, Env{}, filepath.Join(t.TempDir(), "restore.json"))
	if err != nil {
		t.Fatal(err)
	}
	w.Register(&fakeStep{entries: []Entry{
		{ID: "ok", Title: "fine"},
		{ID: "stuck", Title: "Stuck tool", Blocked: "install node first"},
		{ID: "gone", Title: "Done one", Done: true},
		{ID: "dir", Title: "needs folder", Blocked: "choose a folder"},
	}})
	if err := w.Record("tools", "failed-one", Failed, "boom"); err != nil {
		t.Fatal(err)
	}
	if err := w.Record("tools", "unsure", Unknown, "stopped"); err != nil {
		t.Fatal(err)
	}
	step := NewManualStep(w, func() []string { return []string{"git"} })
	w.Register(step)
	entries, err := w.Preview(context.Background(), "manual")
	if err != nil {
		t.Fatal(err)
	}
	by := byID(entries)
	for _, id := range []string{
		"secret/API_TOKEN", "program/Some Old Program", "game/steam/10", "game/gog/x", "package/msstore/9NBLGGH4NNS1",
		"repo/Org/Local", "state/tools/failed-one", "state/tools/unsure", "blocked/tools/stuck",
		"signin/browsers", "signin/ssh", "signin/git", "signin/cloud", "signin/stores",
	} {
		if _, ok := by[id]; !ok {
			t.Errorf("missing %s in %+v", id, entries)
		}
	}
	for _, id := range []string{"program/Git", "repo/Org/Cloned", "blocked/tools/gone", "blocked/tools/dir", "blocked/tools/ok"} {
		if _, ok := by[id]; ok {
			t.Errorf("%s should not be listed", id)
		}
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.Ticked || e.Blocked != "" {
			t.Errorf("a manual entry must be plain: %+v", e)
		}
		if seen[e.ID] {
			t.Errorf("%s listed twice", e.ID)
		}
		seen[e.ID] = true
	}
	// Nothing runs.
	fs := w.Steps[0].(*fakeStep)
	if err := w.Apply(context.Background(), "manual", []string{"signin/ssh"}, func(Outcome) {}); err != nil || len(fs.run) != 0 {
		t.Errorf("err = %v, ran = %v", err, fs.run)
	}
	if !strings.Contains(by["state/tools/failed-one"].Detail, "boom") {
		t.Errorf("detail = %q", by["state/tools/failed-one"].Detail)
	}
}

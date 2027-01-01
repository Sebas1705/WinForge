package main

import (
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/install"
)

// An app can leave the catalog (winget-pkgs removes packages) while a person's saved profile or
// unfinished run still names it. It is skipped by name and the rest carries on.
func TestAppThatLeftTheCatalogIsNamedAndSkipped(t *testing.T) {
	a := testApp(t)
	if err := a.store.Save(catalog.Profile{ID: "mine", Name: "Mine", Apps: []catalog.ProfileApp{{ID: "gone"}, {ID: "git"}}}); err != nil {
		t.Fatal(err)
	}
	list, err := a.store.List(a.cat)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	plan, err := a.Plan(list[0])
	if err != nil || len(plan.Steps) != 1 || plan.Steps[0].ID != "git" {
		t.Fatalf("the rest of the profile must still install: %+v, %v", plan.Steps, err)
	}
	if got := a.store.Missing("mine", a.cat); !slices.Equal(got, []string{"gone"}) {
		t.Fatalf("missing = %v", got)
	}

	if err := a.pending.Save(install.Pending{Title: "t", Steps: []install.Step{
		{Kind: install.StepApp, ID: "gone"}, {Kind: install.StepApp, ID: "git"},
	}}); err != nil {
		t.Fatal(err)
	}
	if got := a.pendingSkipped(); !slices.Equal(got, []string{"gone"}) {
		t.Fatalf("pendingSkipped = %v", got)
	}
	if p := a.livePending(nil); p == nil || len(p.Steps) != 1 || p.Steps[0].ID != "git" {
		t.Fatalf("pending = %+v", p)
	}
}

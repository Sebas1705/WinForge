package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/widgets"
)

func TestImportSkipsWhatThisPCDoesNotHave(t *testing.T) {
	here := t.TempDir()
	gone := filepath.Join(here, "gone")
	cfg := widgets.Config{Cards: map[string]widgets.Card{
		"projects": {Folders: []string{here, gone, `\\evil\share`, "relative"}},
		"disks":    {Drives: []string{"c:", "Q:"}},
	}}
	got, missing := dropMissing(cfg.Normalized(), []string{filepath.VolumeName(here)}, os.Stat)
	if !slices.Equal(got.Cards["projects"].Folders, []string{here}) {
		t.Fatalf("folders: %v", got.Cards["projects"].Folders)
	}
	if !slices.Equal(missing, []string{gone, `\\evil\share`, "relative", "Q:"}) {
		t.Fatalf("missing: %v", missing)
	}
}

// Nothing here applies settings: that would drive the Rainmeter of the PC running the tests.
func TestProfilesTakeAndGiveWidgets(t *testing.T) {
	a := testApp(t)
	if err := a.SaveProfile(catalog.Profile{ID: "mine", Name: "Mine"}); err != nil {
		t.Fatal(err)
	}
	if saved, err := a.WidgetsToProfile("mine", true); saved || err != nil {
		t.Fatal("kept widgets while none is on")
	}
	if _, err := a.WidgetsPreviewProfile("mine"); err == nil {
		t.Fatal("previewed a profile without widgets")
	}
	if err := a.WidgetsImport(); err == nil {
		t.Fatal("imported without a preview")
	}

	cfg := widgets.Config{Cards: map[string]widgets.Card{"projects": {On: true, Folders: []string{`\\evil\share`}}}}
	if err := widgets.Save(a.store.Dir, cfg.Normalized()); err != nil {
		t.Fatal(err)
	}
	if got := a.ProfileFromPC("pc", "This PC", false); got.Widgets == nil || !got.Widgets.Cards["projects"].On {
		t.Fatalf("a profile of this PC without its widgets: %+v", got.Widgets)
	}
	if saved, err := a.WidgetsToProfile("mine", true); !saved || err != nil {
		t.Fatal(err)
	}
	preview, err := a.WidgetsPreviewProfile("mine")
	if err != nil || preview.File != "Mine" || !slices.Equal(preview.Cards, []string{"projects"}) {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	// A network folder from a profile is never read.
	if len(preview.Folders) != 0 || !slices.Equal(preview.Missing, []string{`\\evil\share`}) {
		t.Fatalf("folders: %+v", preview)
	}
	if _, err := a.WidgetsToProfile("mine", false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.WidgetsPreviewProfile("mine"); err == nil {
		t.Fatal("still carries widgets")
	}
}

package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/widgets"
)

func TestImportSkipsWhatThisPCDoesNotHave(t *testing.T) {
	here := t.TempDir()
	gone := filepath.Join(here, "gone")
	cfg := widgets.Config{Cards: map[string]widgets.Card{
		"projects": {Folders: []string{here, gone, `\\evil\share`, "relative"}},
		"disks":    {Drives: []string{"c:", "Q:"}},
	}}
	got, missing := dropMissing(cfg.Normalized(), []string{"C:"}, os.Stat)
	if !slices.Equal(got.Cards["projects"].Folders, []string{here}) {
		t.Fatalf("folders: %v", got.Cards["projects"].Folders)
	}
	if !slices.Equal(missing, []string{"Q:", gone, `\\evil\share`, "relative"}) {
		t.Fatalf("missing: %v", missing)
	}
}

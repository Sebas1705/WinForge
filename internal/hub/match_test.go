package hub_test

import (
	"maps"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/hub"
)

func TestMatch(t *testing.T) {
	t.Setenv("WINFORGE_TEST_HUB_ROOT", `X:\Fictional Apps`)
	c := &catalog.Catalog{Apps: map[string]*catalog.App{
		"prism": {
			Name:      "Prism Atelier™",
			Publisher: "Marble Kite Labs",
			Detect:    catalog.Detect{Paths: []string{`%WINFORGE_TEST_HUB_ROOT%\Prism\paint.exe`}},
		},
		"mosaic": {
			Name:      "Mosaic Mill",
			Publisher: "Copper Quill Works",
			Detect:    catalog.Detect{Commands: []string{"tile", "weave.exe"}},
		},
	}}
	items := []hub.Item{
		{ID: "path", Exe: `x:/Fictional Apps/Prism/PAINT.EXE`},
		{ID: "command", Exe: `X:\Tools\Tile.EXE`},
		{ID: "command-with-extension", Exe: `X:\Tools\Weave.exe`},
		{ID: "publisher-and-name", Company: "marble kite labs", Name: "PRISM ATELIER™ Studio"},
		{ID: "publisher-only", Company: "Marble Kite Labs", Name: "Glass Garden"},
		{ID: "name-only", Name: "Prism Atelier™ Studio"},
		{ID: "path-basename-only", Exe: `X:\Other\paint.exe`},
		{ID: "ambiguous", Exe: `X:\Tools\tile.exe`, Company: "Marble Kite Labs", Name: "Prism Atelier™ Studio"},
		{ID: "two-rules-one-app", Exe: `X:\Tools\tile.exe`, Company: "Copper Quill Works", Name: "Mosaic Mill Plus"},
	}
	want := map[string]string{
		"path":                   "prism",
		"command":                "mosaic",
		"command-with-extension": "mosaic",
		"publisher-and-name":     "prism",
		"two-rules-one-app":      "mosaic",
	}
	if got := hub.Match(items, c); !maps.Equal(got, want) {
		t.Fatalf("Match() = %v, want %v", got, want)
	}
}

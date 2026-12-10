package hub_test

import (
	"reflect"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/hub"
)

func TestBuildEntryPrecedenceAndHiddenApps(t *testing.T) {
	c := &catalog.Catalog{Apps: map[string]*catalog.App{
		"prism": {Name: "Prism Atelier™", Category: "Art/Illustration"},
	}}
	items := []hub.Item{
		{ID: "default", Name: "Prism Shortcut"},
		{ID: "custom", Name: "Another Prism Shortcut"},
		{ID: "manual", Name: "Mosaic Mill"},
		{ID: "unknown", Name: "Quill Garden"},
		{ID: "hidden-matched", Name: "Hidden Prism Shortcut"},
		{ID: "hidden-unmatched", Name: "Hidden Glassworks"},
	}
	matches := map[string]string{"default": "prism", "custom": "prism", "hidden-matched": "prism"}
	f := hub.File{Entries: map[string]hub.Entry{
		"custom":           {Name: `Taller "Órbita"`, Group: "Favoritos"},
		"manual":           {Group: "Favoritos"},
		"hidden-matched":   {Group: "Secret", Hidden: true},
		"hidden-unmatched": {Hidden: true},
		"absent":           {Name: "Paper Comet", Group: "Remote"},
	}}
	want := hub.View{
		Groups: []hub.Group{
			{Name: "Art", Apps: []hub.App{{ID: "default", Name: "Prism Atelier™", CatalogID: "prism"}}},
			{Name: "Favoritos", Apps: []hub.App{
				{ID: "custom", Name: `Taller "Órbita"`, CatalogID: "prism"},
				{ID: "manual", Name: "Mosaic Mill"},
			}},
		},
		Uncatalogued: []hub.App{{ID: "unknown", Name: "Quill Garden"}},
	}
	if got := hub.Build(items, matches, c, f); !reflect.DeepEqual(got, want) {
		t.Fatalf("Build() = %#v, want %#v", got, want)
	}
}

func TestBuildGroupOrder(t *testing.T) {
	items := []hub.Item{{ID: "map"}, {ID: "orbit"}, {ID: "kite"}, {ID: "reed"}}
	f := hub.File{
		Groups: []string{"Observatory", "Studio"},
		Entries: map[string]hub.Entry{
			"map":   {Group: "Studio"},
			"orbit": {Group: "Observatory"},
			"kite":  {Group: "Workshop"},
			"reed":  {Group: "Archive"},
		},
	}
	want := []hub.Group{
		{Name: "Observatory", Apps: []hub.App{{ID: "orbit"}}},
		{Name: "Studio", Apps: []hub.App{{ID: "map"}}},
		{Name: "Archive", Apps: []hub.App{{ID: "reed"}}},
		{Name: "Workshop", Apps: []hub.App{{ID: "kite"}}},
	}
	if got := hub.Build(items, nil, nil, f).Groups; !reflect.DeepEqual(got, want) {
		t.Fatalf("Build().Groups = %#v, want %#v", got, want)
	}
}

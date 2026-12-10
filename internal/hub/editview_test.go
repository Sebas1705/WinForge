package hub

import (
	"path/filepath"
	"testing"
)

func TestEditViewIncludesHiddenAppsThatCanBeRestored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "apps.json")
	item := Item{ID: `lnk:c:\fake\app.exe`, Name: "Example"}
	entry := Entry{Name: "Personal name", Group: "Tools", Hidden: true}
	if err := Save(path, File{Entries: map[string]Entry{item.ID: entry}}); err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceOptions{
		EntriesPath: func() string { return path },
		Scan: func() ([]Item, []Folder, error) {
			return []Item{item}, nil, nil
		},
	})
	if err := service.Refresh(); err != nil {
		t.Fatal(err)
	}
	if view := service.View(); len(view.Groups) != 0 || len(view.Uncatalogued) != 0 {
		t.Fatalf("launcher lists the hidden app: %+v", view)
	}
	editor := service.EditView()
	id := publicID(item.ID)
	if len(editor.Groups) != 1 || len(editor.Groups[0].Apps) != 1 || editor.Groups[0].Apps[0].ID != id || editor.Entries[id] != entry {
		t.Fatalf("editor did not return the hidden app and its overrides: %+v", editor)
	}
	entry.Hidden = false
	if err := service.SaveEntries(map[string]Entry{id: entry}, []string{"Tools"}); err != nil {
		t.Fatal(err)
	}
	if view := service.View(); len(view.Groups) != 1 || len(view.Groups[0].Apps) != 1 || view.Groups[0].Apps[0].Name != entry.Name {
		t.Fatalf("launcher did not restore the app: %+v", view)
	}
}

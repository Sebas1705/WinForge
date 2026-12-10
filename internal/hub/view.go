package hub

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/Sebas1705/WinForge/internal/catalog"
)

type App struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CatalogID string `json:"catalogId"`
}

type Group struct {
	Name string `json:"name"`
	Apps []App  `json:"apps"`
}

type View struct {
	Groups       []Group `json:"groups"`
	Uncatalogued []App   `json:"uncatalogued"`
}

// Build applies catalog defaults and personal entries to the current inventory.
func Build(items []Item, matches map[string]string, c *catalog.Catalog, f File) View {
	view := View{Groups: []Group{}, Uncatalogued: []App{}}
	grouped := make(map[string][]App)
	for _, name := range f.Groups {
		grouped[name] = []App{}
	}
	for _, item := range items {
		entry, hasEntry := f.Entries[item.ID]
		if entry.Hidden {
			continue
		}
		app := App{ID: item.ID, Name: item.Name}
		var group string
		if id := matches[item.ID]; c != nil && id != "" {
			if matched := c.Apps[id]; matched != nil {
				app.CatalogID = id
				app.Name = matched.Name
				group, _, _ = strings.Cut(matched.Category, "/")
			}
		}
		if app.CatalogID == "" && !hasEntry {
			view.Uncatalogued = append(view.Uncatalogued, app)
			continue
		}
		app.Name = cmp.Or(entry.Name, app.Name)
		group = cmp.Or(entry.Group, group)
		grouped[group] = append(grouped[group], app)
	}
	for _, name := range f.Groups {
		if apps, ok := grouped[name]; ok {
			view.Groups = append(view.Groups, Group{Name: name, Apps: apps})
			delete(grouped, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(grouped)) {
		view.Groups = append(view.Groups, Group{Name: name, Apps: grouped[name]})
	}
	return view
}

func sortApps(apps []App) {
	slices.SortFunc(apps, func(a, b App) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
}

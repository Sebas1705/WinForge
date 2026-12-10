package hub

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

type Folder struct {
	Name string
	IDs  []string
}

var numberedFolder = regexp.MustCompile(`^[1-9] (.+)$`)

// ShortcutFolders groups eligible shortcuts by their containing Start menu folder.
func ShortcutFolders(shortcuts []Shortcut, exists func(string) bool, env func(string) string) []Folder {
	var folders []Folder
	index := make(map[string]int)
	for _, shortcut := range shortcuts {
		dir := path.Dir(strings.ReplaceAll(shortcut.Path, "\\", "/"))
		if dir == "." || dir == "/" {
			continue
		}
		item, ok := shortcutItem(shortcut, exists, env)
		if !ok {
			continue
		}
		name := path.Base(dir)
		i, found := index[name]
		if !found {
			i = len(folders)
			index[name] = i
			folders = append(folders, Folder{Name: name})
		}
		if !slices.Contains(folders[i].IDs, item.ID) {
			folders[i].IDs = append(folders[i].IDs, item.ID)
		}
	}
	return folders
}

// Import adds numbered folders and entries in folder order.
func Import(folders []Folder, f File) File {
	ordered := slices.Clone(folders)
	slices.SortStableFunc(ordered, func(a, b Folder) int {
		return cmp.Compare(a.Name, b.Name)
	})
	f.Groups = slices.Clone(f.Groups)
	f.Entries = maps.Clone(f.Entries)
	for _, folder := range ordered {
		match := numberedFolder.FindStringSubmatch(folder.Name)
		if match == nil {
			continue
		}
		group := match[1]
		if !slices.Contains(f.Groups, group) {
			f.Groups = append(f.Groups, group)
		}
		for _, id := range folder.IDs {
			if _, ok := f.Entries[id]; ok {
				continue
			}
			if f.Entries == nil {
				f.Entries = make(map[string]Entry)
			}
			f.Entries[id] = Entry{Group: group}
		}
	}
	return f
}

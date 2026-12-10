package hub

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
)

type Folder struct {
	Name string
	IDs  []string
}

var numberedFolder = regexp.MustCompile(`^[1-9] (.+)$`)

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

// Package hub collects and identifies installed apps for the launcher.
package hub

import "cmp"

type Kind string

const (
	KindShortcut Kind = "shortcut"
	KindStore    Kind = "store"
	KindSteam    Kind = "steam"
	KindEpic     Kind = "epic"
)

type Item struct {
	ID, Name                         string
	Kind                             Kind
	Target, Args, Exe, Company, Link string
}

type Source func() ([]Item, error)

// Collect keeps partial results from sources that report an error.
func Collect(sources ...Source) ([]Item, []error) {
	var items []Item
	var errs []error
	for _, source := range sources {
		found, err := source()
		items = append(items, found...)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return items, errs
}

// Dedupe keeps the first item for each ID and fills in missing details from duplicates.
func Dedupe(items []Item) []Item {
	var unique []Item
	index := make(map[string]int, len(items))
	for _, item := range items {
		if i, ok := index[item.ID]; ok {
			first := &unique[i]
			first.Name = cmp.Or(first.Name, item.Name)
			first.Kind = cmp.Or(first.Kind, item.Kind)
			if first.Target == "" && item.Target != "" {
				first.Target, first.Args = item.Target, item.Args
			}
			first.Exe = cmp.Or(first.Exe, item.Exe)
			first.Company = cmp.Or(first.Company, item.Company)
			first.Link = cmp.Or(first.Link, item.Link)
			first.Link = cmp.Or(first.Link, item.Link)
			continue
		}
		index[item.ID] = len(unique)
		unique = append(unique, item)
	}
	return unique
}

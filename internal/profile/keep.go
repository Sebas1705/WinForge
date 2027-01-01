package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/widgets"
)

// SaveKeeping saves a profile without losing what this PC cannot show. List drops the app and recipe
// ids the catalog does not know, for example a local recipe that is not approved here yet, or an app
// added by a newer WinForge on another PC that shares the folder. Writing the listed profile back
// would delete them for every PC, so they are taken over from the stored file.
func (s *Store) SaveKeeping(p catalog.Profile, cat *catalog.Catalog) error {
	if old := s.stored(p.ID); old != nil {
		apps := slices.Clone(p.Apps)
		for _, a := range old.Apps {
			if cat.Apps[a.ID] == nil && !slices.ContainsFunc(apps, func(x catalog.ProfileApp) bool { return x.ID == a.ID }) {
				apps = append(apps, a)
			}
		}
		recipes := slices.Clone(p.Recipes)
		for _, r := range old.Recipes {
			if cat.Recipes[r] == nil && !slices.Contains(recipes, r) {
				recipes = append(recipes, r)
			}
		}
		p.Apps, p.Recipes = apps, recipes
		if p.Widgets == nil {
			p.Widgets = old.Widgets // an edit of the apps keeps the cards
		}
	}
	return s.Save(p)
}

// Missing lists the app ids the stored profile id names that cat does not have, for example one that
// winget-pkgs removed. List leaves them out, so whoever shows or runs the profile has to say so.
func (s *Store) Missing(id string, cat *catalog.Catalog) []string {
	p := s.stored(id)
	if p == nil {
		return nil
	}
	var out []string
	for _, a := range p.Apps {
		if cat.Apps[a.ID] == nil && !slices.Contains(out, a.ID) {
			out = append(out, a.ID)
		}
	}
	return out
}

// SetWidgets puts the desktop cards into a stored profile, or takes them out with nil.
func (s *Store) SetWidgets(id string, cards *widgets.Config) error {
	p := s.stored(id)
	if p == nil {
		return fmt.Errorf("no profile %q", id)
	}
	p.Widgets = cards
	return s.Save(*p)
}

// stored is the profile with this id as it is on disk, with nothing dropped: from the same file List
// would show. It is nil when there is none or the folder cannot be read.
func (s *Store) stored(id string) *catalog.Profile {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil
	}
	var best *catalog.Profile
	var bestMod time.Time
	bestCanonical := false
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, e.Name()))
		if err != nil {
			continue
		}
		var f File
		if json.Unmarshal(b, &f) != nil || f.WinForge < 1 || f.WinForge > FormatVersion || f.Profile.ID != id {
			continue
		}
		var mod time.Time
		if info, err := e.Info(); err == nil {
			mod = info.ModTime()
		}
		canonical := e.Name() == id+".json"
		if best == nil || newer(mod, canonical, bestMod, bestCanonical) {
			best, bestMod, bestCanonical = &f.Profile, mod, canonical
		}
	}
	return best
}

// newer says whether a copy of a profile replaces another: the one written last wins, and on a tie
// the one named after its id.
func newer(mod time.Time, canonical bool, than time.Time, thanCanonical bool) bool {
	return mod.After(than) || (mod.Equal(than) && canonical && !thanCanonical)
}

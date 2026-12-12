package restore

import (
	"context"
	"fmt"
	"slices"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/profile"
)

// AppsStep is step 1: the apps of the catalog that the copy's profile names.
// It runs nothing itself. Apply hands the chosen apps to OnProfile as a
// profile, and the existing install dialog installs them, so the person sees
// the same plan, progress and failures as anywhere else in WinForge.
type AppsStep struct {
	c         *Copy
	cat       *catalog.Catalog
	installed func() map[string]string

	// OnProfile receives the profile of the chosen apps, without recipes.
	OnProfile func(catalog.Profile)

	imported *profile.Imported
}

// NewAppsStep reads apps from the copy's profile. installed maps catalog app
// ids to their version on this PC.
func NewAppsStep(c *Copy, cat *catalog.Catalog, installed func() map[string]string) *AppsStep {
	return &AppsStep{c: c, cat: cat, installed: installed}
}

// ID implements Step.
func (s *AppsStep) ID() string { return "apps" }

func (s *AppsStep) load() (*profile.Imported, error) {
	if s.imported != nil {
		return s.imported, nil
	}
	raw, err := s.c.Profile()
	if err != nil || raw == nil {
		return nil, err
	}
	imp, err := profile.Import(raw, s.cat)
	if err != nil {
		return nil, fmt.Errorf("the profile in the copy was refused: %w", err)
	}
	s.imported = imp
	return imp, nil
}

// AsideRecipes lists the recipe ids the profile names, known or not. They are
// kept apart from the apps: a recipe runs code, so it is shown in its own step.
func (s *AppsStep) AsideRecipes() []string {
	imp, err := s.load()
	if err != nil || imp == nil {
		return nil
	}
	out := append([]string{}, imp.Profile.Recipes...)
	out = append(out, imp.UnknownRecipes...)
	slices.Sort(out)
	return slices.Compact(out)
}

// UnknownApps lists app ids the profile names that this catalog does not have.
func (s *AppsStep) UnknownApps() []string {
	imp, err := s.load()
	if err != nil || imp == nil {
		return nil
	}
	return imp.UnknownApps
}

// Preview implements Step.
func (s *AppsStep) Preview(ctx context.Context) ([]Entry, error) {
	imp, err := s.load()
	if err != nil || imp == nil {
		return nil, err
	}
	have := s.installed()
	out := []Entry{}
	for _, a := range imp.Profile.Apps {
		app := s.cat.Apps[a.ID]
		_, ok := have[a.ID]
		out = append(out, Entry{ID: a.ID, Title: app.Name, Detail: a.Version, Ticked: !ok, Done: ok})
	}
	for _, id := range imp.UnknownApps {
		out = append(out, Entry{ID: "unknown/" + id, Title: id, Blocked: "this catalog does not have this app"})
	}
	return out, nil
}

// Apply implements Step: it passes the chosen apps on and reports nothing,
// because the install dialog reports each app as it runs.
func (s *AppsStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	imp, err := s.load()
	if err != nil || imp == nil {
		return err
	}
	chosen := imp.Profile
	chosen.Recipes = nil
	chosen.Apps = nil
	for _, a := range imp.Profile.Apps {
		if slices.Contains(ids, a.ID) {
			chosen.Apps = append(chosen.Apps, a)
		}
	}
	if s.OnProfile != nil {
		s.OnProfile(chosen)
	}
	return nil
}

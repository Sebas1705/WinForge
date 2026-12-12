package restore

import (
	"context"
	"slices"
	"strings"
)

// ManualStep is step 10: everything the wizard could not or did not do, so that
// nothing is left out in silence. It runs nothing.
type ManualStep struct {
	w *Wizard
	// known returns names of programs the earlier steps can bring back (catalog
	// app names, winget package names); a program of the copy that matches none
	// of them is listed here.
	known func() []string
}

// NewManualStep builds the last list from the wizard's copy and progress.
func NewManualStep(w *Wizard, known func() []string) *ManualStep {
	return &ManualStep{w: w, known: known}
}

// ID implements Step.
func (s *ManualStep) ID() string { return "manual" }

// signIn is guidance that no copy can carry: logins are not in a copy, on purpose.
var signIn = []Entry{
	{ID: "signin/browsers", Title: "Sign in to your browsers", Detail: "Browser profiles and saved logins are not in a copy. Use the browser's own sync."},
	{ID: "signin/ssh", Title: "Bring your SSH keys", Detail: "Keys are never copied. Restore them from where you keep them safe, or make new ones."},
	{ID: "signin/git", Title: "Sign in to Git hosts", Detail: "Git credentials and tokens are not in a copy. Sign in again (for example with the GitHub CLI)."},
	{ID: "signin/cloud", Title: "Sign in to cloud tools", Detail: "Cloud CLIs, Docker and Kubernetes keep their logins outside a copy."},
	{ID: "signin/stores", Title: "Sign in to Steam and the other stores", Detail: "Install the clients and sign in; games download again from there."},
}

// Preview implements Step.
func (s *ManualStep) Preview(ctx context.Context) ([]Entry, error) {
	out := []Entry{}
	add := func(e Entry) { out = append(out, e) }
	inv := s.w.Copy.Inventory
	if inv != nil {
		for _, v := range inv.Env {
			if v.Secret {
				add(Entry{ID: "secret/" + v.Name, Title: "Variable " + v.Name, Detail: "Its value is not in the copy: set it by hand."})
			}
		}
		known := []string{}
		if s.known != nil {
			known = s.known()
		}
		for _, p := range inv.Programs {
			if !matchesAny(p, known) {
				add(Entry{ID: "program/" + p, Title: p, Detail: "Installed on the old PC; nothing here installs it."})
			}
		}
		for _, g := range inv.Games {
			add(Entry{ID: "game/" + g.Store + "/" + g.ID, Title: g.Name, Detail: "Game of " + g.Store + ": install it again from there."})
		}
		for _, p := range inv.Packages {
			if p.Source != "winget" {
				add(Entry{ID: "package/" + p.Source + "/" + p.ID, Title: p.ID, Detail: "Source " + shorten(p.Source) + ": install it from there."})
			}
		}
		for _, r := range inv.Repos {
			if r.Remote == "" {
				add(Entry{ID: "repo/" + r.Path, Title: r.Path, Detail: "No remote: its work only existed on the old PC."})
			}
		}
	}
	snap := s.w.State.Snapshot()
	for _, key := range sortedKeys(snap) {
		it := snap[key]
		if it.Status == Failed || it.Status == Unknown || (it.Status == Pending && !it.At.IsZero()) {
			add(Entry{ID: "state/" + key, Title: key, Detail: string(it.Status) + ": " + it.Detail})
		}
	}
	for _, st := range s.w.Steps {
		if st.ID() == "manual" {
			continue
		}
		entries, err := s.w.Preview(ctx, st.ID())
		if err != nil {
			add(Entry{ID: "step/" + st.ID(), Title: "Step " + st.ID(), Detail: "Could not be read: " + err.Error()})
			continue
		}
		for _, e := range entries {
			if e.Done || e.Blocked == "" || strings.HasPrefix(e.Blocked, "value not in the copy") ||
				strings.HasPrefix(e.Blocked, "no remote") || e.Blocked == "choose a folder" || strings.HasPrefix(e.Blocked, "choose a folder") {
				continue
			}
			add(Entry{ID: "blocked/" + st.ID() + "/" + e.ID, Title: e.Title, Detail: st.ID() + ": " + e.Blocked})
		}
	}
	for _, g := range signIn {
		add(g)
	}
	return out, nil
}

// Apply implements Step: there is nothing to run.
func (s *ManualStep) Apply(context.Context, []string, func(Outcome)) error { return nil }

func matchesAny(program string, known []string) bool {
	p := strings.ToLower(program)
	return slices.ContainsFunc(known, func(k string) bool {
		k = strings.ToLower(strings.TrimSpace(k))
		return k != "" && (strings.Contains(p, k) || strings.Contains(k, p))
	})
}

func sortedKeys(m map[string]Item) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

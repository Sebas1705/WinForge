package restore

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Sebas1705/WinForge/internal/install"
)

// PackagesStep is step 2: winget packages that were installed on the old PC and
// that the catalog does not cover. Nobody reviewed them, so every entry starts
// unticked and every id and version is matched against a strict pattern before
// it can reach winget.
type PackagesStep struct {
	c *Copy
	e Env
}

// NewPackagesStep lists the packages of the copy's inventory.
func NewPackagesStep(c *Copy, e Env) *PackagesStep { return &PackagesStep{c: c, e: e} }

// ID implements Step.
func (s *PackagesStep) ID() string { return "packages" }

func (s *PackagesStep) list() (refs map[string]string, order []string) {
	refs = map[string]string{}
	if s.c.Inventory == nil {
		return refs, nil
	}
	for _, p := range s.c.Inventory.Packages {
		id := p.ID
		if _, dup := refs[id]; dup {
			continue
		}
		refs[id] = p.Version
		order = append(order, id)
	}
	return refs, order
}

// Preview implements Step.
func (s *PackagesStep) Preview(ctx context.Context) ([]Entry, error) {
	out := []Entry{}
	if s.c.Inventory == nil {
		return out, nil
	}
	winget, haveWinget := s.e.Find("winget")
	online := s.e.Network == nil || s.e.Network(ctx)
	seen, refused := map[string]bool{}, 0
	for _, p := range s.c.Inventory.Packages {
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		e := Entry{ID: p.ID, Title: p.ID + " (not checked by the catalog)", Detail: p.Version}
		switch {
		case !ValidPackageID(p.ID):
			refused++
			e.ID, e.Title = "refused/"+strconv.Itoa(refused), "refused: "+shorten(p.ID)
			e.Blocked = "refused: invalid id"
		case p.Version != "" && !ValidVersion(p.Version):
			e.Blocked = "refused: invalid version"
		case p.Source != "winget":
			e.Blocked = "source not supported: " + shorten(p.Source)
		case !haveWinget:
			e.Blocked = "install winget first"
		default:
			if s.installed(ctx, winget, p.ID) {
				e.Done = true
			} else if !online {
				e.Blocked = "no network"
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// installed asks winget whether the package is on this PC.
func (s *PackagesStep) installed(ctx context.Context, winget, id string) bool {
	out, err := s.e.Run(ctx, winget, "list", "--id", id, "--exact", "--accept-source-agreements", "--disable-interactivity")
	return err == nil && strings.Contains(strings.ToLower(string(out)), strings.ToLower(id))
}

// Apply implements Step. A package that fails does not stop the others.
func (s *PackagesStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	winget, ok := s.e.Find("winget")
	if !ok {
		return errors.New("install winget first")
	}
	versions, _ := s.list()
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		version, known := versions[id]
		if !known || !ValidPackageID(id) || (version != "" && !ValidVersion(version)) {
			progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
			continue
		}
		progress(Outcome{ID: id, Status: Pending})
		_, err := s.e.Run(ctx, winget, install.WingetPackageArgs(id, version)...)
		if err != nil && !exitOK(err) {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
			continue
		}
		progress(Outcome{ID: id, Status: Done})
	}
	return nil
}

// exitOK says whether err is a winget exit code that means the package is there.
func exitOK(err error) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee) && install.WingetDone(ee.ExitCode())
}

// shorten keeps a refused value short enough to show.
func shorten(s string) string {
	r := []rune(s)
	if len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return string(r)
}

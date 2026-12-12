package restore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/settings"
)

var localRecipeID = regexp.MustCompile(`^local-[a-z0-9][a-z0-9-]{0,58}$`)

// RecipesStep is step 3: the local recipes of the copy. A recipe is a script,
// so nothing is written until the person has read it and ticked it, and then
// only the exact bytes that were shown are written and approved by their hash
// (ADR 0001). Approvals never travel with a copy: this PC makes its own.
type RecipesStep struct {
	c   *Copy
	e   Env
	src localrecipes.Sources
	cat *catalog.Catalog
}

// NewRecipesStep lists the recipes of the copy. src.Dirs must include
// e.Dirs.Recipes, where files are written and approved.
func NewRecipesStep(c *Copy, e Env, src localrecipes.Sources, cat *catalog.Catalog) *RecipesStep {
	return &RecipesStep{c: c, e: e, src: src, cat: cat}
}

// ID implements Step.
func (s *RecipesStep) ID() string { return "recipes" }

// recipe is one file of the copy after the same checks as any local recipe.
type recipe struct {
	name    string // file name, for example "my-tool.yml"
	id      string
	sha     string
	body    []byte
	problem string
}

// files validates the recipe files of the copy in a throw-away folder, with the
// rules of ADR 0001 (one recipe per file, local- prefix, size, known `after`).
func (s *RecipesStep) files() ([]recipe, error) {
	var names []string
	for name := range s.c.Extra {
		if file, ok := strings.CutPrefix(name, "recipes/"); ok {
			names = append(names, file)
		}
	}
	slices.Sort(names)
	if len(names) == 0 {
		return nil, nil
	}
	tmp, err := os.MkdirTemp("", "winforge-recipes-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	out := make([]recipe, 0, len(names))
	valid := map[string]bool{}
	for _, n := range names {
		r := recipe{name: n, body: s.c.Extra["recipes/"+n]}
		sum := sha256.Sum256(r.body)
		r.sha = hex.EncodeToString(sum[:])
		if _, ok := SafeRelPath(n); !ok {
			r.problem = "the file name is not allowed"
		} else if err := os.WriteFile(filepath.Join(tmp, n), r.body, 0o644); err != nil {
			r.problem = "could not be checked: " + err.Error()
		} else {
			valid[n] = true
		}
		out = append(out, r)
	}
	scanned, err := localrecipes.Scan(tmp, s.cat)
	if err != nil {
		return nil, err
	}
	for _, e := range scanned {
		n := filepath.Base(e.File)
		i := slices.IndexFunc(out, func(r recipe) bool { return r.name == n })
		if i < 0 || !valid[n] {
			continue
		}
		out[i].id, out[i].problem = e.ID, e.Problem
	}
	return out, nil
}

// named returns the local recipe ids the profile of the copy asks for.
func (s *RecipesStep) named() []string {
	raw, err := s.c.Profile()
	if err != nil || raw == nil {
		return nil
	}
	imp, err := profile.Import(raw, s.cat)
	if err != nil {
		return nil
	}
	var ids []string
	for _, id := range append(append([]string{}, imp.Profile.Recipes...), imp.UnknownRecipes...) {
		if localRecipeID.MatchString(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// Missing lists local recipe ids the profile names that the copy has no file for.
func (s *RecipesStep) Missing() []string {
	files, _ := s.files()
	var out []string
	for _, id := range s.named() {
		if !slices.ContainsFunc(files, func(r recipe) bool { return r.id == id && r.problem == "" }) {
			out = append(out, id)
		}
	}
	return out
}

// Preview implements Step.
func (s *RecipesStep) Preview(ctx context.Context) ([]Entry, error) {
	files, err := s.files()
	if err != nil {
		return nil, err
	}
	here, err := s.src.Scan(s.cat)
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, r := range files {
		e := Entry{ID: r.id, Title: r.id, Risk: "code", Body: string(r.body), Detail: "SHA-256 " + r.sha}
		if r.problem != "" {
			e.ID, e.Title, e.Blocked = "file/"+r.name, r.name, "refused: "+r.problem
			out = append(out, e)
			continue
		}
		target := filepath.Join(s.e.Dirs.Recipes, r.name)
		switch old, err := os.ReadFile(target); {
		case err == nil && !bytes.Equal(old, r.body):
			sum := sha256.Sum256(old)
			e.Blocked = "a different file with this name exists"
			e.Previous = hex.EncodeToString(sum[:])
		case err == nil:
			for _, h := range here {
				if filepath.Clean(h.File) == filepath.Clean(target) && h.Approved {
					e.Done = true
				}
			}
		default:
			for _, h := range here {
				if h.ID == r.id && h.Problem == "" {
					e.Blocked = "a recipe with this id is already in another file"
				}
			}
		}
		out = append(out, e)
	}
	for _, id := range s.named() {
		if !slices.ContainsFunc(files, func(r recipe) bool { return r.id == id && r.problem == "" }) {
			out = append(out, Entry{ID: "missing/" + id, Title: id, Blocked: "the copy has no file for this recipe"})
		}
	}
	return out, nil
}

// Apply implements Step: it writes the files named by ids and approves their
// exact bytes. It never runs a recipe; running is the normal install plan.
func (s *RecipesStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	files, err := s.files()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.e.Dirs.Recipes, 0o755); err != nil {
		return err
	}
	for _, id := range ids {
		i := slices.IndexFunc(files, func(r recipe) bool { return r.id == id && r.problem == "" })
		if i < 0 {
			progress(Outcome{ID: id, Status: Failed, Detail: "not in the copy"})
			continue
		}
		r := files[i]
		progress(Outcome{ID: id, Status: Pending})
		target := filepath.Join(s.e.Dirs.Recipes, r.name)
		if err := settings.Contained(s.e.Dirs.Recipes, target); err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
			continue
		}
		if old, err := os.ReadFile(target); err == nil && !bytes.Equal(old, r.body) {
			progress(Outcome{ID: id, Status: Failed, Detail: "a different file with this name exists"})
			continue
		}
		if err := settings.WriteAtomic(target, r.body); err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
			continue
		}
		if err := s.src.Approve(id, r.sha, s.cat); err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: fmt.Sprint("written but not approved: ", err)})
			continue
		}
		progress(Outcome{ID: id, Status: Done, Detail: "approved " + r.sha})
	}
	return nil
}

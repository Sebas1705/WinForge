package restore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/settings"
)

// WinforgeStep is step 5: WinForge's own settings, the person's profiles and
// their widgets. Only the names that pccopy.OwnFiles writes are accepted; each
// file is checked as data (JSON, and a profile as a profile) and lands in its
// own folder. A file that differs from the one on this PC replaces it only
// when picked, and the old one stays next to it.
type WinforgeStep struct {
	c   *Copy
	e   Env
	cat *catalog.Catalog
}

// NewWinforgeStep lists the winforge/ entries of the copy.
func NewWinforgeStep(c *Copy, e Env, cat *catalog.Catalog) *WinforgeStep {
	return &WinforgeStep{c: c, e: e, cat: cat}
}

// ID implements Step.
func (s *WinforgeStep) ID() string { return "winforge" }

// target is where one entry goes: the folder it is written under and its path.
type ownTarget struct {
	root, path string
	profile    bool
}

// locate maps an entry name to its place, or says why it is refused.
func (s *WinforgeStep) locate(name string) (ownTarget, string) {
	rel, ok := strings.CutPrefix(name, "winforge/")
	if !ok {
		return ownTarget{}, "not a WinForge file"
	}
	if _, ok := SafeRelPath(rel); !ok {
		return ownTarget{}, "the name is not allowed"
	}
	var root string
	var t ownTarget
	switch {
	case rel == "config.json":
		root, t.path = s.e.Dirs.Config, rel
	case rel == "widgets.json" || rel == "hub/apps.json":
		root, t.path = s.e.Dirs.Profiles, rel
	case strings.HasPrefix(rel, "profiles/"):
		base := strings.TrimPrefix(rel, "profiles/")
		if strings.Contains(base, "/") || path.Ext(base) != ".json" || strings.EqualFold(base, "widgets.json") {
			return ownTarget{}, "not a profile file name"
		}
		root, t.path, t.profile = s.e.Dirs.Profiles, base, true
	default:
		return ownTarget{}, "not a file WinForge restores"
	}
	if root == "" {
		return ownTarget{}, "this PC has no folder for it"
	}
	t.root = root
	t.path = filepath.Join(root, filepath.FromSlash(t.path))
	return t, ""
}

// check says why the content of an entry cannot be used, or "".
func (s *WinforgeStep) check(t ownTarget, b []byte) string {
	if t.profile {
		if _, err := profile.Import(b, s.cat); err != nil {
			return "not a valid profile: " + err.Error()
		}
		return ""
	}
	if !json.Valid(b) {
		return "not valid JSON"
	}
	return ""
}

func (s *WinforgeStep) names() []string {
	var out []string
	for name := range s.c.Extra {
		if strings.HasPrefix(name, "winforge/") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// Preview implements Step.
func (s *WinforgeStep) Preview(ctx context.Context) ([]Entry, error) {
	out := []Entry{}
	for _, name := range s.names() {
		b := s.c.Extra[name]
		e := Entry{ID: name, Title: strings.TrimPrefix(name, "winforge/")}
		t, why := s.locate(name)
		if why == "" {
			why = s.check(t, b)
		}
		if why != "" {
			e.Blocked = "refused: " + why
			out = append(out, e)
			continue
		}
		switch old, err := os.ReadFile(t.path); {
		case err != nil:
			e.Detail, e.Ticked = "new", true
		case bytes.Equal(old, b):
			e.Detail, e.Done = "same", true
		default:
			e.Detail = "changed: the file on this PC is kept next to it as " + settings.BackupSuffix
		}
		if name == "winforge/config.json" && hasProfilesDir(b) && !e.Done {
			e.Detail += "; holds the old PC's profiles folder path"
			e.Ticked = false
		}
		out = append(out, e)
	}
	return out, nil
}

// hasProfilesDir tells whether a settings file names a profiles folder, a path
// that belongs to the PC it came from.
func hasProfilesDir(b []byte) bool {
	var c struct {
		ProfilesDir string `json:"profilesDir"`
	}
	return json.Unmarshal(b, &c) == nil && c.ProfilesDir != ""
}

// Apply implements Step.
func (s *WinforgeStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		b, ok := s.c.Extra[id]
		t, why := s.locate(id)
		if !ok || why != "" || s.check(t, b) != "" {
			progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
			continue
		}
		progress(Outcome{ID: id, Status: Pending})
		if err := settings.Contained(t.root, t.path); err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
			continue
		}
		detail := "written"
		if old, err := os.ReadFile(t.path); err == nil {
			if bytes.Equal(old, b) {
				progress(Outcome{ID: id, Status: Done, Detail: "already the same"})
				continue
			}
			if err := settings.Contained(t.root, t.path+settings.BackupSuffix); err != nil {
				progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
				continue
			}
			if err := settings.WriteAtomic(t.path+settings.BackupSuffix, old); err != nil {
				progress(Outcome{ID: id, Status: Failed, Detail: "could not keep the old file: " + err.Error()})
				continue
			}
			detail = "replaced; the old file is kept as " + filepath.Base(t.path) + settings.BackupSuffix
		}
		if err := settings.WriteAtomic(t.path, b); err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: fmt.Sprint(err)})
			continue
		}
		progress(Outcome{ID: id, Status: Done, Detail: detail})
	}
	return nil
}

package restore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/Sebas1705/WinForge/internal/settings"
)

// SettingsStep is step 4: settings sets, editor extensions and the folders the
// person chose to carry. Files that run as code (a shell profile, a Git
// configuration...) are listed with their reason and never ticked; nothing is
// written that is not picked by name.
type SettingsStep struct {
	c *Copy
	e Env
	// Dest is the folder the copy's folders are restored into. Until it is set,
	// folder entries say so and cannot run.
	Dest string
}

// NewSettingsStep lists what the copy holds for this step.
func NewSettingsStep(c *Copy, e Env) *SettingsStep { return &SettingsStep{c: c, e: e} }

// ID implements Step.
func (s *SettingsStep) ID() string { return "settings" }

const folderPrefix = "folder/"

func (s *SettingsStep) setIDs() []string {
	var ids []string
	for _, f := range s.c.Manifest.Sets {
		ids = append(ids, f.ID)
	}
	return ids
}

// Preview implements Step.
func (s *SettingsStep) Preview(ctx context.Context) ([]Entry, error) {
	r, size, err := s.c.Reader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	ids := s.setIDs()
	changes, err := settings.Diff(r, size, ids, s.e.Dirs.Roots)
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	var order []string
	groups := map[string][]settings.Change{}
	for _, ch := range changes {
		if g := groupOf(ch); g != "" {
			if groups[g] == nil {
				order = append(order, g)
			}
			groups[g] = append(groups[g], ch)
			continue
		}
		e := Entry{ID: ch.Set + "/" + ch.File, Title: ch.Set + ": " + ch.File, Detail: ch.State, Done: ch.State == "same"}
		if ch.Code {
			e.Risk = "code"
			e.Detail += ", runs as code"
		} else {
			e.Ticked = !e.Done
		}
		out = append(out, e)
	}
	for _, g := range order {
		out = append(out, groupEntry(g, groups[g]))
	}
	for _, id := range ids {
		list, editor, err := settings.ExtensionIDs(r, size, id)
		if err != nil || len(list) == 0 {
			continue
		}
		e := Entry{
			ID: settings.ExtensionsEntry(id), Title: fmt.Sprintf("%s: %d extensions", id, len(list)),
			Detail: strings.Join(list, ", "), Risk: "code",
		}
		path, ok := s.e.Find(editor)
		switch {
		case !ok:
			e.Blocked = "install " + editor + " first"
		case s.haveAll(ctx, path, list):
			e.Done = true
		}
		out = append(out, e)
	}
	for _, fo := range s.c.Manifest.Folders {
		e := Entry{
			ID: folderPrefix + fo.Name, Title: "folder " + fo.Name,
			Detail: fmt.Sprintf("%d files, %d bytes", fo.Files, fo.Bytes), Ticked: true,
		}
		if st, err := os.Stat(s.Dest); s.Dest == "" || err != nil || !st.IsDir() {
			e.Blocked = "choose a folder to restore into"
		}
		out = append(out, e)
	}
	return out, nil
}

// haveAll asks the editor which extensions it has.
func (s *SettingsStep) haveAll(ctx context.Context, editor string, want []string) bool {
	out, err := s.e.Run(ctx, editor, "--list-extensions")
	if err != nil {
		return false
	}
	have := map[string]bool{}
	for _, l := range strings.Fields(string(out)) {
		have[strings.ToLower(l)] = true
	}
	return !slices.ContainsFunc(want, func(id string) bool { return !have[strings.ToLower(id)] })
}

// envRunner lets settings run an editor, found by Find, never through PATH.
type envRunner struct {
	ctx context.Context
	e   Env
}

func (r envRunner) Run(name string, args ...string) ([]byte, error) {
	path, ok := r.e.Find(name)
	if !ok {
		return nil, errors.New("install " + name + " first")
	}
	return r.e.Run(r.ctx, path, args...)
}

// Apply implements Step. Each entry is restored on its own, so its outcome is
// known and saved before the next one starts.
func (s *SettingsStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	r, size, err := s.c.Reader()
	if err != nil {
		return err
	}
	defer r.Close()
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		progress(Outcome{ID: id, Status: Pending})
		if name, ok := strings.CutPrefix(id, folderPrefix); ok {
			res, err := settings.RestoreFolders(r, size, s.Dest, []string{name})
			switch {
			case err != nil:
				progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
			case len(res.Skipped) > 0:
				progress(Outcome{ID: id, Status: Failed, Detail: fmt.Sprintf("%d files skipped, %d written", len(res.Skipped), res.Written)})
			default:
				progress(Outcome{ID: id, Status: Done, Detail: fmt.Sprintf("%d written, %d already there, %d kept as they were", res.Written, res.Same, res.Kept)})
			}
			continue
		}
		if strings.HasPrefix(id, groupPrefix) {
			progress(s.applyGroup(r, size, id))
			continue
		}
		sel := settings.Selection{Files: map[string]bool{}, Extensions: map[string]bool{}}
		isExt := settings.IsExtensionsEntry(id)
		if isExt {
			sel.Extensions[id] = true
		} else {
			sel.Files[id] = true
		}
		res, err := settings.RestoreSelected(r, size, sel, s.e.Dirs.Roots, envRunner{ctx, s.e})
		switch {
		case err != nil:
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
		case len(res.Skipped) > 0:
			progress(Outcome{ID: id, Status: Failed, Detail: "skipped: changed, not allowed or in the way"})
		case isExt && res.Extensions == 0:
			progress(Outcome{ID: id, Status: Failed, Detail: "no extension was installed"})
		case isExt:
			progress(Outcome{ID: id, Status: Done, Detail: fmt.Sprintf("%d extensions installed", res.Extensions)})
		case res.Unchanged > 0:
			progress(Outcome{ID: id, Status: Done, Detail: "already the same"})
		case res.BackedUp > 0:
			progress(Outcome{ID: id, Status: Done, Detail: "replaced; the old file is kept next to it as " + settings.BackupSuffix})
		case res.Restored > 0:
			progress(Outcome{ID: id, Status: Done, Detail: "written"})
		default:
			progress(Outcome{ID: id, Status: Failed, Detail: "not in the copy"})
		}
	}
	return nil
}

package restore

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
)

// Registry is the user's environment (HKCU\Environment), injected so tests do
// not touch the real one.
type Registry interface {
	Get(name string) (value string, expand, ok bool, err error)
	Set(name, value string, expand bool) error
}

// EnvStep is step 6: the user's environment variables and the folders of PATH.
// A value that differs from this PC's is never written unseen, and PATH entries
// are approved one by one: a folder on PATH is a folder whose programs run by
// name.
type EnvStep struct {
	c   *Copy
	reg Registry
	// Exists says whether a folder is there; os.Stat by default.
	Exists func(path string) bool
}

// NewEnvStep lists the variables of the copy's inventory.
func NewEnvStep(c *Copy, e Env, reg Registry) *EnvStep {
	return &EnvStep{c: c, reg: reg, Exists: func(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }}
}

// ID implements Step.
func (s *EnvStep) ID() string { return "env" }

const (
	varPrefix  = "var/"
	pathPrefix = "path/"
	maxEnvLen  = 32767
)

// protectedVars are the variables whose change redirects how Windows or a shell
// starts programs; a copy never sets them.
var protectedVars = map[string]bool{
	"comspec": true, "pathext": true, "psmodulepath": true, "windir": true, "systemroot": true,
	"systemdrive": true, "programfiles": true, "programdata": true, "userprofile": true,
	"appdata": true, "localappdata": true, "homedrive": true, "homepath": true, "username": true,
}

var pathEntry = regexp.MustCompile(`^([A-Za-z]:[\\/]|\\\\|%[A-Za-z_][A-Za-z0-9_]*%)`)

// validPathEntry says whether one PATH entry is an absolute folder without
// characters that break the list or a command line.
func validPathEntry(s string) bool {
	if s == "" || len(s) > 1024 || !pathEntry.MatchString(s) {
		return false
	}
	return !strings.ContainsAny(s, "\"\r\n\x00;<>|")
}

func validEnvValue(s string) bool {
	return len(s) <= maxEnvLen && !strings.ContainsRune(s, 0)
}

func normPath(s string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(s), `\/`))
}

var percentVar = regexp.MustCompile(`%([A-Za-z_][A-Za-z0-9_]*)%`)

// expandPercent expands %NAME% the way Windows does, leaving unknown names.
func expandPercent(s string) string {
	return percentVar.ReplaceAllStringFunc(s, func(m string) string {
		if v := os.Getenv(m[1 : len(m)-1]); v != "" {
			return v
		}
		return m
	})
}

func splitPath(p string) []string {
	var out []string
	for _, part := range strings.Split(p, ";") {
		if strings.TrimSpace(part) != "" {
			out = append(out, part)
		}
	}
	return out
}

// Preview implements Step.
func (s *EnvStep) Preview(ctx context.Context) ([]Entry, error) {
	out := []Entry{}
	if s.c.Inventory == nil {
		return out, nil
	}
	for _, v := range s.c.Inventory.Env {
		if strings.EqualFold(v.Name, "path") {
			if !v.Secret {
				pe, err := s.pathEntries(v.Value)
				if err != nil {
					return nil, err
				}
				out = append(out, pe...)
			}
			continue
		}
		e := Entry{ID: varPrefix + v.Name, Title: v.Name}
		switch {
		case !ValidEnvName(v.Name):
			e.ID, e.Title, e.Blocked = "refused/"+shorten(v.Name), "refused variable", "refused: invalid name"
		case protectedVars[strings.ToLower(v.Name)]:
			e.Blocked = "refused: Windows sets this variable"
		case v.Secret:
			e.Blocked = "value not in the copy: set it by hand"
		case !validEnvValue(v.Value):
			e.Blocked = "refused: invalid value"
		default:
			cur, _, ok, err := s.reg.Get(v.Name)
			if err != nil {
				return nil, err
			}
			switch {
			case !ok:
				e.Detail, e.Ticked = v.Value, true
			case cur == v.Value:
				e.Detail, e.Done = v.Value, true
			default:
				e.Detail = "this PC: " + cur + " | copy: " + v.Value
				e.Previous = cur
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *EnvStep) pathEntries(copyPath string) ([]Entry, error) {
	cur, _, _, err := s.reg.Get("Path")
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, p := range splitPath(cur) {
		have[normPath(p)] = true
	}
	var out []Entry
	seen := map[string]bool{}
	for _, p := range splitPath(copyPath) {
		p = strings.TrimSpace(p)
		if seen[normPath(p)] {
			continue
		}
		seen[normPath(p)] = true
		e := Entry{ID: pathPrefix + p, Title: "PATH: " + p}
		switch {
		case !validPathEntry(p):
			e.ID, e.Blocked = pathPrefix+"refused/"+shorten(p), "refused: not a plain absolute folder"
		case have[normPath(p)]:
			e.Done = true
		case s.Exists(expandPercent(p)):
			e.Detail = "the folder exists on this PC"
		default:
			e.Detail = "the folder does not exist on this PC yet"
		}
		out = append(out, e)
	}
	return out, nil
}

// Apply implements Step.
func (s *EnvStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	if s.c.Inventory == nil {
		return errors.New("the copy has no inventory")
	}
	vars := map[string]string{}
	expand := map[string]bool{}
	for _, v := range s.c.Inventory.Env {
		if !v.Secret && !strings.EqualFold(v.Name, "path") {
			vars[v.Name] = v.Value
			expand[v.Name] = v.Expand || strings.Contains(v.Value, "%")
		}
	}
	var pathIDs []string
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if strings.HasPrefix(id, pathPrefix) {
			pathIDs = append(pathIDs, id)
			continue
		}
		name, ok := strings.CutPrefix(id, varPrefix)
		value, known := vars[name]
		if !ok || !known || !ValidEnvName(name) || protectedVars[strings.ToLower(name)] || !validEnvValue(value) {
			progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
			continue
		}
		old, _, had, err := s.reg.Get(name)
		if err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
			continue
		}
		prev := ""
		if had {
			prev = old
		}
		// The old value is saved before it is replaced.
		progress(Outcome{ID: id, Status: Pending, Previous: prev})
		if err := s.reg.Set(name, value, expand[name]); err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error(), Previous: prev})
			continue
		}
		progress(Outcome{ID: id, Status: Done, Previous: prev})
	}
	if len(pathIDs) > 0 {
		s.applyPath(pathIDs, progress)
	}
	return nil
}

// applyPath appends the approved entries to the current PATH in one write.
func (s *EnvStep) applyPath(ids []string, progress func(Outcome)) {
	var copyPath string
	for _, v := range s.c.Inventory.Env {
		if strings.EqualFold(v.Name, "path") && !v.Secret {
			copyPath = v.Value
		}
	}
	offered := map[string]bool{}
	for _, p := range splitPath(copyPath) {
		offered[pathPrefix+strings.TrimSpace(p)] = true
	}
	cur, expand, had, err := s.reg.Get("Path")
	if err != nil {
		for _, id := range ids {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error()})
		}
		return
	}
	if !had {
		expand = true
	}
	list := splitPath(cur)
	var added []string
	for _, id := range ids {
		entry := strings.TrimPrefix(id, pathPrefix)
		if !offered[id] || !validPathEntry(entry) {
			progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
			continue
		}
		progress(Outcome{ID: id, Status: Pending, Previous: cur})
		if slices.ContainsFunc(list, func(p string) bool { return normPath(p) == normPath(entry) }) {
			progress(Outcome{ID: id, Status: Done, Detail: "already on PATH"})
			continue
		}
		list = append(list, entry)
		added = append(added, id)
	}
	if len(added) == 0 {
		return
	}
	if err := s.reg.Set("Path", strings.Join(list, ";"), expand || strings.Contains(strings.Join(list, ";"), "%")); err != nil {
		for _, id := range added {
			progress(Outcome{ID: id, Status: Failed, Detail: err.Error(), Previous: cur})
		}
		return
	}
	for _, id := range added {
		progress(Outcome{ID: id, Status: Done, Previous: cur})
	}
}

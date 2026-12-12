package restore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Sebas1705/WinForge/internal/settings"
)

// ReposStep is step 9: clone the repositories of the copy under a folder the
// person chooses. Only what was pushed comes back; the note on each entry says
// what was not. A folder that exists is never touched.
type ReposStep struct {
	c    *Copy
	e    Env
	dest func() string
}

// NewReposStep lists the repositories of the copy's inventory. dest returns the
// folder the person chose, or "".
func NewReposStep(c *Copy, e Env, dest func() string) *ReposStep {
	return &ReposStep{c: c, e: e, dest: dest}
}

// ID implements Step.
func (s *ReposStep) ID() string { return "repos" }

// cloneConfig keeps a clone from running hooks, or from reaching a local file
// or a command through the URL scheme.
var cloneConfig = []string{"-c", "core.hooksPath=NUL", "-c", "protocol.ext.allow=never", "-c", "protocol.file.allow=never"}

func sameRemote(a, b string) bool {
	norm := func(s string) string { return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".git") }
	return norm(a) == norm(b)
}

// Preview implements Step.
func (s *ReposStep) Preview(ctx context.Context) ([]Entry, error) {
	out := []Entry{}
	if s.c.Inventory == nil {
		return out, nil
	}
	dest := s.dest()
	git, haveGit := s.e.Find("git")
	online := s.e.online(ctx)
	for i, r := range s.c.Inventory.Repos {
		e := Entry{ID: "repo/" + r.Path, Title: r.Path, Ticked: true}
		var notes []string
		if r.Dirty > 0 {
			notes = append(notes, fmt.Sprintf("%d changed files", r.Dirty))
		}
		if r.Unpushed > 0 {
			notes = append(notes, fmt.Sprintf("%d unpushed commits", r.Unpushed))
		}
		if r.Stashes > 0 {
			notes = append(notes, fmt.Sprintf("%d stashes", r.Stashes))
		}
		if len(notes) > 0 {
			e.Detail = strings.Join(notes, ", ") + ": not in the clone"
		}
		rel, okPath := SafeRelPath(r.Path)
		remote, okRemote := SafeRemote(r.Remote)
		switch {
		case !okPath:
			e.ID, e.Title, e.Ticked = "repo/refused-"+strconv.Itoa(i+1), "refused: "+shorten(r.Path), false
			e.Blocked = "refused: invalid folder name"
		case r.Remote == "":
			e.Ticked, e.Blocked = false, "no remote: its work only existed on the old PC"
		case !okRemote:
			e.Ticked, e.Blocked = false, "refused: the remote is not a plain https or ssh address"
		case dest == "":
			e.Blocked = "choose a folder"
		case !haveGit:
			e.Blocked = "install git first"
		default:
			target := filepath.Join(dest, filepath.FromSlash(rel))
			if _, err := os.Lstat(target); err == nil {
				if cur, err := s.e.Run(ctx, git, "-C", target, "remote", "get-url", "origin"); err == nil && sameRemote(string(cur), remote) {
					e.Done = true
				} else {
					e.Blocked = "a folder with this name exists"
				}
			} else if !online {
				e.Blocked = "no network"
			}
		}
		if e.Done || e.Blocked != "" {
			e.Ticked = false
		}
		out = append(out, e)
	}
	return out, nil
}

// Apply implements Step. One failing clone does not stop the next.
func (s *ReposStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	dest := s.dest()
	git, haveGit := s.e.Find("git")
	if dest == "" || !haveGit {
		return fmt.Errorf("choose a folder and install git first")
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var found bool
		for _, r := range s.c.Inventory.Repos {
			if "repo/"+r.Path != id {
				continue
			}
			found = true
			rel, okPath := SafeRelPath(r.Path)
			remote, okRemote := SafeRemote(r.Remote)
			target := filepath.Join(dest, filepath.FromSlash(rel))
			if !okPath || !okRemote || settings.Contained(dest, target) != nil {
				progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
				break
			}
			if _, err := os.Lstat(target); err == nil {
				progress(Outcome{ID: id, Status: Failed, Detail: "a folder with this name exists"})
				break
			}
			progress(Outcome{ID: id, Status: Pending})
			args := append(append([]string{}, cloneConfig...), "clone", "--", remote, target)
			if _, err := s.e.Run(ctx, git, args...); err != nil {
				progress(Outcome{ID: id, Status: Failed, Detail: errLine(err)})
				break
			}
			progress(Outcome{ID: id, Status: Done})
			break
		}
		if !found {
			progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
		}
	}
	return nil
}

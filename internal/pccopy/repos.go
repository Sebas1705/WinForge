package pccopy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Sebas1705/WinForge/internal/gitsafe"
)

// skippedFolders hold checkouts that belong to another one.
var skippedFolders = []string{"node_modules", ".worktrees", ".claude"}

func collectRepos(ctx context.Context, s Sources, inv *Inventory) {
	root := filepath.Clean(s.RepoRoot)
	var found []string
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			inv.gap("repos", err)
			return
		}
		if slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == ".git" }) {
			found = append(found, dir)
			return
		}
		if depth == repoDepth {
			return
		}
		for _, e := range entries {
			// IsDir is false for links and junctions, so the walk stays under root.
			if e.IsDir() && !slices.Contains(skippedFolders, e.Name()) {
				walk(filepath.Join(dir, e.Name()), depth+1)
			}
		}
	}
	walk(root, 0)

	noGit := false
	for _, dir := range found {
		path, err := filepath.Rel(root, dir)
		if err != nil {
			path = dir
		}
		repo := Repo{Path: filepath.ToSlash(path)}
		if !noGit {
			if err := s.readRepo(ctx, dir, &repo); errors.Is(err, exec.ErrNotFound) {
				noGit = true
				inv.gap("git", err)
			} else if err != nil {
				inv.gap("git", fmt.Errorf("%s: %w", repo.Path, err))
			}
		}
		inv.Repos = append(inv.Repos, repo)
	}
}

// readRepo fills in a repository. Nothing it runs writes to the repository or
// starts a program its configuration names.
func (s Sources) readRepo(ctx context.Context, dir string, repo *Repo) error {
	git := func(args ...string) (string, error) {
		out, err := s.command(ctx, "git", gitsafe.Args(dir, args...)...)
		return strings.TrimSpace(string(out)), err
	}
	lines := func(out string) []string {
		if out == "" {
			return nil
		}
		return strings.Split(out, "\n")
	}

	remotes, err := git("remote")
	if err != nil {
		return err
	}
	if names := lines(remotes); len(names) > 0 {
		name := strings.TrimSpace(names[0])
		if slices.ContainsFunc(names, func(n string) bool { return strings.TrimSpace(n) == "origin" }) {
			name = "origin"
		}
		url, err := git("remote", "get-url", name)
		if err != nil {
			return err
		}
		repo.Remote = CleanRemote(url)
	}
	// Fails on a detached HEAD, which has no branch to report.
	repo.Branch, _ = git("symbolic-ref", "--quiet", "--short", "HEAD")

	// Fails when there is no such setting, which is the usual case.
	filters, _ := git("config", "--local", "--includes", "--name-only", "--get-regexp", gitsafe.FilterPattern)
	status, err := git(append(gitsafe.DisableFilters(lines(filters)), "status", "--porcelain", "--ignore-submodules=dirty")...)
	if err != nil {
		return err
	}
	repo.Dirty = len(lines(status))

	count := []string{"rev-list", "--count", "--branches"}
	if repo.Branch == "" {
		count = append(count, "HEAD") // commits on no branch
	}
	unpushed, err := git(append(count, "--not", "--remotes")...)
	if err != nil {
		return err
	}
	if repo.Unpushed, err = strconv.Atoi(unpushed); err != nil {
		return err
	}

	// "stash list" is a log, which a repository can configure to run a program.
	stash, err := git("for-each-ref", "--count=1", "refs/stash")
	if err != nil || stash == "" {
		return err
	}
	stashes, err := git("rev-list", "--walk-reflogs", "--count", "refs/stash")
	if err != nil {
		return err
	}
	repo.Stashes, err = strconv.Atoi(stashes)
	return err
}

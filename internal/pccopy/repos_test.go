package pccopy

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// isolatedGit runs the real git against folders of the test only: neither the
// global nor the system configuration of this PC is read.
func isolatedGit(t *testing.T) func(context.Context, string, ...string) ([]byte, error) {
	t.Helper()
	exe, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	empty := filepath.Join(t.TempDir(), "gitconfig")
	writeFixture(t, filepath.Dir(empty), "gitconfig", "[user]\nname = Example\nemail = example@example.com\n[init]\ndefaultBranch = main\n")
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name != "git" {
			return nil, exec.ErrNotFound
		}
		return exec.CommandContext(ctx, exe, args...).Output()
	}
}

func TestRepositoriesReportWorkThatIsOnlyHere(t *testing.T) {
	run := isolatedGit(t)
	git := func(dir string, args ...string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := run(context.Background(), "git", append([]string{"-C", dir}, args...)...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	root := t.TempDir()
	server := filepath.Join(t.TempDir(), "server.git")
	git(server, "init", "--bare")

	published := filepath.Join(root, "Proyectos año", "my published")
	git(published, "init")
	writeFixture(t, published, "a.txt", "one")
	git(published, "add", "a.txt")
	git(published, "commit", "-m", "one")
	git(published, "remote", "add", "origin", filepath.ToSlash(server))
	git(published, "push", "origin", "main")

	busy := filepath.Join(root, "busy")
	git(busy, "init")
	writeFixture(t, busy, "a.txt", "one")
	git(busy, "add", "a.txt")
	git(busy, "commit", "-m", "one")
	writeFixture(t, busy, "a.txt", "two")
	git(busy, "stash")
	git(busy, "checkout", "-b", "side")
	writeFixture(t, busy, "b.txt", "new")

	git(filepath.Join(root, "empty"), "init")
	git(filepath.Join(root, "node_modules", "dependency"), "init")
	git(filepath.Join(root, "one", "two", "three", "too-deep"), "init")

	inv := Collect(context.Background(), Sources{Run: run, RepoRoot: root}, nil)
	var got []Repo
	for _, repo := range inv.Repos {
		got = append(got, repo)
	}
	want := []Repo{
		{Path: "Proyectos año/my published", Remote: filepath.ToSlash(server), Branch: "main"},
		{Path: "busy", Branch: "side", Dirty: 1, Unpushed: 1, Stashes: 1},
		{Path: "empty", Branch: "main"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("repos = %+v\nwant %+v", got, want)
	}
	for _, g := range inv.Gaps {
		if g.Source == "git" || strings.HasPrefix(g.Source, "git ") {
			t.Errorf("gap: %+v", g)
		}
	}
}

func TestMissingGitIsReportedOnce(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "a/.git/HEAD", "ref: refs/heads/main")
	writeFixture(t, root, "b/.git/HEAD", "ref: refs/heads/main")
	run := func(context.Context, string, ...string) ([]byte, error) { return nil, exec.ErrNotFound }
	inv := Collect(context.Background(), Sources{Run: run, RepoRoot: root}, nil)
	got := gapSources(inv.Gaps)
	if i := slices.Index(got, "git"); i < 0 || slices.Contains(got[i+1:], "git") {
		t.Errorf("want one git gap in %v", got)
	}
	if len(inv.Repos) != 2 {
		t.Errorf("repos = %+v", inv.Repos)
	}
}

func TestAnUnreadableRepoRootIsReported(t *testing.T) {
	s := Sources{Run: fakeTools(nil), RepoRoot: filepath.Join(t.TempDir(), "absent")}
	if !slices.Contains(gapSources(Collect(context.Background(), s, nil).Gaps), "repos") {
		t.Error("no repos gap")
	}
}

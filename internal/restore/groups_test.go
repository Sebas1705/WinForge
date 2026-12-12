package restore

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/settings"
)

func TestAgentFoldersAreOneEntryEachAndRestoreWhole(t *testing.T) {
	src, dst := testRoots(t), testRoots(t)
	for f, s := range map[string]string{
		".claude/CLAUDE.md": "rules", ".claude/skills/a/SKILL.md": "a", ".claude/skills/a/ref.md": "r",
		".claude/skills/b/SKILL.md": "b", ".claude/hooks/h.py": "h",
	} {
		put(t, filepath.Join(src["home"], f), s)
	}
	put(t, filepath.Join(dst["home"], ".claude/skills/a/SKILL.md"), "old")
	c := openOptions(t, settings.Options{IDs: []string{"claude"}, Roots: src})
	m := &fakeMachine{}
	step := NewSettingsStep(c, Env{Run: m.run, Find: m.env().Find, Dirs: Dirs{Roots: dst}})

	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range entries {
		ids = append(ids, e.ID)
		if e.Ticked || e.Risk != "code" {
			t.Errorf("%s: ticked %v, risk %q", e.ID, e.Ticked, e.Risk)
		}
	}
	slices.Sort(ids)
	skills := "group:claude/home/.claude/skills"
	if want := []string{"claude/home/.claude/CLAUDE.md", "group:claude/home/.claude/hooks", skills}; !slices.Equal(ids, want) {
		t.Fatalf("entries: %v", ids)
	}
	e := byID(entries)[skills]
	if !strings.Contains(e.Detail, "2 new, 1 changed, 0 same") || !strings.HasSuffix(e.Detail, ": a, b") {
		t.Errorf("detail: %s", e.Detail)
	}

	var last Outcome
	if err := step.Apply(context.Background(), []string{skills}, func(o Outcome) { last = o }); err != nil {
		t.Fatal(err)
	}
	if last.Status != Done || !strings.HasPrefix(last.Detail, "3 written, 1 replaced") {
		t.Errorf("outcome: %+v", last)
	}
	for f, want := range map[string]string{"a/SKILL.md": "a", "a/SKILL.md" + settings.BackupSuffix: "old", "b/SKILL.md": "b"} {
		if got, _ := os.ReadFile(filepath.Join(dst["home"], ".claude/skills", f)); string(got) != want {
			t.Errorf("%s: %q", f, got)
		}
	}
	if _, err := os.Stat(filepath.Join(dst["home"], ".claude/hooks/h.py")); err == nil {
		t.Error("a folder that was not picked was written")
	}
	entries, _ = step.Preview(context.Background())
	if !byID(entries)[skills].Done {
		t.Error("a restored folder is not marked done")
	}
}

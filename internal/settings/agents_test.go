package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// collected lists what a set takes from a fake home and AppData, as paths relative to them.
func collected(t *testing.T, id string, files ...string) []string {
	t.Helper()
	root := t.TempDir()
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := Roots{RootHome: root, RootAppData: root, RootLocalAppData: root, RootDocuments: root}
	var got []string
	for _, abs := range Files([]string{id}, r) {
		rel, _ := filepath.Rel(root, abs)
		got = append(got, filepath.ToSlash(rel))
	}
	slices.Sort(got)
	return got
}

func TestAgentSetsNeverTakeLoginsHistoryOrSecrets(t *testing.T) {
	got := collected(t, "claude",
		".claude/CLAUDE.md", ".claude/settings.json", ".claude/.credentials.json", ".claude/history.jsonl", ".claude.json",
		".claude/skills/a/SKILL.md", ".claude/skills/a/.env", ".claude/skills/a/key.pem", ".claude/hooks/h.py", ".claude/hooks/h.pyc",
		".claude/projects/C--x/memory/MEMORY.md", ".claude/projects/C--x/session.jsonl", ".claude/sessions/s.json")
	want := []string{".claude/CLAUDE.md", ".claude/hooks/h.py", ".claude/projects/C--x/memory/MEMORY.md", ".claude/settings.json", ".claude/skills/a/SKILL.md"}
	if !slices.Equal(got, want) {
		t.Errorf("claude: %v", got)
	}
	got = collected(t, "codex", ".codex/config.toml", ".codex/AGENTS.md", ".codex/auth.json", ".codex/sessions/s.json", ".codex/skills/s/auth.json", ".codex/skills/s/SKILL.md")
	if want = []string{".codex/AGENTS.md", ".codex/config.toml", ".codex/skills/s/SKILL.md"}; !slices.Equal(got, want) {
		t.Errorf("codex: %v", got)
	}
}

func TestAgentAndThemeFilesAreCodeAndRestorable(t *testing.T) {
	for set, rel := range map[string]string{
		"claude": ".claude/settings.json", "codex": ".codex/config.toml", "agentskills": ".agents/skills/x/SKILL.md", "ohmyposh": ".config/oh-my-posh/me.omp.json",
	} {
		if !RunsCode(set, rel) {
			t.Errorf("%s must not be restored unless picked", set)
		}
		if _, ok := resolve(*find(set), Roots{RootHome: t.TempDir()}, RootHome, rel); !ok {
			t.Errorf("%s: %s cannot be restored", set, rel)
		}
	}
	if _, ok := resolve(*find("claude"), Roots{RootHome: t.TempDir()}, RootHome, ".claude/.credentials.json"); ok {
		t.Error("a restore could write the credentials file")
	}
	got := collected(t, "ohmyposh", ".config/oh-my-posh/me.omp.json", ".config/oh-my-posh/me.omp.json.bak")
	if want := []string{".config/oh-my-posh/me.omp.json"}; !slices.Equal(got, want) {
		t.Errorf("ohmyposh: %v", got)
	}
}

func TestIDESetsTakeTheNewestVersionWithoutItsState(t *testing.T) {
	var files []string
	for _, v := range []string{"AndroidStudio2026.1.3", "AndroidStudio2026.1.4", "AndroidStudio2026.2.1", "AndroidStudioPreview2025.3"} {
		files = append(files, "Google/"+v+"/options/editor-font.xml")
	}
	for _, f := range []string{"recentProjects.xml", "googleLoginApplicationSettings.xml", "trusted-paths.xml", "jdk.table.xml", "other.xml", "ManagedVirtualDeviceCatalogService.xml"} {
		files = append(files, "Google/AndroidStudio2026.2.1/options/"+f)
	}
	// Newer folders that hold only state, or nothing, do not hide the version in use.
	files = append(files, "Google/AndroidStudio2026.2.2/options/other.xml", "Google/AndroidStudio2026.2.3/port")
	got := collected(t, "androidstudio", files...)
	want := []string{"Google/AndroidStudio2026.2.1/options/editor-font.xml", "Google/AndroidStudioPreview2025.3/options/editor-font.xml"}
	if !slices.Equal(got, want) {
		t.Errorf("androidstudio: %v", got)
	}
	got = collected(t, "jetbrains", "JetBrains/IntelliJIdea2025.3/options/ui.lnf.xml", "JetBrains/IntelliJIdea2026.1/options/ui.lnf.xml", "JetBrains/GoLand2025.1/options/ui.lnf.xml")
	if strings.Join(got, " ") != "JetBrains/GoLand2025.1/options/ui.lnf.xml JetBrains/IntelliJIdea2026.1/options/ui.lnf.xml" {
		t.Errorf("jetbrains: %v", got)
	}
}

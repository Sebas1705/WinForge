package settings

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOversizedSettingsAreOfferedAndReported(t *testing.T) {
	home := t.TempDir()
	roots := Roots{RootHome: home, RootLocalAppData: home}
	for _, name := range []string{".gitconfig", "nvim/init.lua"} {
		target := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(target, maxFile+1); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"git", "vim"} {
		if !slices.Contains(Detect(roots, nil), Found{ID: id}) {
			t.Errorf("%s was not offered with zero readable files", id)
		}
	}

	var out bytes.Buffer
	m, err := Backup(&out, []string{"git", "vim"}, roots, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"git/home/.gitconfig", "vim/localappdata/nvim/init.lua"}
	if !slices.Equal(m.Unread, want) {
		t.Fatalf("unread: %v, want %v", m.Unread, want)
	}
}

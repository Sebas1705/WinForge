//go:build unix

package settings

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestInaccessibleSettingsAreOfferedAndReported(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{".config/git", "nvim"} {
		dir := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(dir, 0o700); err != nil {
				t.Error(err)
			}
		})
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(filepath.Join(home, ".config", "git", "config")); !errors.Is(err, fs.ErrPermission) {
		t.Skip("the current user can access directories without permission bits")
	}

	ids := []string{"git", "vim"}
	roots := Roots{RootHome: home, RootLocalAppData: home}
	for _, id := range ids {
		if !slices.Contains(Detect(roots, nil), Found{ID: id}) {
			t.Errorf("%s was not offered with zero readable files", id)
		}
	}

	var out bytes.Buffer
	m, err := Backup(&out, ids, roots, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"git/home/.config/git/config", "git/home/.config/git/ignore", "vim/localappdata/nvim"}
	if !slices.Equal(m.Unread, want) {
		t.Fatalf("unread: %v, want %v", m.Unread, want)
	}
}

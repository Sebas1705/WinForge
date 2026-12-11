package settings

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestWriteNamesTheSettingsItCouldNotRead(t *testing.T) {
	home, out := t.TempDir(), t.TempDir()
	for _, name := range []string{".gitconfig", ".gitignore_global"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	readFile = func(path string) ([]byte, error) {
		if filepath.Base(path) == ".gitconfig" {
			return nil, errors.New("in use")
		}
		return os.ReadFile(path)
	}
	defer func() { readFile = os.ReadFile }()

	roots := Roots{RootHome: home}
	m, err := Write(filepath.Join(out, "copy.zip"), Options{IDs: []string{"git"}, Roots: roots, Extra: map[string][]byte{"inventory.json": []byte("{}")}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Unread, []string{"git/home/.gitconfig"}) {
		t.Fatalf("unread: %v", m.Unread)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 1 || entries[0].Name() != "copy.zip" {
		t.Fatalf("left behind: %v %v", entries, err)
	}
	if got := Files([]string{"git", "unknown"}, roots); len(got) == 0 {
		t.Fatal("no files listed")
	}
}

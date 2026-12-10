package pccopy_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

func TestSuspectsNamesTheFileNeverTheValue(t *testing.T) {
	root := t.TempDir()
	// Built at run time so that no scanner reads it as a real token.
	token := "ghp_" + strings.Repeat("a", 36)
	byContent := filepath.Join(root, "Mis notas", "configuración.txt")
	write(t, byContent, "token: "+token)
	want := []string{byContent}
	for _, name := range []string{".env", "server.PEM", "cert.pfx", "id_rsa", "id_ed25519"} {
		path := filepath.Join(root, name)
		write(t, path, "nothing to see")
		want = append(want, path)
	}
	write(t, filepath.Join(root, "readme.md"), "an ordinary file")
	write(t, filepath.Join(root, "id_rsa.pub"), "ssh-rsa AAAA")
	write(t, filepath.Join(root, "huge.log"), strings.Repeat(" ", 1<<20)+token)
	single := filepath.Join(t.TempDir(), "profile.ps1")
	write(t, single, "$u = 'https://user:hunter2@example.com'")
	want = append(want, single)
	slices.Sort(want)

	// A root given twice, and one that is not there, change nothing.
	got := pccopy.Suspects([]string{root, single, root, filepath.Join(root, "missing")})

	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, line := range got {
		if strings.Contains(line, token) || strings.Contains(line, "hunter2") {
			t.Fatalf("a value was reported: %q", line)
		}
	}
}

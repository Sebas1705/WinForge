package settings_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Sebas1705/WinForge/internal/settings"
)

// linkDir makes a junction, which needs no privilege.
func linkDir(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("cannot make a junction here: %v: %s", err, out)
	}
}

func TestRestoreDoesNotFollowAJunction(t *testing.T) {
	src := roots(t)
	write(t, filepath.Join(src["appdata"], "Code", "User", "snippets", "go.json"), "{}")
	var buf bytes.Buffer
	if _, err := settings.Backup(&buf, []string{"vscode"}, src, nil); err != nil {
		t.Fatal(err)
	}
	dst, outside := roots(t), t.TempDir()
	user := filepath.Join(dst["appdata"], "Code", "User")
	if err := os.MkdirAll(user, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir(t, filepath.Join(user, "snippets"), outside)
	res, err := settings.Restore(bytes.NewReader(buf.Bytes()), int64(buf.Len()), []string{"vscode"}, dst, nil)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 || res.Restored != 0 || len(res.Skipped) != 1 {
		t.Errorf("outside = %v, result = %+v", left, res)
	}
}

func TestRestoringFoldersDoesNotFollowAJunction(t *testing.T) {
	src := filepath.Join(t.TempDir(), "notes")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := settings.Create(&buf, settings.Options{Folders: []string{src}}); err != nil {
		t.Fatal(err)
	}
	dest, outside := t.TempDir(), t.TempDir()
	linkDir(t, filepath.Join(dest, "notes"), outside)
	res, err := settings.RestoreFolders(bytes.NewReader(buf.Bytes()), int64(buf.Len()), dest, []string{"notes"})
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 || res.Written != 0 || len(res.Skipped) != 1 {
		t.Errorf("outside = %v, result = %+v", left, res)
	}
}

func TestRestoreSelectedDoesNotFollowAJunction(t *testing.T) {
	src := roots(t)
	write(t, filepath.Join(src["appdata"], "Code", "User", "snippets", "go.json"), "{}")
	var buf bytes.Buffer
	if _, err := settings.Backup(&buf, []string{"vscode"}, src, nil); err != nil {
		t.Fatal(err)
	}
	dst, outside := roots(t), t.TempDir()
	user := filepath.Join(dst["appdata"], "Code", "User")
	if err := os.MkdirAll(user, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir(t, filepath.Join(user, "snippets"), outside)
	sel := settings.Selection{Files: map[string]bool{"vscode/appdata/Code/User/snippets/go.json": true}}
	res, err := settings.RestoreSelected(bytes.NewReader(buf.Bytes()), int64(buf.Len()), sel, dst, nil)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 || res.Restored != 0 || len(res.Skipped) != 1 {
		t.Errorf("outside = %v, result = %+v", left, res)
	}
}

package settings

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// junction needs no privilege, unlike a symlink.
func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("cannot make a junction here: %v: %s", err, out)
	}
}

func TestContainedRefusesAJunction(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	junction(t, filepath.Join(root, "a"), outside)
	if Contained(root, filepath.Join(root, "a", "f")) == nil {
		t.Error("a path through a junction was accepted")
	}
}

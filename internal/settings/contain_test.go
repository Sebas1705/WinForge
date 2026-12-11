package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestContainedRefusesALinkOnTheWay(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Contained(root, filepath.Join(root, "b", "f")); err != nil {
		t.Errorf("a plain path was refused: %v", err)
	}
	for _, bad := range []string{filepath.Join(root, "..", "x"), outside, root} {
		if Contained(root, bad) == nil {
			t.Errorf("%q is not below the root and was accepted", bad)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "a")); err != nil {
		t.Skipf("cannot make a symlink here: %v", err)
	}
	if Contained(root, filepath.Join(root, "a", "f")) == nil {
		t.Error("a path through a link was accepted")
	}
}

func TestContainedIsExportedForRestoreSteps(t *testing.T) {
	root := t.TempDir()
	if err := Contained(root, filepath.Join(root, "a", "f")); err != nil {
		t.Errorf("a plain path below the root was refused: %v", err)
	}
	if Contained(root, filepath.Join(root, "..", "x")) == nil {
		t.Error("a path outside the root was accepted")
	}
}

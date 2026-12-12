package restore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateSurvivesRestartAndIgnoresAnotherCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "restore.json")
	s, err := LoadState(path, "aaa")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Set(path, "env/PATH", Item{Status: Done, Previous: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(path, "repos/x", Item{Status: Failed, Detail: "no network"}); err != nil {
		t.Fatal(err)
	}
	again, _ := LoadState(path, "aaa")
	if got := again.Get("env/PATH"); got.Status != Done || got.Previous != "old" || got.At.IsZero() {
		t.Errorf("reloaded item: %+v", got)
	}
	if again.Get("repos/x").Status != Failed || again.Get("nothing").Status != Pending {
		t.Error("reloaded state is wrong")
	}
	other, _ := LoadState(path, "bbb")
	if len(other.Items) != 0 || other.Copy != "bbb" {
		t.Errorf("progress leaked to another copy: %+v", other)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestADamagedStateFileIsEmptyNotAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restore.json")
	for _, content := range []string{`{"copy":"aaa","items":{"x":`, ``, `null`, `{"copy":"aaa"}`} {
		os.WriteFile(path, []byte(content), 0o644)
		s, err := LoadState(path, "aaa")
		if err != nil || s.Items == nil || len(s.Items) != 0 {
			t.Errorf("%q: %+v %v", content, s, err)
		}
	}
}

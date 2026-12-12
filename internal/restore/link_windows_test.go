package restore

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// linkDir makes a junction, which needs no privilege.
func linkDir(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("cannot make a junction here: %v: %s", err, out)
	}
}

func TestWinforgeDoesNotFollowAJunction(t *testing.T) {
	env, _, profiles := ownEnv(t)
	outside := t.TempDir()
	os.MkdirAll(profiles, 0o755)
	linkDir(t, filepath.Join(profiles, "hub"), outside)
	c := openWith(t, nil, map[string][]byte{"winforge/hub/apps.json": []byte(`[]`)})
	step := NewWinforgeStep(c, env, testCatalog(t))
	var o Outcome
	step.Apply(context.Background(), []string{"winforge/hub/apps.json"}, func(x Outcome) { o = x })
	if o.Status != Failed {
		t.Errorf("outcome = %+v", o)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("a file was written through the junction: %v", left)
	}
}

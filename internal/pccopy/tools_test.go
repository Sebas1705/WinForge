package pccopy

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func fakeTools(replies map[string]string) func(context.Context, string, ...string) ([]byte, error) {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		key := name
		if name == "go" && len(args) > 0 {
			key = "go " + filepath.Base(args[len(args)-1])
		}
		if out, ok := replies[key]; ok {
			return []byte(out), nil
		}
		return nil, exec.ErrNotFound
	}
}

func TestGlobalNpmPackagesCarryTheirVersion(t *testing.T) {
	run := fakeTools(map[string]string{"npm": `{"dependencies":{"npm":{"version":"11.0.0"},"corepack":{"version":"0.30.0"},"typescript":{"version":"5.9.0"},"@example/cli":{"version":"1.2.3"}}}`})
	inv := Collect(context.Background(), Sources{Run: run}, nil)
	want := []string{"@example/cli@1.2.3", "typescript@5.9.0"}
	if !reflect.DeepEqual(inv.Npm, want) {
		t.Errorf("npm = %v, want %v", inv.Npm, want)
	}
}

func TestNpmProblemsKeepWhatWasListed(t *testing.T) {
	run := func(_ context.Context, name string, _ ...string) ([]byte, error) {
		if name != "npm" {
			return nil, exec.ErrNotFound
		}
		return []byte(`{"dependencies":{"typescript":{"version":"5.9.0"}}}`), errors.New("exit status 1")
	}
	inv := Collect(context.Background(), Sources{Run: run}, nil)
	if !reflect.DeepEqual(inv.Npm, []string{"typescript@5.9.0"}) {
		t.Errorf("npm = %v", inv.Npm)
	}
	if !slices.Contains(gapSources(inv.Gaps), "npm") {
		t.Errorf("no npm gap: %+v", inv.Gaps)
	}
}

func TestGoToolsKeepTheirModuleVersion(t *testing.T) {
	bin := t.TempDir()
	writeFixture(t, bin, "tool.exe", "")
	writeFixture(t, bin, "local.exe", "")
	writeFixture(t, bin, "notes.txt", "")
	run := fakeTools(map[string]string{
		"go tool.exe":  "tool.exe: go1.26\n\tpath\texample.com/tool/cmd/tool\n\tmod\texample.com/tool\tv1.4.0\th1:x=\n\tdep\texample.com/other\tv0.1.0\th1:y=\n",
		"go local.exe": "local.exe: go1.26\n\tpath\texample.com/local\n\tmod\texample.com/local\t(devel)\t\n",
	})
	inv := Collect(context.Background(), Sources{Run: run, GoBin: bin}, nil)
	want := []GoTool{{Path: "example.com/tool/cmd/tool", Version: "v1.4.0"}}
	if !reflect.DeepEqual(inv.Go, want) {
		t.Errorf("go = %+v, want %+v", inv.Go, want)
	}
	if !slices.Contains(gapSources(inv.Gaps), "go") {
		t.Errorf("no go gap: %+v", inv.Gaps)
	}
}

func TestNoGoBinaryFolderIsNotAGap(t *testing.T) {
	inv := Collect(context.Background(), Sources{Run: fakeTools(nil), GoBin: filepath.Join(t.TempDir(), "absent")}, nil)
	if slices.Contains(gapSources(inv.Gaps), "go") {
		t.Errorf("gaps = %+v", inv.Gaps)
	}
}

func TestOllamaModelNames(t *testing.T) {
	run := fakeTools(map[string]string{"ollama": "NAME            ID      SIZE    MODIFIED\nzeta:7b         abc     4 GB    2 days ago\nalpha:latest    def     2 GB    3 weeks ago\n\n"})
	inv := Collect(context.Background(), Sources{Run: run}, nil)
	want := []string{"alpha:latest", "zeta:7b"}
	if !reflect.DeepEqual(inv.Ollama, want) {
		t.Errorf("ollama = %v, want %v", inv.Ollama, want)
	}
}

func TestAHangingToolEndsWithAGap(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	run := func(context.Context, string, ...string) ([]byte, error) {
		<-release // ignores its context on purpose
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	done := make(chan Inventory)
	go func() { done <- Collect(ctx, Sources{Run: run}, nil) }()
	select {
	case inv := <-done:
		got := gapSources(inv.Gaps)
		for _, source := range []string{"winget", "npm", "ollama"} {
			if !slices.Contains(got, source) {
				t.Errorf("no %q gap in %v", source, got)
			}
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a hanging tool held up the copy")
	}
}

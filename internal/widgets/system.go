package widgets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ErrNoGit means git is not installed.
var ErrNoGit = errors.New("git is not available")

// ErrNoTool means the program a card reads with is not installed.
var ErrNoTool = errors.New("the tool is not installed")

// SystemSources reads this PC.
func SystemSources() Sources {
	claude := ""
	if home, err := os.UserHomeDir(); err == nil {
		claude = filepath.Join(home, ".claude", "projects")
	}
	return Sources{Volumes: volumes, Git: runGit, Now: time.Now, Run: runTool, Get: getLocal, ClaudeDir: claude, Host: host}
}

func host() string {
	name, _ := os.Hostname()
	return name
}

func runTool(ctx context.Context, tool string, args ...string) (string, error) {
	exe, err := exec.LookPath(tool)
	if err != nil {
		return "", ErrNoTool
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	hide(cmd)
	out, err := cmd.Output()
	return string(out), err
}

func getLocal(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", url, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 8<<20))
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	exe, err := exec.LookPath("git")
	if err != nil {
		return "", ErrNoGit
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	// Looking must not write: no index refresh, and no repository hook through fsmonitor.
	cmd := exec.CommandContext(ctx, exe, append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-C", dir}, args...)...)
	hide(cmd)
	out, err := cmd.Output()
	return string(out), err
}

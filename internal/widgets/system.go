package widgets

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// ErrNoGit means git is not installed.
var ErrNoGit = errors.New("git is not available")

// SystemSources reads this PC.
func SystemSources() Sources {
	return Sources{Volumes: volumes, Git: runGit, Now: time.Now}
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

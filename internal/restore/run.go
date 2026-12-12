package restore

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// ErrNeedsAdmin is returned by a step that cannot run without administrator
// rights; the screen offers to restart WinForge as administrator, and the saved
// progress makes the wizard continue where it was.
var ErrNeedsAdmin = errors.New("this step needs administrator rights")

// errLine is the first useful line of why a command failed: what it wrote to
// standard error when there is any, else the error itself.
func errLine(err error) string {
	var ee *exec.ExitError
	text := err.Error()
	if errors.As(err, &ee) && strings.TrimSpace(string(ee.Stderr)) != "" {
		text = string(ee.Stderr)
	}
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return shorten(l)
		}
	}
	return "failed"
}

// exitCode returns the exit status carried by err, or -1.
func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

// online says whether the network is there; unknown counts as there.
func (e Env) online(ctx context.Context) bool { return e.Network == nil || e.Network(ctx) }

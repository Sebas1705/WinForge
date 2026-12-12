package restore

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/settings"
	"github.com/Sebas1705/WinForge/internal/system"
)

// SystemEnv is this PC: real folders, real commands. Profiles is filled in by
// the caller, which knows where the person keeps their profiles.
func SystemEnv() Env {
	local := os.Getenv("LOCALAPPDATA")
	e := Env{
		Run:  runProgram,
		Find: nil,
		Dirs: Dirs{
			Roots: settings.DefaultRoots(),
			Tools: ToolDirs{ProgramFiles: os.Getenv("ProgramFiles"), LocalAppData: local, SystemRoot: os.Getenv("SystemRoot")},
		},
		Network:  online,
		Elevated: system.IsElevated,
	}
	e.Find = e.Dirs.Tools.Locate
	if cfg, err := os.UserConfigDir(); err == nil {
		e.Dirs.Config = filepath.Join(cfg, "WinForge")
	}
	if dir, err := localrecipes.DefaultDir(); err == nil {
		e.Dirs.Recipes = dir
	}
	if home, err := os.UserHomeDir(); err == nil {
		e.Dirs.GoBin = filepath.Join(home, "go", "bin")
	}
	return e
}

// runProgram starts exe with args, without a shell and without a console
// window, and returns its standard output. A failure carries standard error.
func runProgram(ctx context.Context, exe string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	hide(cmd)
	// A child that outlives a cancelled tool keeps the pipe open; do not wait for it.
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	return cmd.Output()
}

// online says whether the name of a code host resolves: winget, npm, Go and git
// all need to reach one.
func online(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, "github.com")
	return err == nil && len(addrs) > 0
}

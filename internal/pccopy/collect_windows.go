//go:build windows

package pccopy

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/Sebas1705/WinForge/internal/privacy"
	"github.com/Sebas1705/WinForge/internal/system"
	"github.com/Sebas1705/WinForge/internal/winfeatures"
)

// createNoWindow keeps console tools from flashing a window over the app.
const createNoWindow = 0x08000000

// SystemSources reads this PC. repoRoot is the folder the person keeps their repositories in.
func SystemSources(repoRoot string) Sources {
	s := Sources{
		Run:       runTool,
		Env:       userEnvironment,
		Programs:  installedPrograms,
		Features:  winfeatures.NewSystem().OptionalFeatures,
		Registry:  privacy.NewSystem().Get,
		SteamDirs: steamDirs(),
		RepoRoot:  repoRoot,
	}
	if home, err := os.UserHomeDir(); err == nil {
		s.GoBin = filepath.Join(home, "go", "bin")
	}
	return s
}

func runTool(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	// A child that outlives a cancelled tool keeps the pipe open; do not wait for it.
	cmd.WaitDelay = 2 * time.Second
	return cmd.Output()
}

// userEnvironment is the person's own variables; the machine's belong to Windows and installers.
func userEnvironment() (map[string]EnvValue, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}
	out := map[string]EnvValue{}
	for _, name := range names {
		if value, typ, err := k.GetStringValue(name); err == nil {
			out[name] = EnvValue{Value: value, Expand: typ == registry.EXPAND_SZ}
		}
	}
	return out, nil
}

func installedPrograms() ([]string, error) {
	names := system.RegistryDisplayNames()
	if len(names) == 0 {
		return nil, errors.New("the list of installed programs could not be read")
	}
	return names, nil
}

func steamDirs() []string {
	read := func(root registry.Key, name string, access uint32) string {
		k, err := registry.OpenKey(root, `Software\Valve\Steam`, access)
		if err != nil {
			return ""
		}
		defer k.Close()
		value, _, _ := k.GetStringValue(name)
		return value
	}
	root := read(registry.CURRENT_USER, "SteamPath", registry.QUERY_VALUE)
	if root == "" {
		root = read(registry.LOCAL_MACHINE, "InstallPath", registry.QUERY_VALUE|registry.WOW64_32KEY)
	}
	if !filepath.IsAbs(root) {
		return nil
	}
	return []string{filepath.Clean(root)}
}

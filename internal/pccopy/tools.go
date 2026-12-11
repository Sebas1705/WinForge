package pccopy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// collectTools lists what package managers of their own installed.
func collectTools(ctx context.Context, s Sources, inv *Inventory) {
	collectNpm(ctx, s, inv)
	collectGo(ctx, s, inv)
	collectOllama(ctx, s, inv)
}

func collectNpm(ctx context.Context, s Sources, inv *Inventory) {
	// npm exits with an error over problems of single packages and still lists them.
	out, runErr := s.command(ctx, "npm", "ls", "-g", "--depth=0", "--json")
	inv.gap("npm", runErr)
	var list struct {
		Dependencies map[string]struct {
			Version string `json:"version"`
		} `json:"dependencies"`
	}
	if len(out) == 0 {
		return
	}
	if err := json.Unmarshal(out, &list); err != nil {
		if runErr == nil {
			inv.gap("npm", err)
		}
		return
	}
	for name, d := range list.Dependencies {
		switch {
		case name == "npm" || name == "corepack": // come with Node
		case d.Version == "":
			inv.gap("npm", fmt.Errorf("%s has no version", name))
		default:
			inv.Npm = append(inv.Npm, name+"@"+d.Version)
		}
	}
}

func collectGo(ctx context.Context, s Sources, inv *Inventory) {
	if s.GoBin == "" {
		return
	}
	entries, err := os.ReadDir(s.GoBin)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	inv.gap("go", err)
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
			continue
		}
		out, err := s.command(ctx, "go", "version", "-m", filepath.Join(s.GoBin, e.Name()))
		if errors.Is(err, exec.ErrNotFound) {
			inv.gap("go", err)
			return
		}
		if err != nil {
			inv.gap("go", fmt.Errorf("%s: %w", e.Name(), err))
			continue
		}
		tool := goTool(string(out))
		if tool.Path == "" || tool.Version == "" || tool.Version == "(devel)" || strings.Contains(tool.Version, "+dirty") {
			inv.gap("go", fmt.Errorf("%s: no published version", e.Name()))
			continue
		}
		inv.Go = append(inv.Go, tool)
	}
}

// goTool reads the package and module version out of `go version -m`.
func goTool(out string) GoTool {
	var tool GoTool
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		switch {
		case len(fields) >= 3 && fields[1] == "path":
			tool.Path = fields[2]
		case len(fields) >= 4 && fields[1] == "mod":
			tool.Version = fields[3]
		}
	}
	return tool
}

func collectOllama(ctx context.Context, s Sources, inv *Inventory) {
	out, err := s.command(ctx, "ollama", "list")
	if err != nil {
		inv.gap("ollama", err)
		return
	}
	for i, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); i > 0 && len(fields) > 0 {
			inv.Ollama = append(inv.Ollama, fields[0])
		}
	}
}

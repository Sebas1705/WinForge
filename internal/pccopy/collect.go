package pccopy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Sebas1705/WinForge/internal/privacy"
	"github.com/Sebas1705/WinForge/internal/system"
)

// Sources is what an inventory is read from. A nil function or an empty folder
// is skipped, so that tests inject only what they look at.
type Sources struct {
	// Run starts a program and returns what it wrote to standard output.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// Env returns the user's own environment variables.
	Env func() (map[string]EnvValue, error)
	// Programs returns the display names of the uninstall registry.
	Programs func() ([]string, error)
	// Features returns the state of the Windows optional features; 1 is enabled.
	Features func() (map[string]int, error)
	// Registry reads one value below HKEY_CURRENT_USER.
	Registry  func(path, name string) (privacy.Value, error)
	SteamDirs []string
	RepoRoot  string
	// GoBin is the folder `go install` writes to.
	GoBin string

	gaps []Gap // found while building the sources
}

// commandTimeout ends a tool that never answers.
const commandTimeout = time.Minute

const repoDepth = 3

// Collect reads the inventory. It only reads; what cannot be read becomes a gap.
// inCatalog reports whether the catalog already covers a lower-case winget id;
// it may be nil.
func Collect(ctx context.Context, s Sources, inCatalog func(wingetID string) bool) Inventory {
	inv := Inventory{Version: InventoryVersion, Gaps: slices.Clone(s.gaps)}
	if s.Run != nil {
		collectPackages(ctx, s, &inv, inCatalog)
		collectTools(ctx, s, &inv)
		if s.RepoRoot != "" {
			collectRepos(ctx, s, &inv)
		}
	}
	if s.Env != nil {
		env, err := s.Env()
		inv.gap("env", err)
		for name, ev := range env {
			v := Variable{Name: name, Value: ev.Value, Expand: ev.Expand}
			if SecretLooking(name, ev.Value) {
				v.Value, v.Secret = "", true
			}
			inv.Env = append(inv.Env, v)
		}
	}
	if s.Programs != nil {
		programs, err := s.Programs()
		inv.gap("programs", err)
		inv.Programs = slices.Clone(programs)
	}
	if s.Features != nil {
		features, err := s.Features()
		inv.gap("features", err)
		for name, state := range features {
			if state == 1 {
				inv.Features = append(inv.Features, name)
			}
		}
	}
	collectSteam(s.SteamDirs, &inv)
	if s.Registry != nil {
		collectPreferences(s, &inv)
	}

	slices.SortFunc(inv.Packages, func(a, b Package) int { return cmp.Compare(a.ID, b.ID) })
	slices.Sort(inv.Programs)
	inv.Programs = slices.Compact(inv.Programs)
	slices.SortFunc(inv.Games, func(a, b Game) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	slices.SortFunc(inv.Env, func(a, b Variable) int { return cmp.Compare(a.Name, b.Name) })
	slices.Sort(inv.Features)
	slices.Sort(inv.Npm)
	slices.SortFunc(inv.Go, func(a, b GoTool) int { return cmp.Compare(a.Path, b.Path) })
	slices.Sort(inv.Ollama)
	slices.SortFunc(inv.Repos, func(a, b Repo) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortStableFunc(inv.Gaps, func(a, b Gap) int { return cmp.Compare(a.Source, b.Source) })
	return inv
}

func (inv *Inventory) gap(source string, err error) {
	if err != nil {
		inv.Gaps = append(inv.Gaps, Gap{Source: source, Reason: err.Error()})
	}
}

// command runs one tool. It returns when the time is up even if the tool does
// not, so that nothing can hold up a copy.
func (s Sources) command(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type result struct {
		out []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := s.Run(ctx, name, args...)
		done <- result{out, err}
	}()
	select {
	case r := <-done:
		return r.out, r.err
	case <-ctx.Done():
		return nil, fmt.Errorf("%s did not finish: %w", name, ctx.Err())
	}
}

// runtimePrefixes are packages Windows installs by itself with other programs.
var runtimePrefixes = []string{"microsoft.vclibs.", "microsoft.windowsappruntime.", "microsoft.dotnet.native."}

func collectPackages(ctx context.Context, s Sources, inv *Inventory, inCatalog func(string) bool) {
	f, err := os.CreateTemp("", "winforge-export-*.json")
	if err != nil {
		inv.gap("winget", err)
		return
	}
	path := f.Name()
	defer os.Remove(path)
	if err := f.Close(); err != nil {
		inv.gap("winget", err)
		return
	}
	_, runErr := s.command(ctx, "winget", "export", "-o", path, "--include-versions",
		"--accept-source-agreements", "--disable-interactivity")
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		inv.gap("winget", cmp.Or(runErr, err, errors.New("empty export")))
		return
	}
	packages, err := system.ParseWingetPackages(b)
	if err != nil {
		inv.gap("winget", cmp.Or(runErr, err))
		return
	}
	if runErr != nil {
		inv.gap("winget", fmt.Errorf("winget could not export every package: %w", runErr))
	}
	for _, p := range packages {
		id := strings.ToLower(p.ID)
		switch {
		case id == "":
			inv.gap("winget", errors.New("a package of the export has no id"))
			continue
		case slices.ContainsFunc(runtimePrefixes, func(prefix string) bool { return strings.HasPrefix(id, prefix) }):
			continue
		case inCatalog != nil && inCatalog(id):
			continue
		case p.Source == "":
			inv.gap("winget", fmt.Errorf("%s has no source", p.ID))
		}
		inv.Packages = append(inv.Packages, Package{ID: p.ID, Source: p.Source, Version: p.Version})
	}
}

func collectSteam(roots []string, inv *Inventory) {
	seen := map[string]bool{}
	for _, root := range roots {
		index, err := readVDF(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			inv.gap("steam", err)
			continue
		}
		folders := index["libraryfolders"].children
		if folders == nil {
			inv.gap("steam", errors.New("the Steam library index lists no folders"))
			continue
		}
		for key, library := range folders {
			if _, err := strconv.Atoi(key); err != nil {
				continue
			}
			path := library.text
			if path == "" {
				path = library.children["path"].text
			}
			if path == "" {
				inv.gap("steam", fmt.Errorf("library %s has no path", key))
				continue
			}
			apps := filepath.Join(path, "steamapps")
			entries, err := os.ReadDir(apps)
			if err != nil {
				inv.gap("steam", err)
				continue
			}
			for _, e := range entries {
				if ok, _ := filepath.Match("appmanifest_*.acf", e.Name()); !ok {
					continue
				}
				manifest, err := readVDF(filepath.Join(apps, e.Name()))
				if err != nil {
					inv.gap("steam", fmt.Errorf("%s: %w", e.Name(), err))
					continue
				}
				state := manifest["appstate"].children
				id, name := state["appid"].text, state["name"].text
				if id == "" || name == "" {
					inv.gap("steam", fmt.Errorf("%s names no game", e.Name()))
					continue
				}
				if !seen[id] {
					seen[id] = true
					inv.Games = append(inv.Games, Game{Store: "steam", ID: id, Name: name})
				}
			}
		}
	}
}

// vdfValue is a value of Valve's key-value format: a text or a block.
type vdfValue struct {
	text     string
	children map[string]vdfValue
}

var (
	vdfToken    = regexp.MustCompile(`^(?://[^\r\n]*|"((?:\\.|[^"\\])*)"|([{}]))`)
	vdfUnescape = strings.NewReplacer(`\\`, `\`, `\"`, `"`)
)

// readVDF reads a VDF file; keys come back in lower case.
func readVDF(path string) (map[string]vdfValue, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	root := map[string]vdfValue{}
	stack := []map[string]vdfValue{root}
	var key string
	var haveKey bool
	for rest := strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")); rest != ""; rest = strings.TrimSpace(rest) {
		token := vdfToken.FindStringSubmatch(rest)
		if token == nil {
			return nil, errors.New("invalid Steam VDF token")
		}
		rest = rest[len(token[0]):]
		current := stack[len(stack)-1]
		switch {
		case strings.HasPrefix(token[0], "//"):
		case token[2] == "{" && haveKey:
			child := map[string]vdfValue{}
			current[key] = vdfValue{children: child}
			stack = append(stack, child)
			haveKey = false
		case token[2] == "}" && !haveKey && len(stack) > 1:
			stack = stack[:len(stack)-1]
		case token[2] != "":
			return nil, errors.New("invalid Steam VDF block")
		case haveKey:
			current[key] = vdfValue{text: vdfUnescape.Replace(token[1])}
			haveKey = false
		default:
			key, haveKey = strings.ToLower(vdfUnescape.Replace(token[1])), true
		}
	}
	if len(stack) != 1 || haveKey {
		return nil, errors.New("incomplete Steam VDF")
	}
	return root, nil
}

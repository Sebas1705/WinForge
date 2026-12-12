package restore

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// ToolsStep is step 8: global npm packages, `go install` programs and Ollama
// models. Programs are started by the path Find returned, never through
// npm.cmd or PATH, so no shell reads the names.
type ToolsStep struct {
	c *Copy
	e Env
}

// NewToolsStep lists the tools of the copy's inventory.
func NewToolsStep(c *Copy, e Env) *ToolsStep { return &ToolsStep{c: c, e: e} }

// ID implements Step.
func (s *ToolsStep) ID() string { return "tools" }

type tool struct {
	id, kind, name, version string
}

func (s *ToolsStep) list() (out []tool, refused []string) {
	inv := s.c.Inventory
	if inv == nil {
		return nil, nil
	}
	for _, spec := range inv.Npm {
		if ValidNpmSpec(spec) {
			i := strings.LastIndex(spec, "@")
			out = append(out, tool{"npm/" + spec, "npm", spec[:i], spec[i+1:]})
		} else {
			refused = append(refused, spec)
		}
	}
	for _, g := range inv.Go {
		if ValidGoSpec(g.Path, g.Version) {
			out = append(out, tool{"go/" + g.Path + "@" + g.Version, "go", g.Path, g.Version})
		} else {
			refused = append(refused, g.Path)
		}
	}
	for _, m := range inv.Ollama {
		if ValidOllamaName(m) {
			out = append(out, tool{"ollama/" + m, "ollama", m, ""})
		} else {
			refused = append(refused, m)
		}
	}
	return out, refused
}

// present reads what this PC already has, once per Preview.
type present struct {
	npm    map[string]string
	ollama map[string]bool
}

func (s *ToolsStep) read(ctx context.Context) present {
	p := present{npm: map[string]string{}, ollama: map[string]bool{}}
	if node, ok := s.e.Find("node"); ok {
		if cli, ok := s.e.Find("npm-cli"); ok {
			if out, err := s.e.Run(ctx, node, cli, "ls", "-g", "--depth=0", "--json"); len(out) > 0 {
				_ = err // npm exits non-zero over single packages and still lists them
				var l struct {
					Dependencies map[string]struct {
						Version string `json:"version"`
					} `json:"dependencies"`
				}
				if json.Unmarshal(out, &l) == nil {
					for n, d := range l.Dependencies {
						p.npm[n] = d.Version
					}
				}
			}
		}
	}
	if ol, ok := s.e.Find("ollama"); ok {
		if out, err := s.e.Run(ctx, ol, "list"); err == nil {
			for i, line := range strings.Split(string(out), "\n") {
				if f := strings.Fields(line); i > 0 && len(f) > 0 {
					p.ollama[f[0]] = true
				}
			}
		}
	}
	return p
}

func ollamaHas(have map[string]bool, name string) bool {
	if !strings.Contains(name, ":") {
		name += ":latest"
	}
	return have[name]
}

// Preview implements Step.
func (s *ToolsStep) Preview(ctx context.Context) ([]Entry, error) {
	list, refused := s.list()
	out := []Entry{}
	for i, r := range refused {
		out = append(out, Entry{ID: "refused/" + itoa(i+1), Title: "refused: " + shorten(r), Blocked: "refused: invalid name or version"})
	}
	have := s.read(ctx)
	online := s.e.online(ctx)
	for _, t := range list {
		e := Entry{ID: t.id, Title: t.kind + ": " + t.name, Detail: t.version, Ticked: true}
		need := map[string][]string{"npm": {"node", "npm-cli"}, "go": {"go"}, "ollama": {"ollama"}}[t.kind]
		for _, n := range need {
			if _, ok := s.e.Find(n); !ok && e.Blocked == "" {
				label := map[string]string{"npm-cli": "node", "node": "node", "go": "Go", "ollama": "Ollama"}[n]
				e.Blocked = "install " + label + " first"
			}
		}
		switch t.kind {
		case "npm":
			e.Done = have.npm[t.name] == t.version
		case "go":
			if s.e.Dirs.GoBin != "" {
				if st, err := os.Stat(filepath.Join(s.e.Dirs.GoBin, path.Base(t.name)+".exe")); err == nil && st.Mode().IsRegular() {
					e.Done = true
				}
			}
		case "ollama":
			e.Ticked = false
			e.Detail = "large download"
			e.Done = ollamaHas(have.ollama, t.name)
		}
		if e.Blocked == "" && !e.Done && !online {
			e.Blocked = "no network"
		}
		if e.Done {
			e.Ticked = false
		}
		out = append(out, e)
	}
	return out, nil
}

func itoa(n int) string { return strconv.Itoa(n) }

// Apply implements Step. One failing tool does not stop the next.
func (s *ToolsStep) Apply(ctx context.Context, ids []string, progress func(Outcome)) error {
	list, _ := s.list()
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var t *tool
		for i := range list {
			if list[i].id == id {
				t = &list[i]
			}
		}
		if t == nil {
			progress(Outcome{ID: id, Status: Failed, Detail: "refused"})
			continue
		}
		exe, args, why := s.command(*t)
		if why != "" {
			progress(Outcome{ID: id, Status: Failed, Detail: why})
			continue
		}
		progress(Outcome{ID: id, Status: Pending})
		if _, err := s.e.Run(ctx, exe, args...); err != nil {
			progress(Outcome{ID: id, Status: Failed, Detail: errLine(err)})
			continue
		}
		progress(Outcome{ID: id, Status: Done})
	}
	return nil
}

func (s *ToolsStep) command(t tool) (exe string, args []string, why string) {
	switch t.kind {
	case "npm":
		node, ok := s.e.Find("node")
		cli, ok2 := s.e.Find("npm-cli")
		if !ok || !ok2 {
			return "", nil, "install node first"
		}
		return node, []string{cli, "install", "-g", t.name + "@" + t.version}, ""
	case "go":
		goExe, ok := s.e.Find("go")
		if !ok {
			return "", nil, "install Go first"
		}
		return goExe, []string{"install", t.name + "@" + t.version}, ""
	default:
		ol, ok := s.e.Find("ollama")
		if !ok {
			return "", nil, "install Ollama first"
		}
		return ol, []string{"pull", t.name}, ""
	}
}

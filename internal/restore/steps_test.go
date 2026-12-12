package restore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

// script records commands and answers them with handler.
type script struct {
	calls   []string
	handler func(exe string, args []string) ([]byte, error)
	tools   []string
}

func (s *script) run(_ context.Context, exe string, args ...string) ([]byte, error) {
	s.calls = append(s.calls, exe+" "+strings.Join(args, " "))
	if s.handler != nil {
		return s.handler(exe, args)
	}
	return nil, nil
}

func (s *script) env() Env {
	return Env{Run: s.run, Find: func(t string) (string, bool) { return t + ".exe", slices.Contains(s.tools, t) }}
}

func inventoryCopy(t *testing.T, inv pccopy.Inventory) *Copy {
	inv.Version = 1
	b, _ := json.Marshal(inv)
	return openWith(t, nil, map[string][]byte{"inventory.json": b})
}

func TestFeaturesStep(t *testing.T) {
	c := inventoryCopy(t, pccopy.Inventory{Features: []string{"Microsoft-Windows-Subsystem-Linux", "VirtualMachinePlatform", "Already-On", "Gone-Feature", "--evil", "a b"}})
	state := func() (map[string]int, error) {
		return map[string]int{"Microsoft-Windows-Subsystem-Linux": 2, "VirtualMachinePlatform": 2, "Already-On": 1, "Gone-Feature": 3}, nil
	}
	s := &script{tools: []string{"dism"}}
	env := s.env()
	step := NewFeaturesStep(c, env, state)
	entries, _ := step.Preview(context.Background())
	by := byID(entries)
	if e := by["VirtualMachinePlatform"]; !e.Ticked || e.Risk != "admin" || e.Blocked != "" {
		t.Errorf("disabled: %+v", e)
	}
	if !by["Already-On"].Done {
		t.Errorf("enabled: %+v", by["Already-On"])
	}
	if by["Gone-Feature"].Blocked != "not available on this Windows" {
		t.Errorf("absent: %+v", by["Gone-Feature"])
	}
	refused := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Blocked, "refused") {
			refused++
		}
	}
	if refused != 2 {
		t.Errorf("refused = %d", refused)
	}

	// Without administrator rights nothing runs.
	ids := []string{"Microsoft-Windows-Subsystem-Linux", "VirtualMachinePlatform", "--evil"}
	if err := step.Apply(context.Background(), ids, func(Outcome) {}); !errors.Is(err, ErrNeedsAdmin) || len(s.calls) != 0 {
		t.Fatalf("err = %v, calls = %v", err, s.calls)
	}
	env.Elevated = func() bool { return true }
	step = NewFeaturesStep(c, env, state)
	var out []Outcome
	if err := step.Apply(context.Background(), ids, func(o Outcome) { out = append(out, o) }); err != nil {
		t.Fatal(err)
	}
	want := "dism.exe /online /enable-feature /featurename:Microsoft-Windows-Subsystem-Linux /featurename:VirtualMachinePlatform /norestart"
	if len(s.calls) != 1 || s.calls[0] != want {
		t.Fatalf("calls = %v", s.calls)
	}
	done, failed := 0, 0
	for _, o := range out {
		switch o.Status {
		case Done:
			done++
			if !strings.Contains(o.Detail, "restart") {
				t.Errorf("a restart may be needed: %+v", o)
			}
		case Failed:
			failed++
		}
	}
	if done != 2 || failed != 1 {
		t.Errorf("outcomes = %+v", out)
	}
}

func TestFeaturesStepFailureIsReportedPerItem(t *testing.T) {
	c := inventoryCopy(t, pccopy.Inventory{Features: []string{"A-Feature"}})
	s := &script{tools: []string{"dism"}, handler: func(string, []string) ([]byte, error) {
		return nil, errors.New("Error: 50\nthe request is not supported")
	}}
	env := s.env()
	env.Elevated = func() bool { return true }
	var o Outcome
	NewFeaturesStep(c, env, func() (map[string]int, error) { return map[string]int{"A-Feature": 2}, nil }).
		Apply(context.Background(), []string{"A-Feature"}, func(x Outcome) { o = x })
	if o.Status != Failed || o.Detail != "Error: 50" {
		t.Errorf("outcome = %+v", o)
	}
}

func TestToolsStep(t *testing.T) {
	c := inventoryCopy(t, pccopy.Inventory{
		Npm:    []string{"prettier@3.0.0", "left-pad@1.3.0", "--bad@1", "@scope/pkg@2.0.0"},
		Go:     []pccopy.GoTool{{Path: "golang.org/x/tools/cmd/stringer", Version: "v0.30.0"}, {Path: "evil", Version: "v1"}},
		Ollama: []string{"llama3.1:8b", "mistral", "bad name"},
	})
	s := &script{tools: []string{"node", "npm-cli", "go", "ollama"}}
	s.handler = func(exe string, args []string) ([]byte, error) {
		switch {
		case exe == "node.exe" && args[1] == "ls":
			return []byte(`{"dependencies":{"prettier":{"version":"3.0.0"}}}`), nil
		case exe == "ollama.exe" && args[0] == "list":
			return []byte("NAME ID SIZE\nmistral:latest abc 4GB\n"), nil
		case exe == "node.exe" && strings.Contains(strings.Join(args, " "), "left-pad"):
			return nil, errors.New("npm ERR! 404\nnot found")
		}
		return nil, nil
	}
	env := s.env()
	env.Dirs.GoBin = t.TempDir()
	step := NewToolsStep(c, env)
	entries, _ := step.Preview(context.Background())
	by := byID(entries)
	if !by["npm/prettier@3.0.0"].Done {
		t.Errorf("present npm: %+v", by["npm/prettier@3.0.0"])
	}
	if e := by["npm/left-pad@1.3.0"]; e.Done || !e.Ticked || e.Blocked != "" {
		t.Errorf("missing npm: %+v", e)
	}
	if e := by["ollama/llama3.1:8b"]; e.Ticked || !strings.Contains(e.Detail, "large download") {
		t.Errorf("ollama: %+v", e)
	}
	if !by["ollama/mistral"].Done {
		t.Errorf("present model (latest tag): %+v", by["ollama/mistral"])
	}
	refused := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Blocked, "refused") {
			refused++
		}
	}
	if refused != 3 {
		t.Errorf("refused = %d: %+v", refused, entries)
	}
	var out []Outcome
	step.Apply(context.Background(), []string{"npm/left-pad@1.3.0", "npm/@scope/pkg@2.0.0", "go/golang.org/x/tools/cmd/stringer@v0.30.0", "ollama/llama3.1:8b", "npm/not-listed@1"}, func(o Outcome) { out = append(out, o) })
	final := map[string]Outcome{}
	for _, o := range out {
		final[o.ID] = o
	}
	if final["npm/left-pad@1.3.0"].Status != Failed || final["npm/left-pad@1.3.0"].Detail != "npm ERR! 404" ||
		final["npm/@scope/pkg@2.0.0"].Status != Done || final["go/golang.org/x/tools/cmd/stringer@v0.30.0"].Status != Done ||
		final["ollama/llama3.1:8b"].Status != Done || final["npm/not-listed@1"].Status != Failed {
		t.Errorf("outcomes = %+v", final)
	}
	for _, want := range []string{
		"node.exe npm-cli.exe install -g left-pad@1.3.0",
		"go.exe install golang.org/x/tools/cmd/stringer@v0.30.0",
		"ollama.exe pull llama3.1:8b",
	} {
		if !slices.Contains(s.calls, want) {
			t.Errorf("missing call %q in %v", want, s.calls)
		}
	}
	for _, c := range s.calls {
		if strings.Contains(c, "npm.cmd") || strings.Contains(c, "evil") || strings.Contains(c, "--bad") {
			t.Errorf("call %q", c)
		}
	}
}

func TestToolsStepNeedsItsToolsAndTheNetwork(t *testing.T) {
	c := inventoryCopy(t, pccopy.Inventory{Npm: []string{"a@1.0.0"}, Go: []pccopy.GoTool{{Path: "example.org/x/y", Version: "v1.0.0"}}, Ollama: []string{"m"}})
	s := &script{}
	entries, _ := NewToolsStep(c, s.env()).Preview(context.Background())
	got := map[string]string{}
	for _, e := range entries {
		got[e.ID] = e.Blocked
	}
	if got["npm/a@1.0.0"] != "install node first" || got["go/example.org/x/y@v1.0.0"] != "install Go first" || got["ollama/m"] != "install Ollama first" {
		t.Errorf("blocked = %v", got)
	}
	s.tools = []string{"node", "npm-cli", "go", "ollama"}
	env := s.env()
	env.Network = func(context.Context) bool { return false }
	entries, _ = NewToolsStep(c, env).Preview(context.Background())
	for _, e := range entries {
		if e.Blocked != "no network" {
			t.Errorf("%+v", e)
		}
	}
}

func TestReposStep(t *testing.T) {
	dest := t.TempDir()
	os.MkdirAll(filepath.Join(dest, "Org", "Present"), 0o755)
	os.MkdirAll(filepath.Join(dest, "Org", "Other"), 0o755)
	c := inventoryCopy(t, pccopy.Inventory{Repos: []pccopy.Repo{
		{Path: "Org/Name", Remote: "https://host.example/Org/Name.git", Dirty: 2, Unpushed: 1, Stashes: 1},
		{Path: "Org/Present", Remote: "https://host.example/Org/Present.git"},
		{Path: "Org/Other", Remote: "https://host.example/Org/Other.git"},
		{Path: "Local/Only"},
		{Path: "Org/Ext", Remote: "ext::sh -c calc"},
		{Path: "Org/File", Remote: "file:///c:/x"},
		{Path: "Org/Creds", Remote: "https://user:pw@host.example/x.git"},
		{Path: `..\..\x`, Remote: "https://host.example/x.git"},
		{Path: "Org/Dash", Remote: "-oProxyCommand=calc"},
	}})
	s := &script{tools: []string{"git"}}
	s.handler = func(exe string, args []string) ([]byte, error) {
		if args[0] == "-C" && strings.HasSuffix(filepath.ToSlash(args[1]), "Org/Present") {
			return []byte("https://host.example/Org/Present.git\n"), nil
		}
		if args[0] == "-C" {
			return []byte("https://elsewhere.example/other.git\n"), nil
		}
		return nil, nil
	}
	env := s.env()
	step := NewReposStep(c, env, func() string { return dest })
	entries, _ := step.Preview(context.Background())
	by := byID(entries)
	if e := by["repo/Org/Name"]; !e.Ticked || e.Blocked != "" || !strings.Contains(e.Detail, "2 changed files") || !strings.Contains(e.Detail, "1 unpushed") || !strings.Contains(e.Detail, "1 stashes") {
		t.Errorf("clone: %+v", e)
	}
	if !by["repo/Org/Present"].Done {
		t.Errorf("present: %+v", by["repo/Org/Present"])
	}
	if by["repo/Org/Other"].Blocked != "a folder with this name exists" {
		t.Errorf("other: %+v", by["repo/Org/Other"])
	}
	if by["repo/Local/Only"].Blocked != "no remote: its work only existed on the old PC" {
		t.Errorf("no remote: %+v", by["repo/Local/Only"])
	}
	for _, id := range []string{"repo/Org/Ext", "repo/Org/File", "repo/Org/Creds", "repo/Org/Dash"} {
		if !strings.HasPrefix(by[id].Blocked, "refused") || by[id].Ticked {
			t.Errorf("%s: %+v", id, by[id])
		}
	}
	refusedPath := 0
	for _, e := range entries {
		if strings.HasPrefix(e.ID, "repo/refused-") && strings.HasPrefix(e.Blocked, "refused") {
			refusedPath++
		}
	}
	if refusedPath != 1 {
		t.Errorf("a hostile path was not refused: %+v", entries)
	}

	var out []Outcome
	ids := []string{"repo/Org/Name", "repo/Org/Other", "repo/Org/Ext", "repo/Org/Creds", "repo/Local/Only", "repo/missing"}
	step.Apply(context.Background(), ids, func(o Outcome) { out = append(out, o) })
	want := "git.exe -c core.hooksPath=NUL -c protocol.ext.allow=never -c protocol.file.allow=never clone -- https://host.example/Org/Name.git " + filepath.Join(dest, "Org", "Name")
	var clones []string
	for _, c := range s.calls {
		if strings.Contains(c, " clone ") {
			clones = append(clones, c)
		}
	}
	if len(clones) != 1 || clones[0] != want {
		t.Errorf("clones = %v", clones)
	}
	statuses := map[string]Status{}
	for _, o := range out {
		statuses[o.ID] = o.Status
	}
	if statuses["repo/Org/Name"] != Done || statuses["repo/Org/Other"] != Failed || statuses["repo/Org/Ext"] != Failed || statuses["repo/missing"] != Failed {
		t.Errorf("statuses = %v", statuses)
	}
	if _, err := os.Stat(filepath.Join(dest, "Org", "Other", ".git")); err == nil {
		t.Error("an existing folder was touched")
	}
}

func TestReposStepNeedsAFolderAndGit(t *testing.T) {
	c := inventoryCopy(t, pccopy.Inventory{Repos: []pccopy.Repo{{Path: "Org/Name", Remote: "https://host.example/Org/Name.git"}}})
	s := &script{tools: []string{"git"}}
	entries, _ := NewReposStep(c, s.env(), func() string { return "" }).Preview(context.Background())
	if entries[0].Blocked != "choose a folder" || entries[0].Ticked {
		t.Errorf("no folder: %+v", entries[0])
	}
	s.tools = nil
	entries, _ = NewReposStep(c, s.env(), func() string { return t.TempDir() }).Preview(context.Background())
	if entries[0].Blocked != "install git first" {
		t.Errorf("no git: %+v", entries[0])
	}
	if err := NewReposStep(c, s.env(), func() string { return "" }).Apply(context.Background(), []string{"repo/Org/Name"}, func(Outcome) {}); err == nil {
		t.Error("Apply without a folder succeeded")
	}
}

func TestErrLineUsesStderr(t *testing.T) {
	ee := &exec.ExitError{Stderr: []byte("\nfatal: nope\nmore\n")}
	if got := errLine(ee); got != "fatal: nope" {
		t.Errorf("errLine = %q", got)
	}
}

package restore

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

// tickedIDs are the entries a person who leaves the defaults alone would apply.
func tickedIDs(entries []Entry) []string {
	var ids []string
	for _, e := range entries {
		if e.Ticked && !e.Done && e.Blocked == "" {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

func TestRoundTripFakePC(t *testing.T) {
	inv := pccopy.Inventory{
		Env:      []pccopy.Variable{{Name: "EDITOR", Value: "vim"}, {Name: "API_TOKEN", Secret: true}},
		Features: []string{"VirtualMachinePlatform"},
		Npm:      []string{"prettier@3.0.0"},
		Go:       []pccopy.GoTool{{Path: "golang.org/x/tools/cmd/stringer", Version: "v0.30.0"}},
		Ollama:   []string{"mistral"},
		Games:    []pccopy.Game{{Store: "steam", ID: "10", Name: "Game A"}},
		Repos: []pccopy.Repo{
			{Path: "Org/Cloned", Remote: "https://host.example/Org/Cloned.git"},
			{Path: "Org/Local"},
		},
	}
	c := inventoryCopy(t, inv)
	s := &script{tools: []string{"node", "npm-cli", "go", "ollama", "git", "dism"}}
	env := s.env()
	env.Elevated = func() bool { return true }
	env.Network = func(context.Context) bool { return true }
	env.Dirs.GoBin = t.TempDir()
	reg := newFakeReg(map[string]string{})
	dest := t.TempDir()
	w, err := NewWizard(c, env, filepath.Join(t.TempDir(), "restore.json"))
	if err != nil {
		t.Fatal(err)
	}
	w.Register(
		NewEnvStep(c, env, reg),
		NewFeaturesStep(c, env, func() (map[string]int, error) { return map[string]int{"VirtualMachinePlatform": 2}, nil }),
		NewToolsStep(c, env),
		NewReposStep(c, env, func() string { return dest }),
	)
	w.Register(NewManualStep(w, nil))
	ctx := context.Background()
	for _, st := range w.Steps {
		if st.ID() == "manual" {
			continue
		}
		entries, err := w.Preview(ctx, st.ID())
		if err != nil {
			t.Fatal(err)
		}
		if ids := tickedIDs(entries); len(ids) > 0 {
			if err := w.Apply(ctx, st.ID(), ids, func(Outcome) {}); err != nil {
				t.Fatalf("%s: %v", st.ID(), err)
			}
		}
	}

	if reg.vals["EDITOR"] != "vim" {
		t.Errorf("registry = %v", reg.vals)
	}
	if _, ok := reg.vals["API_TOKEN"]; ok {
		t.Error("a secret was written")
	}
	all := strings.Join(s.calls, "\n")
	for _, want := range []string{"dism.exe /online /enable-feature /featurename:VirtualMachinePlatform", "install -g prettier@3.0.0", "install golang.org/x/tools/cmd/stringer@v0.30.0", "git.exe -c core.hooksPath=NUL"} {
		if !strings.Contains(all, want) {
			t.Errorf("no command %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "ollama.exe pull") {
		t.Error("a large model was pulled without being ticked")
	}

	entries, err := w.Preview(ctx, "manual")
	if err != nil {
		t.Fatal(err)
	}
	by := byID(entries)
	for _, id := range []string{"secret/API_TOKEN", "game/steam/10", "repo/Org/Local"} {
		if _, ok := by[id]; !ok {
			t.Errorf("manual list lacks %s", id)
		}
	}
	for id := range by {
		if strings.HasPrefix(id, "repo/Org/Cloned") || strings.HasPrefix(id, "secret/EDITOR") {
			t.Errorf("manual list has %s, which was restored", id)
		}
	}
}

// openBytes writes b to a file and opens it as a copy.
func openBytes(b []byte) (*Copy, error) {
	dir, err := os.MkdirTemp("", "winforge-restore-open-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "copy.zip")
	if err := os.WriteFile(src, b, 0o600); err != nil {
		return nil, err
	}
	return Open(src, filepath.Join(dir, "private"))
}

// hostileZips are archives built to fool a reader: each must be refused whole.
func hostileZips(t *testing.T) map[string][]byte {
	t.Helper()
	good := makeCopy(t, map[string][]byte{"inventory.json": []byte(`{"version":1}`)})
	out := map[string][]byte{}
	for name, add := range map[string]string{
		"parent":    "../evil.txt",
		"nested":    "winforge/../../evil.txt",
		"drive":     "C:/evil.txt",
		"backslash": `winforge\..\evil.txt`,
		"approved":  "winforge/approved.json",
	} {
		p := rewrite(t, good, nil, map[string]string{add: "x"})
		b, _ := os.ReadFile(p)
		out[name] = b
	}
	// A duplicate entry name: the second one would win in some readers and lose in others.
	raw, _ := os.ReadFile(good)
	zr, _ := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	var dup bytes.Buffer
	zw := zip.NewWriter(&dup)
	for _, f := range zr.File {
		rc, _ := f.Open()
		var buf bytes.Buffer
		buf.ReadFrom(rc)
		rc.Close()
		for i := 0; i < 2; i++ {
			w, _ := zw.Create(f.Name)
			if i == 1 && f.Name == "inventory.json" {
				w.Write([]byte(`{"version":1,"npm":["x@1;calc"]}`))
				continue
			}
			w.Write(buf.Bytes())
		}
	}
	zw.Close()
	out["duplicate"] = dup.Bytes()
	// A symlink entry.
	link := rewrite(t, good, nil, nil)
	raw, _ = os.ReadFile(link)
	zr, _ = zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	var sym bytes.Buffer
	zw = zip.NewWriter(&sym)
	for _, f := range zr.File {
		rc, _ := f.Open()
		var buf bytes.Buffer
		buf.ReadFrom(rc)
		rc.Close()
		w, _ := zw.Create(f.Name)
		w.Write(buf.Bytes())
	}
	h := &zip.FileHeader{Name: "winforge/link"}
	h.SetMode(os.ModeSymlink | 0o777)
	w, _ := zw.CreateHeader(h)
	w.Write([]byte(`C:\Windows`))
	zw.Close()
	out["symlink"] = sym.Bytes()
	out["notazip"] = []byte("PK nothing")
	return out
}

func TestHostileCopiesAreRefusedWhole(t *testing.T) {
	for name, b := range hostileZips(t) {
		t.Run(name, func(t *testing.T) {
			c, err := openBytes(b)
			if err == nil {
				t.Fatalf("a hostile copy was opened: %+v", c.Manifest)
			}
		})
	}
}

// TestHostileInventoryNeverReachesRun feeds every hostile value of the inventory through every step and fails
// when any command carries one of them.
func TestHostileInventoryNeverReachesRun(t *testing.T) {
	inv := pccopy.Inventory{
		Packages: []pccopy.Package{{ID: "x;calc", Source: "winget"}, {ID: "--source evil", Source: "winget"}, {ID: "A.B", Source: "winget", Version: "1&calc"}, {ID: "A.C", Source: "evil"}},
		Env:      []pccopy.Variable{{Name: "PATH", Value: `..\..\x;calc|x`}, {Name: "ComSpec", Value: "cmd /c calc"}, {Name: "A=B", Value: "x"}},
		Features: []string{"--evil", "a b", "x;calc"},
		Npm:      []string{"--registry=evil@1", "x@1;calc", "git+https://evil/x@1"},
		Go:       []pccopy.GoTool{{Path: "evil.com/x;calc", Version: "v1"}, {Path: "-x", Version: "v1"}, {Path: "golang.org/x/tools/cmd/stringer", Version: "latest; calc"}},
		Ollama:   []string{"bad name", "../x", "x;calc"},
		Repos: []pccopy.Repo{
			{Path: "Org/Ext", Remote: "ext::sh -c calc"}, {Path: "Org/File", Remote: "file:///c:/x"}, {Path: "Org/Creds", Remote: "https://u:p@host.example/x.git"},
			{Path: `..\..\x`, Remote: "https://host.example/x.git"}, {Path: "Org/Dash", Remote: "-oProxyCommand=calc"},
		},
	}
	c := inventoryCopy(t, inv)
	var mu sync.Mutex
	var seen []string
	s := &script{tools: []string{"node", "npm-cli", "go", "ollama", "git", "dism", "winget"}}
	s.handler = func(exe string, args []string) ([]byte, error) {
		line := exe + " " + strings.Join(args, " ")
		mu.Lock()
		seen = append(seen, line)
		mu.Unlock()
		for _, bad := range []string{"calc", "evil", "ComSpec", "..", "u:p@", "A=B"} {
			if strings.Contains(line, bad) {
				t.Errorf("a refused value reached Run: %s", line)
			}
		}
		return nil, nil
	}
	env := s.env()
	env.Elevated = func() bool { return true }
	env.Network = func(context.Context) bool { return true }
	env.Dirs.GoBin = t.TempDir()
	reg := newFakeReg(map[string]string{})
	dest := t.TempDir()
	w, err := NewWizard(c, env, filepath.Join(t.TempDir(), "restore.json"))
	if err != nil {
		t.Fatal(err)
	}
	w.Register(
		NewPackagesStep(c, env), NewEnvStep(c, env, reg),
		NewFeaturesStep(c, env, func() (map[string]int, error) { return map[string]int{}, nil }),
		NewToolsStep(c, env), NewReposStep(c, env, func() string { return dest }),
	)
	ctx := context.Background()
	for _, st := range w.Steps {
		entries, err := w.Preview(ctx, st.ID())
		if err != nil {
			t.Fatal(err)
		}
		// Even if a person (or a bug) ticked everything, a refused entry is not offered and is not applied.
		var every []string
		for _, e := range entries {
			every = append(every, e.ID)
		}
		_ = w.Apply(ctx, st.ID(), every, func(Outcome) {})
	}
	for name := range reg.vals {
		if name == "ComSpec" || strings.Contains(name, "=") {
			t.Errorf("the registry got %q", name)
		}
	}
}

func FuzzOpen(f *testing.F) {
	good := makeCopyForFuzz(f)
	f.Add(good)
	f.Add([]byte("PK"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		c, err := openBytes(b)
		if err == nil && c == nil {
			t.Fatal("nil copy without an error")
		}
	})
}

func makeCopyForFuzz(f *testing.F) []byte {
	f.Helper()
	b, err := os.ReadFile(makeCopy(f, map[string][]byte{"inventory.json": []byte(`{"version":1}`)}))
	if err != nil {
		f.Fatal(err)
	}
	return b
}

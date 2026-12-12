package restore

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

// TestInterruptionAtEveryStep stops each step after its first item, opens the copy again and finishes: the end
// state equals an uninterrupted run and no item is installed twice.
func TestInterruptionAtEveryStep(t *testing.T) {
	inv := pccopy.Inventory{
		Packages: []pccopy.Package{{ID: "A.One", Source: "winget"}, {ID: "A.Two", Source: "winget"}, {ID: "A.Three", Source: "winget"}},
		Npm:      []string{"one@1.0.0", "two@1.0.0", "three@1.0.0"},
		Env:      []pccopy.Variable{{Name: "ONE", Value: "1"}, {Name: "TWO", Value: "2"}, {Name: "THREE", Value: "3"}},
	}
	for _, step := range []string{"packages", "tools", "env"} {
		t.Run(step, func(t *testing.T) {
			run := func(interrupt bool) (map[string]int, map[string]string) {
				c := inventoryCopy(t, inv)
				done := map[string]bool{} // what the fake PC has
				installs := map[string]int{}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				s := &script{tools: []string{"winget", "node", "npm-cli"}}
				s.handler = func(exe string, args []string) ([]byte, error) {
					line := strings.Join(args, " ")
					switch {
					case exe == "winget.exe" && args[0] == "list":
						if done[args[2]] {
							return []byte("Name Id\n" + args[2] + " 1\n"), nil
						}
						return nil, context.DeadlineExceeded
					case exe == "winget.exe" && args[0] == "install":
						installs[args[2]]++
						done[args[2]] = true
					case exe == "node.exe" && strings.Contains(line, " ls "):
						out := `{"dependencies":{`
						sep := ""
						for k := range done {
							out += sep + `"` + k + `":{"version":"1.0.0"}`
							sep = ","
						}
						return []byte(out + "}}"), nil
					case exe == "node.exe" && strings.Contains(line, "install"):
						name := args[len(args)-1]
						name = name[:strings.Index(name, "@")]
						installs[name]++
						done[name] = true
					}
					if interrupt && len(installs) >= 1 {
						cancel()
					}
					return nil, nil
				}
				env := s.env()
				env.Network = func(context.Context) bool { return true }
				reg := newFakeReg(map[string]string{})
				statePath := filepath.Join(t.TempDir(), "restore.json")
				build := func() *Wizard {
					w, err := NewWizard(c, env, statePath)
					if err != nil {
						t.Fatal(err)
					}
					w.Register(NewPackagesStep(c, env), NewToolsStep(c, env), NewEnvStep(c, env, reg))
					return w
				}
				apply := func(ctx context.Context, w *Wizard) {
					entries, err := w.Preview(ctx, step)
					if err != nil {
						t.Fatal(err)
					}
					var ids []string
					for _, e := range entries {
						if !e.Done && e.Blocked == "" {
							ids = append(ids, e.ID)
						}
					}
					_ = w.Apply(ctx, step, ids, func(Outcome) {})
				}
				apply(ctx, build())
				// "Close the app": a new wizard over the same progress file, with a live context.
				apply(context.Background(), build())
				for k, n := range installs {
					if n > 1 {
						t.Errorf("%s ran %d times", k, n)
					}
				}
				return installs, reg.vals
			}
			cleanInstalls, cleanVals := run(false)
			cutInstalls, cutVals := run(true)
			if len(cleanInstalls) != len(cutInstalls) {
				t.Errorf("installs differ: %v vs %v", cleanInstalls, cutInstalls)
			}
			if len(cleanVals) != len(cutVals) {
				t.Errorf("registry differs: %v vs %v", cleanVals, cutVals)
			}
			if step != "env" && len(cleanInstalls) != 3 {
				t.Errorf("a clean run installed %v", cleanInstalls)
			}
			if step == "env" && len(cleanVals) != 3 {
				t.Errorf("a clean run wrote %v", cleanVals)
			}
		})
	}
}

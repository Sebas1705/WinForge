package restore

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// fakeMachine records every command and answers from a table.
type fakeMachine struct {
	calls     []string
	installed map[string]bool // winget ids "installed"
	failOn    string          // an id whose install fails
}

func (m *fakeMachine) run(_ context.Context, exe string, args ...string) ([]byte, error) {
	m.calls = append(m.calls, exe+" "+strings.Join(args, " "))
	if len(args) > 2 && args[0] == "list" {
		if m.installed[args[2]] {
			return []byte("Name Id\n" + args[2] + " 1.0\n"), nil
		}
		return []byte("No installed package found"), errors.New("exit status 1")
	}
	if len(args) > 2 && args[0] == "install" && args[2] == m.failOn {
		return nil, errors.New("exit status 1")
	}
	return nil, nil
}

func (m *fakeMachine) env(tools ...string) Env {
	return Env{
		Run:  m.run,
		Find: func(t string) (string, bool) { return t + ".exe", slices.Contains(tools, t) },
	}
}

func packageCopy(t *testing.T, inventory string) *Copy {
	return openWith(t, nil, map[string][]byte{"inventory.json": []byte(inventory)})
}

func TestPackagesStepIsUntickedAndStrict(t *testing.T) {
	c := packageCopy(t, `{"version":1,"packages":[
		{"id":"Good.Tool","source":"winget","version":"1.0"},
		{"id":"Have.Already","source":"winget"},
		{"id":"--source evil","source":"winget"},
		{"id":"Bad.Version","source":"winget","version":"1 --force"},
		{"id":"Store.App","source":"msstore"}]}`)
	m := &fakeMachine{installed: map[string]bool{"Have.Already": true}}
	step := NewPackagesStep(c, m.env("winget"))
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Entry{}
	for _, e := range entries {
		if e.Ticked {
			t.Errorf("%s is ticked by default", e.ID)
		}
		by[e.ID] = e
	}
	if len(entries) != 5 {
		t.Fatalf("entries = %+v", entries)
	}
	if e := by["Good.Tool"]; e.Blocked != "" || e.Done || !strings.Contains(e.Title, "not checked by the catalog") {
		t.Errorf("good: %+v", e)
	}
	if !by["Have.Already"].Done {
		t.Error("an installed package is not marked done")
	}
	if e := by["refused/1"]; e.Blocked != "refused: invalid id" {
		t.Errorf("hostile id: %+v", e)
	}
	if e := by["Bad.Version"]; e.Blocked != "refused: invalid version" {
		t.Errorf("hostile version: %+v", e)
	}
	if e := by["Store.App"]; !strings.HasPrefix(e.Blocked, "source not supported") {
		t.Errorf("store app: %+v", e)
	}
	for _, c := range m.calls {
		if strings.Contains(c, "evil") || strings.Contains(c, "--force") {
			t.Errorf("a refused value reached a command: %s", c)
		}
	}
}

func TestPackagesApplyRunsOnlyWhatWasOfferedAndKeepsGoing(t *testing.T) {
	c := packageCopy(t, `{"version":1,"packages":[{"id":"A.One","source":"winget","version":"2.0"},{"id":"B.Two","source":"winget"},{"id":"C.Three","source":"winget"}]}`)
	m := &fakeMachine{failOn: "B.Two"}
	step := NewPackagesStep(c, m.env("winget"))
	var got []Outcome
	err := step.Apply(context.Background(), []string{"A.One", "B.Two", "C.Three", "Not.InTheCopy", "--source"}, func(o Outcome) { got = append(got, o) })
	if err != nil {
		t.Fatal(err)
	}
	final := map[string]Status{}
	for _, o := range got {
		final[o.ID] = o.Status
	}
	want := map[string]Status{"A.One": Done, "B.Two": Failed, "C.Three": Done, "Not.InTheCopy": Failed, "--source": Failed}
	for id, st := range want {
		if final[id] != st {
			t.Errorf("%s = %q, want %q", id, final[id], st)
		}
	}
	if got[0].Status != Pending {
		t.Errorf("an item must be recorded as started before it runs: %+v", got[0])
	}
	var installs []string
	for _, c := range m.calls {
		if strings.Contains(c, " install ") || strings.HasPrefix(c, "winget.exe install") {
			installs = append(installs, c)
		}
	}
	if len(installs) != 3 || !strings.Contains(installs[0], "--version 2.0") {
		t.Errorf("installs = %v", installs)
	}
}

func TestPackagesNeedWingetAndTheNetwork(t *testing.T) {
	c := packageCopy(t, `{"version":1,"packages":[{"id":"A.One","source":"winget"}]}`)
	m := &fakeMachine{}
	entries, _ := NewPackagesStep(c, m.env()).Preview(context.Background())
	if len(entries) != 1 || entries[0].Blocked != "install winget first" {
		t.Errorf("without winget: %+v", entries)
	}
	if err := NewPackagesStep(c, m.env()).Apply(context.Background(), []string{"A.One"}, func(Outcome) {}); err == nil {
		t.Error("Apply without winget did not fail")
	}
	e := m.env("winget")
	e.Network = func(context.Context) bool { return false }
	entries, _ = NewPackagesStep(c, e).Preview(context.Background())
	if entries[0].Blocked != "no network" {
		t.Errorf("offline: %+v", entries)
	}
}

func TestPackagesStepWithoutInventoryIsEmpty(t *testing.T) {
	c := openWith(t, nil, map[string][]byte{"winforge/config.json": []byte("{}")})
	if entries, err := NewPackagesStep(c, (&fakeMachine{}).env("winget")).Preview(context.Background()); err != nil || len(entries) != 0 {
		t.Errorf("entries = %v, err = %v", entries, err)
	}
}

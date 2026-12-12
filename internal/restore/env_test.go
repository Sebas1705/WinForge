package restore

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

type fakeReg struct {
	vals   map[string]string
	expand map[string]bool
	sets   []string
}

func newFakeReg(vals map[string]string) *fakeReg {
	return &fakeReg{vals: vals, expand: map[string]bool{}}
}

func (r *fakeReg) Get(name string) (string, bool, bool, error) {
	v, ok := r.vals[name]
	return v, r.expand[name], ok, nil
}

func (r *fakeReg) Set(name, value string, expand bool) error {
	r.sets = append(r.sets, name)
	r.vals[name], r.expand[name] = value, expand
	return nil
}

func envCopy(t *testing.T, vars []pccopy.Variable) *Copy {
	b, _ := json.Marshal(pccopy.Inventory{Version: 1, Env: vars})
	return openWith(t, nil, map[string][]byte{"inventory.json": b})
}

func TestEnvStepNeverOverwritesUnseen(t *testing.T) {
	c := envCopy(t, []pccopy.Variable{
		{Name: "NEW_VAR", Value: "n"}, {Name: "SAME_VAR", Value: "s"}, {Name: "DIFF_VAR", Value: "copy", Expand: false},
		{Name: "API_TOKEN", Secret: true}, {Name: "ComSpec", Value: `C:\evil.exe`},
		{Name: "HOME_BIN", Value: `%USERPROFILE%\bin`, Expand: true},
	})
	reg := newFakeReg(map[string]string{"SAME_VAR": "s", "DIFF_VAR": "mine"})
	step := NewEnvStep(c, Env{}, reg)
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	by := byID(entries)
	if e := by["var/NEW_VAR"]; !e.Ticked || e.Blocked != "" {
		t.Errorf("new: %+v", e)
	}
	if e := by["var/SAME_VAR"]; !e.Done {
		t.Errorf("same: %+v", e)
	}
	if e := by["var/DIFF_VAR"]; e.Ticked || e.Done || !strings.Contains(e.Detail, "mine") || !strings.Contains(e.Detail, "copy") || e.Previous != "mine" {
		t.Errorf("different: %+v", e)
	}
	if e := by["var/API_TOKEN"]; e.Blocked != "value not in the copy: set it by hand" {
		t.Errorf("secret: %+v", e)
	}
	if e := by["var/ComSpec"]; !strings.HasPrefix(e.Blocked, "refused") {
		t.Errorf("protected: %+v", e)
	}
	var out []Outcome
	step.Apply(context.Background(), []string{"var/DIFF_VAR", "var/HOME_BIN", "var/API_TOKEN", "var/ComSpec", "var/NOT_IN_COPY"}, func(o Outcome) { out = append(out, o) })
	if out[0].Status != Pending || out[0].Previous != "mine" || out[1].Status != Done || out[1].Previous != "mine" {
		t.Errorf("the old value must be saved before it is replaced: %+v", out)
	}
	if reg.vals["DIFF_VAR"] != "copy" || reg.vals["HOME_BIN"] != `%USERPROFILE%\bin` || !reg.expand["HOME_BIN"] || reg.expand["DIFF_VAR"] {
		t.Errorf("registry = %+v %+v", reg.vals, reg.expand)
	}
	for _, name := range []string{"API_TOKEN", "ComSpec", "NOT_IN_COPY"} {
		if _, ok := reg.vals[name]; ok {
			t.Errorf("%s was written", name)
		}
	}
}

func TestEnvNamesAreValidated(t *testing.T) {
	long := strings.Repeat("a", 300)
	c := envCopy(t, []pccopy.Variable{{Name: "a=b", Value: "x"}, {Name: "", Value: "x"}, {Name: "=x", Value: "x"}, {Name: long, Value: "x"}, {Name: "OK", Value: "a\x00b"}})
	reg := newFakeReg(map[string]string{})
	step := NewEnvStep(c, Env{}, reg)
	entries, _ := step.Preview(context.Background())
	if len(entries) != 5 {
		t.Fatalf("entries = %+v", entries)
	}
	var ids []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Blocked, "refused") || e.Ticked {
			t.Errorf("%+v", e)
		}
		ids = append(ids, e.ID)
	}
	step.Apply(context.Background(), ids, func(o Outcome) {
		if o.Status == Done {
			t.Errorf("%+v", o)
		}
	})
	if len(reg.sets) != 0 {
		t.Errorf("writes: %v", reg.sets)
	}
}

func TestPathEntriesAreApprovedOneByOne(t *testing.T) {
	existing := `C:\Present\Folder` // the Exists func below stands in for the disk, so this runs the same on any OS
	c := envCopy(t, []pccopy.Variable{{Name: "Path", Value: strings.Join([]string{
		`C:\Have\Already\`, `C:\New\One`, `C:\New\Two`, `%USERPROFILE%\bin`, existing, `C:\Bad"Quote`, "relative\\dir", `C:\a`,
	}, ";")}})
	reg := newFakeReg(map[string]string{"Path": `c:\have\already;D:\other`})
	reg.expand["Path"] = true
	step := NewEnvStep(c, Env{}, reg)
	step.Exists = func(p string) bool { return p == existing }
	entries, _ := step.Preview(context.Background())
	by := byID(entries)
	if !by[`path/C:\Have\Already\`].Done {
		t.Errorf("an entry already on PATH (case and trailing slash ignored): %+v", by)
	}
	for _, id := range []string{`path/C:\New\One`, `path/C:\New\Two`, "path/" + existing, `path/%USERPROFILE%\bin`} {
		if e := by[id]; e.Done || e.Ticked || e.Blocked != "" || e.Detail == "" {
			t.Errorf("%s: %+v", id, e)
		}
	}
	if by["path/"+existing].Detail != "the folder exists on this PC" || by[`path/C:\New\One`].Detail != "the folder does not exist on this PC yet" {
		t.Errorf("existence: %+v", entries)
	}
	refused := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Blocked, "refused") {
			refused++
		}
	}
	if refused != 2 { // the quote and the relative folder
		t.Errorf("refused = %d: %+v", refused, entries)
	}
	var out []Outcome
	step.Apply(context.Background(), []string{`path/C:\New\One`, "path/" + existing, `path/C:\Bad"Quote`, `path/C:\NotOffered`}, func(o Outcome) { out = append(out, o) })
	want := `c:\have\already;D:\other;C:\New\One;` + existing
	if reg.vals["Path"] != want || !reg.expand["Path"] || len(reg.sets) != 1 {
		t.Errorf("Path = %q (expand %v, %d writes)", reg.vals["Path"], reg.expand["Path"], len(reg.sets))
	}
	failed := 0
	for _, o := range out {
		if o.Status == Failed {
			failed++
		}
		if o.Status == Pending && o.Previous != `c:\have\already;D:\other` {
			t.Errorf("previous PATH not saved: %+v", o)
		}
	}
	if failed != 2 {
		t.Errorf("failed = %d: %+v", failed, out)
	}
}

func TestPathEntryChecks(t *testing.T) {
	for s, want := range map[string]bool{
		`C:\x`: true, `C:/x`: true, `\\server\share`: true, `%USERPROFILE%\bin`: true,
		"": false, `relative`: false, `.`: false, `C:\a"b`: false, "C:\\a\nb": false, "C:\\a\x00": false, `C:\a|b`: false,
	} {
		if validPathEntry(s) != want {
			t.Errorf("validPathEntry(%q) = %v", s, !want)
		}
	}
}

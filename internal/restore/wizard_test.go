package restore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLocateUsesKnownFoldersNotPath(t *testing.T) {
	pf, local, onPath := t.TempDir(), t.TempDir(), t.TempDir()
	touch := func(base, rel string) {
		p := filepath.Join(base, filepath.FromSlash(filepathSlash(rel)))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o755)
	}
	touch(onPath, "git.exe")
	t.Setenv("PATH", onPath)
	d := ToolDirs{ProgramFiles: pf, LocalAppData: local}
	if p, ok := d.Locate("git"); ok {
		t.Fatalf("found a tool through PATH: %s", p)
	}
	touch(pf, `Git\cmd\git.exe`)
	touch(local, `Programs\Ollama\ollama.exe`)
	if p, ok := d.Locate("git"); !ok || p != filepath.Join(pf, "Git", "cmd", "git.exe") {
		t.Errorf("git: %q %v", p, ok)
	}
	if _, ok := d.Locate("ollama"); !ok {
		t.Error("ollama was not found in its folder")
	}
	for _, name := range []string{"unknown", "go", "../git"} {
		if _, ok := d.Locate(name); ok {
			t.Errorf("%q should not be found", name)
		}
	}
	if _, ok := (ToolDirs{}).Locate("git"); ok {
		t.Error("empty base folders found something")
	}
}

type fakeStep struct {
	entries []Entry
	// failAt is the id whose outcome is Failed; run records the ids that started.
	failAt string
	run    []string
	err    error
}

func (f *fakeStep) ID() string { return "tools" }
func (f *fakeStep) Preview(context.Context) ([]Entry, error) {
	return append([]Entry(nil), f.entries...), nil
}
func (f *fakeStep) Apply(_ context.Context, ids []string, progress func(Outcome)) error {
	for _, id := range ids {
		f.run = append(f.run, id)
		progress(Outcome{ID: id, Status: Pending})
		if id == f.failAt {
			progress(Outcome{ID: id, Status: Failed, Detail: "boom"})
			continue
		}
		progress(Outcome{ID: id, Status: Done})
	}
	return f.err
}

func newTestWizard(t *testing.T, f *fakeStep) (*Wizard, string) {
	t.Helper()
	c := &Copy{SHA: "abc"}
	path := filepath.Join(t.TempDir(), "restore.json")
	w, err := NewWizard(c, Env{}, path)
	if err != nil {
		t.Fatal(err)
	}
	w.Register(f)
	return w, path
}

func TestApplyRecordsEachOutcomeBeforeReturning(t *testing.T) {
	f := &fakeStep{entries: []Entry{{ID: "a", Ticked: true}, {ID: "b", Ticked: true}, {ID: "c", Blocked: "install x first"}}, failAt: "b"}
	w, path := newTestWizard(t, f)
	var seen []Outcome
	if err := w.Apply(context.Background(), "tools", []string{"a", "b"}, func(o Outcome) { seen = append(seen, o) }); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 4 {
		t.Errorf("progress calls: %v", seen)
	}
	if err := w.Apply(context.Background(), "tools", []string{"zzz"}, nil); !errors.Is(err, ErrNotOffered) {
		t.Errorf("an id that was not offered: %v", err)
	}
	if err := w.Apply(context.Background(), "tools", []string{"c"}, nil); !errors.Is(err, ErrNotOffered) {
		t.Errorf("a blocked entry: %v", err)
	}
	if err := w.Apply(context.Background(), "nope", nil, nil); err == nil {
		t.Error("an unknown step was accepted")
	}
	if len(f.run) != 2 {
		t.Errorf("a refused call ran something: %v", f.run)
	}
	// A new wizard on the same file sees the first entry as done and the second as failed.
	w2, _ := NewWizard(&Copy{SHA: "abc"}, Env{}, path)
	w2.Register(f)
	entries, _ := w2.Preview(context.Background(), "tools")
	if !entries[0].Done || entries[1].Done || w2.State.Get("tools/b").Status != Failed {
		t.Errorf("after reopening: %+v", entries)
	}
}

func TestAnInterruptedEntryIsCheckedNotTrusted(t *testing.T) {
	f := &fakeStep{entries: []Entry{{ID: "a", Ticked: true}, {ID: "b", Ticked: true}, {ID: "c", Ticked: true}}}
	w, path := newTestWizard(t, f)
	w.State.Set(path, "tools/a", Item{Status: Pending}) // started, never finished
	w.State.Set(path, "tools/b", Item{Status: Pending}) // started, never finished
	entries, _ := w.Preview(context.Background(), "tools")
	if entries[0].Blocked == "" || entries[0].Ticked {
		t.Errorf("an interrupted entry was trusted: %+v", entries[0])
	}
	// The step's own check of this PC wins: if it says done, the entry is done.
	f.entries[1].Done = true
	entries, _ = w.Preview(context.Background(), "tools")
	if !entries[1].Done || entries[1].Blocked != "" {
		t.Errorf("the check of the PC was ignored: %+v", entries[1])
	}
	if entries[2].Blocked != "" || !entries[2].Ticked {
		t.Errorf("an untouched entry changed: %+v", entries[2])
	}
}

func TestRecordSavesWhatSomethingElseRan(t *testing.T) {
	f := &fakeStep{entries: []Entry{{ID: "a", Ticked: true}}}
	w, _ := newTestWizard(t, f)
	if err := w.Record("tools", "a", Done, "ran by the install window"); err != nil {
		t.Fatal(err)
	}
	if entries, _ := w.Preview(context.Background(), "tools"); !entries[0].Done {
		t.Error("a recorded entry is not done")
	}
	if err := w.Record("nope", "a", Done, ""); err == nil {
		t.Error("an unknown step was accepted")
	}
}

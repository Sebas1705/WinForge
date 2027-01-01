package restore

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
	"github.com/Sebas1705/WinForge/internal/privacy"
)

// fakePrefs is a registry in memory, by value name. It embeds the interface, so
// any call but Get and Set (a delete, a broadcast) stops the test.
type fakePrefs struct {
	privacy.System
	values  map[string]privacy.Value
	paths   map[string]string
	failSet map[string]error
	failGet map[string]error
}

func newFakePrefs() *fakePrefs {
	return &fakePrefs{values: map[string]privacy.Value{}, paths: map[string]string{}, failSet: map[string]error{}, failGet: map[string]error{}}
}

func (f *fakePrefs) Get(_, name string) (privacy.Value, error) {
	return f.values[name], f.failGet[name]
}

func (f *fakePrefs) Set(path, name string, typ uint32, data []byte) error {
	if err := f.failSet[name]; err != nil {
		return err
	}
	f.values[name] = privacy.Value{Exists: true, Type: typ, Data: data}
	f.paths[name] = path
	return nil
}

func (f *fakePrefs) put(t *testing.T, id string, n int) {
	t.Helper()
	for _, d := range pccopy.Preferences() {
		if d.ID == id {
			typ, data, ok := d.Encode(strconv.Itoa(n))
			if !ok {
				t.Fatalf("%s cannot hold %d", id, n)
			}
			f.values[d.Name] = privacy.Value{Exists: true, Type: typ, Data: data}
			return
		}
	}
	t.Fatalf("no preference %s", id)
}

func TestPreferencesPreviewAndApply(t *testing.T) {
	c := inventoryCopy(t, pccopy.Inventory{Preferences: []pccopy.Preference{
		{ID: "apps-light-theme", Value: "0"},
		{ID: "transparency", Value: "1"},
		{ID: "taskbar-widgets", Value: "0"},
		{ID: "keyboard-speed", Value: "31"},
		{ID: "hidden-files", Value: "1"},
		{ID: "mouse-speed", Value: "1"},
		{ID: "taskbar-search", Value: "9"},   // out of range
		{ID: "not-a-preference", Value: "1"}, // unknown
		{ID: "apps-light-theme", Value: "1"}, // a second time
	}})
	sys := newFakePrefs()
	sys.put(t, "apps-light-theme", 1)
	sys.put(t, "transparency", 1)
	sys.put(t, "taskbar-widgets", 1)
	sys.values["MouseSpeed"] = privacy.Value{Exists: true, Type: privacy.TypeDWord, Data: []byte{1, 0, 0, 0}}
	sys.failGet["Hidden"] = errors.New("access denied")

	step := NewPreferencesStep(c, Env{}, sys)
	if step.ID() != "preferences" {
		t.Fatalf("id = %q", step.ID())
	}
	entries, err := step.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range entries {
		ids = append(ids, e.ID)
		if e.Title != e.ID || e.Risk != "" {
			t.Errorf("entry = %+v", e)
		}
	}
	want := []string{"apps-light-theme", "transparency", "taskbar-widgets", "keyboard-speed", "hidden-files", "mouse-speed"}
	if !slices.Equal(ids, want) {
		t.Fatalf("offered = %v", ids)
	}
	by := byID(entries)
	if e := by["transparency"]; !e.Done || e.Ticked || e.Previous != "" {
		t.Errorf("equal: %+v", e)
	}
	if e := by["apps-light-theme"]; e.Done || !e.Ticked || e.Previous != "1" || e.Detail != "AppsUseLightTheme = 0" {
		t.Errorf("different: %+v", e)
	}
	if e := by["keyboard-speed"]; !e.Ticked || e.Previous != "" {
		t.Errorf("absent: %+v", e)
	}
	// A value of another type is replaced, and what it held is not lost.
	if e := by["mouse-speed"]; !e.Ticked || e.Previous != "0x01000000" {
		t.Errorf("other type: %+v", e)
	}
	if e := by["hidden-files"]; e.Ticked || e.Blocked == "" {
		t.Errorf("unreadable: %+v", e)
	}

	sys.failSet["TaskbarDa"] = errors.New("access denied")
	var out []Outcome
	err = step.Apply(context.Background(),
		[]string{"taskbar-widgets", "apps-light-theme", "keyboard-speed", "not-a-preference", "taskbar-search"},
		func(o Outcome) { out = append(out, o) })
	if err != nil {
		t.Fatal(err)
	}
	wantOut := []Outcome{
		{ID: "taskbar-widgets", Status: Pending, Previous: "1"},
		{ID: "taskbar-widgets", Status: Failed, Detail: "access denied", Previous: "1"},
		{ID: "apps-light-theme", Status: Pending, Previous: "1"},
		{ID: "apps-light-theme", Status: Done, Detail: "sign out to see it", Previous: "1"},
		{ID: "keyboard-speed", Status: Pending},
		{ID: "keyboard-speed", Status: Done, Detail: "sign out to see it"},
		{ID: "not-a-preference", Status: Failed, Detail: "refused"},
		{ID: "taskbar-search", Status: Failed, Detail: "refused"},
	}
	if !slices.Equal(out, wantOut) {
		t.Errorf("outcomes = %+v", out)
	}
	theme := sys.values["AppsUseLightTheme"]
	if theme.Type != privacy.TypeDWord || !slices.Equal(theme.Data, []byte{0, 0, 0, 0}) ||
		sys.paths["AppsUseLightTheme"] != `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize` {
		t.Errorf("theme = %+v at %q", theme, sys.paths["AppsUseLightTheme"])
	}
	speed := sys.values["KeyboardSpeed"]
	if speed.Type != privacy.TypeString || !slices.Equal(speed.Data, []byte{'3', 0, '1', 0, 0, 0}) ||
		sys.paths["KeyboardSpeed"] != `Control Panel\Keyboard` {
		t.Errorf("speed = %+v at %q", speed, sys.paths["KeyboardSpeed"])
	}
	if len(sys.paths) != 2 {
		t.Errorf("written = %v", sys.paths)
	}
}

func TestPreferencesStepOfAnOlderCopy(t *testing.T) {
	for name, c := range map[string]*Copy{
		"no preferences": inventoryCopy(t, pccopy.Inventory{}),
		"no inventory":   {},
	} {
		step := NewPreferencesStep(c, Env{}, newFakePrefs())
		entries, err := step.Preview(context.Background())
		if err != nil || entries == nil || len(entries) != 0 {
			t.Errorf("%s: %+v, %v", name, entries, err)
		}
		var out []Outcome
		if err := step.Apply(context.Background(), []string{"transparency"}, func(o Outcome) { out = append(out, o) }); err != nil {
			t.Fatal(err)
		}
		if len(out) != 1 || out[0].Status != Failed {
			t.Errorf("%s: %+v", name, out)
		}
	}
}

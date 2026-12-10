package widgets

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraggedCardsStayUnlessTheSettingsMoveThem(t *testing.T) {
	r := Rainmeter{Skins: t.TempDir()}
	for _, id := range []string{"disks", "projects"} {
		if err := os.MkdirAll(r.dir(id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(r.dir(id), "position.txt"), []byte("500 -20"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	previous := Config{Cards: map[string]Card{"disks": {On: true, X: 1, Y: 2, Placed: true}, "projects": {On: true, X: 3, Y: 4, Placed: true}}}.Normalized()
	next := previous.Normalized()
	card := next.Cards["projects"]
	card.X = 900 // typed on the page
	next.Cards["projects"] = card

	r.KeepDragged(previous, &next)

	if got := next.Cards["disks"]; got.X != 500 || got.Y != -20 {
		t.Errorf("dragged card: %d %d", got.X, got.Y)
	}
	if got := next.Cards["projects"]; got.X != 900 || got.Y != 4 {
		t.Errorf("moved on the page: %d %d", got.X, got.Y)
	}
	if got := previous.Cards["disks"]; got.X != 1 {
		t.Errorf("previous settings changed: %d", got.X)
	}
}

func TestEveryCardDraws(t *testing.T) {
	cfg := Config{Language: "es"}.Normalized()
	for _, id := range IDs {
		view := View{ID: id, Lang: "es", Title: Title(id, "es"), Items: []Item{{Title: "uno", Percent: 50}}}
		if id == "monitor" {
			view.Sensors = &Sensors{Host: "pc", CPUTemp: "/amdcpu/0/temperature/2", CPULoad: "/amdcpu/0/load/0", RAMLoad: "/ram/load/0", RAMTotal: 64}
		}
		skin := decode(t, Skin(cfg.Cards[id], view))
		// Rainmeter keeps the first of a repeated section or key and ignores the rest.
		sections, keys, section := map[string]bool{}, map[string]bool{}, ""
		for _, line := range strings.Split(skin, "\r\n") {
			if strings.HasPrefix(line, "[") {
				if sections[line] {
					t.Errorf("%s: %s twice", id, line)
				}
				sections[line], section = true, line
				continue
			}
			if key, _, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, ";") {
				if keys[section+key] {
					t.Errorf("%s: %s %s twice", id, section, key)
				}
				keys[section+key] = true
			}
		}
		if strings.Contains(skin, "NaN") || strings.Contains(skin, "%!") {
			t.Errorf("%s: broken value", id)
		}
	}
}

func TestACardIsRedrawnOnlyWhenItsDrawingChanges(t *testing.T) {
	var bangs []string
	r := Rainmeter{Skins: t.TempDir(), Running: func() bool { return true },
		Bang: func(args ...string) error { bangs = append(bangs, strings.Join(args, " ")); return nil }}
	card := Config{}.Normalized().Cards["disks"]
	one := View{ID: "disks", Lang: "en", Items: []Item{{Title: "C:"}}}
	two := View{ID: "disks", Lang: "en", Items: []Item{{Title: "C:"}, {Title: "E:"}}}

	if err := r.Redraw("disks", card, one); err != nil || len(bangs) != 0 {
		t.Fatal("drew a card that was never applied", err, bangs)
	}
	for name, data := range map[string][]byte{"Disks.ini": Skin(card, one), "card.lua": utf16File(script)} {
		if err := writeFile(filepath.Join(r.dir("disks"), name), data); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Redraw("disks", card, one); err != nil || len(bangs) != 0 {
		t.Fatal("reloaded an unchanged card", err, bangs)
	}
	// The card records its own scrolling in the skin; that must not reload it.
	ini := filepath.Join(r.dir("disks"), "Disks.ini")
	scrolled := strings.Replace(readIni(ini), "\r\nOff=0\r\n", "\r\nOff=3\r\n", 1)
	if err := writeFile(ini, utf16File(strings.ReplaceAll(scrolled, "\r\n", "\n"))); err != nil {
		t.Fatal(err)
	}
	if err := r.Redraw("disks", card, one); err != nil || len(bangs) != 0 {
		t.Fatal("reloaded a scrolled card", err, bangs)
	}
	if !strings.Contains(readIni(ini), "Off=3") {
		t.Fatal("lost the scroll position")
	}
	if err := r.Redraw("disks", card, two); err != nil || len(bangs) != 1 || bangs[0] != `!Refresh WinForge\Disks` {
		t.Fatal("a new drive did not reload", err, bangs)
	}
}

func TestListsFollowTheRowsChosen(t *testing.T) {
	card := Config{}.Normalized().Cards["github"]
	card.Rows = 2
	skin := decode(t, Skin(card, View{ID: "github", Lang: "en"}))
	if !strings.Contains(skin, "[Name2]") || strings.Contains(skin, "[Name3]") || !strings.Contains(skin, "[MName4]") {
		t.Error("rows ignored")
	}
}

func TestDockerDesktopIsTheOnlyProgramACardStarts(t *testing.T) {
	programs := t.TempDir()
	t.Setenv("ProgramFiles", programs)
	other := filepath.Join(programs, "Docker", "Docker", "other.exe")
	for _, p := range []string{dockerDesktop(), other} {
		if err := writeFile(p, nil); err != nil {
			t.Fatal(err)
		}
	}
	if openTarget(dockerDesktop()) != dockerDesktop() || openTarget(other) != "" {
		t.Fatal(openTarget(dockerDesktop()), openTarget(other))
	}
}

func TestAHiddenOllamaLeavesNoEmptySection(t *testing.T) {
	card := Config{}.Normalized().Cards["ai"]
	card.HideOllama = true
	skin := decodeText(Skin(card, View{ID: "ai", Lang: "en"}))
	if strings.Contains(skin, "[Heading]") || strings.Contains(skin, "[Name1]") || !strings.Contains(skin, "[MHeading]") || !strings.Contains(skin, "\r\nRows=0\r\n") {
		t.Fatal(skin)
	}
}

func TestACollectionDoesNotUndoAChangeMadeMeanwhile(t *testing.T) {
	dir := t.TempDir()
	r := Rainmeter{Skins: t.TempDir()}
	cfg := Config{Cards: map[string]Card{"disks": {On: true}}}.Normalized()
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	s := fakeSources(nil)
	read := s.Volumes
	s.Volumes = func() ([]Volume, error) {
		changed := cfg.Normalized()
		card := changed.Cards["disks"]
		card.Title = "Changed"
		changed.Cards["disks"] = card
		if err := Save(dir, changed); err != nil {
			t.Fatal(err)
		}
		return read()
	}
	if err := Collect(context.Background(), dir, r, s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.dir("disks"), "data.inc")); err == nil {
		t.Fatal("wrote a reading of the old settings")
	}
}

package widgets

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func decode(t *testing.T, data []byte) string {
	t.Helper()
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xfe {
		t.Fatal("not UTF-16 LE with a byte order mark")
	}
	units := make([]uint16, len(data)/2-1)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[2+2*i:])
	}
	return string(utf16.Decode(units))
}

func TestSettingsLoadSaveAndLimits(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir)
	if err != nil || c.AnyOn() || c.Cards["disks"].Rows != 4 || c.Cards["disks"].Scale != 1 || c.Cards["projects"].Accent != "#fb923c" {
		t.Fatalf("defaults: %+v, %v", c, err)
	}
	c.Cards["disks"] = Card{On: true, Scale: 9, Rows: 99, Accent: "red", Title: `a[!Quit]#x#"`, WarnAt: 90, CriticalAt: 10, X: 1 << 40}
	c.Cards["unknown"] = Card{On: true}
	c.Language = "fr"
	if err := Save(dir, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	d := got.Cards["disks"]
	if err != nil || !d.On || d.Scale != 2 || d.Rows != 12 || d.Accent != "#f472b6" || d.Title != "a!Quitx" || d.CriticalAt != 90 || d.X != 32000 || got.Language != "en" || len(got.Cards) != len(IDs) {
		t.Fatalf("normalised: %+v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("a damaged file was accepted")
	}
	if _, err := Parse([]byte(`{"version":2}`)); err == nil {
		t.Fatal("a newer version was accepted")
	}
}

func TestHostileTextIsInert(t *testing.T) {
	view := View{Status: "[!Quit]", Items: []Item{
		{Title: "x\r\nT9=#CURRENTPATH#", Detail: "%APPDATA% [mTick]", Open: `https://example.com/"][!Quit]`},
		{Title: "año 漢字", Open: "calc.exe"},
		{Open: `\\server\share`},
	}}
	data := decode(t, Data(view))
	for _, bad := range []string{"[!Quit]", "#CURRENTPATH#", "%APPDATA%", "[mTick]", "calc.exe", "server"} {
		if strings.Contains(data, bad) {
			t.Errorf("%q survived:\n%s", bad, data)
		}
	}
	if !strings.Contains(data, "T2=año 漢字\r\n") || strings.Contains(data, "\r\nT9=") {
		t.Errorf("unexpected data:\n%s", data)
	}
}

func TestALonePercentSignStays(t *testing.T) {
	if Sanitize("96% used", 20) != "96% used" || Sanitize("%TEMP%", 20) != "TEMP" {
		t.Error("percent signs")
	}
}

func TestOpenTarget(t *testing.T) {
	dir := t.TempDir()
	if openTarget(dir) != dir || openTarget("https://github.com/a/b") == "" {
		t.Error("a safe target was dropped")
	}
	for _, bad := range []string{"", "http://x", "notepad", filepath.Join(dir, "gone"), `\\host\share`, "file:///c:/x"} {
		if openTarget(bad) != "" {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSkinUsesTheCardsChoices(t *testing.T) {
	skin := decode(t, Skin(Card{Scale: 2, Accent: "#102030", Rows: 3, Title: "Mine"}, View{Title: "Storage"}))
	for _, want := range []string{"Text=MINE  ·  LIVE", "Fill Color 16,32,48,255", "[Name3]", "Rows=3", "Rectangle 0,0,441.6,"} {
		if !strings.Contains(skin, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(skin, "[Name4]") || strings.Contains(skin, "Storage") {
		t.Error("ignored a choice")
	}
}

func fakeSources(git func(dir string, args []string) (string, error)) Sources {
	return Sources{
		Now: func() time.Time { return time.Date(2026, 1, 1, 9, 5, 0, 0, time.UTC) },
		Git: func(_ context.Context, dir string, args ...string) (string, error) { return git(dir, args) },
		Volumes: func() ([]Volume, error) {
			return []Volume{{Name: "C:", Label: "System", Total: 100 << 30, Free: 4 << 30}, {Name: "D:", Total: 2 << 40, Free: 1 << 40}}, nil
		},
	}
}

func TestDisks(t *testing.T) {
	s := fakeSources(nil)
	card := Config{}.Normalized().Cards["disks"]
	v := s.Collect(context.Background(), "disks", card, "es")
	if v.Title != "Almacenamiento" || v.Status != "09:05" || len(v.Items) != 2 || v.Items[0].Right != "96% usado" || v.Items[0].Color != "#f87171" || v.Items[1].Detail != "1.00 TB libres de 2.00 TB" {
		t.Fatalf("%+v", v)
	}
	card.Drives = []string{"d:", "Z:"}
	v = s.Collect(context.Background(), "disks", card, "en")
	if len(v.Items) != 2 || v.Items[0].Title != "D:" || v.Items[1].Right != "not found" {
		t.Fatalf("%+v", v.Items)
	}
}

func TestProjects(t *testing.T) {
	base := t.TempDir()
	for _, repo := range []string{"org/dirty", "clean"} {
		if err := os.MkdirAll(filepath.Join(base, repo, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := fakeSources(func(dir string, args []string) (string, error) {
		if args[0] == "rev-parse" {
			return "main\n", nil
		}
		if filepath.Base(dir) == "dirty" {
			return " M a.txt\n?? b c.txt\n", nil
		}
		return "", nil
	})
	card := Card{Folders: []string{base}}
	v := s.Collect(context.Background(), "projects", card, "en")
	if len(v.Items) != 2 || v.Summary != "2 repositories · 1 with changes" {
		t.Fatalf("%+v", v)
	}
	card.OnlyChanged = true
	v = s.Collect(context.Background(), "projects", card, "en")
	if len(v.Items) != 1 || v.Items[0].Right != "2 changed" || v.Items[0].Detail != "main" {
		t.Fatalf("%+v", v.Items)
	}
	card.Folders = append(card.Folders, filepath.Join(base, "gone"))
	if v = s.Collect(context.Background(), "projects", card, "en"); !strings.HasPrefix(v.Summary, "Folder not found") || len(v.Items) != 1 {
		t.Fatalf("%+v", v)
	}
	noGit := fakeSources(func(string, []string) (string, error) { return "", ErrNoGit })
	if v = noGit.Collect(context.Background(), "projects", card, "en"); v.Status != "ERROR" {
		t.Fatalf("%+v", v)
	}
}

func TestApplyKeepPositionsAndOtherSkins(t *testing.T) {
	skins := t.TempDir()
	ini := filepath.Join(t.TempDir(), "Rainmeter.ini")
	if err := os.WriteFile(ini, utf16File("[Rainmeter]\nSkinPath="+skins+"\n[illustro\\Clock]\nActive=1\n[Off\\Skin]\nActive=0\n[WinForge\\Disks]\nActive=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var bangs []string
	running := false
	r := Rainmeter{
		Ini: ini, Skins: skinPath(ini),
		Running: func() bool { return running },
		Start:   func() error { running = true; return nil },
		Bang:    func(args ...string) error { bangs = append(bangs, strings.Join(args, " ")); return nil },
	}
	if got := r.OtherSkins(); len(got) != 1 || got[0] != `illustro\Clock` {
		t.Fatalf("other skins: %v", got)
	}

	cfg := Config{}.Normalized()
	card := cfg.Cards["disks"]
	card.On, card.Placed, card.X, card.Y = true, true, -1200, 40
	cfg.Cards["disks"] = card
	collect := func(string, Card) View { return View{Title: "Storage"} }
	if err := r.Apply(cfg, collect); err != nil {
		t.Fatal(err)
	}
	want := []string{"!RefreshApp", `!ActivateConfig WinForge\Disks Disks.ini`, `!Move -1200 40 WinForge\Disks`}
	if strings.Join(bangs, "|") != strings.Join(want, "|") {
		t.Fatalf("bangs: %v", bangs)
	}
	for _, f := range []string{"Disks.ini", "data.inc", "card.lua"} {
		if _, err := os.Stat(filepath.Join(skins, "WinForge", "Disks", f)); err != nil {
			t.Error(err)
		}
	}

	if err := os.WriteFile(filepath.Join(skins, "WinForge", "Disks", "position.txt"), []byte("300 -20"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.KeepPositions(&cfg)
	if got := cfg.Cards["disks"]; got.X != 300 || got.Y != -20 {
		t.Fatalf("position: %+v", got)
	}

	bangs = nil
	card.On = false
	cfg.Cards["disks"] = card
	if err := r.Apply(cfg, collect); err != nil || len(bangs) != 1 || bangs[0] != `!DeactivateConfig WinForge\Disks` {
		t.Fatalf("off: %v, %v", bangs, err)
	}
}

func TestCollectWritesOnlyCardsThatAreOn(t *testing.T) {
	dir, skins := t.TempDir(), t.TempDir()
	cfg := Config{}.Normalized()
	card := cfg.Cards["disks"]
	card.On = true
	cfg.Cards["disks"] = card
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	r := Rainmeter{Skins: skins}
	if err := Collect(context.Background(), dir, r, fakeSources(func(string, []string) (string, error) { return "", errors.New("unused") })); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(skins, "WinForge", "Disks", "data.inc")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(skins, "WinForge", "Projects")); !os.IsNotExist(err) {
		t.Fatal("a card that is off was written")
	}
}

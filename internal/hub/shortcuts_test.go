package hub_test

import (
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/hub"
)

func TestShortcutItemsDeduplicateByTargetAndArgs(t *testing.T) {
	const target = `X:\Fake Apps\Écho™\echo.exe`
	const args = `--label "Écho™"`
	shortcuts := []hub.Shortcut{
		{Name: "Écho™", Path: `X:\Fake Menu\Echo.lnk`, Target: target, Args: args},
		{Name: "Echo Alternate", Target: `x:/fake apps/écho™/ECHO.EXE`, Args: args, Company: "Echo Lab"},
		{Name: "Echo Safe Mode", Target: target, Args: "--safe"},
	}
	env := func(key string) string {
		if key == "ProgramFiles" {
			return `X:\Fake Apps`
		}
		return ""
	}
	got := hub.ShortcutItems(shortcuts, func(string) bool { return true }, env)
	want := []hub.Item{
		{ID: `lnk:%programfiles%\écho™\echo.exe|` + args, Name: "Écho™", Kind: hub.KindShortcut, Target: target, Args: args, Exe: target, Company: "Echo Lab", Link: `X:\Fake Menu\Echo.lnk`},
		{ID: `lnk:%programfiles%\écho™\echo.exe|--safe`, Name: "Echo Safe Mode", Kind: hub.KindShortcut, Target: target, Args: "--safe", Exe: target},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestShortcutItemsDropNoiseAndMissingTargets(t *testing.T) {
	const installed = `X:\Fake Apps\loom.exe`
	const missing = `Y:\Missing Drive\loom.exe`
	shortcuts := []hub.Shortcut{
		{Name: "Loom", Target: installed},
		{Name: "Missing Loom", Target: missing},
		{Name: "Uninstall Loom", Target: installed},
		{Name: "Loom Readme", Target: installed},
		{Name: "Loom Guide", Target: `X:\Fake Apps\manual.CHM`},
		{Name: "Loom Site", Target: "HTTPS://example.invalid/loom"},
	}
	var checked []string
	got := hub.ShortcutItems(shortcuts, func(target string) bool {
		checked = append(checked, target)
		return target != missing
	}, nil)
	if len(got) != 1 || got[0].Target != installed {
		t.Fatalf("got %+v, want only the installed app", got)
	}
	if !slices.Equal(checked, []string{installed, missing}) {
		t.Fatalf("checked %v, want only the two app targets", checked)
	}
}

func TestShortcutItemsShareGameIDs(t *testing.T) {
	shortcuts := []hub.Shortcut{
		{Name: "Cloud Loom", Target: "steam://rungameid/10"},
		{Name: "Moon Orchard", Target: "com.epicgames.launcher://apps/Moon%2FOrchard%20%231?action=launch&silent=true"},
	}
	got := hub.ShortcutItems(shortcuts, func(target string) bool {
		t.Errorf("checked game URI as a file: %q", target)
		return false
	}, nil)
	if len(got) != 2 || got[0].ID != "steam:10" || got[1].ID != "epic:Moon/Orchard #1" {
		t.Fatalf("got %+v, want the Steam and Epic game IDs", got)
	}
}

func TestTokeniseUsesLongestFolderOnPathBoundary(t *testing.T) {
	env := func(key string) string {
		return map[string]string{
			"USERPROFILE":  `X:\Fake Home`,
			"LOCALAPPDATA": `X:\Fake Home\Local\`,
		}[key]
	}
	if got := hub.Tokenise(`x:\fake home\LOCAL\Loom.exe`, env); got != `%LOCALAPPDATA%\Loom.exe` {
		t.Errorf("got %q, want the deeper folder token", got)
	}
	const path = `X:\Fake Homeware\Loom.exe`
	if got := hub.Tokenise(path, env); got != path {
		t.Errorf("got %q, want %q", got, path)
	}
}

func TestParseScanPreservesUnicodeAndQuotes(t *testing.T) {
	shortcuts, apps, err := hub.ParseScan([]byte(`{
		"Shortcuts":[{"Name":"Écho \"Lab\"™","Path":"X:\\Fake Menu\\Écho.lnk","Target":"X:\\Fake Apps\\Écho.exe","Args":"--label \"Écho™\"","Company":"Écho Lab"}],
		"Apps":[{"Name":"Atelier Étoile™","AUMID":"Example.Atelier_123456789abcd!App"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	wantShortcuts := []hub.Shortcut{{
		Name:    `Écho "Lab"™`,
		Path:    `X:\Fake Menu\Écho.lnk`,
		Target:  `X:\Fake Apps\Écho.exe`,
		Args:    `--label "Écho™"`,
		Company: "Écho Lab",
	}}
	if !slices.Equal(shortcuts, wantShortcuts) {
		t.Fatalf("got shortcuts %+v, want %+v", shortcuts, wantShortcuts)
	}
	wantItems := []hub.Item{{
		ID:     "app:example.atelier_123456789abcd!app",
		Name:   "Atelier Étoile™",
		Kind:   hub.KindStore,
		Target: `shell:AppsFolder\Example.Atelier_123456789abcd!App`,
	}}
	if got := hub.StoreItems(apps); !slices.Equal(got, wantItems) {
		t.Fatalf("got store items %+v, want %+v", got, wantItems)
	}
}

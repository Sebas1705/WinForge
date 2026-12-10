package hub

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceOpensFromCacheWhileRefreshRuns(t *testing.T) {
	cache := t.TempDir()
	item := Item{ID: "steam:10", Name: "Cloud Loom", Kind: KindSteam, Target: "steam://rungameid/10"}
	seed := NewService(ServiceOptions{CacheDir: cache, Scan: func() ([]Item, []Folder, error) {
		return []Item{item}, nil, nil
	}})
	if err := seed.Refresh(); err != nil {
		t.Fatal(err)
	}

	started, release := make(chan struct{}), make(chan struct{})
	service := NewService(ServiceOptions{CacheDir: cache, Scan: func() ([]Item, []Folder, error) {
		close(started)
		<-release
		return nil, nil, nil
	}})
	done := make(chan error, 1)
	go func() { done <- service.Refresh() }()
	<-started
	cached := service.View()
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := cached.Uncatalogued; len(got) != 1 || got[0].Name != item.Name {
		t.Fatalf("cached apps = %+v, want %s", got, item.Name)
	}
	if got := service.View().Uncatalogued; len(got) != 0 {
		t.Fatalf("refreshed apps = %+v, want empty", got)
	}
	if err := service.Launch(item.ID); err == nil {
		t.Fatal("launched a removed item")
	}
}

func TestServiceLaunchesKnownIDsAndKeepsPartialInventory(t *testing.T) {
	item := Item{
		ID: `lnk:x:\tests\loom.exe|--sample`, Name: "Loom", Kind: KindShortcut,
		Target: `X:\Tests\loom.exe`, Link: `X:\Fake Menu\Loom.lnk`, Args: "--sample",
	}
	sourceErr := errors.New("source failed")
	var launched []string
	service := NewService(ServiceOptions{
		Scan: func() ([]Item, []Folder, error) {
			return []Item{item, {ID: "store:other", Name: "atelier"}}, nil, sourceErr
		},
		Launch: func(item Item) error {
			launched = append(launched, launchPath(item))
			return nil
		},
	})
	if err := service.Refresh(); !errors.Is(err, sourceErr) {
		t.Fatalf("Refresh() = %v, want %v", err, sourceErr)
	}
	view := service.View()
	if got := view.Uncatalogued; len(got) != 2 || got[0].Name != "atelier" || got[1].Name != item.Name {
		t.Fatalf("apps = %+v, want both apps sorted", got)
	}
	data, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"groups":[]`, `"uncatalogued":[`, `"catalogId":`} {
		if !strings.Contains(string(data), field) {
			t.Errorf("view %s is missing %s", data, field)
		}
	}
	for _, sensitive := range []string{"loom.exe", "Loom.lnk", "--sample"} {
		if strings.Contains(string(data), sensitive) {
			t.Errorf("view exposes %q: %s", sensitive, data)
		}
	}
	if err := service.Launch("missing"); err == nil {
		t.Fatal("launched an unknown id")
	}
	if err := service.Launch(view.Uncatalogued[1].ID); err != nil {
		t.Fatal(err)
	}
	if len(launched) != 1 || launched[0] != item.Link {
		t.Fatalf("launched %v, want only %q", launched, item.Link)
	}
}

func TestServiceImportsShellShortcutsAndPreservesSavedEntries(t *testing.T) {
	profilePath := filepath.Join(t.TempDir(), "hub", "apps.json")
	remote := Entry{Name: "Paper Comet", Hidden: true}
	if err := Save(profilePath, File{Entries: map[string]Entry{"steam:20": remote}}); err != nil {
		t.Fatal(err)
	}
	link := Shortcut{Name: "Écho™", Path: `X:\Fake Menu\2 Órbita\Écho™.lnk`}
	shortcuts := []Shortcut{link, {Name: "Uninstall Écho", Path: `X:\Fake Menu\2 Órbita\Uninstall Écho.lnk`}}
	env := func(key string) string {
		if key == "APPDATA" {
			return `X:\Fake Menu`
		}
		return ""
	}
	exists := func(target string) bool {
		t.Errorf("checked the empty shell target: %q", target)
		return false
	}
	items := ShortcutItems(shortcuts, exists, env)
	folders := ShortcutFolders(shortcuts, exists, env)
	const id = `lnk:%appdata%\2 órbita\écho™.lnk`
	if len(items) != 1 || items[0].ID != id || items[0].Link != link.Path {
		t.Fatalf("items = %+v, want the shell shortcut", items)
	}
	if len(folders) != 1 || folders[0].Name != "2 Órbita" || len(folders[0].IDs) != 1 || folders[0].IDs[0] != id {
		t.Fatalf("folders = %+v, want the numbered parent and the shortcut's ID", folders)
	}
	service := NewService(ServiceOptions{
		EntriesPath: func() string { return profilePath },
		Scan:        func() ([]Item, []Folder, error) { return items, folders, nil },
	})
	if err := service.Refresh(); err != nil {
		t.Fatal(err)
	}
	if !service.ImportAvailable() {
		t.Fatal("numbered folder import was unavailable")
	}
	if err := service.Import(); err != nil {
		t.Fatal(err)
	}
	view := service.View()
	if service.ImportAvailable() || len(view.Groups) != 1 || len(view.Groups[0].Apps) != 1 {
		t.Fatalf("expected a one-time import with one app: %+v", view)
	}
	entry := Entry{Name: `Écho "Lab"™`, Group: "Órbita"}
	if err := service.SaveEntries(map[string]Entry{view.Groups[0].Apps[0].ID: entry}, []string{"Órbita"}); err != nil {
		t.Fatal(err)
	}
	file, err := Load(profilePath)
	if err != nil || file.Entries[id] != entry || file.Entries["steam:20"] != remote {
		t.Fatalf("Load() = %+v, %v, want both saved entries", file, err)
	}
}

func TestLaunchPathUsesShellTargetsForStoreAndGames(t *testing.T) {
	for _, item := range []Item{
		{ID: "app:example!app", Kind: KindStore, Target: `shell:AppsFolder\Example!App`},
		{ID: "steam:10", Kind: KindSteam, Target: "steam://rungameid/10", Link: `X:\Fake Menu\Loom.lnk`},
		{ID: "epic:Moon/Orchard", Kind: KindEpic, Target: "com.epicgames.launcher://apps/Moon%2FOrchard?action=launch"},
	} {
		if got := launchPath(item); got != item.Target {
			t.Errorf("launchPath(%q) = %q, want %q", item.ID, got, item.Target)
		}
	}
}

func TestServiceLoadsCachedIconsAndResolvesCachedLaunchesWithAFreshScan(t *testing.T) {
	dir := t.TempDir()
	const id = "steam:10"
	scan := func() ([]Item, []Folder, error) {
		return []Item{{ID: id, Name: "Loom", Kind: KindSteam, Target: "steam://rungameid/10"}}, nil, nil
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	first := NewService(ServiceOptions{CacheDir: dir, Scan: scan, Icon: func(Item) []byte {
		return data.Bytes()
	}})
	if err := first.Refresh(); err != nil {
		t.Fatal(err)
	}
	icon := first.Icon(id)
	if !strings.HasPrefix(icon, "data:image/png;base64,") {
		t.Fatalf("Icon() = %q, want PNG data URL", icon)
	}
	var scanned bool
	second := NewService(ServiceOptions{
		CacheDir: dir,
		Scan: func() ([]Item, []Folder, error) {
			scanned = true
			return scan()
		},
		Launch: func(item Item) error {
			if !scanned || item.Target != "steam://rungameid/10" {
				t.Errorf("Launch used a target from the cache: %+v", item)
			}
			return nil
		},
	})
	if got := second.Icon(id); got != icon {
		t.Fatalf("cached Icon() = %q, want %q", got, icon)
	}
	if err := second.Launch(id); err != nil {
		t.Fatal(err)
	}
}

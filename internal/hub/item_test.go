package hub_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/hub"
)

func TestCollectKeepsGoodSourcesWhenOneFails(t *testing.T) {
	unavailable := errors.New("source unavailable")
	brokenManifest := errors.New("manifest unreadable")
	partial := hub.Item{ID: "epic:MoonOrchard", Name: "Moon Orchard", Kind: hub.KindEpic}
	good := hub.Item{ID: "steam:100001", Name: "Cloud Loom", Kind: hub.KindSteam}

	items, errs := hub.Collect(
		func() ([]hub.Item, error) { return nil, unavailable },
		func() ([]hub.Item, error) { return []hub.Item{partial}, brokenManifest },
		func() ([]hub.Item, error) { return []hub.Item{good}, nil },
	)
	if !slices.Equal(items, []hub.Item{partial, good}) {
		t.Fatalf("got items %+v, want both available items", items)
	}
	if len(errs) != 2 || !errors.Is(errs[0], unavailable) || !errors.Is(errs[1], brokenManifest) {
		t.Fatalf("got errors %v, want both source errors", errs)
	}
}

func TestDedupeByID(t *testing.T) {
	game := hub.Item{ID: "steam:100001", Name: "Cloud Loom", Kind: hub.KindSteam, Target: "steam://rungameid/100001"}
	other := hub.Item{ID: "epic:CloudLoom", Name: game.Name, Kind: hub.KindEpic}
	shortcut := hub.Item{ID: game.ID, Name: "Cloud Loom Shortcut", Kind: hub.KindShortcut, Exe: "loom.exe"}
	want := game
	want.Exe = shortcut.Exe

	items := []hub.Item{game, other, shortcut}
	got := hub.Dedupe(items)
	if !slices.Equal(got, []hub.Item{want, other}) {
		t.Fatalf("got %+v, want %+v", got, []hub.Item{want, other})
	}
	if items[0] != game {
		t.Fatalf("dedupe modified the input: %+v", items[0])
	}
}

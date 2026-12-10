package hub_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Sebas1705/WinForge/internal/hub"
)

func TestSteamGamesFromManifests(t *testing.T) {
	libraries := []fs.FS{
		fstest.MapFS{},
		fstest.MapFS{
			"steamapps/appmanifest_100001.acf": {Data: []byte(`"AppState" {
				// Only the outer fields identify the game.
				"AppID" "100001"
				"name" "Cloud \"Loom\"™"
				"UserConfig" { "name" "Unrelated value" }
			}`)},
			"steamapps/appmanifest_100002.acf": {Data: []byte(`"AppState" { "appid" "100002" "name" "Proton 42.0" }`)},
			"steamapps/appmanifest_100003.acf": {Data: []byte(`"AppState" { "appid" "100003" "name" "STEAMWORKS COMMON REDISTRIBUTABLES" }`)},
			"appmanifest_100004.acf":           {Data: []byte("not under steamapps")},
			"steamapps/notes.txt":              {Data: []byte("not a manifest")},
		},
		fstest.MapFS{
			"steamapps/appmanifest_100005.acf": {Data: []byte(`"AppState" { "appid" "100005" "name" "Comet Mill" }`)},
		},
	}
	got, err := hub.SteamGames(libraries)
	if err != nil {
		t.Fatal(err)
	}
	want := []hub.Item{
		{ID: "steam:100001", Name: `Cloud "Loom"™`, Kind: hub.KindSteam, Target: "steam://rungameid/100001"},
		{ID: "steam:100005", Name: "Comet Mill", Kind: hub.KindSteam, Target: "steam://rungameid/100005"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestEpicSkipsIncompleteAndAddons(t *testing.T) {
	manifests := fstest.MapFS{
		"00-broken.item": {Data: []byte(`{"AppName":`)},
		"base.item": {Data: []byte(`{
			"AppName":"Moon/Orchard #1","DisplayName":"Moon Orchard","InstallLocation":"X:/FakeGames/Orchard",
			"MainGameAppName":"Moon/Orchard #1","bIsApplication":true
		}`)},
		"incomplete.item": {Data: []byte(`{
			"AppName":"RainLattice","DisplayName":"Rain Lattice","InstallLocation":"X:/FakeGames/Orchard",
			"bIsIncompleteInstall":true
		}`)},
		"addon.item": {Data: []byte(`{
			"AppName":"OrchardExtra","DisplayName":"Orchard Extra","InstallLocation":"X:/FakeGames/Orchard",
			"MainGameAppName":"Moon/Orchard #1"
		}`)},
		"dlc.item": {Data: []byte(`{
			"AppName":"OrchardBonus","DisplayName":"Orchard Bonus","InstallLocation":"X:/FakeGames/Orchard",
			"bIsDLC":true
		}`)},
		"missing.item": {Data: []byte(`{
			"AppName":"SunOrchard","DisplayName":"Sun Orchard","InstallLocation":"X:/FakeGames/Missing"
		}`)},
		"notes.txt": {Data: []byte("not a manifest")},
	}
	got, err := hub.EpicGames(manifests, func(location string) bool { return location == "X:/FakeGames/Orchard" })
	if err == nil || !strings.Contains(err.Error(), "00-broken.item") {
		t.Fatalf("got error %v, want the broken manifest reported", err)
	}
	want := []hub.Item{{
		ID:     "epic:Moon/Orchard #1",
		Name:   "Moon Orchard",
		Kind:   hub.KindEpic,
		Target: "com.epicgames.launcher://apps/Moon%2FOrchard%20%231?action=launch&silent=true",
	}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

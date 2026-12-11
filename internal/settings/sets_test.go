package settings_test

import (
	"testing"

	"github.com/Sebas1705/WinForge/internal/settings"
)

func TestSoundSwitchAndTranslucentTBAreListed(t *testing.T) {
	want := map[string]settings.Path{
		"soundswitch":   {Root: settings.RootAppData, Rel: "SoundSwitch/SoundSwitchConfiguration.json"},
		"translucenttb": {Root: settings.RootLocalAppData, Rel: "Packages/28017CharlesMilette.TranslucentTB_v826wp6bftszj/RoamingState/settings.json"},
	}
	found := 0
	for _, s := range settings.Sets {
		p, ok := want[s.ID]
		if !ok {
			continue
		}
		found++
		if len(s.Paths) != 1 || s.Paths[0] != p {
			t.Errorf("%s: paths %+v, want %+v", s.ID, s.Paths, p)
		}
	}
	if found != len(want) {
		t.Fatalf("found %d of %d sets", found, len(want))
	}
}

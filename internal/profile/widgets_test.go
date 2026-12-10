package profile_test

import (
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/widgets"
)

func TestProfilesCarryWidgets(t *testing.T) {
	cat := load(t)
	cards := widgets.Config{Version: 1, Cards: map[string]widgets.Card{"disks": {On: true, Scale: 99}}}.Normalized()
	p := catalog.Profile{ID: "mine", Name: "Mine", Widgets: &cards}
	store := &profile.Store{Dir: t.TempDir()}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	read := func() catalog.Profile {
		all, err := store.List(cat)
		if err != nil || len(all) != 1 {
			t.Fatal(all, err)
		}
		return all[0]
	}
	if got := read().Widgets; got == nil || !got.Cards["disks"].On || got.Cards["disks"].Scale != 2 {
		t.Fatalf("widgets: %+v", got)
	}

	// Editing the apps keeps them.
	if err := store.SaveKeeping(catalog.Profile{ID: "mine", Name: "Renamed"}, cat); err != nil {
		t.Fatal(err)
	}
	if read().Widgets == nil {
		t.Fatal("lost on edit")
	}

	// A share code leaves them out.
	code, err := profile.EncodeCode(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := profile.DecodeCode(code, cat)
	if err != nil || got.Profile.Widgets != nil {
		t.Fatal("code carries widgets", err)
	}

	if err := store.SetWidgets("mine", nil); err != nil {
		t.Fatal(err)
	}
	if read().Widgets != nil {
		t.Fatal("not removed")
	}
	if err := store.SetWidgets("other", &cards); err == nil || !strings.Contains(err.Error(), "other") {
		t.Fatal("unknown profile", err)
	}
}

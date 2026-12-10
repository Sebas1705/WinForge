package appconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLayoutNormalized(t *testing.T) {
	want := LayoutSettings{Window: SizeSmall, Icons: SizeSmall}
	for _, bad := range []LayoutSettings{{}, {Window: "huge", Icons: "x", Columns: 2}, {Columns: 11}} {
		if got := bad.Normalized(); got != want {
			t.Errorf("%+v normalized to %+v", bad, got)
		}
	}
	good := LayoutSettings{Window: SizeLarge, Icons: SizeMedium, Columns: 10, HideNames: true, HideFooter: true}
	if got := good.Normalized(); got != good {
		t.Errorf("a valid layout changed: %+v", got)
	}
}

func TestLayoutInTheSettingsFile(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	// A damaged layout must not take the other settings with it.
	if err := os.WriteFile(s.Path, []byte(`{"hub":{"enabled":true,"layout":{"columns":"many"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := s.Load()
	if err != nil || !c.Hub.Enabled || c.Hub.Layout != (LayoutSettings{}) {
		t.Fatalf("got %+v, %v", c.Hub, err)
	}
	layout := LayoutSettings{Window: SizeLarge, Icons: SizeSmall, Columns: 6, HideNames: true}
	if err := s.UpdateHub(func(h *HubSettings) { h.Layout = layout }); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(Config{ProfilesDir: "elsewhere"}); err != nil {
		t.Fatal(err)
	}
	c, err = s.Load()
	if err != nil || !c.Hub.Enabled || c.Hub.Layout != layout || c.ProfilesDir != "elsewhere" {
		t.Fatalf("got %+v, %v", c, err)
	}
}

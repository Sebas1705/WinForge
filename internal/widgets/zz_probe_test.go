package widgets

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestZZProbe(t *testing.T) {
	if os.Getenv("WF_PROBE") == "" {
		t.Skip()
	}
	r, err := FindRainmeter()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(filepath.Join(os.Getenv("APPDATA"), "WinForge", "profiles"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Language = "es"
	at := map[string][2]int{"runners": {330, 30}, "docker": {660, 30}, "monitor": {990, 30}, "github": {2900, 30}, "reviews": {3220, 30}, "ai": {3540, 30},
		"projects": {3540, 500}, "disks": {24, 426}}
	for id, p := range at {
		c := cfg.Cards[id]
		c.On, c.Placed, c.X, c.Y = true, true, p[0], p[1]
		c.Rows = Config{}.Normalized().Cards[id].Rows
		cfg.Cards[id] = c
	}
	s := SystemSources()
	if err := r.Apply(cfg, func(id string, card Card) View { return s.Collect(context.Background(), id, card, cfg.Language) }); err != nil {
		t.Fatal(err)
	}
}

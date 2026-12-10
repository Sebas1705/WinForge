package widgets

import (
	"context"
	"os"
	"testing"
)

func TestZZEdge(t *testing.T) {
	if os.Getenv("WF_PROBE") == "" {
		t.Skip()
	}
	r, err := FindRainmeter()
	if err != nil {
		t.Fatal(err)
	}
	s := SystemSources()
	cfg := Config{}.Normalized()
	cfg.Language = "en"
	at := map[string][2]int{"github": {30, 30}, "reviews": {440, 30}, "docker": {800, 30}, "monitor": {1200, 30}, "ai": {1560, 30}, "runners": {1900, 30}}
	for id, p := range at {
		c := cfg.Cards[id]
		c.On, c.Placed, c.X, c.Y = true, true, p[0], p[1]
		switch id {
		case "github":
			c.Scale, c.Title, c.Rows = 1.5, "A very long title with % [signs] #x", 3
		case "docker":
			c.HideUsage, c.Rows, c.Scale = true, 3, 0.8
		case "monitor":
			c.Hidden = []string{"gpu", "network"}
		case "ai":
			c.HideClaude = true
		}
		cfg.Cards[id] = c
	}
	cfg.Cards["projects"] = Card{}
	cfg.Cards["disks"] = Card{}
	err = r.Apply(cfg, func(id string, card Card) View {
		switch id {
		case "reviews":
			return View{ID: id, Lang: "en", Status: "09:00", Head: "UP TO DATE", HeadColor: "#4ade80"}
		case "runners":
			return View{ID: id, Lang: "en", Status: "09:00", Error: "Sign in to GitHub: run gh auth login"}
		}
		return s.Collect(context.Background(), id, card, "en")
	})
	if err != nil {
		t.Fatal(err)
	}
}

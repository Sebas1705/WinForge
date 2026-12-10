package hub

import "testing"

func TestCoversScreen(t *testing.T) {
	screen := rect{0, 0, 2560, 1440}
	for name, tc := range map[string]struct {
		window rect
		style  uint32
		want   bool
	}{
		"borderless game":                  {screen, 0, true},
		"maximized, taskbar visible":       {rect{-8, -8, 2568, 1400}, styleMaximize | styleCaption, false},
		"maximized, taskbar hides itself":  {rect{-8, -8, 2568, 1448}, styleMaximize | styleCaption, false},
		"maximized borderless full screen": {screen, styleMaximize, true},
		"normal window":                    {rect{100, 100, 900, 700}, styleCaption, false},
		"on the other monitor only":        {rect{2560, 0, 5120, 1440}, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := coversScreen(tc.window, screen, tc.style); got != tc.want {
				t.Errorf("coversScreen = %v, want %v", got, tc.want)
			}
		})
	}
}

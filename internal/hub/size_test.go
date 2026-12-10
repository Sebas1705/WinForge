package hub

import "testing"

func TestWindowSizeFitsTheWorkArea(t *testing.T) {
	for setting, want := range map[string][2]int{"": {640, 480}, "small": {640, 480}, "medium": {900, 600}, "large": {1280, 660}} {
		if w, h := WindowSize(setting); w != want[0] || h != want[1] {
			t.Errorf("%q: %dx%d", setting, w, h)
		}
	}
	if w, h := FitSize(1920, 990, 1366, 728); w != 1366 || h != 728 {
		t.Errorf("not clamped: %dx%d", w, h)
	}
	if w, h := FitSize(640, 480, 2560, 1400); w != 640 || h != 480 {
		t.Errorf("changed: %dx%d", w, h)
	}
}

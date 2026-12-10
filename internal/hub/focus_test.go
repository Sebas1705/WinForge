package hub

import "testing"

func TestFocusWatchClosesOnlyAfterFocusWasHeldAndThenLost(t *testing.T) {
	const own, other = 1, 2
	for name, tc := range map[string]struct {
		samples []uintptr
		want    bool
	}{
		"still appearing":    {[]uintptr{other, other, other}, false},
		"holds focus":        {[]uintptr{other, own, own}, false},
		"passing change":     {[]uintptr{own, other, own, other}, false},
		"no foreground":      {[]uintptr{own, 0, 0, 0}, false},
		"moved to other app": {[]uintptr{own, other, other}, true},
	} {
		t.Run(name, func(t *testing.T) {
			var watch focusWatch
			var got bool
			for _, foreground := range tc.samples {
				got = watch.lost(foreground, own)
			}
			if got != tc.want {
				t.Errorf("lost = %v, want %v", got, tc.want)
			}
		})
	}
}

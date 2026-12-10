package hub

// lostSamples is how many consecutive samples another window must hold the foreground
// before the launcher counts as abandoned, so a passing focus change does not close it.
const lostSamples = 2

// focusWatch decides when a shown launcher has lost focus. It only counts a loss after
// the launcher has actually held the foreground: while the window is still appearing,
// or if Windows refuses to activate it, it must stay on screen.
type focusWatch struct {
	focused bool
	away    int
}

func (w *focusWatch) lost(foreground, own uintptr) bool {
	switch {
	case foreground == own:
		w.focused, w.away = true, 0
	case w.focused && foreground != 0:
		w.away++
	}
	return w.away >= lostSamples
}

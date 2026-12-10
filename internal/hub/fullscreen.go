package hub

// Window styles that tell a maximized window apart from a full-screen one.
const (
	styleCaption  = 0x00C00000
	styleMaximize = 0x01000000
)

type rect struct{ left, top, right, bottom int32 }

// coversScreen says whether a window is full screen on its monitor, as games, video players and
// presentations are. A maximized window with a title bar is not, even when it reaches the edges
// because the taskbar hides itself.
func coversScreen(window, monitor rect, style uint32) bool {
	if style&styleMaximize != 0 && style&styleCaption == styleCaption {
		return false
	}
	return window.left <= monitor.left && window.top <= monitor.top &&
		window.right >= monitor.right && window.bottom >= monitor.bottom
}

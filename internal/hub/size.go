package hub

// WindowSize is the launcher window's size, in logical pixels, for a size setting.
func WindowSize(setting string) (width, height int) {
	switch setting {
	case "medium":
		return 900, 600
	case "large":
		return 1280, 660
	}
	return 640, 480
}

// FitSize shrinks a window that is larger than the room there is for it.
func FitSize(width, height, maxWidth, maxHeight int) (int, int) {
	return min(width, maxWidth), min(height, maxHeight)
}

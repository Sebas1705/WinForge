package hub

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const DefaultHotkey = "Ctrl+Shift+Space"

var ErrHotkeyTaken = errors.New("hotkey is already registered")

func HotkeyProblem(err error) string {
	if errors.Is(err, ErrHotkeyTaken) {
		return "hotkey-taken"
	}
	return "hotkey-unavailable"
}

// ParseHotkey returns the Win32 modifier mask and virtual-key code.
func ParseHotkey(value string) (mods, vk uint32, err error) {
	parts := strings.Split(strings.ToUpper(value), "+")
	last := len(parts) - 1
	if last == 0 {
		return 0, 0, errors.New("hotkey needs a modifier")
	}
	for _, part := range parts[:last] {
		var mod uint32
		switch strings.TrimSpace(part) {
		case "ALT":
			mod = 0x01
		case "CTRL", "CONTROL":
			mod = 0x02
		case "SHIFT":
			mod = 0x04
		case "WIN", "WINDOWS":
			mod = 0x08
		default:
			return 0, 0, fmt.Errorf("unknown hotkey modifier %q", part)
		}
		if mods&mod != 0 {
			return 0, 0, fmt.Errorf("duplicate hotkey modifier %q", part)
		}
		mods |= mod
	}
	key := strings.TrimSpace(parts[last])
	if len(key) == 1 && (key[0] >= 'A' && key[0] <= 'Z' || key[0] >= '0' && key[0] <= '9') {
		return mods, uint32(key[0]), nil
	}
	switch key {
	case "SPACE":
		return mods, 0x20, nil
	case "TAB":
		return mods, 0x09, nil
	case "ENTER":
		return mods, 0x0d, nil
	case "ESC", "ESCAPE":
		return mods, 0x1b, nil
	}
	if number, ok := strings.CutPrefix(key, "F"); ok {
		if n, err := strconv.Atoi(number); err == nil && n >= 1 && n <= 24 {
			return mods, uint32(0x6f + n), nil
		}
	}
	return 0, 0, fmt.Errorf("unknown hotkey key %q", key)
}

// ResolveHotkey uses the default for a missing or invalid saved value and reports invalid values.
func ResolveHotkey(saved string) (mods, vk uint32, err error) {
	if saved != "" {
		mods, vk, err = ParseHotkey(saved)
		if err == nil {
			return
		}
	}
	mods, vk, _ = ParseHotkey(DefaultHotkey)
	return
}

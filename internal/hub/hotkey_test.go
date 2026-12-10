package hub

import "testing"

func TestParseDefaultHotkey(t *testing.T) {
	mods, key, err := ParseHotkey(DefaultHotkey)
	if err != nil || mods != 0x06 || key != 0x20 {
		t.Fatalf("ParseHotkey(%q) = %#x, %#x, %v", DefaultHotkey, mods, key, err)
	}
}

func TestParseRejectsInvalidHotkeys(t *testing.T) {
	for _, invalid := range []string{"Space", "Ctrl+Unknown", "Ctrl+Ctrl+Space", "Ctrl+"} {
		if _, _, err := ParseHotkey(invalid); err == nil {
			t.Errorf("ParseHotkey(%q) succeeded", invalid)
		}
	}
}

func TestResolveHotkeyReportsInvalidSavedValue(t *testing.T) {
	mods, key, err := ResolveHotkey("Shift+Unknown")
	if err == nil || mods != 0x06 || key != 0x20 {
		t.Fatalf("ResolveHotkey() = %#x, %#x, %v", mods, key, err)
	}
	mods, key, err = ResolveHotkey("")
	if err != nil || mods != 0x06 || key != 0x20 {
		t.Fatalf("ResolveHotkey() with no preference = %#x, %#x, %v", mods, key, err)
	}
}

package pccopy

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/Sebas1705/WinForge/internal/privacy"
)

// Preference is one Windows preference of the fixed list, as a copy holds it.
type Preference struct {
	ID    string `json:"id"`    // for example "file-extensions"
	Value string `json:"value"` // decimal or digit string
}

// PrefDef says where a preference lives below HKEY_CURRENT_USER and which
// values it may hold.
type PrefDef struct {
	ID, Path, Name string
	Type           uint32 // privacy.TypeDWord or privacy.TypeString
	Min, Max       int
}

const (
	themesKey   = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	advancedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
	searchKey   = `Software\Microsoft\Windows\CurrentVersion\Search`
	clipKey     = `Software\Microsoft\Clipboard`
	mouseKey    = `Control Panel\Mouse`
	keyboardKey = `Control Panel\Keyboard`
)

// preferences is the closed list: nothing else is read or written.
var preferences = []PrefDef{
	{"apps-light-theme", themesKey, "AppsUseLightTheme", privacy.TypeDWord, 0, 1},
	{"system-light-theme", themesKey, "SystemUsesLightTheme", privacy.TypeDWord, 0, 1},
	{"transparency", themesKey, "EnableTransparency", privacy.TypeDWord, 0, 1},
	{"file-extensions", advancedKey, "HideFileExt", privacy.TypeDWord, 0, 1},
	{"hidden-files", advancedKey, "Hidden", privacy.TypeDWord, 1, 2},
	{"taskbar-alignment", advancedKey, "TaskbarAl", privacy.TypeDWord, 0, 1},
	{"taskbar-widgets", advancedKey, "TaskbarDa", privacy.TypeDWord, 0, 1},
	{"task-view-button", advancedKey, "ShowTaskViewButton", privacy.TypeDWord, 0, 1},
	{"explorer-opens-on", advancedKey, "LaunchTo", privacy.TypeDWord, 1, 2},
	{"taskbar-search", searchKey, "SearchboxTaskbarMode", privacy.TypeDWord, 0, 3},
	{"clipboard-history", clipKey, "EnableClipboardHistory", privacy.TypeDWord, 0, 1},
	{"mouse-speed", mouseKey, "MouseSpeed", privacy.TypeString, 0, 2},
	{"mouse-threshold-1", mouseKey, "MouseThreshold1", privacy.TypeString, 0, 100},
	{"mouse-threshold-2", mouseKey, "MouseThreshold2", privacy.TypeString, 0, 100},
	{"mouse-sensitivity", mouseKey, "MouseSensitivity", privacy.TypeString, 1, 20},
	{"keyboard-delay", keyboardKey, "KeyboardDelay", privacy.TypeString, 0, 3},
	{"keyboard-speed", keyboardKey, "KeyboardSpeed", privacy.TypeString, 0, 31},
}

// Preferences returns the preferences a copy keeps.
func Preferences() []PrefDef { return append([]PrefDef(nil), preferences...) }

// Parse reads a registry value as a copy writes it. It is false for a value
// that is absent, of another type or out of range.
func (d PrefDef) Parse(v privacy.Value) (string, bool) {
	if !v.Exists || v.Type != d.Type {
		return "", false
	}
	var s string
	switch d.Type {
	case privacy.TypeDWord:
		if len(v.Data) != 4 {
			return "", false
		}
		s = strconv.FormatUint(uint64(binary.LittleEndian.Uint32(v.Data)), 10)
	case privacy.TypeString:
		if len(v.Data)%2 != 0 {
			return "", false
		}
		units := make([]uint16, len(v.Data)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(v.Data[2*i:])
		}
		s = strings.TrimSuffix(string(utf16.Decode(units)), "\x00")
	}
	n, ok := d.number(s)
	if !ok {
		return "", false
	}
	return strconv.Itoa(n), true
}

// Encode returns the type and bytes to write for a value of a copy.
func (d PrefDef) Encode(s string) (typ uint32, data []byte, ok bool) {
	n, ok := d.number(s)
	if !ok {
		return 0, nil, false
	}
	switch d.Type {
	case privacy.TypeDWord:
		data = binary.LittleEndian.AppendUint32(nil, uint32(n))
	case privacy.TypeString:
		for _, u := range utf16.Encode([]rune(strconv.Itoa(n) + "\x00")) {
			data = binary.LittleEndian.AppendUint16(data, u)
		}
	default:
		return 0, nil, false
	}
	return d.Type, data, true
}

// number accepts digits only, within the range of the preference.
func (d PrefDef) number(s string) (int, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= d.Min && n <= d.Max
}

func collectPreferences(s Sources, inv *Inventory) {
	for _, d := range preferences {
		v, err := s.Registry(d.Path, d.Name)
		if err != nil {
			inv.gap("preferences", fmt.Errorf("%s: %w", d.Name, err))
			continue
		}
		if !v.Exists {
			continue
		}
		value, ok := d.Parse(v)
		if !ok {
			inv.gap("preferences", fmt.Errorf("%s holds a value that is not copied", d.Name))
			continue
		}
		inv.Preferences = append(inv.Preferences, Preference{ID: d.ID, Value: value})
	}
}

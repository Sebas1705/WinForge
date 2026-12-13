package pccopy

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Sebas1705/WinForge/internal/privacy"
)

func dwordValue(v uint32) privacy.Value {
	return privacy.Value{Exists: true, Type: privacy.TypeDWord, Data: binary.LittleEndian.AppendUint32(nil, v)}
}

func stringValue(s string) privacy.Value {
	var data []byte
	for _, u := range utf16.Encode([]rune(s + "\x00")) {
		data = binary.LittleEndian.AppendUint16(data, u)
	}
	return privacy.Value{Exists: true, Type: privacy.TypeString, Data: data}
}

func TestPreferenceRoundTripAndRange(t *testing.T) {
	const (
		themes   = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
		advanced = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
		search   = `Software\Microsoft\Windows\CurrentVersion\Search`
		clip     = `Software\Microsoft\Clipboard`
		mouse    = `Control Panel\Mouse`
		keyboard = `Control Panel\Keyboard`
	)
	dword, str := privacy.TypeDWord, privacy.TypeString
	want := []PrefDef{
		{"apps-light-theme", themes, "AppsUseLightTheme", dword, 0, 1},
		{"system-light-theme", themes, "SystemUsesLightTheme", dword, 0, 1},
		{"transparency", themes, "EnableTransparency", dword, 0, 1},
		{"file-extensions", advanced, "HideFileExt", dword, 0, 1},
		{"hidden-files", advanced, "Hidden", dword, 1, 2},
		{"taskbar-alignment", advanced, "TaskbarAl", dword, 0, 1},
		{"taskbar-widgets", advanced, "TaskbarDa", dword, 0, 1},
		{"task-view-button", advanced, "ShowTaskViewButton", dword, 0, 1},
		{"explorer-opens-on", advanced, "LaunchTo", dword, 1, 2},
		{"taskbar-search", search, "SearchboxTaskbarMode", dword, 0, 3},
		{"clipboard-history", clip, "EnableClipboardHistory", dword, 0, 1},
		{"mouse-speed", mouse, "MouseSpeed", str, 0, 2},
		{"mouse-threshold-1", mouse, "MouseThreshold1", str, 0, 100},
		{"mouse-threshold-2", mouse, "MouseThreshold2", str, 0, 100},
		{"mouse-sensitivity", mouse, "MouseSensitivity", str, 1, 20},
		{"keyboard-delay", keyboard, "KeyboardDelay", str, 0, 3},
		{"keyboard-speed", keyboard, "KeyboardSpeed", str, 0, 31},
	}
	got := Preferences()
	if !slices.Equal(got, want) {
		t.Fatalf("Preferences() = %+v", got)
	}

	for _, d := range got {
		for _, n := range []int{d.Min, d.Max} {
			s := strconv.Itoa(n)
			typ, data, ok := d.Encode(s)
			if !ok || typ != d.Type {
				t.Fatalf("%s: Encode(%s) = %d, %v", d.ID, s, typ, ok)
			}
			back, ok := d.Parse(privacy.Value{Exists: true, Type: typ, Data: data})
			if !ok || back != s {
				t.Errorf("%s: %s came back as %q, %v", d.ID, s, back, ok)
			}
		}
		for _, bad := range []string{strconv.Itoa(d.Max + 1), strconv.Itoa(d.Min - 1), "x", "", " 1", "+1", "99999999999999999999"} {
			if _, _, ok := d.Encode(bad); ok {
				t.Errorf("%s: Encode(%q) accepted", d.ID, bad)
			}
		}
		n := strconv.Itoa(d.Min)
		other := stringValue(n)
		if d.Type == privacy.TypeString {
			other = dwordValue(uint32(d.Min))
		}
		for name, v := range map[string]privacy.Value{
			"other type": other,
			"absent":     {},
			"empty data": {Exists: true, Type: d.Type},
			"odd length": {Exists: true, Type: d.Type, Data: []byte{'1', 0, 0}},
		} {
			if s, ok := d.Parse(v); ok {
				t.Errorf("%s: %s parsed as %q", d.ID, name, s)
			}
		}
		over := dwordValue(uint32(d.Max + 1))
		if d.Type == privacy.TypeString {
			over = stringValue(strconv.Itoa(d.Max + 1))
		}
		if s, ok := d.Parse(over); ok {
			t.Errorf("%s: out of range parsed as %q", d.ID, s)
		}
	}

	// A string Windows stored without the final NUL is the same value.
	speed := got[11]
	if s, ok := speed.Parse(privacy.Value{Exists: true, Type: privacy.TypeString, Data: []byte{'1', 0}}); !ok || s != "1" {
		t.Errorf("no NUL: %q, %v", s, ok)
	}
	// The bytes are exact: four little endian, and UTF-16LE with a final NUL.
	if _, data, _ := got[0].Encode("1"); !slices.Equal(data, []byte{1, 0, 0, 0}) {
		t.Errorf("dword data = %v", data)
	}
	if _, data, _ := got[15].Encode("2"); !slices.Equal(data, []byte{'2', 0, 0, 0}) {
		t.Errorf("string data = %v", data)
	}
}

func TestCollectPreferences(t *testing.T) {
	values := map[string]privacy.Value{
		"AppsUseLightTheme": dwordValue(0),
		"Hidden":            dwordValue(1),
		"KeyboardSpeed":     stringValue("31"),
		"LaunchTo":          dwordValue(7), // out of range: named, not copied
	}
	registry := func(path, name string) (privacy.Value, error) {
		if name == "MouseSpeed" {
			return privacy.Value{}, errors.New("access denied")
		}
		return values[name], nil
	}
	inv := Collect(context.Background(), Sources{Registry: registry}, nil)

	want := []Preference{{"apps-light-theme", "0"}, {"hidden-files", "1"}, {"keyboard-speed", "31"}}
	if !slices.Equal(inv.Preferences, want) {
		t.Errorf("preferences = %+v", inv.Preferences)
	}
	var reasons []string
	for _, g := range inv.Gaps {
		if g.Source != "preferences" {
			t.Errorf("gap source = %q", g.Source)
		}
		reasons = append(reasons, g.Reason)
	}
	if len(reasons) != 2 || !strings.Contains(strings.Join(reasons, "\n"), "MouseSpeed: access denied") ||
		!strings.Contains(strings.Join(reasons, "\n"), "LaunchTo") {
		t.Errorf("gaps = %v", reasons)
	}

	b, err := json.Marshal(inv)
	if err != nil || !strings.Contains(string(b), `"preferences":[{"id":"apps-light-theme","value":"0"}`) {
		t.Errorf("inventory = %s, %v", b, err)
	}
	if b, _ := json.Marshal(Collect(context.Background(), Sources{}, nil)); strings.Contains(string(b), "preferences") {
		t.Errorf("empty inventory names preferences: %s", b)
	}
}

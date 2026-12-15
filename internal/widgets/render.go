package widgets

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Item is one row of a card.
type Item struct {
	Title   string
	Name    string // full Docker container name, used by the collector
	Detail  string
	Right   string
	Color   string // "#rrggbb" of the row's mark; empty hides it
	Open    string // folder or https address opened on click
	Percent int    // how full the row's bar is
	state   string // Docker state
	status  string // Docker status, including health
}

// View is what a card shows now.
type View struct {
	ID            string
	Lang          string
	Title         string // the card's own title
	Status        string
	Head          string // short state beside the heading
	HeadColor     string
	Summary       string
	Note          string // dim line under the rows
	Items         []Item
	More          []Item // second list: pull requests, disk usage, Claude Code
	MoreHead      string
	MoreHeadColor string
	Error         string
	Sensors       *Sensors // set for the monitor card, whose skin reads them itself
	controls      bool     // container controls are enabled
}

// Sanitize removes what Rainmeter would read as syntax and cuts the text to max characters.
func Sanitize(s string, max int) string {
	// Rainmeter expands %NAME%, which needs two percent signs: a lone one is just text.
	variables := strings.Count(s, "%") > 1
	s = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(`[]#"`, r) || r == '%' && variables:
			return -1
		case unicode.IsControl(r) || r == '\u2028' || r == '\u2029':
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}

// dockerDesktop is the one program a card may start: it is where containers are looked after.
func dockerDesktop() string {
	return filepath.Join(os.Getenv("ProgramFiles"), "Docker", "Docker", "Docker Desktop.exe")
}

// openTarget keeps a click action only when it is an existing folder, an https address that
// Rainmeter takes literally, or Docker Desktop.
func openTarget(s string) string {
	if s == "" || strings.ContainsAny(s, "[]#%\"\r\n") {
		return ""
	}
	if strings.HasPrefix(s, "https://") {
		return s
	}
	if filepath.IsAbs(s) && !strings.HasPrefix(s, `\\`) {
		if info, err := os.Stat(s); err == nil && (info.IsDir() || s == dockerDesktop()) {
			return s
		}
	}
	return ""
}

// utf16File encodes text the way Rainmeter reads non-ASCII files.
func utf16File(s string) []byte {
	units := utf16.Encode([]rune("\ufeff" + strings.ReplaceAll(s, "\n", "\r\n")))
	out := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[2*i:], u)
	}
	return out
}

func rgb(color string) string {
	if !colorPattern.MatchString(color) {
		return "255,255,255,0"
	}
	v, _ := strconv.ParseUint(color[1:], 16, 32)
	return fmt.Sprintf("%d,%d,%d,255", v>>16&255, v>>8&255, v&255)
}

// Data is the file a card reads its values from.
func Data(view View) []byte {
	var b strings.Builder
	set := func(key, value string) { fmt.Fprintf(&b, "%s=%s\n", key, value) }
	b.WriteString("[Variables]\n")
	if view.controls {
		// The click handler checks that Rainmeter is displaying the rows currently on disk.
		hash := sha256.New()
		for _, item := range view.Items[:min(len(view.Items), maxList)] {
			fmt.Fprintf(hash, "%q %t\n", item.Name, item.canStart())
		}
		set("ActionRows", fmt.Sprintf("%x", hash.Sum(nil)))
	}
	set("Status", Sanitize(view.Status, 20))
	set("Summary", Sanitize(view.Summary, 60))
	set("Note", Sanitize(view.Note, 60))
	set("Error", Sanitize(view.Error, 60))
	list := func(prefix, head, color string, items []Item) {
		set(prefix+"Head", Sanitize(head, 24))
		set(prefix+"HeadCol", rgb(color))
		n := min(len(items), maxList)
		set(prefix+"N", strconv.Itoa(n))
		for i, item := range items[:n] {
			k := strconv.Itoa(i + 1)
			set(prefix+"T"+k, Sanitize(item.Title, 80))
			set(prefix+"D"+k, Sanitize(item.Detail, 44))
			set(prefix+"R"+k, Sanitize(item.Right, 20))
			set(prefix+"C"+k, rgb(item.Color))
			set(prefix+"P"+k, strconv.Itoa(min(max(item.Percent, 0), 100)))
			set(prefix+"O"+k, openTarget(item.Open))
			if view.controls && item.canStart() {
				set(prefix+"S"+k, "1")
			}
		}
	}
	list("", view.Head, view.HeadColor, view.Items)
	list("M", view.MoreHead, view.MoreHeadColor, view.More)
	return utf16File(b.String())
}

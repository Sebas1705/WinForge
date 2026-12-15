// Package widgets draws desktop cards for Rainmeter, feeds them and keeps their settings.
package widgets

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	fileName    = "widgets.json"
	version     = 1
	maxFile     = 1 << 20
	maxList     = 30 // items a card can scroll through
	maxEntries  = 32 // folders or drives per card
	defaultRows = 4
	maxRows     = 12
)

// IDs of the cards, in the order the interface lists them.
var IDs = []string{"github", "reviews", "projects", "disks", "runners", "docker", "ai", "monitor"}

var defaultAccent = map[string]string{"github": "#a78bfa", "reviews": "#fbbf24", "projects": "#fb923c", "disks": "#f472b6",
	"runners": "#4ade80", "docker": "#38bdf8", "ai": "#60a5fa", "monitor": "#c084fc"}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// rowsOf is how many rows each card shows until the person says otherwise.
var rowsOf = map[string]int{"github": 5, "projects": 6, "runners": 12, "docker": 6}

var filterPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{0,64}$`)

// Card is what the person chose for one card.
type Card struct {
	On          bool     `json:"on"`
	X           int      `json:"x"`
	Y           int      `json:"y"`
	Placed      bool     `json:"placed"` // false leaves the position to Rainmeter
	Scale       float64  `json:"scale"`
	Accent      string   `json:"accent"`
	Title       string   `json:"title"` // empty uses the card's own title
	Rows        int      `json:"rows"`
	Folders     []string `json:"folders"`
	Drives      []string `json:"drives"` // empty means every fixed drive
	OnlyChanged bool     `json:"onlyChanged"`
	WarnAt      int      `json:"warnAt"`
	CriticalAt  int      `json:"criticalAt"`
	Include     []string `json:"include"` // GitHub owners or owner/repository; empty means all
	Exclude     []string `json:"exclude"`
	Filter      string   `json:"filter"` // beginning of the runner containers' names
	Click       string   `json:"click"`
	AutoRestart bool     `json:"autoRestart"`
	HideUsage   bool     `json:"hideUsage"`
	HideOllama  bool     `json:"hideOllama"`
	HideClaude  bool     `json:"hideClaude"`
	Hidden      []string `json:"hidden"` // monitor sections: cpu, gpu, ram, network
}

// Config is the whole widget configuration, and the format of an exported file.
type Config struct {
	Version  int             `json:"version"`
	Language string          `json:"language"` // "en" or "es", the language written on the cards
	Cards    map[string]Card `json:"cards"`
}

// Normalized returns the configuration with every value in range and only known cards.
func (c Config) Normalized() Config {
	out := Config{Version: version, Language: c.Language, Cards: map[string]Card{}}
	if out.Language != "es" {
		out.Language = "en"
	}
	for _, id := range IDs {
		card := c.Cards[id]
		if card.Scale == 0 {
			card.Scale = 1
		}
		card.Scale = min(max(card.Scale, 0.7), 2)
		if !colorPattern.MatchString(card.Accent) {
			card.Accent = defaultAccent[id]
		}
		card.Title = Sanitize(card.Title, 30)
		if card.Rows == 0 {
			card.Rows = defaultRows
			if n, ok := rowsOf[id]; ok {
				card.Rows = n
			}
		}
		card.Rows = min(max(card.Rows, 1), maxRows)
		card.X, card.Y = clampPosition(card.X), clampPosition(card.Y)
		card.Folders, card.Drives = cleanList(card.Folders), cleanList(card.Drives)
		card.Include, card.Exclude, card.Hidden = cleanList(card.Include), cleanList(card.Exclude), cleanList(card.Hidden)
		if card.Filter == "" || !filterPattern.MatchString(card.Filter) {
			card.Filter = "runner-"
		}
		if !containerCard(id) {
			card.AutoRestart = false
		}
		if !containerCard(id) || !actionMode(card.Click) {
			card.Click = "open"
		}
		if card.WarnAt < 1 || card.WarnAt > 100 {
			card.WarnAt = 85
		}
		if card.CriticalAt < 1 || card.CriticalAt > 100 {
			card.CriticalAt = 95
		}
		card.CriticalAt = max(card.CriticalAt, card.WarnAt)
		out.Cards[id] = card
	}
	return out
}

// AnyOn reports whether some card has to be collected.
func (c Config) AnyOn() bool {
	for _, card := range c.Cards {
		if card.On {
			return true
		}
	}
	return false
}

func clampPosition(v int) int { return min(max(v, -32000), 32000) }

func cleanList(in []string) []string {
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && len(s) <= 1024 && !slices.Contains(out, s) && len(out) < maxEntries {
			out = append(out, s)
		}
	}
	return out
}

// Parse reads a configuration file's content, rejecting what is not one.
func Parse(data []byte) (Config, error) {
	var c Config
	if len(data) > maxFile {
		return c, errors.New("the widget settings file is too large")
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("read widget settings: %w", err)
	}
	if c.Version != version {
		return Config{}, fmt.Errorf("unsupported widget settings version %d", c.Version)
	}
	return c.Normalized(), nil
}

// Load reads dir's settings; a missing file means the defaults. A damaged file is an error, so
// that it is not silently replaced.
func Load(dir string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, os.ErrNotExist) {
		return Config{}.Normalized(), nil
	}
	if err != nil {
		return Config{}, err
	}
	return Parse(data)
}

// Encode is the settings file's content.
func Encode(c Config) ([]byte, error) {
	data, err := json.MarshalIndent(c.Normalized(), "", "  ")
	return append(data, '\n'), err
}

// Save writes dir's settings atomically.
func Save(dir string, c Config) error {
	data, err := Encode(c)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, fileName), data)
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

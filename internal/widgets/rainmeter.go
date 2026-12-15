package widgets

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// ErrNoRainmeter means Rainmeter is not installed where WinForge can drive it.
var ErrNoRainmeter = errors.New("Rainmeter is not installed")

// root is the only skins folder WinForge writes into.
const root = "WinForge"

var folders = map[string]string{"github": "GitHub", "reviews": "Reviews", "projects": "Projects", "disks": "Disks",
	"runners": "Runners", "docker": "Docker", "ai": "AI", "monitor": "Monitor"}

// Rainmeter drives an installed Rainmeter.
type Rainmeter struct {
	Exe     string
	Ini     string // Rainmeter.ini, only read
	Skins   string
	Bang    func(args ...string) error
	Running func() bool
	Start   func() error
}

// FindRainmeter locates the installation.
func FindRainmeter() (Rainmeter, error) {
	var r Rainmeter
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if base := os.Getenv(env); base != "" {
			exe := filepath.Join(base, "Rainmeter", "Rainmeter.exe")
			if _, err := os.Stat(exe); err == nil {
				r.Exe = exe
				break
			}
		}
	}
	appData, err := os.UserConfigDir()
	if r.Exe == "" || err != nil {
		return Rainmeter{}, ErrNoRainmeter
	}
	r.Ini = filepath.Join(appData, "Rainmeter", "Rainmeter.ini")
	r.Skins = skinPath(r.Ini)
	if r.Skins == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Rainmeter{}, err
		}
		r.Skins = filepath.Join(home, "Documents", "Rainmeter", "Skins")
	}
	r.Running = rainmeterRunning
	r.Bang = func(args ...string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, r.Exe, args...)
		hide(cmd)
		return cmd.Run()
	}
	exe := r.Exe
	r.Start = func() error {
		cmd := exec.Command(exe)
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	return r, nil
}

func readIni(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return decodeText(data)
}

// decodeText reads the encodings Rainmeter writes its files in.
func decodeText(data []byte) string {
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) {
		units := make([]uint16, (len(data)-2)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(data[2+2*i:])
		}
		return string(utf16.Decode(units))
	}
	return string(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
}

func skinPath(ini string) string {
	for _, line := range strings.Split(readIni(ini), "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && strings.EqualFold(key, "SkinPath") {
			return filepath.Clean(strings.TrimSpace(value))
		}
	}
	return ""
}

// OtherSkins lists the loaded skins that WinForge did not make.
func (r Rainmeter) OtherSkins() []string {
	out := []string{}
	section := ""
	for _, line := range strings.Split(readIni(r.Ini), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		ours := section == root || strings.HasPrefix(section, root+`\`)
		if ok && strings.EqualFold(key, "Active") && strings.TrimSpace(value) != "0" && !ours && section != "Rainmeter" && !slices.Contains(out, section) {
			out = append(out, section)
		}
	}
	return out
}

func (r Rainmeter) dir(id string) string { return filepath.Join(r.Skins, root, folders[id]) }

func (r Rainmeter) dataPath(id string) string { return filepath.Join(r.dir(id), "data.inc") }

// WriteData refreshes one card's values.
func (r Rainmeter) WriteData(id string, view View) error {
	path, data := r.dataPath(id), Data(view)
	if containerCard(id) {
		return actions.publish(path, view, data)
	}
	return writeFile(path, data)
}

// Apply writes the skins of the cards that are on and shows, moves or hides each one.
// collect supplies the first content, so that a card does not appear empty.
func (r Rainmeter) Apply(cfg Config, collect func(id string, card Card) View) error {
	cfg = cfg.Normalized()
	if cfg.AnyOn() {
		// Reading is the slow part and the cards do not depend on each other.
		views := collectAll(cfg, collect)
		for _, id := range IDs {
			card := cfg.Cards[id]
			if !card.On {
				continue
			}
			view := views[id]
			if err := errors.Join(
				r.WriteData(id, view),
				writeFile(filepath.Join(r.dir(id), "card.lua"), utf16File(script)),
				writeFile(filepath.Join(r.dir(id), folders[id]+".ini"), Skin(card, view)),
			); err != nil {
				return err
			}
		}
		if !r.Running() {
			if err := r.Start(); err != nil {
				return err
			}
			for range 50 {
				if r.Running() {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
		if err := r.Bang("!RefreshApp"); err != nil {
			return err
		}
	}
	if !r.Running() {
		return nil // nothing is shown, so there is nothing to hide
	}
	for i, id := range IDs {
		card, config := cfg.Cards[id], root+`\`+folders[id]
		if !card.On {
			if _, err := os.Stat(r.dir(id)); err == nil {
				if err := r.Bang("!DeactivateConfig", config); err != nil {
					return err
				}
			}
			continue
		}
		// A card writes its position once shown; until then, keep new cards from piling up.
		_, seenErr := os.Stat(filepath.Join(r.dir(id), "position.txt"))
		if err := r.Bang("!ActivateConfig", config, folders[id]+".ini"); err != nil {
			return err
		}
		if !card.Placed && errors.Is(seenErr, os.ErrNotExist) {
			card.Placed, card.X, card.Y = true, 40+(i%4)*300, 40+(i/4)*380
		}
		if card.Placed {
			if err := r.Bang("!Move", strconv.Itoa(card.X), strconv.Itoa(card.Y), config); err != nil {
				return err
			}
		}
	}
	return nil
}

// collectAll reads every card that is on, all at once.
func collectAll(cfg Config, collect func(id string, card Card) View) map[string]View {
	var mu sync.Mutex
	var wg sync.WaitGroup
	views := map[string]View{}
	for _, id := range IDs {
		if card := cfg.Cards[id]; card.On {
			wg.Add(1)
			go func() {
				defer wg.Done()
				view := collect(id, card)
				mu.Lock()
				defer mu.Unlock()
				views[id] = view
			}()
		}
	}
	wg.Wait()
	return views
}

// Redraw rewrites a card already applied whose drawing changed: more drives, a sensor that
// appeared, or a newer WinForge. Only then is the card reloaded.
func (r Rainmeter) Redraw(id string, card Card, view View) error {
	files := map[string][]byte{folders[id] + ".ini": Skin(card, view), "card.lua": utf16File(script)}
	changed := false
	for name, data := range files {
		path := filepath.Join(r.dir(id), name)
		old, err := os.ReadFile(path)
		if err != nil {
			return nil // never applied: the page does that
		}
		if bytes.Equal(unscrolled(old), unscrolled(data)) {
			continue
		}
		if err := writeFile(path, data); err != nil {
			return err
		}
		changed = true
	}
	if (!changed && !view.controls) || r.Running == nil || !r.Running() {
		return nil
	}
	return r.Bang("!Refresh", root+`\`+folders[id])
}

// A card writes how far each list is scrolled into its own skin; that is not a change of drawing.
var scrollOffset = regexp.MustCompile(`(?m)^(M?Off)=\d+`)

func unscrolled(data []byte) []byte {
	return scrollOffset.ReplaceAll([]byte(decodeText(data)), []byte("$1=0"))
}

// KeepDragged takes over where each card was dragged to, unless the new settings move it.
func (r Rainmeter) KeepDragged(previous Config, next *Config) {
	moved := previous.Normalized() // its own map: previous stays as it was
	r.KeepPositions(&moved)
	for _, id := range IDs {
		old, card := previous.Cards[id], next.Cards[id]
		if !old.On || !card.On || card.X != old.X || card.Y != old.Y {
			continue
		}
		card.X, card.Y, card.Placed = moved.Cards[id].X, moved.Cards[id].Y, moved.Cards[id].Placed
		next.Cards[id] = card
	}
}

// KeepPositions copies where each card is now, as the card itself recorded it.
func (r Rainmeter) KeepPositions(cfg *Config) {
	for _, id := range IDs {
		card, ok := cfg.Cards[id]
		if !ok || !card.On {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.dir(id), "position.txt"))
		if err != nil {
			continue
		}
		fields := strings.Fields(string(data))
		if len(fields) != 2 {
			continue
		}
		x, errX := strconv.Atoi(fields[0])
		y, errY := strconv.Atoi(fields[1])
		if errX == nil && errY == nil {
			card.X, card.Y, card.Placed = clampPosition(x), clampPosition(y), true
			cfg.Cards[id] = card
		}
	}
}

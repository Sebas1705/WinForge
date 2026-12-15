package widgets

import (
	"bytes"
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var containerIDs = []string{"docker", "runners"}

func containerCard(id string) bool { return slices.Contains(containerIDs, id) }
func actionMode(mode string) bool  { return mode == "stop" || mode == "restart" }

func (i Item) canStart() bool {
	return i.state == "exited" || i.state == "dead" || i.state == "created"
}
func (i Item) unhealthy() bool {
	return strings.HasSuffix(i.status, " (unhealthy)")
}

var (
	containerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	actionLine    = regexp.MustCompile(`^(stop|restart)\|1\|([1-9][0-9]?)(?:\r?\n)?$`)
)

func parseAction(data []byte) (mode string, row int) {
	m := actionLine.FindSubmatch(data)
	if m == nil {
		return "", 0
	}
	row, _ = strconv.Atoi(string(m[2]))
	if row > maxList {
		return "", 0
	}
	return string(m[1]), row
}

type publishedRows struct {
	data  []byte
	items []Item
	since time.Time
}

type containerActions struct {
	mu       sync.Mutex
	rows     map[string]publishedRows
	held     map[string]bool
	attempts map[string]int
}

var actions = containerActions{
	rows:     map[string]publishedRows{},
	held:     map[string]bool{},
	attempts: map[string]int{},
}

func (a *containerActions) publish(path string, view View, data []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := writeFile(path, data); err != nil {
		return err
	}
	if view.controls {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		since := info.ModTime()
		items := view.Items[:min(len(view.Items), maxList)]
		last := a.rows[path]
		if !last.since.IsZero() && slices.EqualFunc(last.items, items, func(x, y Item) bool {
			return x.Name == y.Name && x.canStart() == y.canStart()
		}) {
			since = last.since
		}
		a.rows[path] = publishedRows{data, slices.Clone(items), since}
	} else {
		delete(a.rows, path)
	}
	return nil
}

func readAction(path string) (data []byte, written time.Time) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, written
	}
	if f, err := os.Open(path); err == nil {
		data, err = io.ReadAll(io.LimitReader(f, 32))
		_ = f.Close()
		if err != nil {
			data = nil
		}
	}
	if os.Remove(path) != nil {
		return nil, written
	}
	return data, info.ModTime()
}

func runContainerAction(ctx context.Context, s Sources, mode, name string) bool {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := s.Run(ctx, "docker", mode, "--", name)
	if err != nil {
		log.Printf("winforge: docker %s failed for %s", mode, name)
	}
	return err == nil
}

func (a *containerActions) handle(ctx context.Context, dir string, r Rainmeter, s Sources, id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	data, written := readAction(filepath.Join(r.dir(id), "action.txt"))
	mode, row := parseAction(data)
	if mode == "" {
		return false
	}
	path := r.dataPath(id)
	last := a.rows[path]
	if row > len(last.items) || written.Before(last.since) {
		return false
	}
	// Applying settings in the main window can publish a view from another process.
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(current, last.data) {
		return false
	}
	cfg, err := Load(dir)
	card := cfg.Cards[id]
	item := last.items[row-1]
	if err != nil || !card.On || card.Click != mode || !allowedContainer(id, card, item.Name) {
		return false
	}
	if item.canStart() {
		mode = "start"
	}
	if runContainerAction(ctx, s, mode, item.Name) {
		if mode == "stop" {
			a.held[item.Name] = true
		} else {
			delete(a.held, item.Name)
		}
	}
	return true // refresh even if Docker refused the action
}

func allowedContainer(id string, card Card, name string) bool {
	return containerName.MatchString(name) && (id == "docker" || id == "runners" && strings.HasPrefix(name, card.Filter))
}

func (a *containerActions) autoRestart(ctx context.Context, s Sources, cfg Config, views map[string]View) {
	seen := map[string]bool{}
	for _, id := range containerIDs {
		card := cfg.Cards[id]
		if !card.On || !card.AutoRestart {
			continue
		}
		for _, item := range views[id].Items {
			if seen[item.Name] || !allowedContainer(id, card, item.Name) {
				continue
			}
			seen[item.Name] = true
			a.mu.Lock()
			switch {
			case item.state == "running" && !item.unhealthy() && !strings.HasSuffix(item.status, " (health: starting)"):
				delete(a.attempts, item.Name)
			case (item.state == "exited" || item.state == "dead" || item.unhealthy()) &&
				!a.held[item.Name] && a.attempts[item.Name] < 3:
				a.attempts[item.Name]++
				log.Printf("winforge: restarting container %s (attempt %d/3)", item.Name, a.attempts[item.Name])
				runContainerAction(ctx, s, "restart", item.Name)
			}
			a.mu.Unlock()
		}
	}
}

// WatchActions consumes confirmed row clicks while the resident collector is running.
func WatchActions(ctx context.Context, dir func() string, find func() (Rainmeter, error), s Sources) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		d := dir()
		if d == "" {
			continue
		}
		r, err := find()
		if err != nil {
			continue
		}
		pollActions(ctx, d, r, s)
	}
}

func pollActions(ctx context.Context, dir string, r Rainmeter, s Sources) {
	for _, id := range containerIDs {
		if _, err := os.Lstat(filepath.Join(r.dir(id), "action.txt")); err != nil {
			continue
		}
		readingMu.Lock()
		if actions.handle(ctx, dir, r, s, id) {
			if err := collect(ctx, dir, r, s, id); err != nil {
				log.Printf("winforge: widget %s: %v", id, err)
			}
		}
		readingMu.Unlock()
	}
}

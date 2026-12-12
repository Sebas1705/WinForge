package restore

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/Sebas1705/WinForge/internal/settings"
)

// Status of one item of a restore.
type Status string

const (
	Pending Status = "pending" // started or planned, no result yet
	Done    Status = "done"
	Failed  Status = "failed"
	Skipped Status = "skipped"
	Unknown Status = "unknown" // it ran, but what it did could not be told
)

// Item is what is known about one thing a restore does.
type Item struct {
	Status Status    `json:"status"`
	Detail string    `json:"detail,omitempty"`
	At     time.Time `json:"at,omitzero"`
	// Previous is what the item replaced, so that it can be shown and put back by hand.
	Previous string `json:"previous,omitempty"`
}

// State is the progress of restoring one copy. Items are keyed "<step>/<id>".
type State struct {
	Copy  string          `json:"copy"` // SHA-256 of the copy it belongs to
	Items map[string]Item `json:"items"`

	mu sync.Mutex
}

// LoadState reads the progress file. A missing or damaged file, or one that
// belongs to another copy, gives an empty state: progress never carries over
// to a different copy.
func LoadState(path, sha string) (*State, error) {
	s := &State{Copy: sha, Items: map[string]Item{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var read State
	if json.Unmarshal(b, &read) != nil || read.Copy != sha || read.Items == nil {
		return s, nil
	}
	s.Items = read.Items
	return s, nil
}

// Get returns the item, or a pending one.
func (s *State) Get(key string) Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	if it, ok := s.Items[key]; ok {
		return it
	}
	return Item{Status: Pending}
}

// Set records the item and writes the file before returning.
func (s *State) Set(path, key string, it Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if it.At.IsZero() {
		it.At = time.Now().UTC()
	}
	s.Items[key] = it
	b, err := json.MarshalIndent(struct {
		Copy  string          `json:"copy"`
		Items map[string]Item `json:"items"`
	}{s.Copy, s.Items}, "", "  ")
	if err != nil {
		return err
	}
	return settings.WriteAtomic(path, b)
}

// Snapshot returns a copy of every item.
func (s *State) Snapshot() map[string]Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Item, len(s.Items))
	for k, v := range s.Items {
		out[k] = v
	}
	return out
}

// Package appconfig holds the settings shared by WinForge's processes.
package appconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config is what the person chose. A zero value means every default.
type Config struct {
	// ProfilesDir is a folder the person picked for their profiles, for example one inside OneDrive.
	// Empty means %AppData%\WinForge\profiles.
	ProfilesDir string      `json:"profilesDir,omitempty"`
	Hub         HubSettings `json:"hub,omitzero"`
}

// HubSettings keeps launcher preferences shared by the main and launcher windows.
type HubSettings struct {
	Enabled  bool   `json:"enabled"` // the launcher
	Widgets  bool   `json:"widgets"` // some desktop card is on
	Hotkey   string `json:"hotkey"`
	Language string `json:"language"`
	Theme    string `json:"theme"`
	Problem  string `json:"problem"`

	Layout LayoutSettings `json:"layout"`
}

// Store keeps the config in one JSON file, written atomically.
type Store struct{ Path string }

// DefaultStore is %AppData%\WinForge\config.json.
func DefaultStore() (*Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return &Store{Path: filepath.Join(base, "WinForge", "config.json")}, nil
}

// Load returns the config. A missing file is the default config; a damaged one is an error that
// says where it is, so it can be fixed instead of being silently replaced.
func (s *Store) Load() (Config, error) {
	_, c, err := s.read()
	return c, err
}

func (s *Store) read() (map[string]json.RawMessage, Config, error) {
	fields, err := readFields(s.Path)
	if err != nil {
		return nil, Config{}, err
	}
	var c Config
	if value, ok := fields["profilesDir"]; ok {
		err = json.Unmarshal(value, &c.ProfilesDir)
	}
	if value, ok := fields["hub"]; ok && err == nil {
		err = json.Unmarshal(value, &c.Hub)
	}
	if err != nil {
		return nil, Config{}, damaged(s.Path, err)
	}
	return fields, c, nil
}

func readFields(path string) (map[string]json.RawMessage, error) {
	fields := make(map[string]json.RawMessage)
	b, err := readConfigFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return fields, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &fields); err != nil {
		return nil, damaged(path, err)
	}
	if fields == nil {
		return make(map[string]json.RawMessage), nil
	}
	return fields, nil
}

func damaged(path string, err error) error {
	return fmt.Errorf("%s is damaged (%v); fix or delete it", path, err)
}

// Save stores profile preferences and any initial hub settings. Once present, hub settings
// are changed through UpdateHub so a profile change cannot restore a stale launcher setting.
func (s *Store) Save(c Config) error {
	return s.edit(true, func(fields map[string]json.RawMessage, _ Config) (bool, error) {
		if c.ProfilesDir == "" {
			delete(fields, "profilesDir")
		} else {
			fields["profilesDir"], _ = json.Marshal(c.ProfilesDir)
		}
		if _, ok := fields["hub"]; !ok && c.Hub != (HubSettings{}) {
			fields["hub"], _ = json.Marshal(c.Hub)
		}
		return true, nil
	})
}

// UpdateHub reads the latest settings under the config write lock and preserves other fields.
func (s *Store) UpdateHub(update func(*HubSettings)) error {
	return s.edit(false, func(fields map[string]json.RawMessage, c Config) (bool, error) {
		next := c.Hub
		update(&next)
		if next == c.Hub {
			return false, nil
		}
		hubFields := make(map[string]json.RawMessage)
		if raw := fields["hub"]; raw != nil {
			if err := json.Unmarshal(raw, &hubFields); err != nil {
				return false, err
			}
			if hubFields == nil {
				hubFields = make(map[string]json.RawMessage)
			}
		}
		if next.Enabled != c.Hub.Enabled {
			hubFields["enabled"], _ = json.Marshal(next.Enabled)
		}
		if next.Widgets != c.Hub.Widgets {
			hubFields["widgets"], _ = json.Marshal(next.Widgets)
		}
		for key, value := range map[string][2]string{
			"hotkey":   {c.Hub.Hotkey, next.Hotkey},
			"language": {c.Hub.Language, next.Language},
			"theme":    {c.Hub.Theme, next.Theme},
			"problem":  {c.Hub.Problem, next.Problem},
		} {
			if value[0] == value[1] {
				continue
			}
			if value[1] == "" {
				delete(hubFields, key)
			} else {
				hubFields[key], _ = json.Marshal(value[1])
			}
		}
		if next.Layout != c.Hub.Layout {
			hubFields["layout"], _ = json.Marshal(next.Layout)
		}
		fields["hub"], _ = json.Marshal(hubFields)
		return true, nil
	})
}

// edit applies change under the write lock. With repair, a damaged file is replaced: the person
// choosing a profiles folder is how a hand-broken file gets fixed.
func (s *Store) edit(repair bool, change func(map[string]json.RawMessage, Config) (bool, error)) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	unlock, err := lockConfig(s.Path)
	if err != nil {
		return err
	}
	defer unlock()
	fields, current, err := s.read()
	if err != nil {
		if !repair {
			return err
		}
		fields, current = make(map[string]json.RawMessage), Config{}
	}
	changed, err := change(fields, current)
	if err != nil || !changed {
		return err
	}
	if len(fields) == 0 {
		if err := os.Remove(s.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}

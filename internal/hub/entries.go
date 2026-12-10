package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"
)

const entriesVersion = 1

type Entry struct {
	Name   string `json:"name"`
	Group  string `json:"group"`
	Hidden bool   `json:"hidden"`
}

type File struct {
	Version  int              `json:"version"`
	Groups   []string         `json:"groups"`
	Entries  map[string]Entry `json:"entries"`
	Imported bool             `json:"imported,omitempty"`
}

// Load reads launcher entries. A missing file starts with an empty set of entries.
func Load(path string) (File, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return File{Version: entriesVersion, Entries: make(map[string]Entry)}, nil
	}
	if err != nil {
		return File{}, err
	}
	if !utf8.Valid(b) {
		return File{}, fmt.Errorf("%s: invalid UTF-8", path)
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return File{}, fmt.Errorf("read launcher entries %s: %w", path, err)
	}
	if f.Version != entriesVersion {
		return File{}, fmt.Errorf("%s: unsupported launcher entries version %d", path, f.Version)
	}
	if f.Entries == nil {
		f.Entries = make(map[string]Entry)
	}
	return f, nil
}

// Save writes launcher entries via a temporary file in the same directory.
func Save(path string, f File) error {
	if f.Version == 0 {
		f.Version = entriesVersion
	}
	if f.Version != entriesVersion {
		return fmt.Errorf("%s: unsupported launcher entries version %d", path, f.Version)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".apps-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	writeErr := enc.Encode(f)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	if _, err := Load(path); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

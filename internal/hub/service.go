package hub

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Sebas1705/WinForge/internal/catalog"
)

type ServiceOptions struct {
	Catalog     *catalog.Catalog
	EntriesPath func() string
	CacheDir    string
	Scan        func() ([]Item, []Folder, error)
	Launch      func(Item) error
	Icon        func(Item) []byte
}

type Service struct {
	options ServiceOptions

	refreshMu sync.Mutex
	entriesMu sync.Mutex
	mu        sync.RWMutex
	apps      []App
	live      map[string]Item
	folders   []Folder
}

// NewService loads display metadata. Launch actions are available only from a local scan.
func NewService(options ServiceOptions) *Service {
	s := &Service{options: options}
	if options.CacheDir != "" {
		if data, err := os.ReadFile(filepath.Join(options.CacheDir, "inventory.json")); err == nil {
			var apps []App
			if json.Unmarshal(data, &apps) == nil {
				s.apps = apps
			}
		}
	}
	return s
}

func NewLocalService(c *catalog.Catalog, entriesPath func() string) *Service {
	var cacheDir string
	if dir, err := os.UserCacheDir(); err == nil {
		cacheDir = filepath.Join(dir, "WinForge", "hub")
	}
	return NewService(ServiceOptions{
		Catalog: c, EntriesPath: entriesPath, CacheDir: cacheDir,
		Scan: scanInventory, Launch: launchLocal, Icon: localIcon,
	})
}

func (s *Service) Refresh() error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	return s.refresh()
}

func (s *Service) refresh() error {
	if s.options.Scan == nil {
		return errors.New("launcher scan is unavailable")
	}
	items, folders, scanErr := s.options.Scan()
	if items == nil && scanErr != nil {
		return scanErr
	}
	items = Dedupe(items)
	matches := Match(items, s.options.Catalog)
	apps := make([]App, 0, len(items))
	live := make(map[string]Item, len(items))
	for _, item := range items {
		apps = append(apps, App{ID: item.ID, Name: item.Name, CatalogID: matches[item.ID]})
		live[publicID(item.ID)] = item
	}
	s.mu.Lock()
	s.apps, s.live, s.folders = apps, live, folders
	s.mu.Unlock()

	var cacheErr error
	if s.options.CacheDir != "" {
		data, err := json.Marshal(apps)
		if err == nil {
			err = writeCache(filepath.Join(s.options.CacheDir, "inventory.json"), data)
		}
		cacheErr = err
	}
	_, _, entriesErr := s.loadEntries()
	return errors.Join(scanErr, cacheErr, entriesErr)
}

func (s *Service) View() View {
	return s.buildView(false).View
}

type EditView struct {
	View
	Entries map[string]Entry `json:"entries"`
	Problem string           `json:"problem"`
}

// EditView includes hidden apps and the overrides for inventory entries.
func (s *Service) EditView() EditView {
	return s.buildView(true)
}

func (s *Service) buildView(editing bool) EditView {
	s.mu.RLock()
	apps := s.apps
	s.mu.RUnlock()
	items := make([]Item, 0, len(apps))
	matches := make(map[string]string, len(apps))
	for _, app := range apps {
		items = append(items, Item{ID: app.ID, Name: app.Name})
		matches[app.ID] = app.CatalogID
	}
	_, entries, err := s.loadEntries()
	editor := EditView{}
	if editing {
		editor.Entries = make(map[string]Entry)
		if err != nil {
			editor.Problem = err.Error()
		}
		for _, item := range items {
			if entry, ok := entries.Entries[item.ID]; ok {
				editor.Entries[publicID(item.ID)] = entry
				entry.Hidden = false
				entries.Entries[item.ID] = entry
			}
		}
	}
	view := Build(items, matches, s.options.Catalog, entries)
	for _, group := range view.Groups {
		prepareApps(group.Apps)
	}
	prepareApps(view.Uncatalogued)
	editor.View = view
	return editor
}

func prepareApps(apps []App) {
	for i := range apps {
		apps[i].ID = publicID(apps[i].ID)
	}
	sortApps(apps)
}

// Shortcut identities can contain an executable path and arguments.
func publicID(id string) string {
	if strings.HasPrefix(id, "lnk:") {
		return "shortcut:" + cacheKey(id)
	}
	return id
}

func cacheKey(id string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(id)))
}

func (s *Service) Launch(id string) error {
	s.mu.RLock()
	item, ok := s.live[id]
	cached := s.live == nil && hasApp(s.apps, id)
	s.mu.RUnlock()
	if cached {
		s.refreshMu.Lock()
		s.mu.RLock()
		ready := s.live != nil
		s.mu.RUnlock()
		if !ready {
			_ = s.refresh()
		}
		s.mu.RLock()
		item, ok = s.live[id]
		s.mu.RUnlock()
		s.refreshMu.Unlock()
	}
	if !ok {
		return errors.New("app is unavailable in the launcher inventory")
	}
	if s.options.Launch == nil {
		return errors.New("app launching is unavailable")
	}
	return s.options.Launch(item)
}

func hasApp(apps []App, id string) bool {
	return slices.ContainsFunc(apps, func(app App) bool { return publicID(app.ID) == id })
}

func (s *Service) SaveEntries(entries map[string]Entry, groups []string) error {
	s.entriesMu.Lock()
	defer s.entriesMu.Unlock()
	path, f, err := s.loadEntries()
	if err != nil {
		return err
	}
	if path == "" {
		return errors.New("launcher entries folder is unavailable")
	}
	s.mu.RLock()
	apps := s.apps
	s.mu.RUnlock()
	identities := make(map[string]string, len(apps)+len(f.Entries))
	for _, app := range apps {
		identities[publicID(app.ID)] = app.ID
	}
	for id := range f.Entries {
		identities[publicID(id)] = id
	}
	for id, entry := range entries {
		if original, ok := identities[id]; ok {
			id = original
		} else if strings.HasPrefix(id, "shortcut:") {
			return errors.New("shortcut is no longer available in the launcher inventory")
		}
		f.Entries[id] = entry
	}
	f.Groups = append([]string{}, groups...)
	return Save(path, f)
}

func (s *Service) loadEntries() (string, File, error) {
	if s.options.EntriesPath != nil {
		if path := s.options.EntriesPath(); path != "" {
			f, err := Load(path)
			return path, f, err
		}
	}
	return "", File{}, nil
}

func (s *Service) ImportAvailable() bool {
	path, f, err := s.loadEntries()
	return path != "" && err == nil && !f.Imported && hasNumberedFolder(s.shortcutFolders())
}

func (s *Service) Import() error {
	s.entriesMu.Lock()
	defer s.entriesMu.Unlock()
	path, f, err := s.loadEntries()
	if err != nil {
		return err
	}
	if path == "" {
		return errors.New("launcher entries folder is unavailable")
	}
	folders := s.shortcutFolders()
	if f.Imported || !hasNumberedFolder(folders) {
		return nil
	}
	f = Import(folders, f)
	f.Imported = true
	return Save(path, f)
}

func (s *Service) shortcutFolders() []Folder {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.folders
}

func hasNumberedFolder(folders []Folder) bool {
	return slices.ContainsFunc(folders, func(f Folder) bool {
		return len(f.IDs) > 0 && numberedFolder.MatchString(f.Name)
	})
}

func (s *Service) Icon(id string) string {
	s.mu.RLock()
	item, live := s.live[id]
	known := live || s.live == nil && hasApp(s.apps, id)
	s.mu.RUnlock()
	if !known {
		return ""
	}
	var path string
	if s.options.CacheDir != "" {
		path = filepath.Join(s.options.CacheDir, "icons", cacheKey(id)+"-48.png") // the suffix is the icon size
		if data, err := os.ReadFile(path); err == nil {
			if _, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
				return iconURL(data)
			}
		}
	}
	if live && s.options.Icon != nil {
		if data := s.options.Icon(item); len(data) != 0 {
			if path != "" {
				_ = writeCache(path, data)
			}
			return iconURL(data)
		}
	}
	return ""
}

func iconURL(data []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

func writeCache(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".hub-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

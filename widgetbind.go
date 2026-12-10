package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Sebas1705/WinForge/internal/hub"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/widgets"
)

// WidgetsState is what the Widgets page shows.
type WidgetsState struct {
	Config     widgets.Config `json:"config"`
	Installed  bool           `json:"installed"` // Rainmeter is on this PC
	Drives     []string       `json:"drives"`
	OtherSkins []string       `json:"otherSkins"`
}

// WidgetsImport describes a file the person picked, before anything changes.
type WidgetsImport struct {
	File    string   `json:"file"` // empty when the dialog was cancelled
	Cards   []string `json:"cards"`
	Missing []string `json:"missing"` // folders and drives that are not on this PC
	Folders []string `json:"folders"` // folders the cards would read
}

var widgetsMu sync.Mutex

var errNoProfiles = errors.New("the profiles folder is unavailable")

// currentProfilesDir reads the chosen folder again: the resident process outlives a change of it.
func (a *App) currentProfilesDir() string {
	if a.config != nil {
		if cfg, err := a.config.Load(); err == nil && cfg.ProfilesDir != "" && profile.CheckDir(cfg.ProfilesDir) == nil {
			return filepath.Clean(cfg.ProfilesDir)
		}
	}
	if store, err := a.defaultProfileStore(); err == nil {
		return store.Dir
	}
	return ""
}

func (a *App) widgetsDir() (string, error) {
	store := a.profileStore()
	if store == nil {
		return "", errNoProfiles
	}
	return store.Dir, nil
}

// WidgetsState reads the settings and what this PC offers.
func (a *App) WidgetsState() (WidgetsState, error) {
	state := WidgetsState{Drives: []string{}, OtherSkins: []string{}}
	dir, err := a.widgetsDir()
	if err != nil {
		return state, err
	}
	if state.Config, err = widgets.Load(dir); err != nil {
		return state, err
	}
	if r, err := widgets.FindRainmeter(); err == nil {
		state.Installed, state.OtherSkins = true, r.OtherSkins()
	}
	volumes, err := widgets.SystemSources().Volumes()
	if err == nil {
		for _, v := range volumes {
			state.Drives = append(state.Drives, v.Name)
		}
	}
	return state, nil
}

// WidgetsSave saves the settings and applies them to Rainmeter.
func (a *App) WidgetsSave(cfg widgets.Config) error {
	widgetsMu.Lock()
	defer widgetsMu.Unlock()
	// The page may show where a card was before it was dragged. A file or a profile that is
	// applied says where the cards go, so this is only for the page.
	if dir, err := a.widgetsDir(); err == nil {
		if r, err := widgets.FindRainmeter(); err == nil {
			if previous, err := widgets.Load(dir); err == nil {
				r.KeepDragged(previous, &cfg)
			}
		}
	}
	return a.applyWidgets(cfg)
}

func (a *App) applyWidgets(cfg widgets.Config) error {
	dir, err := a.widgetsDir()
	if err != nil {
		return err
	}
	cfg = cfg.Normalized()
	r, findErr := widgets.FindRainmeter()
	if findErr != nil && cfg.AnyOn() {
		return findErr
	}
	if err := widgets.Save(dir, cfg); err != nil {
		return err
	}
	if findErr == nil {
		sources := widgets.SystemSources()
		if err := r.Apply(cfg, func(id string, card widgets.Card) widgets.View {
			ctx := a.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			return sources.Collect(ctx, id, card, cfg.Language)
		}); err != nil {
			return err
		}
	}
	return a.changeResident(func(s hub.ResidentSettings) error { return s.SetWidgets(cfg.AnyOn()) })
}

// WidgetsKeepPositions remembers where the person dragged each card.
func (a *App) WidgetsKeepPositions() error {
	widgetsMu.Lock()
	defer widgetsMu.Unlock()
	dir, err := a.widgetsDir()
	if err != nil {
		return err
	}
	r, err := widgets.FindRainmeter()
	if err != nil {
		return err
	}
	cfg, err := widgets.Load(dir)
	if err != nil {
		return err
	}
	r.KeepPositions(&cfg)
	return widgets.Save(dir, cfg)
}

// WidgetsExport writes the settings to a file the person chooses; false means cancelled.
func (a *App) WidgetsExport() (bool, error) {
	dir, err := a.widgetsDir()
	if err != nil {
		return false, err
	}
	cfg, err := widgets.Load(dir)
	if err != nil {
		return false, err
	}
	data, err := widgets.Encode(cfg)
	if err != nil {
		return false, err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		DefaultFilename: "winforge-widgets.json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return false, err
	}
	return true, os.WriteFile(path, data, 0o600)
}

// WidgetsPreviewImport reads a file the person chooses and says what importing it would do.
func (a *App) WidgetsPreviewImport() (WidgetsImport, error) {
	result := WidgetsImport{Cards: []string{}, Missing: []string{}, Folders: []string{}}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Filters: []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return result, err
	}
	f, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 2<<20))
	if err != nil {
		return result, err
	}
	cfg, err := widgets.Parse(data)
	if err != nil {
		return result, err
	}
	return a.stageWidgets(cfg, path), nil
}

// stageWidgets holds settings until the person confirms them, and says what applying them would do.
func (a *App) stageWidgets(cfg widgets.Config, from string) WidgetsImport {
	result := WidgetsImport{File: from, Cards: []string{}, Missing: []string{}, Folders: []string{}}
	var drives []string
	if volumes, err := widgets.SystemSources().Volumes(); err == nil {
		for _, v := range volumes {
			drives = append(drives, v.Name)
		}
	}
	cfg, result.Missing = dropMissing(cfg, drives, os.Stat)
	for _, id := range widgets.IDs {
		if cfg.Cards[id].On {
			result.Cards = append(result.Cards, id)
			result.Folders = append(result.Folders, cfg.Cards[id].Folders...)
		}
	}
	widgetsMu.Lock()
	defer widgetsMu.Unlock()
	a.widgetsPending = &cfg
	return result
}

// widgetsForProfile is the settings to keep in a profile of this PC; nil while no card is on.
func (a *App) widgetsForProfile() *widgets.Config {
	widgetsMu.Lock()
	defer widgetsMu.Unlock()
	dir, err := a.widgetsDir()
	if err != nil {
		return nil
	}
	cfg, err := widgets.Load(dir)
	if err != nil || !cfg.AnyOn() {
		return nil
	}
	if r, err := widgets.FindRainmeter(); err == nil {
		r.KeepPositions(&cfg) // where the cards are now
	}
	return &cfg
}

// WidgetsToProfile puts this PC's widget settings into one of the person's profiles, or removes
// them from it. False means there was nothing to put in: no card is on.
func (a *App) WidgetsToProfile(id string, include bool) (bool, error) {
	store := a.profileStore()
	if store == nil {
		return false, errStorageUnavailable
	}
	var cards *widgets.Config
	if include {
		if cards = a.widgetsForProfile(); cards == nil {
			return false, nil
		}
	}
	err := store.SetWidgets(id, cards)
	return err == nil, err
}

// WidgetsPreviewProfile stages the widgets a profile carries; WidgetsImport applies them.
func (a *App) WidgetsPreviewProfile(id string) (WidgetsImport, error) {
	store := a.profileStore()
	if store == nil {
		return WidgetsImport{}, errStorageUnavailable
	}
	all, err := store.List(a.cat)
	if err != nil {
		return WidgetsImport{}, err
	}
	for _, p := range all {
		if p.ID == id && p.Widgets != nil {
			return a.stageWidgets(*p.Widgets, p.Name), nil
		}
	}
	return WidgetsImport{}, errors.New("that profile has no widgets")
}

// dropMissing removes folders that do not exist here and lists them with the missing drives.
// Network paths are not even looked at: opening one would send the person's credentials to it.
func dropMissing(cfg widgets.Config, drives []string, stat func(string) (fs.FileInfo, error)) (widgets.Config, []string) {
	missing := []string{}
	for _, id := range widgets.IDs {
		card := cfg.Cards[id]
		kept := []string{}
		for _, folder := range card.Folders {
			// Only this PC's own drives are looked at: asking about a share, mapped or not, would
			// reach another machine before the person has said yes.
			local := slices.ContainsFunc(drives, func(d string) bool { return strings.EqualFold(d, filepath.VolumeName(folder)) })
			if local && filepath.IsAbs(folder) {
				if info, err := stat(folder); err == nil && info.IsDir() {
					kept = append(kept, folder)
					continue
				}
			}
			missing = append(missing, folder)
		}
		card.Folders = kept
		for _, d := range card.Drives {
			found := false
			for _, have := range drives {
				found = found || strings.EqualFold(d, have)
			}
			if !found {
				missing = append(missing, d)
			}
		}
		cfg.Cards[id] = card
	}
	return cfg, missing
}

// WidgetsImport applies the file last previewed, keeping the previous settings beside the new ones.
func (a *App) WidgetsImport() error {
	widgetsMu.Lock()
	defer widgetsMu.Unlock()
	if a.widgetsPending == nil {
		return errors.New("choose a file first")
	}
	dir, err := a.widgetsDir()
	if err != nil {
		return err
	}
	previous, err := os.ReadFile(filepath.Join(dir, "widgets.json"))
	had := err == nil
	if had {
		if err := os.WriteFile(filepath.Join(dir, "widgets.previous.json"), previous, 0o600); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	cfg := *a.widgetsPending
	if err := a.applyWidgets(cfg); err != nil {
		// Put the old settings back, so that trying again does not copy the new ones over the copy.
		if had {
			err = errors.Join(err, os.WriteFile(filepath.Join(dir, "widgets.json"), previous, 0o600))
		}
		return err
	}
	a.widgetsPending = nil
	return nil
}

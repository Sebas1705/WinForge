package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/privacy"
	"github.com/Sebas1705/WinForge/internal/restore"
	"github.com/Sebas1705/WinForge/internal/winfeatures"
)

// restoreSystem is what the restore wizard reads and writes on this PC. Tests
// replace it; nil means the real PC.
type restoreSystem struct {
	env        restore.Env
	reg        restore.Registry
	features   func() (map[string]int, error)
	prefs      privacy.System
	recipes    localrecipes.Sources
	privateDir string // private copies and progress files
	pick       func() (string, error)
}

// restoreSession is the wizard that is open: one copy at a time.
type restoreSession struct {
	mu          sync.Mutex
	w           *restore.Wizard
	apps        *restore.AppsStep
	settings    *restore.SettingsStep
	recipes     *restore.RecipesStep
	reposDest   string
	profile     *catalog.Profile // what the apps step handed on in the last apply
	recipesPath string
}

func (a *App) restoreSystem() restoreSystem {
	if a.restoreSys != nil {
		return *a.restoreSys
	}
	env := restore.SystemEnv()
	if store := a.profileStore(); store != nil {
		env.Dirs.Profiles = store.Dir
	}
	src, err := localrecipes.DefaultSources()
	if err != nil {
		src = localrecipes.Sources{Approvals: env.Dirs.Recipes, Dirs: []string{env.Dirs.Recipes}}
	}
	private := ""
	if env.Dirs.Config != "" {
		private = filepath.Join(env.Dirs.Config, "restore")
	}
	return restoreSystem{
		env: env, reg: restore.UserRegistry(), features: winfeatures.NewSystem().OptionalFeatures, recipes: src, privateDir: private,
		prefs: privacy.NewSystem(),
		pick: func() (string, error) {
			return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
				Filters: []runtime.FileFilter{{DisplayName: "WinForge backup (*.zip)", Pattern: "*.zip"}},
			})
		},
	}
}

// RestoreStepInfo is one step of the wizard as the rail shows it.
type RestoreStepInfo struct {
	ID    string `json:"id"`
	Count int    `json:"count"` // what the copy holds for this step
	Done  int    `json:"done"`  // entries finished, from the saved progress
}

// RestoreSummary says what an opened copy is and where its restore stands.
type RestoreSummary struct {
	Host         string            `json:"host"`
	App          string            `json:"app"`
	CreatedAt    string            `json:"createdAt"`
	SHA          string            `json:"sha"`
	Verified     bool              `json:"verified"`
	HasProfile   bool              `json:"hasProfile"`
	HasInventory bool              `json:"hasInventory"`
	Steps        []RestoreStepInfo `json:"steps"`
}

// RestoreResult is what an apply did. Profile is set when the install dialog
// has to take over: the chosen catalog apps, or the recipes that were approved.
type RestoreResult struct {
	Outcomes   []restore.Outcome `json:"outcomes"`
	NeedsAdmin bool              `json:"needsAdmin,omitempty"`
	Profile    *catalog.Profile  `json:"profile,omitempty"`
}

var errNoCopy = errors.New("choose a copy first")

// PickRestoreCopy asks for a copy to restore. It returns "" when cancelled.
func (a *App) PickRestoreCopy() (string, error) {
	sys := a.restoreSystem()
	if sys.pick == nil {
		return "", nil
	}
	return sys.pick()
}

// RestoreOpen copies the zip to a private place, checks it there and builds the
// steps. A second call replaces the first copy.
func (a *App) RestoreOpen(path string) (*RestoreSummary, error) {
	sys := a.restoreSystem()
	if sys.privateDir == "" {
		return nil, errors.New("WinForge's settings folder is not available")
	}
	c, err := restore.Open(path, sys.privateDir)
	if err != nil {
		return nil, err
	}
	state := filepath.Join(sys.privateDir, "restore-"+c.SHA[:16]+".json")
	w, err := restore.NewWizard(c, sys.env, state)
	if err != nil {
		return nil, err
	}
	s := &a.rs
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reposDest, s.profile = "", nil
	s.apps = restore.NewAppsStep(c, a.cat, a.installedVersions)
	s.apps.OnProfile = func(p catalog.Profile) { s.profile = &p }
	s.settings = restore.NewSettingsStep(c, sys.env)
	s.recipes = restore.NewRecipesStep(c, sys.env, sys.recipes, a.cat)
	s.recipesPath = sys.env.Dirs.Recipes
	w.Register(
		s.apps,
		restore.NewPackagesStep(c, sys.env),
		s.recipes,
		s.settings,
		restore.NewWinforgeStep(c, sys.env, a.cat),
		restore.NewEnvStep(c, sys.env, sys.reg),
		restore.NewFeaturesStep(c, sys.env, sys.features),
		restore.NewPreferencesStep(c, sys.env, sys.prefs),
		restore.NewToolsStep(c, sys.env),
		restore.NewReposStep(c, sys.env, func() string { return s.reposDest }),
		restore.NewManualStep(w, func() []string { return a.knownProgramNames(s.apps, c) }),
	)
	s.w = w
	return restoreSummary(c, w), nil
}

// knownProgramNames are names of programs the earlier steps can bring back.
func (a *App) knownProgramNames(apps *restore.AppsStep, c *restore.Copy) []string {
	var names []string
	if entries, err := apps.Preview(context.Background()); err == nil {
		for _, e := range entries {
			if e.Blocked == "" {
				names = append(names, e.Title)
			}
		}
	}
	if c.Inventory != nil {
		for _, p := range c.Inventory.Packages {
			for _, seg := range strings.Split(p.ID, ".") {
				if len(seg) >= 4 {
					names = append(names, seg)
				}
			}
		}
	}
	return names
}

func restoreSummary(c *restore.Copy, w *restore.Wizard) *RestoreSummary {
	m := c.Manifest
	sum := &RestoreSummary{
		Host: m.Host, App: m.App, CreatedAt: m.CreatedAt.Format("2006-01-02 15:04"), SHA: c.SHA,
		Verified: true, HasProfile: m.HasProfile, HasInventory: c.Inventory != nil,
	}
	counts := map[string]int{"apps": m.Apps, "winforge": 0, "recipes": 0, "settings": len(m.Folders)}
	for _, s := range m.Sets {
		counts["settings"] += s.Files
	}
	for name := range c.Extra {
		switch {
		case strings.HasPrefix(name, "winforge/"):
			counts["winforge"]++
		case strings.HasPrefix(name, "recipes/"):
			counts["recipes"]++
		}
	}
	if inv := c.Inventory; inv != nil {
		counts["packages"], counts["env"], counts["features"] = len(inv.Packages), len(inv.Env), len(inv.Features)
		counts["preferences"] = len(inv.Preferences)
		counts["tools"], counts["repos"] = len(inv.Npm)+len(inv.Go)+len(inv.Ollama), len(inv.Repos)
	}
	done := map[string]int{}
	for key, it := range w.State.Snapshot() {
		if it.Status == restore.Done {
			done[strings.SplitN(key, "/", 2)[0]]++
		}
	}
	for _, s := range w.Steps {
		sum.Steps = append(sum.Steps, RestoreStepInfo{ID: s.ID(), Count: counts[s.ID()], Done: done[s.ID()]})
	}
	return sum
}

// wizard returns the open wizard, or an error before a copy is chosen.
func (a *App) wizard() (*restore.Wizard, error) {
	a.rs.mu.Lock()
	defer a.rs.mu.Unlock()
	if a.rs.w == nil {
		return nil, errNoCopy
	}
	return a.rs.w, nil
}

// RestorePreview lists what a step would do, reading this PC and writing nothing.
func (a *App) RestorePreview(step string) ([]restore.Entry, error) {
	w, err := a.wizard()
	if err != nil {
		return nil, err
	}
	entries, err := w.Preview(a.restoreContext(), step)
	if entries == nil {
		entries = []restore.Entry{}
	}
	return entries, err
}

func (a *App) restoreContext() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// RestoreApply runs the ticked entries of a step. Each outcome is saved first
// and sent as the "restore:outcome" event.
func (a *App) RestoreApply(step string, ids []string) (*RestoreResult, error) {
	w, err := a.wizard()
	if err != nil {
		return nil, err
	}
	a.rs.mu.Lock()
	a.rs.profile = nil
	a.rs.mu.Unlock()
	res := &RestoreResult{Outcomes: []restore.Outcome{}}
	err = w.Apply(a.restoreContext(), step, ids, func(o restore.Outcome) {
		a.emitEvent("restore:outcome", map[string]any{"step": step, "outcome": o})
		res.Outcomes = append(res.Outcomes, o)
	})
	if errors.Is(err, restore.ErrNeedsAdmin) {
		res.NeedsAdmin = true
		return res, nil
	}
	if err != nil {
		return res, err
	}
	a.rs.mu.Lock()
	defer a.rs.mu.Unlock()
	switch step {
	case "apps":
		res.Profile = a.rs.profile
	case "recipes":
		var approved []string
		for _, o := range res.Outcomes {
			if o.Status == restore.Done {
				approved = append(approved, o.ID)
			}
		}
		if len(approved) > 0 {
			// The new recipes join this run's catalog so the install dialog can plan them.
			sys := a.restoreSystem()
			a.mu.Lock()
			_, _ = sys.recipes.Attach(a.cat)
			a.mu.Unlock()
			res.Profile = &catalog.Profile{ID: "restore-recipes", Name: "Restored recipes", Kind: "custom", Recipes: approved}
		}
	}
	return res, nil
}

// RestoreRecord saves the outcome of an entry that something else ran, such as
// the install dialog.
func (a *App) RestoreRecord(step, id, status, detail string) error {
	w, err := a.wizard()
	if err != nil {
		return err
	}
	switch restore.Status(status) {
	case restore.Done, restore.Failed, restore.Skipped:
	default:
		return errors.New("unknown status")
	}
	return w.Record(step, id, restore.Status(status), detail)
}

// RestoreSetDest sets where the copy's folders ("folders") or repositories
// ("repos") are restored to.
func (a *App) RestoreSetDest(kind, dir string) error {
	if _, err := a.wizard(); err != nil {
		return err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() || !filepath.IsAbs(dir) {
		return errors.New("choose an existing folder")
	}
	a.rs.mu.Lock()
	defer a.rs.mu.Unlock()
	switch kind {
	case "repos":
		a.rs.reposDest = dir
	case "folders":
		a.rs.settings.Dest = dir
	default:
		return errors.New("unknown destination")
	}
	return nil
}

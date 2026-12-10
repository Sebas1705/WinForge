package main

import (
	"path/filepath"

	"github.com/Sebas1705/WinForge/internal/hub"
)

func (a *App) hubService() *hub.Service {
	a.hubOnce.Do(func() {
		a.hub = hub.NewLocalService(a.cat, func() string {
			if store := a.profileStore(); store != nil {
				return filepath.Join(store.Dir, "hub", "apps.json")
			}
			return ""
		})
	})
	return a.hub
}

func (a *App) HubView() hub.View { return a.hubService().View() }

func (a *App) HubRefresh() error { return a.hubService().Refresh() }

func (a *App) HubLaunch(id string) error { return a.hubService().Launch(id) }

func (a *App) HubSave(entries map[string]hub.Entry, groups []string) error {
	return a.hubService().SaveEntries(entries, groups)
}

func (a *App) HubIcon(id string) string { return a.hubService().Icon(id) }

func (a *App) HubImportAvailable() bool { return a.hubService().ImportAvailable() }

func (a *App) HubImport() error { return a.hubService().Import() }

func (a *App) Mode() string {
	if a.hubMode {
		return "hub"
	}
	return "main"
}

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Sebas1705/WinForge/internal/appconfig"
	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
)

// settingsProblems says what is wrong with the person's own settings. The commands go on with the
// defaults, so without a word a damaged file only shows up as "unknown profile".
func settingsProblems(cs *appconfig.Store, src localrecipes.Sources, cat *catalog.Catalog) []string {
	var out []string
	cfg, err := cs.Load()
	switch {
	case err != nil:
		out = append(out, fmt.Sprintf("the settings file is not used: %v (in JSON, write a Windows path with / or doubled backslashes)", err))
	case cfg.ProfilesDir != "" && !filepath.IsAbs(cfg.ProfilesDir):
		out = append(out, fmt.Sprintf("the profiles folder %q is not a full path, so it is not used", cfg.ProfilesDir))
	case cfg.ProfilesDir != "":
		if st, serr := os.Stat(cfg.ProfilesDir); serr != nil || !st.IsDir() {
			out = append(out, fmt.Sprintf("the profiles folder %s is not available (is it still syncing?), so the default one is used", cfg.ProfilesDir))
		}
	}
	if _, err := src.Scan(cat); err != nil {
		out = append(out, fmt.Sprintf("no local recipe is used: %v", err))
	}
	return out
}

func realSettingsProblems(cat *catalog.Catalog) []string {
	cs, err := appconfig.DefaultStore()
	if err != nil {
		return nil
	}
	src, err := localrecipes.DefaultSources()
	if err != nil {
		return nil
	}
	return settingsProblems(cs, src, cat)
}

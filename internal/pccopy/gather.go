package pccopy

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Sebas1705/WinForge/internal/appconfig"
	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/widgets"
)

// Full is what a full copy is put together from.
type Full struct {
	Sources Sources
	Catalog *catalog.Catalog
	// Installed maps the installed catalog apps to their versions.
	Installed map[string]string
	Host      string
	// ConfigDir is WinForge's settings folder and ProfilesDir the folder the
	// person keeps their profiles, cards and launcher entries in.
	ConfigDir   string
	ProfilesDir string
	Recipes     localrecipes.Sources
	// Cards are the desktop cards, when the caller knows better than the file.
	Cards *widgets.Config
	// Raw are the other files and folders the copy takes as they are, so that
	// they are searched for secrets too.
	Raw []string
	// Gaps are omissions the caller found while collecting Raw.
	Gaps []Gap
}

// Bundle is what a full copy holds besides settings and folders.
type Bundle struct {
	// Profile is nil when there is nothing to put in one.
	Profile []byte
	Apps    int
	// Extra are the entries of the copy, the inventory among them.
	Extra     map[string][]byte
	Inventory Inventory
	// Counts says how many things of each kind the copy lists or holds.
	Counts   map[string]int
	Recipes  []string // entry names of local recipes
	Suspects []string
}

// SystemFull reads this PC. The caller adds the catalog, the installed apps and
// the host name.
func SystemFull(repoRoot, profilesDir string) Full {
	f := Full{Sources: SystemSources(repoRoot), ProfilesDir: profilesDir}
	if store, err := appconfig.DefaultStore(); err != nil {
		f.Sources.gaps = append(f.Sources.gaps, Gap{Source: "winforge", Reason: err.Error()})
	} else {
		f.ConfigDir = filepath.Dir(store.Path)
	}
	recipes, err := localrecipes.DefaultSources()
	if err != nil {
		f.Sources.gaps = append(f.Sources.gaps, Gap{Source: "recipes", Reason: err.Error()})
	}
	f.Recipes = recipes
	return f
}

// Gather puts a full copy together. It only reads.
func Gather(ctx context.Context, f Full) (*Bundle, error) {
	covered := map[string]bool{}
	if f.Catalog != nil {
		for _, app := range f.Catalog.Apps {
			if app.Winget != "" {
				covered[strings.ToLower(app.Winget)] = true
			}
		}
	}
	inv := Collect(ctx, f.Sources, func(id string) bool { return covered[id] })
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.Sources.RepoRoot == "" {
		inv.Gaps = append(inv.Gaps, Gap{Source: "repos", Reason: "no folder was chosen, so no repository is listed"})
	}
	if len(f.Installed) == 0 {
		inv.Gaps = append(inv.Gaps, Gap{Source: "apps", Reason: "no installed app of the catalog was found"})
	}

	var previous []catalog.Profile
	if f.ProfilesDir != "" && f.Catalog != nil {
		var err error
		previous, err = (&profile.Store{Dir: f.ProfilesDir}).Recent(f.Catalog)
		inv.gap("profiles", err)
	}
	cards := f.Cards
	if cards == nil && f.ProfilesDir != "" {
		c, err := widgets.Load(f.ProfilesDir)
		inv.gap("widgets", err)
		if err == nil && c.AnyOn() {
			cards = &c
		}
	}

	own, gaps, err := OwnFiles(f.ConfigDir, f.ProfilesDir, f.Recipes)
	if err != nil {
		return nil, err
	}
	inv.Gaps = append(inv.Gaps, f.Gaps...)
	inv.Gaps = append(inv.Gaps, gaps...)
	slices.SortStableFunc(inv.Gaps, func(a, b Gap) int { return cmp.Compare(a.Source, b.Source) })

	b := &Bundle{Extra: own, Inventory: inv}
	hasRecipes := slices.ContainsFunc(previous, func(p catalog.Profile) bool { return len(p.Recipes) > 0 })
	if len(f.Installed) > 0 || hasRecipes || cards != nil {
		if b.Profile, err = Profile(f.Installed, f.Host, previous, cards); err != nil {
			return nil, err
		}
		b.Apps = len(f.Installed)
	}
	raw, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		return nil, err
	}
	b.Extra["inventory.json"] = raw

	b.Counts = map[string]int{
		"apps": b.Apps, "packages": len(inv.Packages), "programs": len(inv.Programs), "games": len(inv.Games),
		"env": len(inv.Env), "features": len(inv.Features), "npm": len(inv.Npm), "go": len(inv.Go),
		"ollama": len(inv.Ollama), "repos": len(inv.Repos), "preferences": len(inv.Preferences), "recipes": 0, "profiles": 0,
	}
	b.Suspects = Suspects(f.Raw)
	for _, name := range slices.Sorted(maps.Keys(own)) {
		switch {
		case strings.HasPrefix(name, "recipes/"):
			b.Recipes = append(b.Recipes, name)
			if secretValue(string(own[name])) {
				b.Suspects = append(b.Suspects, name)
			}
		case strings.HasPrefix(name, "winforge/profiles/"):
			b.Counts["profiles"]++
		}
	}
	b.Counts["recipes"] = len(b.Recipes)
	slices.Sort(b.Suspects)
	b.Suspects = slices.Compact(b.Suspects)
	return b, nil
}

// OnlyHere keeps the repositories with work that exists nowhere else, which a
// copy does not hold.
func OnlyHere(repos []Repo) []Repo {
	var out []Repo
	for _, r := range repos {
		if r.Remote == "" || r.Dirty > 0 || r.Unpushed > 0 || r.Stashes > 0 {
			out = append(out, r)
		}
	}
	return out
}

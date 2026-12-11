package pccopy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/localrecipes"
	"github.com/Sebas1705/WinForge/internal/profile"
	"github.com/Sebas1705/WinForge/internal/widgets"
)

// maxOwnFile bounds each of WinForge's own files in a copy.
const maxOwnFile = 8 << 20

// Profile is the profile.json of a copy: the installed catalog apps, the
// recipes of the newest previous PC profile that has any, and the cards.
func Profile(installed map[string]string, host string, previous []catalog.Profile, cards *widgets.Config) ([]byte, error) {
	p := profile.FromInstalled("backup", "Backup "+host, installed, false)
	for _, prev := range previous {
		if len(prev.Recipes) > 0 {
			p.Recipes = append([]string(nil), prev.Recipes...)
			break
		}
	}
	p.Widgets = cards
	return profile.Export(p)
}

// OwnFiles returns WinForge's own settings, the person's profiles and their
// local recipe files, keyed by their entry name in a copy. Only files named
// here are taken, so approvals, locks and machine state stay on this PC.
func OwnFiles(configDir, profilesDir string, recipes localrecipes.Sources) (map[string][]byte, []Gap, error) {
	c := ownFiles{files: map[string][]byte{}}
	// The cards and the launcher's entries live with the profiles.
	for _, own := range []struct{ dir, name string }{
		{configDir, "config.json"}, {profilesDir, "widgets.json"}, {profilesDir, "hub/apps.json"},
	} {
		if own.dir == "" {
			continue
		}
		entry := "winforge/" + own.name
		if b, ok := c.read(filepath.Join(own.dir, filepath.FromSlash(own.name)), entry); ok {
			c.files[entry] = b
		}
	}

	// The profiles folder may be a synced one that holds other files too.
	for _, name := range c.list(profilesDir, ".json") {
		if strings.EqualFold(name, "widgets.json") {
			continue // taken above
		}
		entry := "winforge/profiles/" + name
		b, ok := c.read(filepath.Join(profilesDir, name), entry)
		var f profile.File
		if ok && json.Unmarshal(b, &f) == nil && f.WinForge >= 1 && f.Profile.ID != "" {
			c.files[entry] = b
		}
	}

	taken := map[string][]byte{}
	for _, dir := range recipes.Dirs {
		for _, name := range c.list(dir, ".yml") {
			stem := name[:len(name)-len(".yml")]
			entry := "recipes/" + stem + ".yml"
			b, ok := c.read(filepath.Join(dir, name), entry)
			if !ok {
				continue
			}
			key := strings.ToLower(entry)
			if first, dup := taken[key]; dup {
				if !bytes.Equal(first, b) {
					c.gap(entry, "two recipe folders hold different files with this name; only the first is in the copy")
				}
				continue
			}
			taken[key] = b
			c.files[entry] = b
		}
	}
	return c.files, c.gaps, nil
}

type ownFiles struct {
	files map[string][]byte
	gaps  []Gap
}

func (c *ownFiles) gap(source, reason string) {
	c.gaps = append(c.gaps, Gap{Source: source, Reason: reason})
}

// list returns the names in dir with the extension. A folder that does not
// exist holds nothing.
func (c *ownFiles) list(dir, ext string) []string {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			c.gap(dir, err.Error())
		}
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ext) {
			out = append(out, e.Name())
		}
	}
	return out
}

// read returns the content of a regular file. Links are never followed. A file
// that exists and cannot be taken becomes a gap.
func (c *ownFiles) read(path, source string) ([]byte, bool) {
	b, err := readRegular(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			c.gap(source, err.Error())
		}
		return nil, false
	}
	return b, true
}

func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxOwnFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxOwnFile {
		return nil, fmt.Errorf("larger than %d MB", maxOwnFile>>20)
	}
	return b, nil
}

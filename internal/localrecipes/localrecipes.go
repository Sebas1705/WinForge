// Package localrecipes lets a person keep their own recipes on their own PC, without weakening the
// trust model of the catalog.
//
// The catalog's recipes are embedded in the binary and reviewed in pull requests. A local recipe is
// different: it is a YAML file in %APPDATA%\WinForge\recipes that the person wrote or fetched
// themselves. It never runs on its own. It is listed with the SHA-256 of the exact file, and it joins
// the catalog only after the person approves that hash (`winforge-cli recipes approve <id> <sha256>`).
// Changing one byte of the file revokes the approval, because the approval names the hash and not the
// file. Profiles still only name recipe ids: a profile from somebody else can point at `local-x` but
// cannot bring its code, so it runs only what this PC's owner approved.
package localrecipes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/Sebas1705/WinForge/internal/appconfig"
	"github.com/Sebas1705/WinForge/internal/catalog"
)

// Prefix starts the id of every local recipe. The catalog refuses ids with it, so a local recipe can
// never shadow a vetted one.
const Prefix = "local-"

// maxFile bounds a recipe file: a script that needs more than this belongs in a repository.
const maxFile = 256 << 10

// approvalsFile sits next to the recipes and maps an id to the SHA-256 that was approved.
const approvalsFile = "approved.json"

var idPattern = regexp.MustCompile(`^local-[a-z0-9][a-z0-9-]{0,58}$`)

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Entry is one local recipe file as found on disk.
type Entry struct {
	ID     string
	File   string // path of the file
	SHA256 string // lowercase hex of the file's exact bytes
	Recipe *catalog.Recipe
	// Approved is true when approved.json holds this id with exactly this hash.
	Approved bool
	// Stale is true when an approval exists for the id but for other bytes: the file changed since.
	Stale bool
	// Problem says why the file cannot be used ("" when it can). A recipe with a problem is never attached.
	Problem string
}

// DefaultDir is %APPDATA%\WinForge\recipes.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "WinForge", "recipes"), nil
}

// Sources is where local recipes are read from and where their approvals are kept. The two are
// separate on purpose: recipes may live in a folder that a service such as Google Drive or OneDrive
// syncs between PCs, but an approval must stay on the PC where the person gave it. If approvals
// travelled with the recipes, approving on one PC would approve on all of them.
type Sources struct {
	Approvals string   // folder that holds approved.json (always this PC's)
	Dirs      []string // folders of .yml recipe files
}

// SyncedSubdir is the folder, inside the profiles folder the person chose, that holds recipes.
const SyncedSubdir = "recipes"

// DefaultSources is %APPDATA%\WinForge\recipes plus, when the person keeps their profiles in a folder
// of their own (for example inside Google Drive), the "recipes" folder inside it. Approvals are always
// kept in %APPDATA%\WinForge\recipes.
func DefaultSources() (Sources, error) {
	dir, err := DefaultDir()
	if err != nil {
		return Sources{}, err
	}
	s := Sources{Approvals: dir, Dirs: []string{dir}}
	if store, serr := appconfig.DefaultStore(); serr == nil {
		if cfg, lerr := store.Load(); lerr == nil && cfg.ProfilesDir != "" && filepath.IsAbs(cfg.ProfilesDir) {
			synced := filepath.Join(filepath.Clean(cfg.ProfilesDir), SyncedSubdir)
			if st, e := os.Stat(synced); e == nil && st.IsDir() {
				s.Dirs = append(s.Dirs, synced)
			}
		}
	}
	return s, nil
}

// Scan reads every .yml file of dir. A missing folder is no recipes, not an error. Each file holds
// exactly one recipe; files are checked one by one and a bad one is reported on its Entry, not fatal.
func Scan(dir string, cat *catalog.Catalog) ([]Entry, error) {
	return Sources{Approvals: dir, Dirs: []string{dir}}.Scan(cat)
}

// Scan reads the recipes of every folder of the sources, with the approvals of this PC.
func (s Sources) Scan(cat *catalog.Catalog) ([]Entry, error) {
	approved, err := readApprovals(s.Approvals)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, dir := range s.Dirs {
		names, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			if n.IsDir() || !strings.EqualFold(filepath.Ext(n.Name()), ".yml") {
				continue
			}
			out = append(out, readEntry(filepath.Join(dir, n.Name()), cat, approved))
		}
	}
	// Two files claiming one id cannot both be right: neither is used.
	files := map[string][]string{}
	for _, e := range out {
		if e.ID != "" {
			files[e.ID] = append(files[e.ID], e.File)
		}
	}
	for i := range out {
		if same := files[out[i].ID]; len(same) > 1 && out[i].Problem == "" {
			other := same[0]
			if other == out[i].File {
				other = same[1]
			}
			out[i].Problem = "another file has the same id, so neither is used: " + other
			out[i].Approved = false
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		return out[i].File < out[j].File
	})
	return out, nil
}

func readEntry(file string, cat *catalog.Catalog, approved map[string]string) Entry {
	e := Entry{File: file}
	info, err := os.Lstat(file)
	switch {
	case err != nil:
		e.Problem = err.Error()
		return e
	case !info.Mode().IsRegular():
		e.Problem = "not a regular file (links are never followed)"
		return e
	case info.Size() > maxFile:
		e.Problem = fmt.Sprintf("larger than %d KB", maxFile>>10)
		return e
	}
	b, err := os.ReadFile(file)
	if err != nil {
		e.Problem = err.Error()
		return e
	}
	sum := sha256.Sum256(b)
	e.SHA256 = hex.EncodeToString(sum[:])
	var items []*catalog.Recipe
	if err := yaml.UnmarshalWithOptions(b, &items, yaml.Strict()); err != nil {
		e.Problem = "not a recipe file: " + firstLine(err.Error())
		return e
	}
	if len(items) != 1 {
		e.Problem = fmt.Sprintf("a file holds exactly one recipe (found %d)", len(items))
		return e
	}
	r := items[0]
	e.ID = r.ID
	e.Recipe = r
	switch {
	case !idPattern.MatchString(r.ID):
		e.Problem = fmt.Sprintf("id %q must be %s followed by lowercase letters, digits and dashes", r.ID, Prefix)
	case strings.TrimSpace(r.Description) == "" || strings.TrimSpace(r.PowerShell) == "":
		e.Problem = "description and powershell are required"
	case cat != nil && cat.Recipes[r.ID] != nil && !cat.Recipes[r.ID].Local:
		e.Problem = "the catalog already has a recipe with this id"
	}
	if e.Problem == "" && cat != nil {
		for _, a := range r.After {
			if cat.Apps[a] == nil {
				e.Problem = fmt.Sprintf("after names an app the catalog does not know: %q", a)
				break
			}
		}
	}
	if e.Problem != "" {
		return e
	}
	r.Local = true
	if want, ok := approved[r.ID]; ok {
		e.Approved = want == e.SHA256
		e.Stale = !e.Approved
	}
	return e
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// Attach adds the approved, valid local recipes of dir to the catalog and returns everything it
// found, so a caller can report the rest. The catalog is not changed for a recipe that is unapproved,
// stale or broken.
func Attach(cat *catalog.Catalog, dir string) ([]Entry, error) {
	return Sources{Approvals: dir, Dirs: []string{dir}}.Attach(cat)
}

// Attach is Attach for every folder of the sources.
func (s Sources) Attach(cat *catalog.Catalog) ([]Entry, error) {
	entries, err := s.Scan(cat)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Approved && e.Problem == "" {
			cat.Recipes[e.ID] = e.Recipe
		}
	}
	return entries, nil
}

// Approve records that the person has read the recipe with this id and accepts exactly the bytes
// whose hash is sha. The hash must be the file's current hash: a mistyped or outdated one is refused.
func Approve(dir, id, sha string, cat *catalog.Catalog) error {
	return Sources{Approvals: dir, Dirs: []string{dir}}.Approve(id, sha, cat)
}

// Approve is Approve for every folder of the sources; the approval is written to this PC's folder.
func (s Sources) Approve(id, sha string, cat *catalog.Catalog) error {
	dir := s.Approvals
	sha = strings.ToLower(strings.TrimSpace(sha))
	if !sha256Pattern.MatchString(sha) {
		return errors.New("the hash must be 64 hexadecimal characters (SHA-256)")
	}
	entries, err := s.Scan(cat)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.ID != id {
			continue
		}
		if e.Problem != "" {
			return fmt.Errorf("%s cannot be approved: %s", id, e.Problem)
		}
		if e.SHA256 != sha {
			return fmt.Errorf("%s has changed or the hash is wrong: the file's SHA-256 is %s; read it again before approving", id, e.SHA256)
		}
		approved, err := readApprovals(dir)
		if err != nil {
			return err
		}
		approved[id] = sha
		return writeApprovals(dir, approved)
	}
	return fmt.Errorf("no local recipe %q in %s", id, dir)
}

// Revoke removes the approval of an id. It is not an error when there was none.
func Revoke(dir, id string) error {
	approved, err := readApprovals(dir)
	if err != nil {
		return err
	}
	if _, ok := approved[id]; !ok {
		return nil
	}
	delete(approved, id)
	return writeApprovals(dir, approved)
}

func readApprovals(dir string) (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, approvalsFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s is damaged (%v): delete it to start over, nothing will run until you approve again", approvalsFile, err)
	}
	return m, nil
}

func writeApprovals(dir string, m map[string]string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, approvalsFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

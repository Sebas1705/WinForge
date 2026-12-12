package settings

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	// FormatVersion is bumped when the archive layout changes. Version 1
	// archives (settings only, no checksums) still read.
	FormatVersion = 2
	maxFile       = 8 << 20
	maxSets       = 64 << 20
	// maxFolders bounds the folders a person adds themselves.
	maxFolders    = int64(2) << 30
	partSuffix    = ".winforge-part"
	manifestName  = "manifest.json"
	profileName   = "profile.json"
	extensionsRel = "extensions.txt"
	foldersDir    = "folders"
)

// Roots maps a root name to its folder on this PC.
type Roots map[string]string

// DefaultRoots resolves the real folders of the current user.
func DefaultRoots() Roots {
	home, _ := os.UserHomeDir()
	docs := filepath.Join(home, "Documents")
	// OneDrive can redirect Documents; use it when that is where the files are.
	if od := os.Getenv("OneDrive"); od != "" {
		if _, err := os.Stat(filepath.Join(od, "Documents")); err == nil {
			if _, err := os.Stat(docs); err != nil {
				docs = filepath.Join(od, "Documents")
			}
		}
	}
	return Roots{
		RootAppData:      os.Getenv("APPDATA"),
		RootLocalAppData: os.Getenv("LOCALAPPDATA"),
		RootHome:         home,
		RootDocuments:    docs,
	}
}

// Runner runs an editor's CLI. It exists so tests do not need an editor.
type Runner interface {
	Run(name string, args ...string) ([]byte, error)
}

// Found is a set that has something to back up on this PC.
type Found struct {
	ID    string `json:"id"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// file is one concrete file of a set.
type file struct {
	root, rel, abs string
	size           int64
}

// SkippedFile names a settings file or folder that could not be collected.
type SkippedFile struct {
	Entry  string
	Reason string
}

func (r Roots) files(s Set) (out []file, skipped []SkippedFile) {
	var holds func(string) bool
	if s.Latest {
		holds = s.holdsSettings
	}
	for _, p := range s.Paths {
		base := r[p.Root]
		if base == "" {
			continue
		}
		skip := func(rel string, err error) {
			skipped = append(skipped, SkippedFile{path.Join(s.ID, p.Root, filepath.ToSlash(rel)), err.Error()})
		}
		record := func(abs string, fi fs.FileInfo, err error) {
			rel, relErr := filepath.Rel(base, abs)
			if relErr != nil {
				skip(p.Rel, relErr)
				return
			}
			if err == nil && s.skips(filepath.Base(abs)) {
				return
			}
			switch {
			case err != nil:
				skip(rel, err)
			case !fi.Mode().IsRegular():
				// Links and special files are never followed.
			case fi.Size() > maxFile:
				skip(rel, fmt.Errorf("larger than %d MB", maxFile>>20))
			default:
				out = append(out, file{p.Root, filepath.ToSlash(rel), abs, fi.Size()})
			}
		}
		expandSettingsPath(base, p.Rel, holds, func(abs string) {
			if !p.Dir {
				fi, err := os.Lstat(abs)
				if !errors.Is(err, fs.ErrNotExist) {
					record(abs, fi, err)
				}
				return
			}
			_ = filepath.WalkDir(abs, func(fp string, d fs.DirEntry, err error) error {
				if err != nil {
					if d != nil || fp != abs || !errors.Is(err, fs.ErrNotExist) {
						record(fp, nil, err)
					}
				} else if d.Type().IsRegular() {
					fi, err := d.Info()
					record(fp, fi, err)
				}
				return nil
			})
		}, func(abs string, err error) { record(abs, nil, err) })
	}
	return out, skipped
}

// expandSettingsPath expands "*" segments without hiding directory read errors.
func expandSettingsPath(base, rel string, holds func(string) bool, visit func(string), skip func(string, error)) {
	segments := strings.Split(rel, "/")
	i := slices.IndexFunc(segments, func(s string) bool { return strings.Contains(s, "*") })
	if i < 0 {
		visit(filepath.Join(base, filepath.FromSlash(rel)))
		return
	}
	dir := filepath.Join(base, filepath.FromSlash(strings.Join(segments[:i], "/")))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			skip(dir, err)
		}
		return
	}
	rest := strings.Join(segments[i+1:], "/")
	if holds != nil {
		entries = newestVersions(entries, func(name string) bool { return holds(filepath.Join(dir, name)) })
	}
	for _, entry := range entries {
		// The same matching as Path.matches, so what is copied can be restored.
		if ok, err := path.Match(segments[i], entry.Name()); err != nil || !ok {
			continue
		}
		if rest == "" || entry.IsDir() {
			expandSettingsPath(filepath.Join(dir, entry.Name()), rest, holds, visit, skip)
		}
	}
}

// Detect lists the sets that have files or unread paths on this PC.
func Detect(r Roots, run Runner) []Found {
	var out []Found
	for _, s := range Sets {
		fl, skipped := r.files(s)
		f := Found{ID: s.ID, Files: len(fl)}
		for _, x := range fl {
			f.Bytes += x.size
		}
		if s.Extensions != nil && len(listExtensions(s, run)) > 0 {
			f.Files++
		}
		if f.Files > 0 || len(skipped) > 0 {
			out = append(out, f)
		}
	}
	return out
}

func listExtensions(s Set, run Runner) []string {
	if s.Extensions == nil || run == nil {
		return nil
	}
	b, err := run.Run(s.Extensions.Exe, s.Extensions.List...)
	if err != nil {
		return nil
	}
	var ids []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); extensionID.MatchString(l) {
			ids = append(ids, l)
		}
	}
	sort.Strings(ids)
	return ids
}

// extensionID is publisher.name; anything else is never passed to a command.
var extensionID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*\.[A-Za-z0-9][A-Za-z0-9._-]*$`)

// FolderInfo is a folder the person added to a backup.
type FolderInfo struct {
	Name    string `json:"name"` // what it was called; restored under this name
	Dir     string `json:"dir"`  // its prefix inside the archive
	Files   int    `json:"files"`
	Bytes   int64  `json:"bytes"`
	Skipped int    `json:"skipped"` // files that could not be read (in use, no access)
}

// Manifest describes an archive.
type Manifest struct {
	Format    int       `json:"format"`
	CreatedAt time.Time `json:"createdAt"`
	Sets      []Found   `json:"sets"`
	// Host is the PC the backup came from and App the WinForge that made it,
	// so a restore can say where its contents are from.
	Host string `json:"host,omitempty"`
	App  string `json:"app,omitempty"`
	// HasProfile is true when profile.json (the apps installed at the time) is inside.
	HasProfile bool         `json:"hasProfile,omitempty"`
	Apps       int          `json:"apps,omitempty"`
	Folders    []FolderInfo `json:"folders,omitempty"`
	// HasInventory is true when inventory.json (what is on the PC) is inside.
	HasInventory bool `json:"hasInventory,omitempty"`
	// Unread are the settings paths that could not be read or were too large.
	Unread []string `json:"unread,omitempty"`
	// Sums holds the SHA-256 of every other entry, so damage or editing is noticed.
	Sums map[string]string `json:"sums,omitempty"`
}

// Options says what a backup holds.
type Options struct {
	IDs   []string // settings sets
	Roots Roots
	Run   Runner
	// Profile is the WinForge profile file of the installed apps, if wanted.
	Profile []byte
	Apps    int
	// Folders are directories the person chose. They are restored into a
	// folder the person chooses then, never to where they came from.
	Folders []string
	// Extra are further entries of a full copy: inventory.json,
	// recipes/<name>.yml and winforge/<path>.
	Extra map[string][]byte
	Host  string
	App   string
}

type writer struct {
	zw   *zip.Writer
	sums map[string]string
}

func (w *writer) put(name string, b []byte) error {
	h := sha256.Sum256(b)
	w.sums[name] = hex.EncodeToString(h[:])
	e, err := w.zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		return err
	}
	_, err = e.Write(b)
	return err
}

func (w *writer) stream(name string, src io.Reader) (int64, error) {
	e, err := w.zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		return 0, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(e, h), src)
	if err != nil {
		return n, err
	}
	w.sums[name] = hex.EncodeToString(h.Sum(nil))
	return n, nil
}

// Backup writes a zip with the chosen settings sets only.
func Backup(w io.Writer, ids []string, r Roots, run Runner) (*Manifest, error) {
	return Create(w, Options{IDs: ids, Roots: r, Run: run})
}

// Create writes an archive. The manifest comes last, carrying the checksums.
func Create(out io.Writer, o Options) (*Manifest, error) {
	w := &writer{zw: zip.NewWriter(out), sums: map[string]string{}}
	m := &Manifest{Format: FormatVersion, CreatedAt: time.Now().UTC(), Host: o.Host, App: o.App}
	var total int64
	for _, id := range o.IDs {
		s := find(id)
		if s == nil {
			return nil, fmt.Errorf("unknown settings set %q", id)
		}
		f := Found{ID: id}
		files, skipped := o.Roots.files(*s)
		for _, x := range skipped {
			m.Unread = append(m.Unread, x.Entry)
		}
		for _, x := range files {
			if total += x.size; total > maxSets {
				return nil, errors.New("the settings are too large to back up")
			}
			b, err := readFile(x.abs)
			if err != nil {
				m.Unread = append(m.Unread, path.Join(id, x.root, x.rel))
				continue
			}
			if err := w.put(path.Join(id, x.root, x.rel), b); err != nil {
				return nil, err
			}
			f.Files++
			f.Bytes += x.size
		}
		if exts := listExtensions(*s, o.Run); len(exts) > 0 {
			if err := w.put(path.Join(id, extensionsRel), []byte(strings.Join(exts, "\n")+"\n")); err != nil {
				return nil, err
			}
			f.Files++
		}
		if f.Files > 0 {
			m.Sets = append(m.Sets, f)
		}
	}
	if len(o.Profile) > 0 {
		if err := w.put(profileName, o.Profile); err != nil {
			return nil, err
		}
		m.HasProfile, m.Apps = true, o.Apps
	}
	for _, name := range slices.Sorted(maps.Keys(o.Extra)) {
		b := o.Extra[name]
		if !extraName(name) {
			return nil, fmt.Errorf("%q cannot be added to a backup", name)
		}
		if int64(len(b)) > maxFile {
			return nil, fmt.Errorf("%q is too large to back up", name)
		}
		if err := w.put(name, b); err != nil {
			return nil, err
		}
		m.HasInventory = m.HasInventory || name == inventoryName
	}
	var bytesLeft = maxFolders
	for i, dir := range o.Folders {
		fi, err := addFolder(w, dir, fmt.Sprintf("%s/%d", foldersDir, i+1), &bytesLeft)
		if err != nil {
			return nil, err
		}
		m.Folders = append(m.Folders, fi)
	}
	if len(m.Sets) == 0 && len(m.Unread) == 0 && !m.HasProfile && len(m.Folders) == 0 && len(o.Extra) == 0 {
		return nil, errors.New("nothing to back up")
	}
	m.Sums = w.sums
	mb, _ := json.MarshalIndent(m, "", "  ")
	e, err := w.zw.CreateHeader(&zip.FileHeader{Name: manifestName, Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		return nil, err
	}
	if _, err := e.Write(mb); err != nil {
		return nil, err
	}
	return m, w.zw.Close()
}

func addFolder(w *writer, dir, prefix string, bytesLeft *int64) (FolderInfo, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return FolderInfo{}, err
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return FolderInfo{}, fmt.Errorf("%q is not a folder", dir)
	}
	fi := FolderInfo{Name: safeName(filepath.Base(abs)), Dir: prefix}
	err = filepath.WalkDir(abs, func(fp string, d fs.DirEntry, werr error) error {
		if werr != nil {
			fi.Skipped++
			return nil
		}
		if !d.Type().IsRegular() { // directories descend; links and devices are never followed
			return nil
		}
		rel, err := filepath.Rel(abs, fp)
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			fi.Skipped++
			return nil
		}
		if *bytesLeft -= info.Size(); *bytesLeft < 0 {
			return errors.New("the folders are too large for one backup (2 GB limit)")
		}
		f, err := os.Open(fp)
		if err != nil {
			fi.Skipped++
			*bytesLeft += info.Size()
			return nil
		}
		defer f.Close()
		n, err := w.stream(path.Join(prefix, filepath.ToSlash(rel)), f)
		if err != nil {
			return err
		}
		fi.Files++
		fi.Bytes += n
		return nil
	})
	return fi, err
}

// safeName makes a folder's name usable as a single path segment.
func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, s)
	s = strings.Trim(s, " .")
	if s == "" {
		return "folder"
	}
	return s
}

func open(ra io.ReaderAt, size int64) (*zip.Reader, error) {
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return nil, errors.New("not a WinForge backup")
	}
	return zr, nil
}

// ReadManifest opens an archive and returns what it says it holds. It trusts
// nothing in it: Restore re-validates every entry.
func ReadManifest(ra io.ReaderAt, size int64) (*Manifest, error) {
	zr, err := open(ra, size)
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name != manifestName {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			break
		}
		var m Manifest
		err = json.NewDecoder(io.LimitReader(rc, 8<<20)).Decode(&m)
		rc.Close()
		if err != nil || m.Format < 1 {
			break
		}
		if m.Format > FormatVersion {
			return nil, fmt.Errorf("this backup is from a newer WinForge (format %d)", m.Format)
		}
		known := []Found{}
		for _, s := range m.Sets {
			if find(s.ID) != nil {
				known = append(known, s)
			}
		}
		m.Sets = known
		return &m, nil
	}
	return nil, errors.New("not a WinForge backup")
}

// Integrity is the result of checking an archive against its checksums.
type Integrity struct {
	Files    int      `json:"files"`
	Checked  bool     `json:"checked"` // false for version-1 archives, which carry no checksums
	Damaged  []string `json:"damaged"`
	Missing  []string `json:"missing"`
	Unlisted []string `json:"unlisted"` // entries the manifest does not know: added after the backup was made
}

// OK is true when nothing is wrong.
func (i *Integrity) OK() bool { return len(i.Damaged)+len(i.Missing)+len(i.Unlisted) == 0 }

// Verify reads every entry and compares it with the manifest's checksums.
func Verify(ra io.ReaderAt, size int64) (*Integrity, error) {
	m, err := ReadManifest(ra, size)
	if err != nil {
		return nil, err
	}
	zr, _ := open(ra, size)
	res := &Integrity{Checked: len(m.Sums) > 0, Damaged: []string{}, Missing: []string{}, Unlisted: []string{}}
	seen := map[string]bool{}
	for _, f := range zr.File {
		if f.Name == manifestName {
			continue
		}
		res.Files++
		seen[f.Name] = true
		want, listed := m.Sums[f.Name]
		if !res.Checked {
			continue
		}
		if !listed {
			res.Unlisted = append(res.Unlisted, f.Name)
			continue
		}
		rc, err := f.Open()
		if err != nil {
			res.Damaged = append(res.Damaged, f.Name)
			continue
		}
		h := sha256.New()
		_, err = io.Copy(h, rc) // the zip reader also checks its own CRC at the end
		rc.Close()
		if err != nil || hex.EncodeToString(h.Sum(nil)) != want {
			res.Damaged = append(res.Damaged, f.Name)
		}
	}
	for name := range m.Sums {
		if !seen[name] {
			res.Missing = append(res.Missing, name)
		}
	}
	sort.Strings(res.Missing)
	return res, nil
}

// Profile returns profile.json from the archive, or nil when it has none.
func Profile(ra io.ReaderAt, size int64) ([]byte, error) {
	zr, err := open(ra, size)
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == profileName {
			return readEntry(f, 4<<20)
		}
	}
	return nil, nil
}

const inventoryName = "inventory.json"

// extraName reports whether name is one of the extra entries of a full copy.
func extraName(name string) bool {
	if name == inventoryName {
		return true
	}
	// fs.ValidPath refuses "..", empty segments and a leading slash.
	if !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) {
		return false
	}
	if file, ok := strings.CutPrefix(name, "recipes/"); ok {
		return !strings.Contains(file, "/") && strings.HasSuffix(file, ".yml") && file != ".yml"
	}
	return strings.HasPrefix(name, "winforge/")
}

// Extra returns the extra entries of a full copy, each checked against its sum.
func Extra(ra io.ReaderAt, size int64) (map[string][]byte, error) {
	m, err := ReadManifest(ra, size)
	if err != nil {
		return nil, err
	}
	zr, _ := open(ra, size)
	out := map[string][]byte{}
	var total int64
	for _, f := range zr.File {
		if !extraName(f.Name) {
			continue
		}
		b, err := readEntry(f, maxFile)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", f.Name, err)
		}
		if total += int64(len(b)); total > maxSets {
			return nil, errors.New("the backup holds too much to read")
		}
		if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != m.Sums[f.Name] {
			return nil, fmt.Errorf("%q is damaged or was edited", f.Name)
		}
		out[f.Name] = b
	}
	return out, nil
}

func readEntry(f *zip.File, limit int64) ([]byte, error) {
	if int64(f.UncompressedSize64) > limit {
		return nil, errors.New("entry too large")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("entry too large")
	}
	return b, nil
}

// Change is what restoring one file would do.
type Change struct {
	Set   string `json:"set"`
	File  string `json:"file"`  // root/relative path, for display
	State string `json:"state"` // new, changed, same
	// Code is true for a file that runs, or is read as, code (see RunsCode).
	Code bool `json:"code,omitempty"`
}

// Diff compares the archive with this PC without writing anything, so a
// restore can show what it would add and what it would replace.
func Diff(ra io.ReaderAt, size int64, ids []string, r Roots) ([]Change, error) {
	zr, err := open(ra, size)
	if err != nil {
		return nil, err
	}
	want := wanted(ids)
	var out []Change
	for _, f := range zr.File {
		parts := strings.SplitN(f.Name, "/", 2)
		if len(parts) != 2 || !want[parts[0]] || parts[1] == extensionsRel {
			continue
		}
		s := find(parts[0])
		root, rel, ok := splitRootRel(parts[1])
		target, allowed := resolve(*s, r, root, rel)
		if !ok || !allowed {
			continue
		}
		b, err := readEntry(f, maxFile)
		if err != nil {
			continue
		}
		state := "new"
		if old, err := os.ReadFile(target); err == nil {
			state = "changed"
			if bytes.Equal(old, b) {
				state = "same"
			}
		}
		out = append(out, Change{Set: parts[0], File: root + "/" + rel, State: state, Code: RunsCode(parts[0], rel)})
	}
	return out, nil
}

func wanted(ids []string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		if find(id) != nil {
			m[id] = true
		}
	}
	return m
}

// Result says what a restore did.
type Result struct {
	Restored   int      `json:"restored"`
	Unchanged  int      `json:"unchanged"`
	BackedUp   int      `json:"backedUp"`
	Extensions int      `json:"extensions"`
	Skipped    []string `json:"skipped"`
}

// BackupSuffix is added to a file that a restore replaced.
const BackupSuffix = ".winforge-bak"

// Selection names the entries of an archive to restore. Keys are entry names
// as they are in the archive: "<set>/<root>/<rel>" for a file and
// "<set>/extensions.txt" for an editor's extension list.
type Selection struct {
	Files      map[string]bool
	Extensions map[string]bool
}

// Restore writes the chosen sets from the archive back to this PC, except the
// files that run as code (see RunsCode): those are only written by
// RestoreSelected, when someone has picked them one by one. Editor extensions
// are installed as before.
func Restore(ra io.ReaderAt, size int64, ids []string, r Roots, run Runner) (*Result, error) {
	zr, err := open(ra, size)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if find(id) == nil {
			return nil, fmt.Errorf("unknown settings set %q", id)
		}
	}
	want := wanted(ids)
	sel := Selection{Files: map[string]bool{}, Extensions: map[string]bool{}}
	var code []string
	for _, f := range zr.File {
		parts := strings.SplitN(f.Name, "/", 2)
		if len(parts) != 2 || !want[parts[0]] {
			continue
		}
		if parts[1] == extensionsRel {
			sel.Extensions[f.Name] = true
			continue
		}
		if _, rel, ok := splitRootRel(parts[1]); ok && RunsCode(parts[0], rel) {
			code = append(code, f.Name)
			continue
		}
		sel.Files[f.Name] = true
	}
	res, err := RestoreSelected(ra, size, sel, r, run)
	if res != nil {
		res.Skipped = append(res.Skipped, code...)
	}
	return res, err
}

// RestoreSelected writes only the entries of sel. Every entry must name a file
// that the set list allows, so a crafted archive cannot write anywhere else; a
// file that differs is kept next to the new one with BackupSuffix. An entry
// whose checksum no longer matches is not written.
func RestoreSelected(ra io.ReaderAt, size int64, sel Selection, r Roots, run Runner) (*Result, error) {
	zr, err := open(ra, size)
	if err != nil {
		return nil, err
	}
	sums := manifestSums(ra, size)
	res := &Result{Skipped: []string{}}
	var total int64
	for _, f := range zr.File {
		parts := strings.SplitN(f.Name, "/", 2)
		if len(parts) != 2 || !(sel.Files[f.Name] || sel.Extensions[f.Name]) {
			continue
		}
		s := find(parts[0])
		if s == nil {
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		if parts[1] == extensionsRel {
			if !sel.Extensions[f.Name] || !intact(f, sums) {
				res.Skipped = append(res.Skipped, f.Name)
				continue
			}
			res.Extensions += installExtensions(f, *s, run)
			continue
		}
		if !sel.Files[f.Name] {
			continue
		}
		root, rel, ok := splitRootRel(parts[1])
		target, allowed := resolve(*s, r, root, rel)
		if !ok || !allowed {
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		b, err := readEntry(f, maxFile)
		if err != nil || !matchesSum(f.Name, b, sums) {
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		if total += int64(len(b)); total > maxSets {
			return res, errors.New("the backup is too large")
		}
		// A link under the root could send the write, or the copy of the old
		// file, anywhere on the PC.
		if Contained(r[root], target) != nil || Contained(r[root], target+BackupSuffix) != nil {
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		old, err := os.ReadFile(target)
		switch {
		case err == nil && bytes.Equal(old, b):
			res.Unchanged++
			continue
		case err == nil:
			if os.WriteFile(target+BackupSuffix, old, 0o644) == nil {
				res.BackedUp++
			}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		if err := os.WriteFile(target, b, 0o644); err != nil {
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		res.Restored++
	}
	return res, nil
}

// ExtensionIDs returns the editor extensions the archive lists for a set, only
// those shaped like publisher.name, and the editor program that installs them.
func ExtensionIDs(ra io.ReaderAt, size int64, setID string) (ids []string, editor string, err error) {
	s := find(setID)
	if s == nil || s.Extensions == nil {
		return nil, "", nil
	}
	zr, err := open(ra, size)
	if err != nil {
		return nil, "", err
	}
	for _, f := range zr.File {
		if f.Name != setID+"/"+extensionsRel {
			continue
		}
		b, err := readEntry(f, 1<<20)
		if err != nil {
			return nil, "", err
		}
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); extensionID.MatchString(l) {
				ids = append(ids, l)
			}
		}
	}
	return ids, s.Extensions.Exe, nil
}

// ExtensionsEntry is the archive entry that lists a set's editor extensions.
func ExtensionsEntry(setID string) string { return setID + "/" + extensionsRel }

func manifestSums(ra io.ReaderAt, size int64) map[string]string {
	m, err := ReadManifest(ra, size)
	if err != nil {
		return nil
	}
	return m.Sums
}

func matchesSum(name string, b []byte, sums map[string]string) bool {
	if sums == nil {
		return true // version-1 archive: nothing to compare with
	}
	want, ok := sums[name]
	if !ok {
		return false
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]) == want
}

func intact(f *zip.File, sums map[string]string) bool {
	b, err := readEntry(f, 1<<20)
	return err == nil && matchesSum(f.Name, b, sums)
}

func splitRootRel(s string) (root, rel string, ok bool) {
	i := strings.Index(s, "/")
	if i <= 0 {
		return "", "", false
	}
	return s[:i], s[i+1:], true
}

// cleanRel is true for a relative path that stays inside whatever it is joined to.
func cleanRel(rel string) bool {
	return rel != "" && !strings.Contains(rel, "\\") && !strings.Contains(rel, ":") && !strings.HasPrefix(rel, "/") &&
		path.Clean(rel) == rel && rel != ".." && !strings.HasPrefix(rel, "../")
}

// resolve maps an archive entry to a real path, only when the set lists it.
func resolve(s Set, r Roots, root, rel string) (string, bool) {
	if !cleanRel(rel) {
		return "", false
	}
	base := r[root]
	if base == "" {
		return "", false
	}
	for _, p := range s.Paths {
		if p.Root == root && p.matches(rel) {
			return filepath.Join(base, filepath.FromSlash(rel)), true
		}
	}
	return "", false
}

func installExtensions(f *zip.File, s Set, run Runner) int {
	if s.Extensions == nil || run == nil {
		return 0
	}
	b, err := readEntry(f, 1<<20)
	if err != nil {
		return 0
	}
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if !extensionID.MatchString(l) {
			continue
		}
		args := append(append([]string{}, s.Extensions.Install...), l, "--force")
		if _, err := run.Run(s.Extensions.Exe, args...); err == nil {
			n++
		}
	}
	return n
}

// FolderResult says what restoring folders did.
type FolderResult struct {
	Written int      `json:"written"`
	Same    int      `json:"same"`
	Kept    int      `json:"kept"` // already there and different: left alone
	Skipped []string `json:"skipped"`
	Dest    string   `json:"dest"`
}

// RestoreFolders writes the chosen folders of the archive under dest, each in
// a folder of its own name. Nothing that already exists is overwritten.
func RestoreFolders(ra io.ReaderAt, size int64, dest string, names []string) (*FolderResult, error) {
	m, err := ReadManifest(ra, size)
	if err != nil {
		return nil, err
	}
	zr, _ := open(ra, size)
	if st, err := os.Stat(dest); err != nil || !st.IsDir() {
		return nil, errors.New("choose a folder to restore into")
	}
	pick := map[string]bool{}
	for _, n := range names {
		pick[n] = true
	}
	res := &FolderResult{Skipped: []string{}, Dest: dest}
	for _, fo := range m.Folders {
		if !pick[fo.Name] {
			continue
		}
		// The prefix comes from the manifest, so it is checked like any entry.
		if !regexp.MustCompile(`^folders/\d{1,3}$`).MatchString(fo.Dir) {
			continue
		}
		base := filepath.Join(dest, safeName(fo.Name))
		for _, f := range zr.File {
			rel, ok := strings.CutPrefix(f.Name, fo.Dir+"/")
			if !ok {
				continue
			}
			if !cleanRel(rel) {
				res.Skipped = append(res.Skipped, f.Name)
				continue
			}
			target := filepath.Join(base, filepath.FromSlash(rel))
			if Contained(dest, target) != nil || Contained(dest, target+partSuffix) != nil {
				res.Skipped = append(res.Skipped, f.Name)
				continue
			}
			if exists, same := sameFile(target, f); exists {
				if same {
					res.Same++
				} else {
					res.Kept++
				}
				continue
			}
			if err := writeEntry(f, target, m.Sums[f.Name]); err != nil {
				res.Skipped = append(res.Skipped, f.Name)
				continue
			}
			res.Written++
		}
	}
	return res, nil
}

// sameFile reports whether target exists and, if so, has the entry's content.
func sameFile(target string, f *zip.File) (exists, same bool) {
	st, err := os.Lstat(target)
	if err != nil {
		return false, false
	}
	if !st.Mode().IsRegular() || st.Size() != int64(f.UncompressedSize64) {
		return true, false
	}
	rc, err := f.Open()
	if err != nil {
		return true, false
	}
	defer rc.Close()
	a, err := os.Open(target)
	if err != nil {
		return true, false
	}
	defer a.Close()
	ha, hb := sha256.New(), sha256.New()
	if _, err := io.Copy(ha, a); err != nil {
		return true, false
	}
	if _, err := io.Copy(hb, rc); err != nil {
		return true, false
	}
	return true, bytes.Equal(ha.Sum(nil), hb.Sum(nil))
}

// writeEntry streams an entry to disk through a temporary name, so a failed or
// altered copy never leaves a half-written file under the real one.
func writeEntry(f *zip.File, target, wantSum string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	tmp := target + partSuffix
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && wantSum != "" && hex.EncodeToString(h.Sum(nil)) != wantSum {
		err = errors.New("checksum mismatch")
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, target)
}

// IsExtensionsEntry says whether an archive entry name is a set's extension list.
func IsExtensionsEntry(name string) bool { return strings.HasSuffix(name, "/"+extensionsRel) }

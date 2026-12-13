package settings

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// skips says whether a file name is one the set never collects.
func (s Set) skips(name string) bool {
	return slices.ContainsFunc(s.Skip, func(pattern string) bool {
		ok, err := path.Match(pattern, name)
		return err == nil && ok
	})
}

// splitVersion splits a folder name such as "IntelliJIdea2025.1" into the product and its version numbers.
func splitVersion(name string) (string, []int) {
	product := strings.TrimRight(name, "0123456789.")
	var version []int
	for _, part := range strings.Split(name[len(product):], ".") {
		if n, err := strconv.Atoi(part); err == nil {
			version = append(version, n)
		}
	}
	return product, version
}

// holdsSettings says whether a version folder has anything the set would collect. An IDE leaves empty or
// half-made folders behind for versions that never ran, which must not hide the one in use.
func (s Set) holdsSettings(dir string) bool {
	return slices.ContainsFunc(s.Paths, func(p Path) bool {
		_, rest, ok := strings.Cut(p.Rel, "*/")
		if !ok {
			return false
		}
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(rest)))
		return err == nil && slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return !s.skips(e.Name()) })
	})
}

// newestVersions keeps, for each product, only the folder with the highest version among those that hold
// settings. Names without a version are all kept.
func newestVersions(entries []fs.DirEntry, holds func(string) bool) []fs.DirEntry {
	newest := map[string][]int{}
	for _, e := range entries {
		if product, v := splitVersion(e.Name()); v != nil && e.IsDir() && slices.Compare(v, newest[product]) > 0 && holds(e.Name()) {
			newest[product] = v
		}
	}
	return slices.DeleteFunc(slices.Clone(entries), func(e fs.DirEntry) bool {
		product, v := splitVersion(e.Name())
		return v != nil && e.IsDir() && slices.Compare(v, newest[product]) != 0
	})
}

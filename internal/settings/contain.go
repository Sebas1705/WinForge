package settings

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// contained reports why target must not be written: it is not below root, or a
// folder or file below root is a link or junction that could lead elsewhere.
// root itself may be redirected, as profile folders often are.
func contained(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return err
	}
	if rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("outside the destination folder")
	}
	path := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		fi, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // nothing below it exists yet
		}
		if err != nil {
			return err
		}
		// Junctions are reported as irregular, symlinks as symlinks.
		if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return errors.New("a link is in the way")
		}
	}
	return nil
}

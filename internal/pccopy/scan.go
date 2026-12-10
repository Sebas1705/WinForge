package pccopy

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxScanned is the largest file whose content is searched for secrets.
const maxScanned = 1 << 20

// Suspects lists the files under roots that look like they hold a secret, by
// their name or by their content. It reports paths only, never what it found.
// Links are not followed, as a copy does not follow them either.
func Suspects(roots []string) []string {
	var found []string
	for _, root := range roots {
		// What cannot be read here is reported by the copy itself.
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			if suspectName(d.Name()) || suspectContent(path) {
				found = append(found, path)
			}
			return nil
		})
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func suspectName(name string) bool {
	switch name = strings.ToLower(name); name {
	case ".env", "id_rsa", "id_ed25519":
		return true
	}
	ext := filepath.Ext(name)
	return ext == ".pem" || ext == ".pfx"
}

func suspectContent(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || info.Size() > maxScanned {
		return false
	}
	b, err := os.ReadFile(path)
	return err == nil && secretValue(string(b))
}

package settings

import (
	"errors"
	"os"
	"path/filepath"
)

// readFile is replaced by tests.
var readFile = os.ReadFile

// Files lists the files of the chosen sets on this PC.
func Files(ids []string, r Roots) []string {
	files, _ := InspectFiles(ids, r)
	return files
}

// InspectFiles lists the files and skipped paths of the chosen sets.
func InspectFiles(ids []string, r Roots) (files []string, skipped []SkippedFile) {
	for _, id := range ids {
		if s := find(id); s != nil {
			found, unread := r.files(*s)
			for _, f := range found {
				files = append(files, f.abs)
			}
			skipped = append(skipped, unread...)
		}
	}
	return files, skipped
}

// Write makes an archive at path. It is built next to it, read back and only
// then moved there, so that path never holds a half-written or damaged copy.
func Write(path string, o Options) (_ *Manifest, err error) {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.partial")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	m, err := Create(f, o)
	if err != nil {
		return nil, err
	}
	size, err := f.Seek(0, 2)
	if err != nil {
		return nil, err
	}
	in, err := Verify(f, size)
	if err != nil {
		return nil, err
	}
	if !in.OK() {
		return nil, errors.New("the archive does not read back intact")
	}
	if err = f.Sync(); err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return nil, err
	}
	return m, nil
}

// WriteAtomic writes b to path through a temporary file next to it, so that
// path holds either the old content or the new one, never half of it.
func WriteAtomic(path string, b []byte) (err error) {
	if err = os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	if _, err = f.Write(b); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

package restore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Sebas1705/WinForge/internal/pccopy"
	"github.com/Sebas1705/WinForge/internal/settings"
)

// Copy is a verified copy of a PC, read from a private file so that what was
// previewed is what is applied even if the original is swapped meanwhile.
type Copy struct {
	Path      string // the private file
	SHA       string // SHA-256 of the zip, hex
	Manifest  *settings.Manifest
	Inventory *pccopy.Inventory // nil when the copy has none
	Extra     map[string][]byte // inventory.json, recipes/ and winforge/ entries
}

// Open copies src into privateDir, checks the copy against its own checksums
// and reads what it holds. A damaged copy is removed and refused.
func Open(src, privateDir string) (_ *Copy, err error) {
	in, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	if err = os.MkdirAll(privateDir, 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(privateDir, "copy-*.partial")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	h := sha256.New()
	if _, err = io.Copy(io.MultiWriter(tmp, h), in); err != nil {
		return nil, err
	}
	if err = tmp.Sync(); err != nil {
		return nil, err
	}
	size, err := tmp.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	sha := hex.EncodeToString(h.Sum(nil))
	m, err := settings.ReadManifest(tmp, size)
	if err != nil {
		return nil, err
	}
	integrity, err := settings.Verify(tmp, size)
	if err != nil {
		return nil, err
	}
	if !integrity.OK() {
		problems := append(append(append([]string{}, integrity.Damaged...), integrity.Missing...), integrity.Unlisted...)
		return nil, fmt.Errorf("the copy is damaged or was edited: %s", strings.Join(problems, ", "))
	}
	extra, err := settings.Extra(tmp, size)
	if err != nil {
		return nil, err
	}
	c := &Copy{Path: filepath.Join(privateDir, sha+".zip"), SHA: sha, Manifest: m, Extra: extra}
	if raw, ok := extra["inventory.json"]; ok {
		var inv pccopy.Inventory
		if err = json.Unmarshal(raw, &inv); err != nil {
			return nil, fmt.Errorf("inventory.json: %w", err)
		}
		if inv.Version > pccopy.InventoryVersion {
			return nil, errors.New("the copy is from a newer WinForge (inventory version " + fmt.Sprint(inv.Version) + ")")
		}
		c.Inventory = &inv
	}
	if err = tmp.Close(); err != nil {
		return nil, err
	}
	if err = os.Rename(tmp.Name(), c.Path); err != nil {
		return nil, err
	}
	return c, nil
}

// Reader opens the private file. The caller closes it.
func (c *Copy) Reader() (*os.File, int64, error) {
	f, err := os.Open(c.Path)
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, st.Size(), nil
}

// Profile returns the WinForge profile file of the copy, or nil when it has none.
func (c *Copy) Profile() ([]byte, error) {
	f, size, err := c.Reader()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return settings.Profile(f, size)
}

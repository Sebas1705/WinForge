package restore

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/settings"
)

func makeCopy(t testing.TB, extra map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	if _, err := settings.Create(&buf, settings.Options{Extra: extra, Host: "TEST-PC"}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "copy.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOpenWorksFromAPrivateCopy(t *testing.T) {
	src := makeCopy(t, map[string][]byte{"inventory.json": []byte(`{"version":1,"npm":["a@1.0.0"]}`)})
	orig, _ := os.ReadFile(src)
	c, err := Open(src, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("swapped"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, _, err := c.Reader()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, _ := io.ReadAll(f)
	if !bytes.Equal(got, orig) {
		t.Error("the private copy changed with the original")
	}
	if c.Inventory == nil || len(c.Inventory.Npm) != 1 || c.Manifest.Host != "TEST-PC" || len(c.SHA) != 64 {
		t.Errorf("copy: %+v", c)
	}
}

// rewrite copies a copy's entries, letting edit change or add some, and
// leaves the manifest's checksums as they were.
func rewrite(t *testing.T, src string, edit func(name string, b []byte) []byte, add map[string]string) string {
	t.Helper()
	raw, _ := os.ReadFile(src)
	zr, _ := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if edit != nil {
			b = edit(f.Name, b)
		}
		w, _ := zw.Create(f.Name)
		w.Write(b)
	}
	for name, body := range add {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	p := filepath.Join(t.TempDir(), "rewritten.zip")
	os.WriteFile(p, out.Bytes(), 0o644)
	return p
}

func TestOpenRefusesADamagedCopy(t *testing.T) {
	src := makeCopy(t, map[string][]byte{"inventory.json": []byte(`{"version":1}`), "winforge/config.json": []byte(`{"a":"b"}`)})
	bad := rewrite(t, src, func(name string, b []byte) []byte {
		if name == "winforge/config.json" {
			return []byte(`{"a":"c"}`)
		}
		return b
	}, nil)
	dir := t.TempDir()
	if _, err := Open(bad, dir); err == nil || !strings.Contains(err.Error(), "winforge/config.json") {
		t.Fatalf("want an error naming the entry, got %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Errorf("a refused copy left files behind: %v", left)
	}
}

func TestOpenRefusesAnEntryThatIsNotInTheSums(t *testing.T) {
	src := makeCopy(t, map[string][]byte{"inventory.json": []byte(`{"version":1}`)})
	p := rewrite(t, src, nil, map[string]string{"winforge/added.json": "{}"})
	if _, err := Open(p, t.TempDir()); err == nil || !strings.Contains(err.Error(), "added.json") {
		t.Errorf("want an error naming the extra entry, got %v", err)
	}
}

func TestOpenReadsACopyWithoutInventory(t *testing.T) {
	src := makeCopy(t, map[string][]byte{"winforge/config.json": []byte(`{}`)})
	c, err := Open(src, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if c.Inventory != nil {
		t.Error("inventory should be nil")
	}
}

func TestOpenRefusesAnInventoryFromTheFuture(t *testing.T) {
	src := makeCopy(t, map[string][]byte{"inventory.json": []byte(`{"version":99}`)})
	if _, err := Open(src, t.TempDir()); err == nil {
		t.Error("a newer inventory was accepted")
	}
}

func TestOpenRefusesWhatIsNotACopy(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.zip")
	os.WriteFile(p, []byte("not a zip"), 0o644)
	if _, err := Open(p, t.TempDir()); err == nil {
		t.Error("garbage was accepted")
	}
	if _, err := Open(filepath.Join(t.TempDir(), "missing.zip"), t.TempDir()); err == nil {
		t.Error("a missing file was accepted")
	}
}

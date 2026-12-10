package settings_test

import (
	"archive/zip"
	"bytes"
	"maps"
	"testing"

	"github.com/Sebas1705/WinForge/internal/settings"
)

func TestExtraEntriesAreSummedAndReadBack(t *testing.T) {
	extra := map[string][]byte{
		"inventory.json":              []byte(`{"version":1}`),
		"recipes/local-año.yml":       []byte("id: local-año\n"),
		"winforge/config.json":        []byte(`{}`),
		"winforge/profiles/Mi PC.yml": []byte("name: Mi PC\n"),
	}
	var buf bytes.Buffer
	m, err := settings.Create(&buf, settings.Options{Extra: extra})
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasInventory || len(m.Sums) != len(extra) {
		t.Fatalf("manifest: %+v", m)
	}
	ra := bytes.NewReader(buf.Bytes())
	in, err := settings.Verify(ra, ra.Size())
	if err != nil || !in.OK() {
		t.Fatalf("verify: %+v %v", in, err)
	}
	got, err := settings.Extra(ra, ra.Size())
	if err != nil {
		t.Fatal(err)
	}
	if !maps.EqualFunc(got, extra, bytes.Equal) {
		t.Fatalf("got %q", got)
	}
}

func TestExtraRefusesOtherNames(t *testing.T) {
	for _, name := range []string{
		"../x", "manifest.json", "profile.json", "vscode/x", "folders/1/x",
		"recipes/a/b.yml", "recipes/..yml/..", "recipes/x.txt", "recipes/.yml",
		"winforge/", "winforge/../x", "winforge/a//b", `winforge/a\b`, "winforge/c:/x", "/winforge/x",
	} {
		var buf bytes.Buffer
		if _, err := settings.Create(&buf, settings.Options{Extra: map[string][]byte{name: []byte("x")}}); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
}

func TestAnExtraEntryCountsAsContent(t *testing.T) {
	var buf bytes.Buffer
	if _, err := settings.Create(&buf, settings.Options{Extra: map[string][]byte{"winforge/widgets.json": []byte("{}")}}); err != nil {
		t.Fatal(err)
	}
}

// An edited archive must not hand a tampered entry to the restore.
func TestExtraRefusesAnEntryThatDoesNotMatchItsSum(t *testing.T) {
	var buf bytes.Buffer
	if _, err := settings.Create(&buf, settings.Options{Extra: map[string][]byte{"inventory.json": []byte("{}")}}); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var edited bytes.Buffer
	zw := zip.NewWriter(&edited)
	for _, f := range zr.File {
		if f.Name == "inventory.json" {
			w, _ := zw.Create(f.Name)
			_, _ = w.Write([]byte(`{"evil":1}`))
			continue
		}
		if err := zw.Copy(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	ra := bytes.NewReader(edited.Bytes())
	if got, err := settings.Extra(ra, ra.Size()); err == nil {
		t.Fatalf("accepted: %q", got)
	}
}

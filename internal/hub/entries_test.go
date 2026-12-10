package hub

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEntriesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub", "apps.json")
	id := `lnk:%programfiles%\écho tools\écho.exe|"café file"`
	want := File{
		Version: 1,
		Groups:  []string{"Création ™", "Édition"},
		Entries: map[string]Entry{
			id: {Name: `Écho "Studio" ™`, Group: "Création ™", Hidden: true},
		},
	}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Load = %#v, %v; want %#v", got, err, want)
	}
}

func TestLoadMissingEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub", "apps.json")
	got, err := Load(path)
	if err != nil || len(got.Entries) != 0 || len(got.Groups) != 0 {
		t.Fatalf("Load = %#v, %v; want empty entries and groups", got, err)
	}
}

func TestSaveRefusesDamagedEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "apps.json")
	damaged := `{"version":1,"entries":`
	if err := os.WriteFile(path, []byte(damaged), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted a damaged file")
	}
	if err := Save(path, File{}); err == nil {
		t.Fatal("Save accepted a damaged file")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != damaged {
		t.Fatalf("ReadFile = %q, %v; want %q", got, err, damaged)
	}
}

func TestSavePreservesUnknownEntryIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "apps.json")
	id := "future-source:paper-comet"
	entry := Entry{Name: "Paper Comet", Group: "Games", Hidden: true}
	if err := Save(path, File{Entries: map[string]Entry{id: entry}}); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Groups = []string{"Games"}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || !reflect.DeepEqual(got, f) || got.Entries[id] != entry {
		t.Fatalf("Load = %#v, %v; want %#v with entry %#v", got, err, f, entry)
	}
}

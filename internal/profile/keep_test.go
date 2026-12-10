package profile_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Sebas1705/WinForge/catalogdata"
	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/profile"
)

func writeStored(t *testing.T, path, doc string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
}

func storedFile(t *testing.T, s *profile.Store, id string) catalog.Profile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.Dir, id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	// A catalog that knows every id of these tests, so nothing is dropped on the way back.
	cat := &catalog.Catalog{Apps: map[string]*catalog.App{}, Recipes: map[string]*catalog.Recipe{}, Profiles: map[string]*catalog.Profile{}}
	for _, a := range []string{"git", "vscode", "from-a-newer-catalog"} {
		cat.Apps[a] = &catalog.App{}
	}
	for _, r := range []string{"signin-fast-startup", "local-mine", "local-other"} {
		cat.Recipes[r] = &catalog.Recipe{}
	}
	imp, err := profile.Import(b, cat)
	if err != nil {
		t.Fatal(err)
	}
	return imp.Profile
}

const synced = `{"winforge":1,"profile":{"id":"mine","name":"Mine","kind":"custom",
"apps":[{"id":"git"},{"id":"from-a-newer-catalog","version":"1.2.3"}],
"recipes":["signin-fast-startup","local-mine"]}}`

func TestSaveKeepingKeepsWhatThisPCDoesNotKnow(t *testing.T) {
	cat, err := catalog.Load(catalogdata.FS)
	if err != nil {
		t.Fatal(err)
	}
	s := &profile.Store{Dir: t.TempDir()}
	writeStored(t, filepath.Join(s.Dir, "mine.json"), synced)
	list, err := s.List(cat)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	p := list[0]
	p.Apps = append(p.Apps, catalog.ProfileApp{ID: "vscode"})
	p.Recipes = nil // the person removed the recipe they could see
	// Saving twice must not duplicate what is kept.
	for range 2 {
		if err := s.SaveKeeping(p, cat); err != nil {
			t.Fatal(err)
		}
	}
	got := storedFile(t, s, "mine")
	wantApps := []catalog.ProfileApp{{ID: "from-a-newer-catalog", Version: "1.2.3"}, {ID: "git"}, {ID: "vscode"}} // saved sorted by id
	if !reflect.DeepEqual(got.Apps, wantApps) {
		t.Errorf("apps = %+v, want %+v", got.Apps, wantApps)
	}
	if !reflect.DeepEqual(got.Recipes, []string{"local-mine"}) {
		t.Errorf("recipes = %v, want only the unknown one kept", got.Recipes)
	}
}

// With a sync client's conflicted copy, what is kept comes from the file List shows: the newest.
func TestSaveKeepingReadsTheNewestCopy(t *testing.T) {
	cat, err := catalog.Load(catalogdata.FS)
	if err != nil {
		t.Fatal(err)
	}
	s := &profile.Store{Dir: t.TempDir()}
	old := filepath.Join(s.Dir, "mine.json")
	writeStored(t, old, synced)
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	writeStored(t, filepath.Join(s.Dir, "mine (conflict).json"),
		`{"winforge":1,"profile":{"id":"mine","name":"Mine","apps":[{"id":"git"}],"recipes":["local-other"]}}`)
	if err := s.SaveKeeping(catalog.Profile{ID: "mine", Name: "Mine", Apps: []catalog.ProfileApp{{ID: "git"}}}, cat); err != nil {
		t.Fatal(err)
	}
	if got := storedFile(t, s, "mine"); !reflect.DeepEqual(got.Recipes, []string{"local-other"}) {
		t.Errorf("recipes = %v, want those of the newest copy", got.Recipes)
	}
}

func TestSaveKeepingNewProfileAndDamagedFile(t *testing.T) {
	cat, err := catalog.Load(catalogdata.FS)
	if err != nil {
		t.Fatal(err)
	}
	s := &profile.Store{Dir: filepath.Join(t.TempDir(), "not-yet")}
	p := catalog.Profile{ID: "mine", Name: "Mine", Apps: []catalog.ProfileApp{{ID: "git"}}}
	if err := s.SaveKeeping(p, cat); err != nil {
		t.Fatal(err)
	}
	writeStored(t, filepath.Join(s.Dir, "mine.json"), "not json")
	if err := s.SaveKeeping(p, cat); err != nil {
		t.Fatalf("a damaged file is replaced as before: %v", err)
	}
}

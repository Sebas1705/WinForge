package hub_test

import (
	"reflect"
	"testing"

	"github.com/Sebas1705/WinForge/internal/hub"
)

func TestImportNumberedFolders(t *testing.T) {
	kept := hub.Entry{Name: "Brújula™", Group: "Observatory", Hidden: true}
	f := hub.File{
		Version: 1,
		Groups:  []string{"Observatory"},
		Entries: map[string]hub.Entry{"compass": kept, "remote": {Name: "Paper Comet"}},
	}
	folders := []hub.Folder{
		{Name: "9 Observatorio", IDs: []string{"lens", "shared"}},
		{Name: "Sketches", IDs: []string{"sketch"}},
		{Name: "0 Zero", IDs: []string{"zero"}},
		{Name: "10 Double Digit", IDs: []string{"double"}},
		{Name: "1", IDs: []string{"number"}},
		{Name: "3 ", IDs: []string{"empty"}},
		{Name: `2 Taller "Órbita"`, IDs: []string{"compass", "canvas", "shared"}},
		{Name: "4 Observatory", IDs: []string{"chart"}},
	}
	want := hub.File{
		Version: 1,
		Groups:  []string{"Observatory", `Taller "Órbita"`, "Observatorio"},
		Entries: map[string]hub.Entry{
			"compass": kept,
			"remote":  {Name: "Paper Comet"},
			"canvas":  {Group: `Taller "Órbita"`},
			"shared":  {Group: `Taller "Órbita"`},
			"chart":   {Group: "Observatory"},
			"lens":    {Group: "Observatorio"},
		},
	}
	if got := hub.Import(folders, f); !reflect.DeepEqual(got, want) {
		t.Fatalf("Import() = %#v, want %#v", got, want)
	}
	if len(f.Entries) != 2 || len(f.Groups) != 1 {
		t.Fatalf("Import() changed the original file: %#v", f)
	}
	if got := hub.Import(folders, hub.File{}).Entries["canvas"]; got.Group != `Taller "Órbita"` {
		t.Fatalf("Import() into an empty file assigned canvas to %q", got.Group)
	}
}

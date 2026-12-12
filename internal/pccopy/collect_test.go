package pccopy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func writeFixture(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// onlyWinget answers "winget export" by writing the document where -o points,
// as the real tool does, and reports every other program as missing.
func onlyWinget(t *testing.T, document string, exit error) func(context.Context, string, ...string) ([]byte, error) {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "winget" {
			return nil, exec.ErrNotFound
		}
		i := slices.Index(args, "-o")
		if i < 0 || i+1 >= len(args) {
			t.Fatalf("winget export needs -o <file>: %v", args)
		}
		if document != "" {
			if err := os.WriteFile(args[i+1], []byte(document), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return nil, exit
	}
}

func gapSources(gaps []Gap) []string {
	var out []string
	for _, g := range gaps {
		out = append(out, g.Source)
	}
	return out
}

const wingetDocument = `{"Sources":[
{"SourceDetails":{"Name":"winget"},"Packages":[
 {"PackageIdentifier":"Example.Catalog","Version":"1.0"},
 {"PackageIdentifier":"Microsoft.VCLibs.140","Version":"14.0"},
 {"PackageIdentifier":"Microsoft.WindowsAppRuntime.1.8","Version":"8.0"},
 {"PackageIdentifier":"Microsoft.DotNet.Native.Runtime.2","Version":"2.2"},
 {"PackageIdentifier":"Example.Tool","Version":"1.0"}]},
{"SourceDetails":{"Name":"msstore"},"Packages":[
 {"PackageIdentifier":"Demo.StoreApp","Version":"2.0"}]}]}`

func TestPackagesOutsideTheCatalogKeepTheirSource(t *testing.T) {
	inv := Collect(context.Background(), Sources{Run: onlyWinget(t, wingetDocument, nil)},
		func(id string) bool { return id == "example.catalog" })
	want := []Package{{ID: "Demo.StoreApp", Source: "msstore", Version: "2.0"}, {ID: "Example.Tool", Source: "winget", Version: "1.0"}}
	if !reflect.DeepEqual(inv.Packages, want) {
		t.Errorf("packages = %+v, want %+v", inv.Packages, want)
	}
	if inv.Version != InventoryVersion {
		t.Errorf("version = %d", inv.Version)
	}
	if slices.Contains(gapSources(inv.Gaps), "winget") {
		t.Errorf("unexpected winget gap: %+v", inv.Gaps)
	}
}

func TestAPartialWingetExportIsReportedAsPartial(t *testing.T) {
	run := onlyWinget(t, wingetDocument, errors.New("exit status 1"))
	inv := Collect(context.Background(), Sources{Run: run}, nil)
	if len(inv.Packages) != 3 {
		t.Errorf("packages = %+v", inv.Packages)
	}
	if !slices.Contains(gapSources(inv.Gaps), "winget") {
		t.Errorf("no winget gap: %+v", inv.Gaps)
	}
}

func TestSteamGamesComeFromEveryLibrary(t *testing.T) {
	root := t.TempDir()
	other := filepath.Join(t.TempDir(), "Bibliothèque de jeux")
	writeFixture(t, root, "steamapps/libraryfolders.vdf",
		fmt.Sprintf(`"libraryfolders" { "0" { "path" %q } "1" { "path" %q } }`, root, other))
	writeFixture(t, root, "steamapps/appmanifest_20.acf", `"AppState" { "appid" "20" "name" "Étoile du Nord" }`)
	writeFixture(t, other, "steamapps/appmanifest_10.acf", `"AppState" { "appid" "10" "name" "An Ocean of Stars" }`)

	inv := Collect(context.Background(), Sources{SteamDirs: []string{root}}, nil)
	want := []Game{{Store: "steam", ID: "10", Name: "An Ocean of Stars"}, {Store: "steam", ID: "20", Name: "Étoile du Nord"}}
	if !reflect.DeepEqual(inv.Games, want) {
		t.Errorf("games = %+v, want %+v", inv.Games, want)
	}
	if len(inv.Gaps) != 0 {
		t.Errorf("gaps = %+v", inv.Gaps)
	}
}

func TestCaptureKeepsTheRegistryTypeAndSecretsLoseTheirValue(t *testing.T) {
	env := func() (map[string]EnvValue, error) {
		return map[string]EnvValue{"Path": {Value: "A folder"}, "API_TOKEN": {Value: "example"}, "Home": {Value: "%USERPROFILE%\\x", Expand: true}}, nil
	}
	inv := Collect(context.Background(), Sources{Env: env}, nil)
	want := []Variable{{Name: "API_TOKEN", Secret: true}, {Name: "Home", Value: "%USERPROFILE%\\x", Expand: true}, {Name: "Path", Value: "A folder"}}
	if !reflect.DeepEqual(inv.Env, want) {
		t.Errorf("env = %+v, want %+v", inv.Env, want)
	}
}

func TestEnabledFeaturesOnly(t *testing.T) {
	features := func() (map[string]int, error) {
		return map[string]int{"VirtualMachinePlatform": 1, "TelnetClient": 2, "Containers": 1, "Gone": 3}, nil
	}
	inv := Collect(context.Background(), Sources{Features: features}, nil)
	want := []string{"Containers", "VirtualMachinePlatform"}
	if !reflect.DeepEqual(inv.Features, want) {
		t.Errorf("features = %v, want %v", inv.Features, want)
	}
}

func TestAFailingSourceBecomesAGap(t *testing.T) {
	broken := errors.New("access denied")
	s := Sources{
		Env:      func() (map[string]EnvValue, error) { return nil, broken },
		Programs: func() ([]string, error) { return nil, broken },
		Features: func() (map[string]int, error) { return nil, broken },
		Run:      onlyWinget(t, "", broken),
	}
	got := gapSources(Collect(context.Background(), s, nil).Gaps)
	for _, source := range []string{"env", "programs", "features", "winget", "npm", "ollama"} {
		if !slices.Contains(got, source) {
			t.Errorf("no %q gap in %v", source, got)
		}
	}
}

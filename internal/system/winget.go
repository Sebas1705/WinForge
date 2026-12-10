package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// exportFile is the subset of `winget export` output WinForge reads.
type exportFile struct {
	Sources []struct {
		SourceDetails struct {
			Name string `json:"Name"`
		} `json:"SourceDetails"`
		Packages []struct {
			PackageIdentifier string `json:"PackageIdentifier"`
			Version           string `json:"Version"`
		} `json:"Packages"`
	} `json:"Sources"`
}

// ExportedPackage is one package of a `winget export`, with the source it came from.
type ExportedPackage struct{ ID, Source, Version string }

// ParseWingetPackages lists the packages of `winget export --include-versions`
// JSON, with the identifier as winget writes it.
func ParseWingetPackages(b []byte) ([]ExportedPackage, error) {
	var f exportFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("parse winget export: %w", err)
	}
	var out []ExportedPackage
	for _, s := range f.Sources {
		for _, p := range s.Packages {
			out = append(out, ExportedPackage{ID: p.PackageIdentifier, Source: s.SourceDetails.Name, Version: p.Version})
		}
	}
	return out, nil
}

// ParseWingetExport turns `winget export --include-versions` JSON into a map
// of lower-cased PackageIdentifier to version.
func ParseWingetExport(b []byte) (map[string]string, error) {
	packages, err := ParseWingetPackages(b)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, p := range packages {
		out[strings.ToLower(p.ID)] = p.Version
	}
	return out, nil
}

// ErrNoWinget is returned when winget.exe is not on PATH.
var ErrNoWinget = errors.New("winget is not available; install App Installer from the Microsoft Store")

// WingetInventory asks winget what it knows is installed. The JSON export is
// used instead of scraping `winget list` because that table is localized and
// truncates columns.
func WingetInventory(ctx context.Context) (map[string]string, error) {
	if _, err := exec.LookPath("winget"); err != nil {
		return nil, ErrNoWinget
	}
	tmp, err := os.CreateTemp("", "winforge-export-*.json")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	cmd := exec.CommandContext(ctx, "winget", "export", "-o", tmp.Name(),
		"--include-versions", "--accept-source-agreements", "--disable-interactivity")
	hideWindow(cmd)
	// winget export exits non-zero when some installed packages have no
	// source; the file is still written, so only a missing file is an error.
	_ = cmd.Run()
	b, err := os.ReadFile(tmp.Name())
	if err != nil || len(b) == 0 {
		return nil, fmt.Errorf("winget export produced no output: %v", err)
	}
	return ParseWingetExport(b)
}

// Snapshot takes a full inventory of the machine. Winget being unavailable is
// not fatal: registry, PATH and file detection still work.
func Snapshot(ctx context.Context) (Inventory, error) { return SnapshotWith(ctx, nil) }

// SnapshotWith is Snapshot that reports its stages ("registry", "winget") as
// they start, for progress display.
func SnapshotWith(ctx context.Context, onStep func(step string)) (Inventory, error) {
	step := func(s string) {
		if onStep != nil {
			onStep(s)
		}
	}
	step("registry")
	inv := Inventory{LookPath: LookPath, Exists: Exists, DisplayNames: RegistryDisplayNames()}
	step("winget")
	w, err := WingetInventory(ctx)
	if err != nil {
		inv.Winget = map[string]string{}
		return inv, err
	}
	inv.Winget = w
	return inv, nil
}

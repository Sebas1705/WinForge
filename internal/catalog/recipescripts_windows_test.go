//go:build windows

package catalog_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/catalogdata"
	"github.com/Sebas1705/WinForge/internal/catalog"
)

// Every script of every recipe is parsed, never run: ParseFile builds the syntax tree and reports
// errors without executing a line, so a typo in a recipe fails here and not on somebody's PC.
func TestEveryRecipeScriptParses(t *testing.T) {
	ps, err := exec.LookPath("powershell.exe")
	if err != nil {
		t.Skip("no Windows PowerShell")
	}
	cat, err := catalog.Load(catalogdata.FS)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var ids []string
	for id := range cat.Recipes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		r := cat.Recipes[id]
		for kind, body := range map[string]string{"check": r.Check, "run": r.PowerShell} {
			if strings.TrimSpace(body) == "" {
				continue
			}
			// A BOM keeps Windows PowerShell 5 from reading the script as ANSI.
			if err := os.WriteFile(filepath.Join(dir, id+"."+kind+".ps1"), append([]byte("\xef\xbb\xbf"), body...), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", `
$bad = 0
Get-ChildItem -LiteralPath $env:WF_DIR -Filter *.ps1 | ForEach-Object {
  $e = $null; $t = $null
  [void][System.Management.Automation.Language.Parser]::ParseFile($_.FullName, [ref]$t, [ref]$e)
  if ($e.Count -gt 0) { $bad++; "$($_.Name): $($e[0].Message)" }
}
if ($bad -gt 0) { exit 1 }`)
	cmd.Env = append(os.Environ(), "WF_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("recipe scripts with syntax errors:\n%s", out)
	}
}

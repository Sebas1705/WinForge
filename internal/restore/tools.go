package restore

import (
	"os"
	"path/filepath"
	"strings"
)

// ToolDirs are the base folders tools are installed under.
type ToolDirs struct {
	ProgramFiles string
	LocalAppData string
	SystemRoot   string // %SystemRoot%
}

// tools maps a tool to its place below one of the base folders. The copy
// is not trusted to say where a program is, and neither is PATH, which may
// have come from the copy.
var tools = map[string]struct {
	base func(ToolDirs) string
	rel  string
}{
	"winget":  {func(d ToolDirs) string { return d.LocalAppData }, `Microsoft\WindowsApps\winget.exe`},
	"git":     {func(d ToolDirs) string { return d.ProgramFiles }, `Git\cmd\git.exe`},
	"node":    {func(d ToolDirs) string { return d.ProgramFiles }, `nodejs\node.exe`},
	"npm-cli": {func(d ToolDirs) string { return d.ProgramFiles }, `nodejs\node_modules\npm\bin\npm-cli.js`},
	"go":      {func(d ToolDirs) string { return d.ProgramFiles }, `Go\bin\go.exe`},
	"dism":    {func(d ToolDirs) string { return d.SystemRoot }, `System32\dism.exe`},
	"ollama":  {func(d ToolDirs) string { return d.LocalAppData }, `Programs\Ollama\ollama.exe`},
	// Editors whose command line installs extensions (see settings.ExtensionCmd).
	"code":          {func(d ToolDirs) string { return d.LocalAppData }, `Programs\Microsoft VS Code\bin\code.cmd`},
	"code-insiders": {func(d ToolDirs) string { return d.LocalAppData }, `Programs\Microsoft VS Code Insiders\bin\code-insiders.cmd`},
	"codium":        {func(d ToolDirs) string { return d.LocalAppData }, `Programs\VSCodium\bin\codium.cmd`},
	"cursor":        {func(d ToolDirs) string { return d.LocalAppData }, `Programs\cursor\resources\app\bin\cursor.cmd`},
}

// Locate returns the path of a tool in its known install folder.
func (d ToolDirs) Locate(tool string) (string, bool) {
	t, ok := tools[tool]
	if !ok {
		return "", false
	}
	base := t.base(d)
	if base == "" {
		return "", false
	}
	p := filepath.Join(base, filepath.FromSlash(filepathSlash(t.rel)))
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return "", false
	}
	return p, true
}

// filepathSlash turns the backslashes of the table into slashes, so the table
// reads like Windows paths while joining works on any OS.
func filepathSlash(s string) string { return strings.ReplaceAll(s, `\`, "/") }

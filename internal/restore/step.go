package restore

import (
	"context"

	"github.com/Sebas1705/WinForge/internal/settings"
)

// Entry is one thing a step can do, shown before anything is written.
type Entry struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
	// Ticked is the default tick; Done says this PC already matches.
	Ticked bool `json:"ticked"`
	Done   bool `json:"done"`
	// Blocked says why it cannot run now ("install git first"); empty when it can.
	Blocked string `json:"blocked,omitempty"`
	// Risk is "" , "code" (it runs, or is read as, code) or "admin".
	Risk string `json:"risk,omitempty"`
	// Body is text to read before approving, such as a script.
	Body string `json:"body,omitempty"`
	// Previous says what this PC holds that the entry would replace, such as the
	// hash of a file with the same name; empty when nothing differs.
	Previous string `json:"previous,omitempty"`
}

// Outcome is what happened to one entry. A Pending outcome says the entry has
// started: if the restore stops before a final outcome, the entry is checked
// again rather than trusted.
type Outcome struct {
	ID       string `json:"id"`
	Status   Status `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Previous string `json:"previous,omitempty"`
}

// Step is one stage of the wizard.
type Step interface {
	// ID is apps, packages, recipes, settings, winforge, env, features, preferences, tools,
	// repos or manual.
	ID() string
	// Preview reads this PC and the copy. It writes nothing.
	Preview(ctx context.Context) ([]Entry, error)
	// Apply does the entries named by ids, reporting every one through progress.
	Apply(ctx context.Context, ids []string, progress func(Outcome)) error
}

// Dirs are the folders a restore writes to, so tests can point them elsewhere.
type Dirs struct {
	Config   string // WinForge's settings folder
	Profiles string // the profiles folder
	Recipes  string // the local recipes folder (and its approvals)
	Roots    settings.Roots
	Tools    ToolDirs
	GoBin    string // where `go install` writes
}

// Env is everything a step needs from the machine.
type Env struct {
	// Run runs a program and returns its standard output. exe is a path
	// found by Find, never a name looked up on PATH.
	Run      func(ctx context.Context, exe string, args ...string) ([]byte, error)
	Find     func(tool string) (string, bool)
	Dirs     Dirs
	Network  func(ctx context.Context) bool
	Elevated func() bool
}

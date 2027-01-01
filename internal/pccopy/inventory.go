// Package pccopy collects what a full copy of a PC needs besides settings: the
// programs, tools and repositories that a restore has to bring back.
//
// Collecting reads only. It never runs recipe code.
package pccopy

// Package is an installed winget package that the catalog does not cover.
type Package struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Version string `json:"version,omitempty"`
}

// Game is an installed game of a store client.
type Game struct {
	Store string `json:"store"`
	ID    string `json:"id"`
	Name  string `json:"name"`
}

// EnvValue is a variable as the registry holds it: Expand is true for REG_EXPAND_SZ,
// which Windows expands (%USERPROFILE%) when a program reads it.
type EnvValue struct {
	Value  string
	Expand bool
}

// Variable is a user environment variable. Value is empty when Secret is set.
type Variable struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
	// Expand says the registry type is REG_EXPAND_SZ.
	Expand bool `json:"expand,omitempty"`
	Secret bool `json:"secret,omitempty"`
}

// GoTool is a program installed with `go install`.
type GoTool struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

// Repo is a git repository and the work in it that exists only on this PC.
type Repo struct {
	Path     string `json:"path"`
	Remote   string `json:"remote,omitempty"`
	Branch   string `json:"branch,omitempty"`
	Dirty    int    `json:"dirty,omitempty"`
	Unpushed int    `json:"unpushed,omitempty"`
	Stashes  int    `json:"stashes,omitempty"`
}

// Gap is something that could not be read, so that a copy never leaves it out
// in silence.
type Gap struct {
	Source string `json:"source"`
	Reason string `json:"reason"`
}

// Inventory is the content of inventory.json in a copy.
type Inventory struct {
	Version  int        `json:"version"`
	Packages []Package  `json:"packages,omitempty"`
	Programs []string   `json:"programs,omitempty"`
	Games    []Game     `json:"games,omitempty"`
	Env      []Variable `json:"env,omitempty"`
	Features []string   `json:"features,omitempty"`
	Npm      []string   `json:"npm,omitempty"`
	Go       []GoTool   `json:"go,omitempty"`
	Ollama   []string   `json:"ollama,omitempty"`
	Repos    []Repo     `json:"repos,omitempty"`
	// Preferences are the values of the fixed list of Windows preferences.
	Preferences []Preference `json:"preferences,omitempty"`
	Gaps        []Gap        `json:"gaps,omitempty"`
}

// InventoryVersion is the version of the inventory this build writes.
const InventoryVersion = 1

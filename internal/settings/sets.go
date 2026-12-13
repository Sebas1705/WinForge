// Package settings backs up and restores the configuration of common apps
// (editors, terminals, git...) so a reinstalled PC feels like the old one. It
// only touches an explicit list of files: nothing outside it is ever read from
// the PC or written to it, and secrets (SSH keys, tokens, saved logins,
// browser profiles) are not on it.
package settings

import (
	"path"
	"sort"
	"strings"
)

// Roots are the folders a Path is relative to. They are resolved per PC, which
// is why a backup made on one account restores on another.
const (
	RootAppData      = "appdata"
	RootLocalAppData = "localappdata"
	RootHome         = "home"
	RootDocuments    = "documents"
)

// Path is a file, or a folder whose files are all included, under a root. A
// segment may be "*" (any one name, for example a versioned folder such as
// JetBrains/IntelliJIdea2025.1).
type Path struct {
	Root string
	Rel  string // forward slashes
	Dir  bool
}

// Set is one app's settings.
type Set struct {
	ID    string
	Paths []Path
	// Extensions, when set, is the command that lists installed editor
	// extensions; they are reinstalled on restore rather than copied.
	Extensions *ExtensionCmd
	// Skip lists file names (path.Match patterns, any folder) that are never collected: state of this PC,
	// the signed-in account, or secrets that could sit inside a folder that is copied whole.
	Skip []string
	// Latest keeps only the newest version of each product among the folders a "*" matches, such as
	// AndroidStudio2026.2 and not the 2026.1 it replaced.
	Latest bool
}

// ExtensionCmd lists and installs editor extensions through the editor's CLI.
type ExtensionCmd struct {
	Exe     string   // "code"
	List    []string // arguments that print one extension id per line
	Install []string // arguments before the id
}

func vscodeLike(id, folder, exe string) Set {
	return Set{ID: id, Paths: []Path{
		{RootAppData, folder + "/User/settings.json", false},
		{RootAppData, folder + "/User/keybindings.json", false},
		{RootAppData, folder + "/User/snippets", true},
	}, Extensions: &ExtensionCmd{Exe: exe, List: []string{"--list-extensions"}, Install: []string{"--install-extension"}}}
}

// Sets is the whole list. Adding an app is adding an entry here; the files
// are never discovered by scanning the PC. Nothing that holds a login (browser
// profiles, chat apps, SSH keys, CLI tokens, kube configs) belongs here.
var Sets = []Set{
	vscodeLike("vscode", "Code", "code"),
	vscodeLike("vscode-insiders", "Code - Insiders", "code-insiders"),
	vscodeLike("vscodium", "VSCodium", "codium"),
	vscodeLike("cursor", "Cursor", "cursor"),
	{ID: "jetbrains", Latest: true, Skip: ideState, Paths: []Path{
		{RootAppData, "JetBrains/*/options", true},
		{RootAppData, "JetBrains/*/keymaps", true},
		{RootAppData, "JetBrains/*/codestyles", true},
		{RootAppData, "JetBrains/*/colors", true},
	}},
	{ID: "androidstudio", Latest: true, Skip: ideState, Paths: []Path{
		{RootAppData, "Google/AndroidStudio*/options", true},
		{RootAppData, "Google/AndroidStudio*/keymaps", true},
		{RootAppData, "Google/AndroidStudio*/codestyles", true},
		{RootAppData, "Google/AndroidStudio*/colors", true},
	}},
	{ID: "sublime", Paths: []Path{{RootAppData, "Sublime Text/Packages/User", true}}},
	{ID: "vim", Paths: []Path{
		{RootHome, ".vimrc", false},
		{RootHome, "_vimrc", false},
		{RootHome, ".ideavimrc", false},
		{RootLocalAppData, "nvim", true},
	}},
	{ID: "git", Paths: []Path{
		{RootHome, ".gitconfig", false},
		{RootHome, ".gitignore_global", false},
		{RootHome, ".config/git/config", false},
		{RootHome, ".config/git/ignore", false},
	}},
	{ID: "githubcli", Paths: []Path{{RootAppData, "GitHub CLI/config.yml", false}}}, // never hosts.yml: it holds the token
	{ID: "terminal", Paths: []Path{
		{RootLocalAppData, "Packages/Microsoft.WindowsTerminal_8wekyb3d8bbwe/LocalState/settings.json", false},
		{RootLocalAppData, "Packages/Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe/LocalState/settings.json", false},
	}},
	{ID: "alacritty", Paths: []Path{
		{RootAppData, "alacritty/alacritty.toml", false},
		{RootAppData, "alacritty/alacritty.yml", false},
	}},
	{ID: "wezterm", Paths: []Path{
		{RootHome, ".wezterm.lua", false},
		{RootHome, ".config/wezterm", true},
	}},
	{ID: "powershell", Paths: []Path{
		{RootDocuments, "PowerShell/Microsoft.PowerShell_profile.ps1", false},
		{RootDocuments, "PowerShell/powershell.config.json", false},
		{RootDocuments, "WindowsPowerShell/Microsoft.PowerShell_profile.ps1", false},
	}},
	{ID: "shell", Paths: []Path{
		{RootHome, ".bashrc", false},
		{RootHome, ".bash_profile", false},
		{RootHome, ".profile", false},
		{RootHome, ".zshrc", false},
		{RootHome, ".config/starship.toml", false},
	}},
	// Only the config file: never keys, never known_hosts.
	{ID: "ssh", Paths: []Path{{RootHome, ".ssh/config", false}}},
	{ID: "docker", Paths: []Path{
		{RootAppData, "Docker/settings.json", false},
		{RootAppData, "Docker/settings-store.json", false},
	}},
	{ID: "wsl", Paths: []Path{{RootHome, ".wslconfig", false}}},
	{ID: "cargo", Paths: []Path{{RootHome, ".cargo/config.toml", false}}},
	{ID: "notepadpp", Paths: []Path{
		{RootAppData, "Notepad++/config.xml", false},
		{RootAppData, "Notepad++/shortcuts.xml", false},
		{RootAppData, "Notepad++/stylers.xml", false},
		{RootAppData, "Notepad++/themes", true},
		{RootAppData, "Notepad++/userDefineLangs", true},
	}},
	{ID: "powertoys", Paths: []Path{
		{RootLocalAppData, "Microsoft/PowerToys/settings.json", false},
		{RootLocalAppData, "Microsoft/PowerToys/*/settings.json", false},
	}},
	{ID: "flowlauncher", Paths: []Path{{RootAppData, "FlowLauncher/Settings/Settings.json", false}}},
	{ID: "altsnap", Paths: []Path{{RootAppData, "AltSnap/AltSnap.ini", false}}},
	{ID: "soundswitch", Paths: []Path{{RootAppData, "SoundSwitch/SoundSwitchConfiguration.json", false}}},
	{ID: "translucenttb", Paths: []Path{{RootLocalAppData, "Packages/28017CharlesMilette.TranslucentTB_v826wp6bftszj/RoamingState/settings.json", false}}},
	{ID: "autohotkey", Paths: []Path{{RootDocuments, "AutoHotkey", true}}},
	{ID: "sharex", Paths: []Path{
		{RootDocuments, "ShareX/ApplicationConfig.json", false},
		{RootDocuments, "ShareX/HotkeysConfig.json", false},
	}},
	{ID: "obs", Paths: []Path{{RootAppData, "obs-studio/basic/scenes", true}}}, // scenes only: profiles hold the stream key
	{ID: "vlc", Paths: []Path{{RootAppData, "vlc/vlcrc", false}}},
	{ID: "mpv", Paths: []Path{{RootAppData, "mpv", true}}},
	{ID: "twinkletray", Paths: []Path{{RootAppData, "twinkle-tray/settings.json", false}}},
	{ID: "everything", Paths: []Path{
		{RootAppData, "Everything/Everything.ini", false},
		{RootAppData, "Everything/Bookmarks.csv", false},
		{RootAppData, "Everything/Filters.csv", false},
	}},
	{ID: "rainmeter", Paths: []Path{
		{RootAppData, "Rainmeter/Rainmeter.ini", false},
		{RootAppData, "Rainmeter/Layouts", true},
		{RootDocuments, "Rainmeter/Skins", true},
	}},
	{ID: "winget", Paths: []Path{
		{RootLocalAppData, "Packages/Microsoft.DesktopAppInstaller_8wekyb3d8bbwe/LocalState/settings.json", false},
	}},
	// The theme a PowerShell profile points oh-my-posh at; without it the restored prompt fails.
	{ID: "ohmyposh", Skip: []string{"*.bak"}, Paths: []Path{{RootHome, ".config/oh-my-posh", true}}},
	// AI coding agents: instructions, settings, skills and memory. Never their logins (.credentials.json,
	// .claude.json, auth.json), history or sessions.
	{ID: "claude", Skip: agentSkip, Paths: []Path{
		{RootHome, ".claude/CLAUDE.md", false},
		{RootHome, ".claude/settings.json", false},
		{RootHome, ".claude/keybindings.json", false},
		{RootHome, ".claude/agents", true},
		{RootHome, ".claude/commands", true},
		{RootHome, ".claude/hooks", true},
		{RootHome, ".claude/skills", true},
		{RootHome, ".claude/projects/*/memory", true},
	}},
	{ID: "codex", Skip: agentSkip, Paths: []Path{
		{RootHome, ".codex/config.toml", false},
		{RootHome, ".codex/local.config.toml", false},
		{RootHome, ".codex/AGENTS.md", false},
		{RootHome, ".codex/skills", true},
	}},
	{ID: "agentskills", Skip: agentSkip, Paths: []Path{
		{RootHome, ".agents/skills", true},
		{RootHome, ".agents/.skill-lock.json", false},
	}},
}

// ideState are files a JetBrains IDE or Android Studio keeps in its options folder that describe this PC
// or the signed-in account, not the person's preferences.
var ideState = []string{
	"recentProjects.xml", "recentSolutions.xml", "trusted-paths.xml", "trustedPaths.xml", "jdk.table.xml", "android.sdk.path.xml",
	"window.state.xml", "other.xml", "actionSummary.xml", "features.usage.statistics.xml", "usage.statistics.xml", "updates.xml",
	"server_notification_store.xml", "DontShowAgainFeedbackService.xml", "ManagedVirtualDeviceCatalog*.xml", "settingsSync.xml",
	"googleLoginApplicationSettings.xml", "github.xml", "gitlab.xml", "security.xml", "proxy.settings.xml",
}

// agentSkip keeps secrets and caches out of the skill and hook folders of AI agents.
var agentSkip = []string{".env", ".env.*", "*.pem", "*.pfx", "*.key", ".credentials.json", "auth.json", "*.pyc", "*.bak"}

// IDs lists every set id, sorted.
func IDs() []string {
	out := make([]string, 0, len(Sets))
	for _, s := range Sets {
		out = append(out, s.ID)
	}
	sort.Strings(out)
	return out
}

func find(id string) *Set {
	for i := range Sets {
		if Sets[i].ID == id {
			return &Sets[i]
		}
	}
	return nil
}

// matches reports whether rel (a concrete relative path, forward slashes) is
// covered by the pattern: a file path equal to it, or any file under a folder
// path. Each "*" stands for exactly one path segment.
func (p Path) matches(rel string) bool {
	pat := strings.Split(p.Rel, "/")
	got := strings.Split(rel, "/")
	if p.Dir {
		if len(got) <= len(pat) {
			return false
		}
	} else if len(got) != len(pat) {
		return false
	}
	for i, seg := range pat {
		if ok, err := path.Match(seg, got[i]); err != nil || !ok {
			return false
		}
	}
	return true
}

// RunsCode says whether a file of a set runs, or is read as, code: a shell or
// PowerShell profile, an editor's init script, a Git configuration (aliases and
// hooks run programs), an SSH configuration (ProxyCommand), a WezTerm Lua
// configuration, an AutoHotkey script, Rainmeter (skins run commands). A
// restore never writes these unless they are picked one by one, after the
// person has read them. Any file whose name says script is treated the same.
func RunsCode(set, rel string) bool {
	switch set {
	case "powershell", "shell", "git", "ssh", "wezterm", "autohotkey", "rainmeter", "vim", "ohmyposh", "claude", "codex", "agentskills":
		return true
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".ps1", ".psm1", ".sh", ".bat", ".cmd", ".vbs", ".ahk", ".lua", ".vim", ".js", ".py":
		return true
	}
	return false
}

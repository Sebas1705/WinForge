package hub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

type Shortcut struct {
	Name, Path, Target, Args, Company string
}

type StoreApp struct {
	Name, AUMID string
}

// ShortcutItems filters shortcuts and identifies them by their target and arguments.
func ShortcutItems(shortcuts []Shortcut, exists func(string) bool, env func(string) string) []Item {
	var items []Item
	for _, shortcut := range shortcuts {
		if strings.TrimSpace(shortcut.Name) == "" || IsNoise(shortcut.Name, shortcut.Target) {
			continue
		}

		item := Item{
			Name:    shortcut.Name,
			Kind:    KindShortcut,
			Target:  shortcut.Target,
			Args:    shortcut.Args,
			Company: shortcut.Company,
		}
		if id, kind := gameShortcut(item.Target); id != "" {
			item.ID, item.Kind = id, kind
		} else {
			if exists != nil && !exists(item.Target) {
				continue
			}
			target := strings.ReplaceAll(item.Target, "\\", "/")
			if strings.EqualFold(path.Base(target), "explorer.exe") {
				uri := strings.Trim(strings.TrimSpace(item.Args), `"`)
				if id, kind := gameShortcut(uri); id != "" {
					items = append(items, Item{ID: id, Name: item.Name, Kind: kind, Target: uri})
					continue
				}
			}
			item.ID = "lnk:" + strings.ToLower(Tokenise(item.Target, env)) + "|" + item.Args
			if strings.EqualFold(path.Ext(target), ".exe") {
				item.Exe = item.Target
			}
		}
		items = append(items, item)
	}
	return Dedupe(items)
}

func StoreItems(apps []StoreApp) []Item {
	var items []Item
	for _, app := range apps {
		if strings.TrimSpace(app.Name) == "" || strings.TrimSpace(app.AUMID) == "" {
			continue
		}
		items = append(items, Item{
			ID:     "app:" + strings.ToLower(app.AUMID),
			Name:   app.Name,
			Kind:   KindStore,
			Target: `shell:AppsFolder\` + app.AUMID,
		})
	}
	return Dedupe(items)
}

// Tokenise replaces the longest matching known folder with its environment token.
func Tokenise(path string, env func(string) string) string {
	path = strings.ReplaceAll(path, "/", "\\")
	if env == nil {
		return path
	}
	var token string
	var prefixLen int
	for _, key := range []string{"LOCALAPPDATA", "APPDATA", "USERPROFILE", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "SystemRoot"} {
		prefix := strings.TrimRight(strings.ReplaceAll(env(key), "/", "\\"), "\\")
		n := len(prefix)
		if n <= prefixLen || n > len(path) || (n < len(path) && path[n] != '\\') {
			continue
		}
		if strings.EqualFold(path[:n], prefix) {
			token, prefixLen = "%"+key+"%", n
		}
	}
	return token + path[prefixLen:]
}

var noiseWords = regexp.MustCompile(`(^|[^\pL\pN])(uninstall(er|[0-9]+)?|unins[0-9]+|desinstalar|read[ -]?me|help|ayuda)([^\pL\pN]|$)`)

func IsNoise(name, target string) bool {
	target = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(target, "\\", "/")))
	switch path.Ext(target) {
	case ".chm", ".hlp", ".url", ".htm", ".html":
		return true
	}
	return target == "" || strings.HasPrefix(target, "http:") || strings.HasPrefix(target, "https:") ||
		strings.HasPrefix(target, "ftp:") || noiseWords.MatchString(strings.ToLower(name)) ||
		noiseWords.MatchString(path.Base(target))
}

func gameShortcut(target string) (string, Kind) {
	u, err := url.Parse(target)
	if err != nil {
		return "", ""
	}
	switch {
	case u.Scheme == "steam" && strings.EqualFold(u.Host, "rungameid"):
		if id := strings.TrimPrefix(u.Path, "/"); steamAppID.MatchString(id) {
			return "steam:" + id, KindSteam
		}
	case u.Scheme == "com.epicgames.launcher" && strings.EqualFold(u.Host, "apps"):
		if id := strings.TrimPrefix(u.EscapedPath(), "/"); id != "" && !strings.Contains(id, "/") {
			return "epic:" + strings.TrimPrefix(u.Path, "/"), KindEpic
		}
	}
	return "", ""
}

func ParseScan(data []byte) ([]Shortcut, []StoreApp, error) {
	var scan struct {
		Shortcuts []Shortcut
		Apps      []StoreApp
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &scan); err != nil {
		return nil, nil, fmt.Errorf("decode Start menu scan: %w", err)
	}
	return scan.Shortcuts, scan.Apps, nil
}

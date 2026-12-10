package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// SteamGames reads the app manifests under each Steam library root.
func SteamGames(libraries []fs.FS) ([]Item, error) {
	var games []Item
	var errs []error
	for i, library := range libraries {
		found, err := readManifests(library, "steamapps", "appmanifest_*.acf", steamGame)
		games = append(games, found...)
		if err != nil {
			errs = append(errs, fmt.Errorf("Steam library %d: %w", i+1, err))
		}
	}
	return games, errors.Join(errs...)
}

// EpicGames reads base game manifests whose installation directory still exists.
func EpicGames(manifests fs.FS, exists func(string) bool) ([]Item, error) {
	return readManifests(manifests, ".", "*.item", func(data []byte) (Item, error) {
		var m struct {
			AppName, DisplayName, InstallLocation, MainGameAppName string

			Incomplete  bool  `json:"bIsIncompleteInstall"`
			DLC         bool  `json:"bIsDLC"`
			Addon       bool  `json:"bIsAddon"`
			Application *bool `json:"bIsApplication"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			return Item{}, err
		}
		if m.AppName == "" || m.DisplayName == "" || m.InstallLocation == "" ||
			m.Incomplete || m.DLC || m.Addon || (m.Application != nil && !*m.Application) ||
			(m.MainGameAppName != "" && m.MainGameAppName != m.AppName) ||
			(exists != nil && !exists(m.InstallLocation)) {
			return Item{}, nil
		}
		return Item{
			ID:     "epic:" + m.AppName,
			Name:   m.DisplayName,
			Kind:   KindEpic,
			Target: "com.epicgames.launcher://apps/" + url.PathEscape(m.AppName) + "?action=launch&silent=true",
		}, nil
	})
}

func readManifests(root fs.FS, dir, pattern string, parse func([]byte) (Item, error)) ([]Item, error) {
	entries, err := fs.ReadDir(root, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var items []Item
	var errs []error
	for _, entry := range entries {
		match, _ := path.Match(pattern, entry.Name())
		if !match || entry.IsDir() {
			continue
		}

		file := path.Join(dir, entry.Name())
		data, err := fs.ReadFile(root, file)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file, err))
			continue
		}
		item, err := parse(data)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file, err))
			continue
		}
		if item.ID != "" {
			items = append(items, item)
		}
	}
	return items, errors.Join(errs...)
}

// Match KeyValues strings, comments and braces. The fallback keeps a stray
// quote visible so an unterminated string cannot disappear from the token stream.
var acfToken = regexp.MustCompile(`//[^\r\n]*|"(\\.|[^"\\])*"|[{}]|[^\s{}"]+|"`)
var steamAppID = regexp.MustCompile(`^[0-9]+$`)
var acfUnescape = strings.NewReplacer(`\"`, `"`, `\\`, `\`)

func steamGame(data []byte) (Item, error) {
	var tokens []string
	for _, token := range acfToken.FindAllString(strings.TrimPrefix(string(data), "\uFEFF"), -1) {
		if !strings.HasPrefix(token, "//") {
			tokens = append(tokens, token)
		}
	}
	if len(tokens) < 3 || !strings.EqualFold(acfString(tokens[0]), "AppState") || tokens[1] != "{" {
		return Item{}, errors.New("invalid Steam AppState")
	}

	var id, name string
	depth := 1
	for i := 2; i < len(tokens); {
		key := tokens[i]
		i++
		if key == "}" {
			depth--
			if depth == 0 {
				if i != len(tokens) || !steamAppID.MatchString(id) || strings.TrimSpace(name) == "" {
					break
				}
				if steamTool(name) {
					return Item{}, nil
				}
				return Item{ID: "steam:" + id, Name: name, Kind: KindSteam, Target: "steam://rungameid/" + id}, nil
			}
			continue
		}
		if key == "{" || key == "\"" || i == len(tokens) || tokens[i] == "}" || tokens[i] == "\"" {
			break
		}
		value := tokens[i]
		i++
		if value == "{" {
			depth++
			continue
		}
		if depth == 1 {
			switch strings.ToLower(acfString(key)) {
			case "appid":
				id = acfString(value)
			case "name":
				name = acfString(value)
			}
		}
	}
	return Item{}, errors.New("invalid Steam app manifest")
}

func acfString(token string) string {
	if len(token) >= 2 && token[0] == '"' {
		return acfUnescape.Replace(token[1 : len(token)-1])
	}
	return token
}

func steamTool(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == "steamworks common redistributables" || name == "proton" ||
		strings.HasPrefix(name, "proton ") || strings.HasPrefix(name, "steam linux runtime") ||
		strings.HasPrefix(name, "steam runtime")
}

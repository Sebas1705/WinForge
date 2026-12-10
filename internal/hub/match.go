package hub

import (
	"os"
	"regexp"
	"strings"

	"github.com/Sebas1705/WinForge/internal/catalog"
)

var detectPathVar = regexp.MustCompile(`%([^%]+)%`)

// Match maps inventory item IDs to their unambiguous catalog IDs.
func Match(items []Item, c *catalog.Catalog) map[string]string {
	matches := make(map[string]string)
	if c == nil {
		return matches
	}
	for _, item := range items {
		exe := Tokenise(item.Exe, nil)
		command := strings.ToLower(exe[strings.LastIndexByte(exe, '\\')+1:])
		name := strings.ToLower(item.Name)
		var candidate string
		for id, app := range c.Apps {
			if !matchesApp(exe, command, name, item.Company, app) {
				continue
			}
			if candidate != "" {
				candidate = ""
				break
			}
			candidate = id
		}
		if candidate != "" {
			matches[item.ID] = candidate
		}
	}
	return matches
}

func matchesApp(exe, command, name, company string, app *catalog.App) bool {
	if app.Publisher != "" && app.Name != "" && strings.EqualFold(company, app.Publisher) &&
		strings.HasPrefix(name, strings.ToLower(app.Name)) {
		return true
	}
	if exe == "" {
		return false
	}
	for _, detectPath := range app.Detect.Paths {
		expanded := detectPathVar.ReplaceAllStringFunc(detectPath, func(token string) string {
			if value := os.Getenv(token[1 : len(token)-1]); value != "" {
				return value
			}
			return token
		})
		if strings.EqualFold(exe, Tokenise(expanded, nil)) {
			return true
		}
	}
	for _, detectCommand := range app.Detect.Commands {
		detectCommand = strings.ToLower(detectCommand)
		if detectCommand != "" && (command == detectCommand || command == detectCommand+".exe") {
			return true
		}
	}
	return false
}

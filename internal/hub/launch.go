package hub

import (
	"path"
	"strings"
)

func launchPath(item Item) string {
	switch item.Kind {
	case KindShortcut:
		if strings.EqualFold(path.Ext(strings.ReplaceAll(item.Link, "\\", "/")), ".lnk") {
			return item.Link
		}
	case KindStore:
		if aumid, ok := strings.CutPrefix(item.Target, `shell:AppsFolder\`); ok && aumid != "" {
			return item.Target
		}
	case KindSteam, KindEpic:
		if id, kind := gameShortcut(item.Target); id == item.ID && kind == item.Kind {
			return item.Target
		}
	}
	return ""
}

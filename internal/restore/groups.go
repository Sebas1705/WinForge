package restore

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Sebas1705/WinForge/internal/settings"
)

const groupPrefix = "group:"

// groupedSets hold hundreds of files, so their folders are offered as a whole: one tick per file would be
// no review at all.
var groupedSets = map[string]bool{"claude": true, "codex": true, "agentskills": true}

// groupOf names the folder entry a file belongs to, or "" when it gets an entry of its own. A file is
// "<root>/<tool folder>/<folder>/...", and everything under <folder> is one entry.
func groupOf(ch settings.Change) string {
	parts := strings.Split(ch.File, "/")
	if !groupedSets[ch.Set] || len(parts) < 4 {
		return ""
	}
	return groupPrefix + ch.Set + "/" + strings.Join(parts[:3], "/")
}

// groupEntry describes a folder: how many of its files differ and what is in it.
func groupEntry(id string, files []settings.Change) Entry {
	states := map[string]int{}
	var names []string
	for _, ch := range files {
		states[ch.State]++
		names = append(names, strings.Split(ch.File, "/")[3])
	}
	slices.Sort(names)
	folder := strings.Split(files[0].File, "/")
	e := Entry{
		ID:     id,
		Title:  fmt.Sprintf("%s: %s/%s (%d files)", files[0].Set, folder[1], folder[2], len(files)),
		Detail: fmt.Sprintf("%d new, %d changed, %d same, runs as code: %s", states["new"], states["changed"], states["same"], strings.Join(slices.Compact(names), ", ")),
		Done:   states["same"] == len(files),
		Risk:   "code",
	}
	return e
}

// applyGroup writes the files of one folder entry that differ from this PC.
func (s *SettingsStep) applyGroup(r io.ReaderAt, size int64, id string) Outcome {
	changes, err := settings.Diff(r, size, s.setIDs(), s.e.Dirs.Roots)
	if err != nil {
		return Outcome{ID: id, Status: Failed, Detail: err.Error()}
	}
	sel := settings.Selection{Files: map[string]bool{}}
	found := false
	for _, ch := range changes {
		if groupOf(ch) == id {
			found = true
			if ch.State != "same" {
				sel.Files[ch.Set+"/"+ch.File] = true
			}
		}
	}
	if !found {
		return Outcome{ID: id, Status: Failed, Detail: "not in the copy"}
	}
	res, err := settings.RestoreSelected(r, size, sel, s.e.Dirs.Roots, nil)
	switch {
	case err != nil:
		return Outcome{ID: id, Status: Failed, Detail: err.Error()}
	case len(res.Skipped) > 0:
		return Outcome{ID: id, Status: Failed, Detail: fmt.Sprintf("%d files skipped, %d written", len(res.Skipped), res.Restored)}
	}
	return Outcome{ID: id, Status: Done, Detail: fmt.Sprintf("%d written, %d replaced and kept as %s", res.Restored, res.BackedUp, settings.BackupSuffix)}
}

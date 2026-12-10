package widgets

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Volume is a drive with its space in bytes.
type Volume struct {
	Name  string // "C:"
	Label string
	Total uint64
	Free  uint64
}

// Sources is what the cards read from the PC. Tests replace it.
type Sources struct {
	Volumes func() ([]Volume, error)
	Git     func(ctx context.Context, dir string, args ...string) (string, error)
	Now     func() time.Time
}

var words = map[string]map[string]string{
	"en": {"disks": "Storage", "projects": "Projects", "free": "%s free of %s", "used": "%d%% used",
		"missing": "not found", "clean": "clean", "changed": "%d changed", "summary": "%d repositories · %d with changes",
		"noFolders": "Choose folders in WinForge", "noGit": "git is not available", "error": "ERROR", "gone": "Folder not found: %s"},
	"es": {"disks": "Almacenamiento", "projects": "Proyectos", "free": "%s libres de %s", "used": "%d%% usado",
		"missing": "no encontrado", "clean": "limpio", "changed": "%d cambios", "summary": "%d repositorios · %d con cambios",
		"noFolders": "Elige carpetas en WinForge", "noGit": "git no está disponible", "error": "ERROR", "gone": "No existe la carpeta: %s"},
}

func word(lang, key string) string {
	if w, ok := words[lang]; ok {
		return w[key]
	}
	return words["en"][key]
}

// Title is a card's own title.
func Title(id, lang string) string { return word(lang, id) }

// Collect gathers what the card id shows. A problem is reported on the card itself.
func (s Sources) Collect(ctx context.Context, id string, card Card, lang string) View {
	var view View
	var err error
	switch id {
	case "disks":
		view, err = s.disks(card, lang)
	case "projects":
		view, err = s.projects(ctx, card, lang)
	}
	view.Title = Title(id, lang)
	if err != nil {
		view.Status, view.Summary = word(lang, "error"), err.Error()
		return view
	}
	view.Status = s.Now().Format("15:04")
	return view
}

func size(b uint64) string {
	const gb, tb = 1 << 30, 1 << 40
	if b >= tb {
		return fmt.Sprintf("%.2f TB", float64(b)/tb)
	}
	return fmt.Sprintf("%.1f GB", float64(b)/gb)
}

func (s Sources) disks(card Card, lang string) (View, error) {
	var view View
	all, err := s.Volumes()
	if err != nil {
		return view, err
	}
	seen := map[string]bool{}
	for _, v := range all {
		if len(card.Drives) > 0 && !slices.ContainsFunc(card.Drives, func(d string) bool { return strings.EqualFold(d, v.Name) }) {
			continue
		}
		seen[strings.ToUpper(v.Name)] = true
		if v.Total == 0 {
			continue
		}
		used := int((float64(v.Total-v.Free)/float64(v.Total))*100 + 0.5)
		color := "#4ade80"
		if used >= card.CriticalAt {
			color = "#f87171"
		} else if used >= card.WarnAt {
			color = "#fbbf24"
		}
		view.Items = append(view.Items, Item{
			Title: strings.TrimSpace(v.Name + "  " + v.Label), Right: fmt.Sprintf(word(lang, "used"), used),
			Detail: fmt.Sprintf(word(lang, "free"), size(v.Free), size(v.Total)), Color: color, Open: v.Name + `\`,
		})
	}
	for _, d := range card.Drives {
		if !seen[strings.ToUpper(d)] {
			view.Items = append(view.Items, Item{Title: d, Right: word(lang, "missing"), Color: "#f87171"})
		}
	}
	return view, nil
}

const maxRepositories = 200

// repositories finds git working trees in folder, its children and its grandchildren.
func repositories(folder string, depth int, found *[]string) {
	if len(*found) >= maxRepositories {
		return
	}
	if _, err := os.Stat(filepath.Join(folder, ".git")); err == nil {
		if !slices.Contains(*found, folder) {
			*found = append(*found, folder)
		}
		return
	}
	if depth == 0 {
		return
	}
	entries, _ := os.ReadDir(folder)
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" {
			repositories(filepath.Join(folder, e.Name()), depth-1, found)
		}
	}
}

func activity(repo string) time.Time {
	for _, p := range []string{filepath.Join(repo, ".git", "logs", "HEAD"), filepath.Join(repo, ".git")} {
		if info, err := os.Stat(p); err == nil {
			return info.ModTime()
		}
	}
	return time.Time{}
}

func (s Sources) projects(ctx context.Context, card Card, lang string) (View, error) {
	var view View
	if len(card.Folders) == 0 {
		view.Summary = word(lang, "noFolders")
		return view, nil
	}
	var repos []string
	var gone string
	for _, folder := range card.Folders {
		if info, err := os.Stat(folder); err != nil || !info.IsDir() {
			gone = fmt.Sprintf(word(lang, "gone"), folder)
			continue
		}
		repositories(folder, 2, &repos)
	}
	slices.SortStableFunc(repos, func(a, b string) int { return activity(b).Compare(activity(a)) })

	changed := 0
	for _, repo := range repos {
		status, err := s.Git(ctx, repo, "status", "--porcelain")
		if errors.Is(err, ErrNoGit) {
			return view, errors.New(word(lang, "noGit"))
		}
		if err != nil {
			continue // a broken repository does not hide the others
		}
		count := len(strings.Fields(strings.ReplaceAll(strings.TrimSpace(status), " ", "_")))
		if count > 0 {
			changed++
		} else if card.OnlyChanged {
			continue
		}
		if len(view.Items) >= maxList {
			continue
		}
		branch, _ := s.Git(ctx, repo, "rev-parse", "--abbrev-ref", "HEAD")
		item := Item{Title: filepath.Base(repo), Detail: strings.TrimSpace(branch), Right: word(lang, "clean"), Color: "#4ade80", Open: repo}
		if count > 0 {
			item.Right, item.Color = fmt.Sprintf(word(lang, "changed"), count), "#fbbf24"
		}
		view.Items = append(view.Items, item)
	}
	view.Summary = fmt.Sprintf(word(lang, "summary"), len(repos), changed)
	if gone != "" {
		view.Summary = gone
	}
	return view, nil
}

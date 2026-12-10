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
	// Run executes an installed tool (gh, docker) and returns what it printed.
	Run func(ctx context.Context, tool string, args ...string) (string, error)
	// Get reads a local web address.
	Get       func(ctx context.Context, url string) ([]byte, error)
	ClaudeDir string // where Claude Code keeps its sessions
	Host      func() string
}

var words = map[string]map[string]string{
	"en": {"nothingToReview": "Nothing to review", "noRequests": "No review requests open", "oneChange": "1 change", "dirty": "%d dirty", "repos": "%d repos", "allOnline": "ALL ONLINE", "someOffline": "%d OFFLINE", "waitingHead": "%d WAITING", "upToDate": "ALL CLEAR", "running": "RUNNING", "idle": "IDLE", "active": "ACTIVE", "offline": "OFFLINE", "now": "active now", "today": "Sessions today", "week": "Sessions, last 7 days", "localOnly": "Local session files only.", "images": "Images (%d)", "volumes": "Volumes", "cache": "Build cache", "network": "NETWORK", "ramOf": "GB used of %d GB", "github": "GitHub", "reviews": "To review", "docker": "Docker", "ai": "AI", "monitor": "System",
		"noTool": "%s is not installed", "toolFailed": "%s did not answer", "openPRs": "%d open pull requests", "waiting": "%d waiting for review",
		"containers": "%d containers running", "reclaimable": "%s reclaimable", "claude": "Claude Code: %d today · %d this week", "noSensors": "LibreHardwareMonitor's web server is off",
		"runners": "%d/%d online · %d busy", "disks": "Storage", "projects": "Projects", "free": "%s free of %s", "used": "%d%% used",
		"missing": "not found", "clean": "clean", "changed": "%d changed", "summary": "%d repositories · %d with changes",
		"noFolders": "Choose folders in WinForge", "noGit": "git is not available", "error": "ERROR", "gone": "Folder not found: %s"},
	"es": {"nothingToReview": "Nada que revisar", "noRequests": "No hay revisiones pendientes", "oneChange": "1 cambio", "dirty": "%d con cambios", "repos": "%d repos", "allOnline": "TODOS EN LÍNEA", "someOffline": "%d CAÍDOS", "waitingHead": "%d ESPERAN", "upToDate": "AL DÍA", "running": "ACTIVO", "idle": "EN REPOSO", "active": "ACTIVO", "offline": "APAGADO", "now": "activo ahora", "today": "Sesiones hoy", "week": "Sesiones, últimos 7 días", "localOnly": "Solo archivos de sesión locales.", "images": "Imágenes (%d)", "volumes": "Volúmenes", "cache": "Caché de compilación", "network": "RED", "ramOf": "GB usados de %d GB", "github": "GitHub", "reviews": "Por revisar", "docker": "Docker", "ai": "IA", "monitor": "Sistema",
		"noTool": "%s no está instalado", "toolFailed": "%s no respondió", "openPRs": "%d pull requests abiertos", "waiting": "%d esperando revisión",
		"containers": "%d contenedores en marcha", "reclaimable": "%s recuperables", "claude": "Claude Code: %d hoy · %d esta semana", "noSensors": "El servidor web de LibreHardwareMonitor está apagado",
		"runners": "%d/%d conectados · %d ocupados", "disks": "Almacenamiento", "projects": "Proyectos", "free": "%s libres de %s", "used": "%d%% usado",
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
func Title(id, lang string) string {
	if id == "runners" {
		return "CI runners"
	}
	return word(lang, id)
}

// Collect gathers what the card id shows. A problem is reported on the card itself.
func (s Sources) Collect(ctx context.Context, id string, card Card, lang string) View {
	var view View
	var err error
	switch id {
	case "disks":
		view, err = s.disks(card, lang)
	case "projects":
		view, err = s.projects(ctx, card, lang)
	case "github":
		view, err = s.github(ctx, card, lang)
	case "reviews":
		view, err = s.reviews(ctx, card, lang)
	case "runners":
		view, err = s.runners(ctx, card, lang)
	case "docker":
		view, err = s.docker(ctx, card, lang)
	case "ai":
		view, err = s.ai(ctx, card, lang)
	case "monitor":
		view, err = s.monitor(ctx, lang)
	}
	view.ID, view.Lang, view.Title = id, lang, Title(id, lang)
	if err != nil {
		view.Status, view.Error = word(lang, "error"), err.Error()
		return view
	}
	if view.Status == "" {
		view.Status = s.Now().Format("15:04")
	}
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
			Detail: fmt.Sprintf(word(lang, "free"), size(v.Free), size(v.Total)), Color: color, Open: v.Name + `\`, Percent: used,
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

// status is "git status" without the programs a repository's own configuration can ask it to run:
// its content filters are blanked, and nothing is run inside submodules.
func (s Sources) status(ctx context.Context, repo string) (string, error) {
	// Fails when there is no such setting, which is the usual case.
	own, err := s.Git(ctx, repo, "config", "--local", "--includes", "--name-only", "--get-regexp", `^filter\..*\.(clean|process)$`)
	if errors.Is(err, ErrNoGit) {
		return "", err
	}
	var args []string
	for _, key := range strings.Split(own, "\n") {
		key = strings.TrimSpace(key)
		if name, ok := strings.CutPrefix(key, "filter."); ok {
			name = name[:strings.LastIndex(name, ".")]
			args = append(args, "-c", "filter."+name+".clean=", "-c", "filter."+name+".process=", "-c", "filter."+name+".required=false")
		}
	}
	return s.Git(ctx, repo, append(args, "status", "--porcelain", "--ignore-submodules=dirty")...)
}

func (s Sources) projects(ctx context.Context, card Card, lang string) (View, error) {
	var view View
	if len(card.Folders) == 0 {
		view.Summary, view.Note = word(lang, "noFolders"), word(lang, "noFolders")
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

	// Dozens of repositories read one after another take many seconds; a few at a time do not.
	statuses, failures := make([]string, len(repos)), make([]error, len(repos))
	slots := make(chan struct{}, 8)
	together(len(repos), func(i int) {
		slots <- struct{}{}
		defer func() { <-slots }()
		statuses[i], failures[i] = s.status(ctx, repos[i])
	})

	changed := 0
	for i, repo := range repos {
		status, err := statuses[i], failures[i]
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
			if count == 1 {
				item.Right = word(lang, "oneChange")
			}
		}
		view.Items = append(view.Items, item)
	}
	view.Summary = fmt.Sprintf(word(lang, "summary"), len(repos), changed)
	view.Head, view.HeadColor = fmt.Sprintf(word(lang, "dirty"), changed), card.Accent
	view.Note = fmt.Sprintf(word(lang, "repos"), len(repos))
	if gone != "" {
		view.Summary, view.Note = gone, gone
	}
	return view, nil
}

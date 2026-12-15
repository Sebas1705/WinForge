package widgets

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	green, red, amber, blue, grey = "#4ade80", "#f87171", "#fbbf24", "#60a5fa", "#6b7280"
	maxRepos                      = 8 // each one costs a request for its checks
)

func (s Sources) ago(t time.Time) string {
	d := s.Now().Sub(t)
	switch {
	case d < time.Minute:
		return "0m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func (s Sources) tool(ctx context.Context, lang, tool string, args ...string) (string, error) {
	out, err := s.Run(ctx, tool, args...)
	if errors.Is(err, ErrNoTool) {
		return "", fmt.Errorf(word(lang, "noTool"), tool)
	}
	if err != nil {
		return "", fmt.Errorf(word(lang, "toolFailed"), tool)
	}
	return out, nil
}

// wanted applies the card's owners and repositories to "owner/repository".
func wanted(card Card, repo string) bool {
	owner, _, _ := strings.Cut(repo, "/")
	match := func(list []string) bool {
		return slices.ContainsFunc(list, func(e string) bool { return strings.EqualFold(e, repo) || strings.EqualFold(e, owner) })
	}
	return (len(card.Include) == 0 || match(card.Include)) && !match(card.Exclude)
}

type pullRequest struct {
	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
	Title  string `json:"title"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	UpdatedAt time.Time `json:"updatedAt"`
	IsDraft   bool      `json:"isDraft"`
}

func (s Sources) pullRequests(ctx context.Context, card Card, lang, who, fields string) ([]pullRequest, error) {
	out, err := s.tool(ctx, lang, "gh", "search", "prs", who, "@me", "--state", "open", "--limit", "100", "--json", fields)
	if err != nil {
		return nil, err
	}
	var all []pullRequest
	if err := json.Unmarshal([]byte(out), &all); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(p pullRequest) bool { return !wanted(card, p.Repository.NameWithOwner) }), nil
}

// together runs n independent questions at once.
func together(n int, ask func(i int)) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ask(i)
		}()
	}
	wg.Wait()
}

// checks is the colour of a repository's latest workflow run.
func (s Sources) checks(ctx context.Context, repo string) string {
	var runs []struct{ Status, Conclusion string }
	out, err := s.Run(ctx, "gh", "run", "list", "-R", repo, "-L", "1", "--json", "conclusion,status")
	switch {
	case err != nil || json.Unmarshal([]byte(out), &runs) != nil || len(runs) == 0:
		return grey
	case runs[0].Status != "completed":
		return amber
	case runs[0].Conclusion == "success":
		return green
	}
	return red
}

func (s Sources) github(ctx context.Context, card Card, lang string) (View, error) {
	var view View
	out, err := s.tool(ctx, lang, "gh", "api", "user/repos?sort=pushed&per_page=50&affiliation=owner,organization_member",
		"--jq", `.[] | [.full_name, .pushed_at] | @tsv`)
	if err != nil {
		return view, err
	}
	var repos []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		repo, pushed, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || !wanted(card, repo) || len(view.Items) >= maxRepos {
			continue
		}
		owner, name, _ := strings.Cut(repo, "/")
		item := Item{Title: name, Detail: owner, Color: grey, Open: "https://github.com/" + repo}
		if t, err := time.Parse(time.RFC3339, pushed); err == nil {
			item.Right = s.ago(t)
		}
		repos, view.Items = append(repos, repo), append(view.Items, item)
	}
	together(len(repos), func(i int) {
		view.Items[i].Color = s.checks(ctx, repos[i])
	})
	prs, err := s.pullRequests(ctx, card, lang, "--author", "repository,title,number,url")
	if err != nil {
		return view, err
	}
	view.HeadColor = card.Accent // the first list shows only its counter there
	view.MoreHead, view.MoreHeadColor = strconv.Itoa(len(prs)), card.Accent
	for _, p := range prs {
		_, name, _ := strings.Cut(p.Repository.NameWithOwner, "/")
		view.More = append(view.More, Item{Title: fmt.Sprintf("%s No.%d %s", name, p.Number, p.Title), Open: p.URL})
	}
	return view, nil
}

func (s Sources) reviews(ctx context.Context, card Card, lang string) (View, error) {
	var view View
	prs, err := s.pullRequests(ctx, card, lang, "--review-requested", "repository,title,number,author,updatedAt,isDraft,url")
	if err != nil {
		return view, err
	}
	slices.SortStableFunc(prs, func(a, b pullRequest) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	view.Head, view.HeadColor = fmt.Sprintf(word(lang, "waitingHead"), len(prs)), amber
	if len(prs) == 0 {
		view.Head, view.HeadColor = word(lang, "upToDate"), green
		view.Items = []Item{{Title: word(lang, "nothingToReview"), Detail: word(lang, "noRequests")}}
	}
	for _, p := range prs {
		_, name, _ := strings.Cut(p.Repository.NameWithOwner, "/")
		detail := fmt.Sprintf("%s/%d  ·  %s", name, p.Number, strings.Replace(p.Author.Login, "[bot]", " bot", 1))
		color := amber
		if p.IsDraft {
			color = grey
		}
		view.Items = append(view.Items, Item{Title: p.Title, Detail: detail, Right: s.ago(p.UpdatedAt), Color: color, Open: p.URL})
	}
	return view, nil
}

// rows splits "a|b|c" lines.
func rows(out string, n int) [][]string {
	var all [][]string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if f := strings.Split(strings.TrimSpace(line), "|"); len(f) == n {
			all = append(all, f)
		}
	}
	return all
}

// runnerOf is the repository and name a runner container registered with.
func (s Sources) runnerOf(ctx context.Context, container string) (repo, name string) {
	// The environment also holds credentials: only these two values are read, nothing is kept or logged.
	env, _ := s.Run(ctx, "docker", "inspect", container, "--format", "{{range .Config.Env}}{{println .}}{{end}}")
	var url string
	for _, line := range strings.Split(env, "\n") {
		switch key, value, _ := strings.Cut(strings.TrimSpace(line), "="); key {
		case "REPO_URL":
			url = value
		case "RUNNER_NAME":
			name = value
		}
	}
	repo, ok := strings.CutPrefix(strings.TrimSuffix(url, ".git"), "https://github.com/")
	if !ok || !repositoryName.MatchString(repo) {
		return "", name
	}
	return repo, name
}

func (s Sources) runners(ctx context.Context, card Card, lang string) (View, error) {
	var view View
	format, fields := "{{.Names}}|{{.State}}", 2
	if card.AutoRestart {
		format, fields = format+"|{{.Status}}", 3
	}
	out, err := s.tool(ctx, lang, "docker", "ps", "-a", "--filter", "name=^"+regexp.QuoteMeta(card.Filter), "--format", format)
	if err != nil {
		return view, err
	}
	containers := slices.DeleteFunc(rows(out, fields), func(c []string) bool {
		return !strings.HasPrefix(c[0], card.Filter)
	})
	type registration struct{ repo, name string }
	found := make([]registration, len(containers))
	together(len(containers), func(i int) {
		if containers[i][1] == "running" {
			found[i].repo, found[i].name = s.runnerOf(ctx, containers[i][0])
		}
	})
	var repos []string
	for _, f := range found {
		if f.repo != "" && !slices.Contains(repos, f.repo) {
			repos = append(repos, f.repo)
		}
	}
	lists := make([]string, len(repos))
	together(len(repos), func(i int) {
		lists[i], _ = s.Run(ctx, "gh", "api", "repos/"+repos[i]+"/actions/runners", "--jq", `.runners[] | [.name, .status, (.busy|tostring)] | join("|")`)
	})

	var online, busy int
	for i, c := range containers {
		item := Item{Name: c[0], Title: strings.TrimPrefix(c[0], card.Filter), Right: "offline", Color: red, state: c[1]}
		if fields == 3 {
			item.status = c[2]
		}
		if c[1] == "running" {
			item.Right, item.Color = "up", amber
		}
		if repo := found[i].repo; repo != "" {
			item.Detail, item.Open = repo, "https://github.com/"+repo+"/settings/actions/runners"
			for _, r := range rows(lists[slices.Index(repos, repo)], 3) {
				if r[0] != found[i].name {
					continue
				}
				switch {
				case r[1] == "online" && r[2] == "true":
					item.Right, item.Color = "busy", blue
					busy++
					online++
				case r[1] == "online":
					item.Right, item.Color = "idle", green
					online++
				default:
					item.Right, item.Color = "unlinked", red
				}
			}
		}
		view.Items = append(view.Items, item)
	}
	slices.SortStableFunc(view.Items, func(a, b Item) int { return cmp.Compare(a.Title, b.Title) })
	view.Summary = fmt.Sprintf(word(lang, "runners"), online, len(view.Items), busy)
	view.Head, view.HeadColor = word(lang, "allOnline"), green
	if online < len(view.Items) {
		view.Head, view.HeadColor = fmt.Sprintf(word(lang, "someOffline"), len(view.Items)-online), red
	}
	return view, nil
}

// repositoryName keeps a value read from a container from reaching any other address of the API.
var repositoryName = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$`)

var unit = regexp.MustCompile(`^([0-9.]+)([kKMGT]?B)`)

// megabytes reads docker's "12.5MiB" or "1.2GiB".
func megabytes(text string) float64 {
	text = strings.TrimSpace(text)
	for _, u := range []struct {
		suffix string
		factor float64
	}{{"GiB", 1024}, {"MiB", 1}, {"KiB", 1.0 / 1024}, {"B", 1.0 / (1024 * 1024)}} {
		if number, ok := strings.CutSuffix(text, u.suffix); ok {
			v, _ := strconv.ParseFloat(number, 64)
			return v * u.factor
		}
	}
	return 0
}

func memory(mb float64) string {
	if mb >= 1024 {
		return fmt.Sprintf("%.1f GB", mb/1024)
	}
	return fmt.Sprintf("%.0f MB", mb)
}

func (s Sources) docker(ctx context.Context, card Card, lang string) (View, error) {
	var view View
	// Each of these takes seconds on its own, so they are asked together.
	var out, list, usage, ids string
	var err, listErr, usageErr error
	allContainers := actionMode(card.Click) || card.AutoRestart
	questions := []func(){
		func() {
			out, err = s.tool(ctx, lang, "docker", "stats", "--no-stream", "--format", "{{.Name}}|{{.CPUPerc}}|{{.MemUsage}}")
		},
		func() {
			if allContainers {
				list, listErr = s.tool(ctx, lang, "docker", "ps", "-a", "--format", "{{.Names}}|{{.Image}}|{{.Status}}|{{.State}}")
			} else {
				list, _ = s.Run(ctx, "docker", "ps", "--format", "{{.Names}}|{{.Image}}|{{.Status}}")
			}
		},
	}
	if !card.HideUsage {
		questions = append(questions,
			func() {
				usage, usageErr = s.tool(ctx, lang, "docker", "system", "df", "--format", "{{.Type}}|{{.Size}}|{{.Reclaimable}}")
			},
			func() { ids, _ = s.Run(ctx, "docker", "images", "-q") })
	}
	together(len(questions), func(i int) { questions[i]() })
	if err != nil && !allContainers {
		return view, err
	}
	if listErr != nil {
		return view, listErr
	}
	fields := 3
	if allContainers {
		fields = 4
	}
	listed := rows(list, fields)
	items := make(map[string]Item, len(listed))
	desktop := dockerDesktop()
	for _, c := range listed {
		item := Item{Name: c[0], Title: c[0], Detail: c[1], Open: desktop, status: c[2], state: "running"}
		if allContainers {
			item.state = c[3]
		}
		items[item.Name] = item
	}
	type container struct {
		name     string
		cpu, mem float64
	}
	var all []container
	var cpu, mem float64
	for _, c := range rows(out, 3) {
		if allContainers && items[c[0]].state != "running" {
			continue
		}
		used, _, _ := strings.Cut(c[2], "/")
		percent, _ := strconv.ParseFloat(strings.TrimSuffix(c[1], "%"), 64)
		all = append(all, container{c[0], percent, megabytes(used)})
		cpu, mem = cpu+percent, mem+megabytes(used)
	}
	slices.SortStableFunc(all, func(a, b container) int { return cmp.Compare(b.mem, a.mem) })
	for _, c := range all {
		item := items[c.name]
		item.Name, item.Title, item.Open = c.name, c.name, desktop
		item.Right, item.Color = fmt.Sprintf("%.1f%%   %s", c.cpu, memory(c.mem)), green
		if item.unhealthy() {
			item.Color = red
		}
		view.Items = append(view.Items, item)
		delete(items, c.name)
	}
	running := len(all)
	if allContainers {
		for _, c := range listed {
			item, ok := items[c[0]]
			if !ok {
				continue
			}
			item.Right, item.Color = word(lang, "stopped"), grey
			if item.state == "running" {
				running++
				item.Right, item.Color = "", green
				if item.unhealthy() {
					item.Color = red
				}
			}
			view.Items = append(view.Items, item)
		}
	}
	view.Head, view.HeadColor = word(lang, "running"), green
	view.Summary = fmt.Sprintf("%d up  ·  CPU %.1f%%  ·  %s", running, cpu, memory(mem))
	if card.HideUsage {
		return view, err
	}
	if usageErr != nil {
		return view, usageErr
	}
	byType := map[string][]string{}
	for _, u := range rows(usage, 3) {
		byType[u[0]] = u
	}
	field := func(kind string, i int) string {
		if row := byType[kind]; i < len(row) {
			return unit.ReplaceAllString(row[i], "$1 $2") // "28.7GB" reads better apart
		}
		return "–"
	}
	reclaimable, _, _ := strings.Cut(field("Images", 2), " ")
	view.More = []Item{
		{Title: fmt.Sprintf(word(lang, "images"), len(strings.Fields(ids))), Right: field("Images", 1),
			Detail: fmt.Sprintf(word(lang, "reclaimable"), reclaimable)},
		{Title: word(lang, "volumes"), Right: field("Local Volumes", 1)},
		{Title: word(lang, "cache"), Right: field("Build Cache", 1)},
	}
	return view, err
}

func (s Sources) ai(ctx context.Context, card Card, lang string) (View, error) {
	var view View
	if !card.HideClaude && s.ClaudeDir != "" {
		var today, week int
		var latest time.Time
		now := s.Now()
		midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		_ = filepath.WalkDir(s.ClaudeDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if d.Name() == "subagents" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".jsonl") {
				return nil
			}
			// Only the file's date is read, never its content.
			if info, err := d.Info(); err == nil {
				if info.ModTime().After(latest) {
					latest = info.ModTime()
				}
				if info.ModTime().After(midnight) {
					today++
				}
				if info.ModTime().After(now.AddDate(0, 0, -7)) {
					week++
				}
			}
			return nil
		})
		view.More = []Item{{Title: word(lang, "today"), Right: strconv.Itoa(today)}, {Title: word(lang, "week"), Right: strconv.Itoa(week)}}
		view.MoreHeadColor, view.Note = card.Accent, word(lang, "localOnly")
		switch {
		case latest.IsZero():
		case now.Sub(latest) < 10*time.Minute:
			view.MoreHead = word(lang, "now")
		default:
			view.MoreHead = s.ago(latest)
		}
	}
	if card.HideOllama {
		return view, nil
	}
	type models struct {
		Models []struct {
			Name string
			Size uint64
		}
	}
	read := func(path string) (m models, err error) {
		data, err := s.Get(ctx, "http://localhost:11434/api/"+path)
		if err != nil {
			return m, err
		}
		return m, json.Unmarshal(data, &m)
	}
	installed, err := read("tags")
	if err != nil {
		view.Head, view.HeadColor = word(lang, "offline"), red
		return view, nil
	}
	running, _ := read("ps")
	view.Head, view.HeadColor = word(lang, "idle"), green
	if len(running.Models) > 0 {
		view.Head, view.HeadColor = word(lang, "active"), amber
	}
	for _, m := range installed.Models {
		item := Item{Title: m.Name, Right: size(m.Size), Color: grey}
		for _, r := range running.Models {
			if r.Name == m.Name {
				item.Color = amber
			}
		}
		view.Items = append(view.Items, item)
	}
	return view, nil
}

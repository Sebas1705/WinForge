package widgets

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestContainerSettings(t *testing.T) {
	cfg, err := Parse([]byte(`{"version":1,"cards":{"docker":{"click":"run","autoRestart":true},"runners":{"click":"restart"},"github":{"click":"stop","autoRestart":true}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		id, click string
		auto      bool
	}{{"docker", "open", true}, {"runners", "restart", false}, {"github", "open", false}, {"ai", "open", false}} {
		if got := cfg.Cards[tt.id]; got.Click != tt.click || got.AutoRestart != tt.auto {
			t.Errorf("%s: click=%q, autoRestart=%t", tt.id, got.Click, got.AutoRestart)
		}
	}
	if d := card("docker"); d.Click != "open" || d.AutoRestart {
		t.Fatalf("Docker defaults: %+v", d)
	}
}

func TestParseContainerAction(t *testing.T) {
	for _, data := range []string{"stop|1|3", "stop|1|3\n", "stop|1|3\r\n"} {
		if mode, row := parseAction([]byte(data)); mode != "stop" || row != 3 {
			t.Errorf("%q parsed as %q %d", data, mode, row)
		}
	}
}

func TestContainerActionRequests(t *testing.T) {
	for _, tt := range []struct {
		request, click, state, name, want string
		off                               bool
	}{
		{request: "stop|1|2", click: "stop", state: "running", want: "docker stop -- runner-app"},
		{request: "restart|1|2", click: "restart", state: "running", want: "docker restart -- runner-app"},
		{request: "stop|1|2", click: "stop", state: "exited", want: "docker start -- runner-app"},
		{request: "restart|1|2", click: "restart", state: "exited", want: "docker start -- runner-app"},
		{request: "stop|1|2", click: "restart"},
		{request: "stop|1|2", click: "stop", off: true},
		{request: "stop|1|2", click: "open"},
		{request: "stop|1|2", click: "stop", name: "-runner"},
		{request: "stop|1|2", click: "stop", name: "runner-x]"},
		{request: "stop|1|2", click: "stop", name: "runner-é"},
		{request: "stop|1|2", click: "stop", name: "runner-../app"},
		{request: "stop|1|2", click: "stop", name: "runner-" + strings.Repeat("x", 128)},
		{request: "stop|1|2", click: "stop", name: "other-app"},
		{request: "start|1|2", click: "stop"},
		{request: "stop|1|0", click: "stop"},
		{request: "stop|1|3", click: "stop"},
		{request: "stop|2|2", click: "stop"},
		{request: "stop|1|99999999999999999999999999999999", click: "stop"},
		{request: "stop|1|../../app", click: "stop"},
		{request: "stop|1|..\\app", click: "stop"},
		{request: "stop|1|2]", click: "stop"},
		{request: "stop|1|2\nrestart|1|1", click: "stop"},
		{request: "stop|1|2\n\n", click: "stop"},
		{request: "stop|1|２", click: "stop"},
	} {
		t.Run(tt.click+"/"+tt.request+"/"+tt.state+"/"+tt.name, func(t *testing.T) {
			a, dir, r, s, calls := actionFixture(t)
			name := tt.name
			if name == "" {
				name = "runner-app"
			}
			cfg := Config{Cards: map[string]Card{"runners": {On: !tt.off, Click: tt.click}}}
			if err := Save(dir, cfg); err != nil {
				t.Fatal(err)
			}
			publishTestRows(t, a, r, "runners", []Item{{Name: "runner-old"}, {Name: "runner-previous"}})
			publishTestRows(t, a, r, "runners", []Item{{Name: "runner-old"}, {Title: "app", Name: name, state: tt.state}})
			postTestAction(t, r, "runners", tt.request)
			a.handle(context.Background(), dir, r, s, "runners")
			var want []string
			if tt.want != "" {
				want = []string{tt.want}
			}
			if !slices.Equal(*calls, want) {
				t.Fatalf("ran %v, want %v", *calls, want)
			}
			if _, err := os.Stat(filepath.Join(r.dir("runners"), "action.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("request remains: %v", err)
			}
		})
	}
}

func TestAutomaticContainerRestart(t *testing.T) {
	a, dir, r, s, calls := actionFixture(t)
	ctx := context.Background()
	cfg := (Config{Cards: map[string]Card{
		"docker":  {On: true, Click: "stop", AutoRestart: true},
		"runners": {On: true, AutoRestart: true},
	}}).Normalized()
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	held := Item{Name: "runner-held", state: "running"}
	publishTestRows(t, a, r, "docker", []Item{held})
	postTestAction(t, r, "docker", "stop|1|1")
	a.handle(ctx, dir, r, s, "docker")
	held.state = "exited"
	exited := Item{Name: "runner-exited", state: "exited"}
	unhealthy := Item{Name: "unhealthy", state: "running", status: "Up 3 seconds (unhealthy)"}
	views := map[string]View{
		"docker":  {Items: []Item{held, exited, unhealthy}},
		"runners": {Items: []Item{held, exited, {Name: "filtered", state: "dead"}}},
	}
	for range 4 {
		a.autoRestart(ctx, s, cfg, views)
	}
	want := []string{"docker stop -- runner-held"}
	for range 3 {
		want = append(want, "docker restart -- runner-exited", "docker restart -- unhealthy")
	}
	if !slices.Equal(*calls, want) {
		t.Fatalf("ran %v, want %v", *calls, want)
	}
	exited.state = "running"
	a.autoRestart(ctx, s, cfg, map[string]View{"docker": {Items: []Item{exited}}})
	exited.state = "dead"
	a.autoRestart(ctx, s, cfg, map[string]View{"docker": {Items: []Item{exited}}})
	publishTestRows(t, a, r, "docker", []Item{held})
	postTestAction(t, r, "docker", "stop|1|1")
	a.handle(ctx, dir, r, s, "docker")
	a.autoRestart(ctx, s, cfg, map[string]View{"docker": {Items: []Item{held}}})
	want = append(want, "docker restart -- runner-exited", "docker start -- runner-held", "docker restart -- runner-held")
	if !slices.Equal(*calls, want) {
		t.Fatalf("ran %v, want %v", *calls, want)
	}
}

func TestContainerActionIgnoresRowsReplacedByAnotherProcess(t *testing.T) {
	a, dir, r, s, calls := actionFixture(t)
	cfg := Config{Cards: map[string]Card{"docker": {On: true, Click: "stop"}}}
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	publishTestRows(t, a, r, "docker", []Item{{Name: "old", state: "running"}})
	// Applying card settings from the main window writes the same file from another process.
	newView := View{ID: "docker", Items: []Item{{Name: "new", state: "running"}}, controls: true}
	if err := writeFile(r.dataPath("docker"), Data(newView)); err != nil {
		t.Fatal(err)
	}
	postTestAction(t, r, "docker", "stop|1|1")
	a.handle(context.Background(), dir, r, s, "docker")
	if len(*calls) != 0 {
		t.Fatalf("ran a command for unpublished rows: %v", *calls)
	}
}

func actionFixture(t *testing.T) (*containerActions, string, Rainmeter, Sources, *[]string) {
	t.Helper()
	a := &containerActions{rows: map[string]publishedRows{}, held: map[string]bool{}, attempts: map[string]int{}}
	dir := t.TempDir()
	r := Rainmeter{Skins: dir}
	var calls []string
	s := Sources{Run: func(ctx context.Context, tool string, args ...string) (string, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("container command has no timeout")
		}
		calls = append(calls, tool+" "+strings.Join(args, " "))
		return "", nil
	}}
	return a, dir, r, s, &calls
}

func publishTestRows(t *testing.T, a *containerActions, r Rainmeter, id string, items []Item) {
	t.Helper()
	view := View{ID: id, Items: items, controls: true}
	if err := a.publish(r.dataPath(id), view, Data(view)); err != nil {
		t.Fatal(err)
	}
}

func postTestAction(t *testing.T, r Rainmeter, id, request string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir(id), "action.txt"), []byte(request), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDockerControlsListStoppedContainers(t *testing.T) {
	s := remoteSources(map[string]string{
		"docker ps -a": "web|nginx|Up 2 hours|running\nold|nginx|Exited (0) 3 minutes ago|exited\n",
		"docker stats": "web|0.5%|12MiB / 1GiB\n",
	})
	c := card("docker")
	c.Click, c.HideUsage = "stop", true
	v := s.Collect(context.Background(), "docker", c, "es")
	if len(v.Items) != 2 || v.Items[1].Name != "old" || v.Items[1].Right != "parado" ||
		v.Items[1].Color != grey || !strings.HasPrefix(v.Summary, "1 up") {
		t.Fatalf("Docker view: %+v", v)
	}
	if data := decodeText(Data(v)); !strings.Contains(data, "S2=1\r\n") || strings.Contains(data, "S1=") {
		t.Fatalf("stopped row flag missing or assigned to a running container: %q", data)
	}
}

func TestDockerControlSkin(t *testing.T) {
	c := card("docker")
	v := View{ID: "docker", Lang: "en"}
	open := decodeText(Skin(c, v))
	c.Click = "stop"
	stop := decodeText(Skin(c, v))
	options := "Click=stop\r\nConfirmStop=click again to stop\r\nConfirmRestart=click again to restart\r\nConfirmStart=click again to start\r\n"
	if !strings.Contains(stop, options) || strings.Replace(stop, options, "", 1) != open {
		t.Fatal("stop mode should add only script options to the skin")
	}
	for _, fragment := range []string{"[Hit1]\r\nMeter=Shape", `LeftMouseUpAction=[!CommandMeasure mScript "Open(1,1)"]`,
		`LeftMouseUpAction=[!CommandMeasure mScript "Open(2,1)"]`, "ScriptFile=#CURRENTPATH#card.lua"} {
		if !strings.Contains(open, fragment) {
			t.Errorf("open skin missing %q", fragment)
		}
	}
	for _, fragment := range []string{"function Open(list, row)", "tick + 16", "f:write(click .. '|1|' .. index)",
		"os.rename(path .. 'action.tmp', path .. 'action.txt')"} {
		if !strings.Contains(script, fragment) {
			t.Errorf("Lua script missing %q", fragment)
		}
	}
	if strings.Contains(script, "os.execute") || strings.Contains(script, "io.popen") {
		t.Fatal("the skin must not run Docker commands")
	}
}

package widgets

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func remoteSources(run map[string]string) Sources {
	s := fakeSources(nil)
	s.Now = func() time.Time { return time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC) }
	s.Run = func(_ context.Context, tool string, args ...string) (string, error) {
		line := tool + " " + strings.Join(args, " ")
		for prefix, out := range run {
			if strings.HasPrefix(line, prefix) {
				return out, nil
			}
		}
		return "", errors.New("unexpected " + line)
	}
	s.Get = func(context.Context, string) ([]byte, error) { return nil, errors.New("off") }
	return s
}

func card(id string) Card { return Config{}.Normalized().Cards[id] }

func TestGitHubAndReviewsFilter(t *testing.T) {
	prs := `[{"repository":{"nameWithOwner":"me/app"},"title":"Fix","number":3,"url":"https://github.com/me/app/pull/3","updatedAt":"2026-01-09T12:00:00Z"},
		{"repository":{"nameWithOwner":"other/lib"},"title":"No","number":1,"url":"x"}]`
	s := remoteSources(map[string]string{
		"gh api user/repos": "me/app\t2026-01-10T11:00:00Z\nother/lib\t2026-01-10T10:00:00Z\n",
		"gh run list":       `[{"status":"completed","conclusion":"failure"}]`,
		"gh search prs":     prs,
	})
	c := card("github")
	c.Exclude = []string{"Other"}
	v := s.Collect(context.Background(), "github", c, "en")
	if len(v.Items) != 1 || v.Items[0].Right != "1h" || v.Items[0].Color != red || len(v.More) != 1 || v.MoreHead != "1" {
		t.Fatalf("%+v", v)
	}
	r := s.Collect(context.Background(), "reviews", card("reviews"), "es")
	if len(r.Items) != 2 || r.Items[0].Right != "24h" || r.Head != "2 ESPERAN" {
		t.Fatalf("%+v", r)
	}
}

func TestRunnersAndDocker(t *testing.T) {
	s := remoteSources(map[string]string{
		"docker ps -a":       "runner-app|running\nrunner-old|exited\n",
		"docker inspect":     "TOKEN=secret\nREPO_URL=https://github.com/me/app\nRUNNER_NAME=pc\n",
		"gh api repos/me/":   "pc|online|true\n",
		"docker stats":       "web|0.5%|12MiB / 1GiB\n",
		"docker system df":   "Images|2GB|1GB (50%)\n",
		"docker ps --format": "web|nginx|Up 2 hours\n",
		"docker images":      "a\nb\n",
	})
	v := s.Collect(context.Background(), "runners", card("runners"), "en")
	if len(v.Items) != 2 || v.Items[0].Right != "busy" || v.Items[1].Right != "offline" || v.Summary != "1/2 online · 1 busy" {
		t.Fatalf("%+v", v)
	}
	if strings.Contains(string(Data(v)), "s\x00e\x00c\x00r\x00e\x00t") {
		t.Fatal("a credential reached the card")
	}
	d := s.Collect(context.Background(), "docker", card("docker"), "en")
	if len(d.Items) != 1 || d.Items[0].Right != "0.5%   12 MB" || d.Items[0].Detail != "nginx" || len(d.More) != 3 || d.More[0].Title != "Images (2)" || d.More[1].Right != "–" {
		t.Fatalf("%+v", d)
	}
}

func TestAI(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a/one.jsonl", "a/subagents/two.jsonl"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := remoteSources(nil)
	s.Now, s.ClaudeDir = time.Now, dir
	v := s.Collect(context.Background(), "ai", card("ai"), "en")
	if len(v.More) != 2 || v.More[0].Right != "1" || v.MoreHead != "active now" || v.Head != "OFFLINE" || len(v.Items) != 0 {
		t.Fatalf("%+v", v)
	}
}

func TestMonitor(t *testing.T) {
	s := remoteSources(nil)
	s.Get = func(context.Context, string) ([]byte, error) {
		return []byte(`{"Children":[{"Text":"Core (Tctl/Tdie)","Type":"Temperature","SensorId":"/amdcpu/0/temperature/2"},
			{"Text":"CPU Total","Type":"Load","SensorId":"/amdcpu/0/load/0"},{"Text":"GPU Core","Type":"Temperature","SensorId":"/gpu-nvidia/0/temperature/0"},
			{"Text":"Memory","Type":"Load","SensorId":"/ram/load/0"},{"Text":"bad","Type":"Power","SensorId":"/amdcpu/\"]"}]}`), nil
	}
	v := s.Collect(context.Background(), "monitor", card("monitor"), "en")
	if v.Sensors == nil || v.Sensors.CPUTemp != "/amdcpu/0/temperature/2" || v.Sensors.CPUPower != "" || v.Sensors.GPUTemp == "" {
		t.Fatalf("%+v", v.Sensors)
	}
	c := card("monitor")
	c.Hidden = []string{"gpu"}
	skin := decode(t, Skin(c, v))
	if !strings.Contains(skin, "/amdcpu/0/load/0") || strings.Contains(skin, "gpu-nvidia") || !strings.Contains(skin, "MeasureName=mNetIn") {
		t.Fatal(skin)
	}
}

func TestMonitorNamesItsDevicesAndSaysWhenItIsOff(t *testing.T) {
	s := remoteSources(nil)
	s.Host = func() string { return "desk" }
	s.Get = func(context.Context, string) ([]byte, error) {
		return []byte(`{"Text":"PC","Children":[
			{"Text":"AMD Ryzen 9 7950X 16-Core Processor","Children":[{"Text":"Load","Children":[{"Text":"CPU Total","Type":"Load","SensorId":"/amdcpu/0/load/0"}]}]},
			{"Text":"Generic Memory","Children":[{"Text":"Data","Children":[
				{"Text":"Memory Used","Type":"Data","Value":"30,2 GB","SensorId":"/ram/data/0"},
				{"Text":"Memory Available","Type":"Data","Value":"32,9 GB","SensorId":"/ram/data/1"}]}]}]}`), nil
	}
	v := s.Collect(context.Background(), "monitor", card("monitor"), "es")
	if v.Sensors == nil || v.Sensors.CPUName != "Ryzen 9 7950X" || v.Sensors.RAMTotal != 64 || v.Sensors.Host != "desk" {
		t.Fatalf("%+v", v.Sensors)
	}
	if skin := decode(t, Skin(card("monitor"), v)); !strings.Contains(skin, "DESK  ·  LIVE") || !strings.Contains(skin, "GB usados de 64 GB") {
		t.Fatal(skin)
	}

	s.Get = func(context.Context, string) ([]byte, error) { return nil, errors.New("refused") }
	v = s.Collect(context.Background(), "monitor", card("monitor"), "es")
	if skin := decode(t, Skin(card("monitor"), v)); v.Error == "" || !strings.Contains(skin, "[Error]") || strings.Contains(skin, "WebParser") {
		t.Fatalf("%q\n%s", v.Error, skin)
	}
}

func TestAIShowsOnlyWhatIsChosen(t *testing.T) {
	s := remoteSources(nil)
	s.ClaudeDir = t.TempDir()
	s.Get = func(_ context.Context, url string) ([]byte, error) {
		if strings.HasSuffix(url, "/ps") {
			return []byte(`{"models":[{"name":"small","size":1}]}`), nil
		}
		return []byte(`{"models":[{"name":"small","size":2147483648}]}`), nil
	}
	c := card("ai")
	c.HideClaude = true
	v := s.Collect(context.Background(), "ai", c, "en")
	if len(v.Items) != 1 || len(v.More) != 0 || v.Head != "ACTIVE" || strings.Contains(decode(t, Skin(c, v)), "[MHeading]") {
		t.Fatalf("%+v", v)
	}
	c.HideClaude, c.HideOllama = false, true
	v = s.Collect(context.Background(), "ai", c, "en")
	if len(v.Items) != 0 || len(v.More) != 2 || v.More[0].Right != "0" || v.MoreHead != "" {
		t.Fatalf("%+v", v)
	}
}

func TestAnEmptyReviewListSaysSo(t *testing.T) {
	s := remoteSources(map[string]string{"gh search prs": "[]"})
	v := s.Collect(context.Background(), "reviews", card("reviews"), "es")
	if v.Head != "AL DÍA" || len(v.Items) != 1 || v.Items[0].Title != "Nada que revisar" || v.Items[0].Open != "" {
		t.Fatalf("%+v", v)
	}
}

func TestGitStatusRunsNoneOfTheRepositorysFilters(t *testing.T) {
	var status []string
	s := fakeSources(func(_ string, args []string) (string, error) {
		if args[0] == "config" {
			return "filter.evil.clean\nfilter.a.b.process\n", nil
		}
		status = args
		return "", nil
	})
	if _, err := s.status(context.Background(), "repo"); err != nil {
		t.Fatal(err)
	}
	line := strings.Join(status, " ")
	for _, want := range []string{"-c filter.evil.clean= ", "-c filter.a.b.process= ", "-c filter.evil.required=false", "status --porcelain --ignore-submodules=dirty"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in %q", want, line)
		}
	}
}

func TestMonitorKeepsTheNetworkWhenSensorsAreOff(t *testing.T) {
	s := remoteSources(nil)
	v := s.Collect(context.Background(), "monitor", card("monitor"), "en")
	skin := decode(t, Skin(card("monitor"), v))
	if !strings.Contains(skin, "[Error]") || !strings.Contains(skin, "MeasureName=mNetIn") || strings.Contains(skin, "[CpuName]") {
		t.Fatal(skin)
	}
}

func TestABotAuthorReadsAsTwoWords(t *testing.T) {
	s := remoteSources(map[string]string{
		"gh search prs --review-requested": `[{"title":"t","number":7,"repository":{"nameWithOwner":"o/r"},"author":{"login":"dependabot[bot]"}}]`,
		"gh search prs":                    "[]",
	})
	data := decodeText(Data(s.Collect(context.Background(), "reviews", card("reviews"), "en")))
	if !strings.Contains(data, "dependabot bot") {
		t.Fatal(data)
	}
}

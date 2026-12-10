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
	if len(v.Items) != 3 || v.Items[0].Right != "60m" && v.Items[0].Right != "1h" || v.Items[0].Color != red || v.Summary != "1 open pull requests" {
		t.Fatalf("%+v", v)
	}
	r := s.Collect(context.Background(), "reviews", card("reviews"), "es")
	if len(r.Items) != 2 || r.Items[0].Right != "24h" || r.Title != "Por revisar" {
		t.Fatalf("%+v", r)
	}
}

func TestRunnersAndDocker(t *testing.T) {
	s := remoteSources(map[string]string{
		"docker ps -a":     "runner-app|running\nrunner-old|exited\n",
		"docker inspect":   "TOKEN=secret\nREPO_URL=https://github.com/me/app\nRUNNER_NAME=pc\n",
		"gh api repos/me/": "pc|online|true\n",
		"docker stats":     "web|0.5%|12MiB / 1GiB\n",
		"docker system df": "Images|2GB|1GB (50%)\n",
	})
	v := s.Collect(context.Background(), "runners", card("runners"), "en")
	if len(v.Items) != 2 || v.Items[0].Right != "busy" || v.Items[1].Right != "offline" || v.Summary != "1/2 online · 1 busy" {
		t.Fatalf("%+v", v)
	}
	if strings.Contains(string(Data(v)), "s\x00e\x00c\x00r\x00e\x00t") {
		t.Fatal("a credential reached the card")
	}
	d := s.Collect(context.Background(), "docker", card("docker"), "en")
	if len(d.Items) != 2 || d.Items[0].Right != "12MiB" || d.Items[1].Title != "Images" {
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
	if v.Summary != "Claude Code: 1 today · 1 this week" || len(v.Items) != 1 || v.Items[0].Right != "offline" {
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

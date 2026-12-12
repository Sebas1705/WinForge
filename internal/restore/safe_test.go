package restore

import (
	"strings"
	"testing"
)

func TestValidators(t *testing.T) {
	hostile := []string{"", "--source", "a b", "a;b", "a&b", "a|b", "$(x)", "a\nb", "a\x00b", "é.é", strings.Repeat("a", 10000), "-x.y", "a.b c"}
	type check struct {
		name  string
		f     func(string) bool
		good  []string
		extra []string // more refused values
	}
	for _, c := range []check{
		{"package", ValidPackageID, []string{"Microsoft.VisualStudioCode", "Notepad++.Notepad++", "Microsoft.DotNet.Native.Runtime"}, []string{"nodots", "a..b", ".a.b", "a.b."}},
		{"version", ValidVersion, []string{"1.2.3", "2024.1-beta+5"}, []string{"-1", ".1"}},
		{"npm", ValidNpmSpec, []string{"typescript@5.4.2", "@scope/pkg@1.2.3"}, []string{"typescript", "pkg@latest", "@scope/pkg", "../x@1"}},
		{"ollama", ValidOllamaName, []string{"llama3.1:8b", "library/x", "qwen2.5-coder:7b"}, []string{"Llama", "a::b", "/x", "a/../b"}},
		{"feature", ValidFeatureName, []string{"Microsoft-Windows-Subsystem-Linux", "VirtualMachinePlatform"}, []string{"/online", "a:b"}},
	} {
		for _, g := range c.good {
			if !c.f(g) {
				t.Errorf("%s: %q was refused", c.name, g)
			}
		}
		for _, b := range append(append([]string{}, hostile...), c.extra...) {
			if c.f(b) {
				t.Errorf("%s: %q was accepted", c.name, b)
			}
		}
	}
}

func TestEnvName(t *testing.T) {
	for _, ok := range []string{"PATH", "My Var", "ñandú"} {
		if !ValidEnvName(ok) {
			t.Errorf("%q was refused", ok)
		}
	}
	for _, bad := range []string{"", "a=b", "=x", "a\x00b", "a\nb", strings.Repeat("a", 256)} {
		if ValidEnvName(bad) {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestGoSpec(t *testing.T) {
	if !ValidGoSpec("golang.org/x/tools/cmd/stringer", "v0.30.0") || !ValidGoSpec("example.com/a", "v0.0.0-20240101000000-abcdefabcdef") {
		t.Error("a good module was refused")
	}
	for _, p := range [][2]string{{"x", "v1.0.0"}, {"golang.org/../x", "v1.0.0"}, {"golang.org/x", "latest"}, {"golang.org/x y", "v1.0.0"}, {"-golang.org/x", "v1.0.0"}, {"golang.org/x", "v1.0.0;rm"}} {
		if ValidGoSpec(p[0], p[1]) {
			t.Errorf("%v was accepted", p)
		}
	}
}

func TestSafeRemote(t *testing.T) {
	for _, ok := range []string{"https://host.example/org/repo.git", "ssh://git@host.example/org/repo.git", "git@host.example:org/repo.git", "https://host.example:8443/o/r"} {
		if _, good := SafeRemote(ok); !good {
			t.Errorf("%q was refused", ok)
		}
	}
	for _, bad := range []string{"", "ext::sh -c touch /tmp/x", "file:///etc", "file://host/x", "http://host.example/o/r", "https://user:pw@host.example/o/r", "https://user@host.example/o/r",
		"ssh://u:pw@host.example/o/r", "-oProxyCommand=x", "https://host.example/../x", "C:/x/y", "/srv/git/x", "git@host.example:../x", "https://host.example/o/r?x=1", "https://host.example/o/r#f",
		"https://host.example/o r", "https://ho st/o/r", "ssh://-oProxyCommand=x/o/r", "git@-host:o/r", "https://host.example/", "fd::17/foo"} {
		if _, good := SafeRemote(bad); good {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestSafeRelPath(t *testing.T) {
	for _, ok := range []string{"Org/Some Repo", "a", "Org/ñandú", "x/y.z"} {
		if _, good := SafeRelPath(ok); !good {
			t.Errorf("%q was refused", ok)
		}
	}
	for _, bad := range []string{"", "..", "a/../b", "../x", "..\\..\\x", "C:/x", "\\\\server\\share", "/x", "-x", "a//b", "a/./b", "CON", "a/con.txt", "a/LPT1", "a/b.", "a/b ", "a/b:c", "a\x00b", "a/b*c"} {
		if _, good := SafeRelPath(bad); good {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func FuzzValidators(f *testing.F) {
	for _, s := range []string{"a.b", "x@1.0.0", "https://h.example/o/r", "git@h.example:o/r", "Org/Name", "--source", "ext::x", "a;b", "$(x)", "\x00"} {
		f.Add(s)
	}
	const forbidden = ";&|<>`$\"'\n\r\x00"
	f.Fuzz(func(t *testing.T, s string) {
		accepted := map[string]bool{
			"package": ValidPackageID(s), "version": ValidVersion(s), "npm": ValidNpmSpec(s),
			"ollama": ValidOllamaName(s), "feature": ValidFeatureName(s),
		}
		if r, ok := SafeRemote(s); ok && r == s {
			accepted["remote"] = true
		}
		if r, ok := SafeRelPath(s); ok && r == s {
			accepted["rel"] = true
		}
		if ValidGoSpec(s, "v1.0.0") {
			accepted["go"] = true
		}
		for name, ok := range accepted {
			if ok && (strings.ContainsAny(s, forbidden) || strings.HasPrefix(s, "-")) {
				t.Errorf("%s accepted %q", name, s)
			}
		}
	})
}

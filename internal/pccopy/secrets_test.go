package pccopy_test

import (
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

func TestSecretLooking(t *testing.T) {
	// Built at run time so that no scanner reads a token in this file.
	token := "ghp_" + strings.Repeat("a1B2", 9)
	secret := []struct{ name, value string }{
		{"API_KEY", "x"},
		{"GH_TOKEN", "x"},
		{"DB_PASSWORD", "x"},
		{"client_secret", "x"},
		{"MY_VAR", token},
		{"CERT", "-----BEGIN PRIVATE KEY-----"},
		{"DATABASE_URL", "postgres://user:pass@localhost/db"},
		{"MY_VAR", "sk-" + strings.Repeat("z9", 20)},
		{"CONN", "Server=db;Password=hunter2;"},
		{"HOOK", "https://token123456789@example.com/hook"},
	}
	for _, c := range secret {
		if !pccopy.SecretLooking(c.name, c.value) {
			t.Errorf("SecretLooking(%q, %q) = false, want true", c.name, c.value)
		}
	}
	plain := []struct{ name, value string }{
		{"JAVA_HOME", `C:\Program Files\Java\jdk-21`},
		{"Path", `C:\Windows;C:\Users\Año Nuevo\bin`},
		{"HTTP_PROXY", "http://proxy.example:8080"},
		{"EDITOR", "code --wait"},
		{"MONKEY", "banana"},
		{"GOFLAGS", "-mod=mod"},
	}
	for _, c := range plain {
		if pccopy.SecretLooking(c.name, c.value) {
			t.Errorf("SecretLooking(%q, %q) = true, want false", c.name, c.value)
		}
	}
}

func TestCleanRemote(t *testing.T) {
	cases := map[string]string{
		"https://u:p@host/r.git":     "https://host/r.git",
		"https://token@host/r.git":   "https://host/r.git",
		"ssh://git@host/o/r.git":     "ssh://git@host/o/r.git",
		"ssh://git:pw@host/o/r.git":  "ssh://git@host/o/r.git",
		"git@host:o/r.git":           "git@host:o/r.git",
		"https://host/r.git":         "https://host/r.git",
		"https://host/r.git?token=1": "https://host/r.git",
		"":                           "",
	}
	for in, want := range cases {
		if got := pccopy.CleanRemote(in); got != want {
			t.Errorf("CleanRemote(%q) = %q, want %q", in, got, want)
		}
	}
}

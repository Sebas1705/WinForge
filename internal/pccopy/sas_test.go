package pccopy_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

func TestAzureSASIsSecretInValuesAndFiles(t *testing.T) {
	dir := t.TempDir()
	var want []string
	for _, tc := range []struct {
		name, value string
		secret      bool
	}{
		{"marker", "Endpoint=sb://example.test/;SharedAccessSignature=example", true},
		{"url", "https://example.test/container?sv=1&sig=a%2Bb%3D", true},
		{"url-first", "https://example.test/container?sig=example&sv=1", true},
		{"connection", "BlobEndpoint=https://example.test/;sig=example", true},
		{"query", "?sv=1&sig=example", true},
		{"name-suffix", "https://example.test/?design=x", false},
		{"assignment", "design=x", false},
		{"path", "C:\\config\\sig=example", false},
		{"path-ampersand", "/tmp/a&sig=example", false},
	} {
		if got := pccopy.SecretLooking("VALUE", tc.value); got != tc.secret {
			t.Errorf("%s: SecretLooking = %t, want %t", tc.name, got, tc.secret)
		}
		file := filepath.Join(dir, tc.name+".txt")
		write(t, file, "value: "+tc.value)
		if tc.secret {
			want = append(want, file)
		}
	}
	slices.Sort(want)
	if got := pccopy.Suspects([]string{dir}); !slices.Equal(got, want) {
		t.Fatalf("suspects: %q, want %q", got, want)
	}
}

package pccopy_test

import (
	"testing"

	"github.com/Sebas1705/WinForge/internal/pccopy"
)

func TestEmptyPasswordLineIsNotSecretButFilledOneIs(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		secret     bool
	}{
		{"empty-then-next-line", "etp_server_password=\r\nhttp_server_password=\r\nhttp_server_port=80\r\n", false},
		{"empty-lf", "password=\nport=80\n", false},
		{"filled", "http_server_password=hunter22\r\nport=80\r\n", true},
		{"spaced", "password = hunter22", true},
		{"connection-string", "Server=x;Password=hunter22;", true},
	} {
		if got := pccopy.SecretLooking("VALUE", tc.text); got != tc.secret {
			t.Errorf("%s: SecretLooking = %t, want %t", tc.name, got, tc.secret)
		}
	}
}

package db

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Behavior against a real server is tested in payment-platform.
func TestOpenErrors(t *testing.T) {
	for name, url := range map[string]string{
		"empty":       "",
		"not a URL":   "postgres://u:topsecret@host:port/db",
		"unreachable": "postgres://u:topsecret@127.0.0.1:1/db",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", url)
			_, err := Open(t.Context(), fstest.MapFS{"migrations/00001_a.sql": {Data: []byte("-- +goose Up\nSELECT 1;\n")}})
			if err == nil {
				t.Fatal("no error")
			}
			if strings.Contains(err.Error(), "topsecret") {
				t.Fatalf("the error shows the password: %v", err)
			}
		})
	}
}

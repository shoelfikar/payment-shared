package config

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestXenditSecretKey(t *testing.T) {
	tests := []struct {
		name, key string
		ok        bool
	}{
		{"test key", "xnd_development_abc", true},
		{"live key", "xnd_production_abc", false},
		{"public key", "xnd_public_development_abc", false},
		{"unknown format", "abc", false},
		{"prefix only", "xnd_development_", false},
		{"leading space", " xnd_development_abc", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(xenditKeyEnv, tt.key)
			got, err := XenditSecretKey()
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok = %v", err, tt.ok)
			}
			if tt.ok && got != tt.key {
				t.Fatalf("got a different key")
			}
			if !tt.ok && got != "" {
				t.Fatal("returned a rejected key")
			}
		})
	}
}

func TestMustXenditSecretKeyStopsProcess(t *testing.T) {
	if os.Getenv("RUN_MUST") == "1" {
		MustXenditSecretKey()
		return
	}
	const live = "xnd_production_topsecret"
	cmd := exec.Command(os.Args[0], "-test.run=^TestMustXenditSecretKeyStopsProcess$")
	cmd.Env = append(os.Environ(), "RUN_MUST=1", xenditKeyEnv+"="+live)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("process kept running with a live key")
	}
	if !strings.Contains(string(out), "not a test mode key") {
		t.Fatalf("stopped for another reason: %s", out)
	}
	if strings.Contains(string(out), "topsecret") {
		t.Fatal("output contains the key")
	}
}

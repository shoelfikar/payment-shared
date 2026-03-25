package devcert

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	if Check(dir, "a") == nil {
		t.Fatal("accepted an empty folder")
	}
	if err := Write(dir, "a", "b"); err != nil {
		t.Fatal(err)
	}
	if err := Check(dir, "a", "b"); err != nil {
		t.Fatal(err)
	}
	if Check(dir, "a", "b", "c") == nil {
		t.Fatal("accepted a service without a certificate")
	}
	info, err := os.Stat(filepath.Join(dir, "a", "tls.key"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("tls.key has mode %v", info.Mode().Perm())
	}
	// Only b moves to a new CA, so a and b cannot talk to each other.
	if err := Write(dir, "b"); err != nil {
		t.Fatal(err)
	}
	if Check(dir, "a", "b") == nil {
		t.Fatal("accepted certificates from two CAs")
	}
}

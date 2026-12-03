package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadReadsFileOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")

	if _, err := Load(path); err == nil {
		t.Fatal("Load of a missing file succeeded")
	}
	if err := os.WriteFile(path, []byte("server:\n  port: 1313\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := Load(path)
	if err != nil {
		t.Fatalf("a failed load must not be cached: %v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	second, err := Load(path)
	if err != nil {
		t.Fatalf("Load re-read the file: %v", err)
	}
	if first != second {
		t.Error("Load returned a different config on the second call")
	}
}

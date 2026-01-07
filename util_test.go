package velo

import (
	"os"
	"testing"
)

func TestWritePrivateFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "util-test-*")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	path := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(path)

	data := []byte("secret data")
	if err := writePrivateFile(path, data); err != nil {
		t.Fatalf("writePrivateFile failed: %v", err)
	}

	// Verify permissions
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat failed: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("expected permissions 0600, got %v", info.Mode().Perm())
	}

	// Verify content
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if string(got) != string(data) {
		t.Errorf("expected content %s, got %s", string(data), string(got))
	}
}

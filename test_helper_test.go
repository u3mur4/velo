package velo

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"gitea.morix.site/velo/losetup"
	"github.com/jaypipes/ghw"
)

const (
	testPassword = "test-password-123"
	MB           = 1024 * 1024
	cacheDir     = "/tmp/velo-test-cache"
)

// setupTestDisk creates a sparse file of the given size in bytes, attaches it to a loop device,
// and optionally initializes it with LUKS2.
func setupTestDisk(t *testing.T, sizeBytes int64, luksHeaderSize int64) (*ghw.Disk, func()) {
	t.Helper()

	cacheName := fmt.Sprintf("disk_%d_%d.img", sizeBytes, luksHeaderSize)
	cachePath := filepath.Join(cacheDir, cacheName)

	_ = os.MkdirAll(cacheDir, 0755)

	// Create and format if not in cache
	if _, err := os.Stat(cachePath); os.IsNotExist(err) {
		t.Logf("Cache miss for %s, formatting...", cacheName)
		prepareCachedDisk(t, cachePath, sizeBytes, luksHeaderSize)
	}

	// Create a temporary file for the test
	tmpFile, err := os.CreateTemp("", "velo-test-disk-*")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()

	// Copy from cache
	if err := copyFile(cachePath, tmpPath); err != nil {
		os.Remove(tmpPath)
		t.Fatalf("failed to copy cached disk: %v", err)
	}

	// Attach to loop device
	dev, err := losetup.Attach(tmpPath, 0, false)
	if err != nil {
		os.Remove(tmpPath)
		t.Fatalf("failed to attach loop device: %v", err)
	}

	disk := &ghw.Disk{
		Name:         filepath.Base(dev.Path()),
		SizeBytes:    uint64(sizeBytes),
		SerialNumber: "TEST-SER-123",
		WWN:          "TEST-WWN-123",
	}

	cleanup := func() {
		if err := dev.Detach(); err != nil {
			t.Errorf("failed to detach loop device %s: %v", dev.Path(), err)
		}
		if err := os.Remove(tmpPath); err != nil {
			t.Errorf("failed to remove temp file %s: %v", tmpPath, err)
		}
	}

	return disk, cleanup
}

func prepareCachedDisk(t *testing.T, targetPath string, sizeBytes int64, luksHeaderSize int64) {
	tmpPath := targetPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		t.Fatalf("failed to create cache temp file: %v", err)
	}
	if err := f.Truncate(sizeBytes); err != nil {
		f.Close()
		os.Remove(tmpPath)
		t.Fatalf("failed to truncate cache temp file: %v", err)
	}
	f.Close()

	if luksHeaderSize > 0 {
		dev, err := losetup.Attach(tmpPath, 0, false)
		if err != nil {
			os.Remove(tmpPath)
			t.Fatalf("failed to attach loop for cache format: %v", err)
		}
		defer dev.Detach()

		sectors := luksHeaderSize / 512
		cmd := exec.Command("cryptsetup", "luksFormat", "--type", "luks2", "--offset", fmt.Sprintf("%d", sectors), "--batch-mode", "--key-file", "-", dev.Path())
		cmd.Stdin = bytes.NewBufferString(testPassword)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("failed to LUKS format cache disk: %v\nOutput: %s", err, string(output))
		}
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		t.Fatalf("failed to move formatted disk to cache: %v", err)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}

func writePattern(t *testing.T, path string, offset int64, size int64) []byte {
	t.Helper()
	pattern := make([]byte, size)
	if _, err := rand.Read(pattern); err != nil {
		t.Fatalf("failed to generate random pattern: %v", err)
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0644)
	if err != nil {
		t.Fatalf("failed to open file for writing pattern: %v", err)
	}
	defer f.Close()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		t.Fatalf("failed to seek: %v", err)
	}

	if _, err := f.Write(pattern); err != nil {
		t.Fatalf("failed to write pattern: %v", err)
	}

	return pattern
}

func verifyPattern(t *testing.T, path string, offset int64, expected []byte) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open file for verifying pattern: %v", err)
	}
	defer f.Close()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		t.Fatalf("failed to seek: %v", err)
	}

	actual := make([]byte, len(expected))
	if _, err := io.ReadFull(f, actual); err != nil {
		t.Fatalf("failed to read pattern: %v", err)
	}

	if !bytes.Equal(actual, expected) {
		t.Errorf("pattern mismatch at offset %d", offset)
	}
}

func waitForFile(path string, timeout time.Duration) error {
	start := time.Now()
	for time.Since(start) < timeout {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for file %s", path)
}

func formatExt4(t *testing.T, path string) {
	t.Helper()
	cmd := exec.Command("mkfs.ext4", "-F", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mkfs.ext4 failed: %v\nOutput: %s", err, string(output))
	}
}

func mount(t *testing.T, source, target string) {
	t.Helper()
	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatalf("failed to create mount point: %v", err)
	}
	cmd := exec.Command("mount", source, target)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mount failed: %v\nOutput: %s", err, string(output))
	}
}

func unmount(t *testing.T, target string) {
	t.Helper()
	cmd := exec.Command("umount", target)
	if _, err := cmd.CombinedOutput(); err != nil {
		// Retry once if busy
		time.Sleep(500 * time.Millisecond)
		cmd = exec.Command("umount", target)
		if output2, err2 := cmd.CombinedOutput(); err2 != nil {
			t.Errorf("unmount failed: %v\nOutput: %s", err2, string(output2))
		}
	}
}

func luksOpen(t *testing.T, device, name string) {
	t.Helper()
	cmd := exec.Command("cryptsetup", "luksOpen", "--batch-mode", "--key-file", "-", device, name)
	cmd.Stdin = bytes.NewBufferString(testPassword)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("luksOpen failed: %v\nOutput: %s", err, string(output))
	}
}

func luksClose(t *testing.T, name string) {
	t.Helper()
	cmd := exec.Command("cryptsetup", "luksClose", name)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("luksClose failed: %v\nOutput: %s", err, string(output))
	}
}

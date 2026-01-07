package losetup

import (
	"os"
	"testing"
	"time"
)

const MB = 1024 * 1024

func TestLosetup(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	// Create a temporary file
	tmpFile, err := os.CreateTemp("", "losetup-test-*")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if err := os.Truncate(tmpPath, 1*MB); err != nil {
		t.Fatalf("failed to truncate temp file: %v", err)
	}
	tmpFile.Close()

	// Test GetFree, Attach, Detach
	dev, err := Attach(tmpPath, 0, false)
	if err != nil {
		t.Fatalf("failed to attach: %v", err)
	}

	// Verify it's in FindAssociatedForFile
	devices, err := FindAssociatedForFile(tmpPath)
	if err != nil {
		t.Fatalf("FindAssociatedForFile failed: %v", err)
	}
	found := false
	for _, d := range devices {
		if d.Path() == dev.Path() {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("attached device %s not found in associated devices for %s", dev.Path(), tmpPath)
	}

	// Test Detach
	if err := dev.Detach(); err != nil {
		t.Fatalf("failed to detach: %v", err)
	}

	// Wait a bit for sysfs/udev to update
	time.Sleep(200 * time.Millisecond)

	// Verify it's NO LONGER in FindAssociatedForFile
	devices, err = FindAssociatedForFile(tmpPath)
	if err != nil {
		t.Fatalf("FindAssociatedForFile failed after detach: %v", err)
	}
	for _, d := range devices {
		if d.Path() == dev.Path() {
			t.Errorf("detached device %s still found in associated devices for %s", dev.Path(), tmpPath)
		}
	}
}

func TestDeviceAddRemove(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	// This is a bit risky as it might pick a number that exists.
	// But GetFree gives us a safe one.
	dev, err := GetFree()
	if err != nil {
		t.Fatalf("GetFree failed: %v", err)
	}

	// Remove it (might fail if it just exists but let's see)
	_ = dev.Remove()

	// Add it
	if err := dev.Add(); err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	// Remove it
	if err := dev.Remove(); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
}

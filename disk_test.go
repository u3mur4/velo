package velo

import (
	"os"
	"testing"
)

func TestGetLUKSHeaderSize(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	tests := []struct {
		name       string
		headerSize int64
	}{
		{"4MB Header", 4 * MB},
		{"16MB Header", 16 * MB},
		{"32MB Header", 32 * MB},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			disk, cleanup := setupTestDisk(t, 64*MB, tt.headerSize)
			defer cleanup()

			path := GetDevicePath(disk)
			got, err := GetLUKSHeaderSize(path)
			if err != nil {
				t.Fatalf("GetLUKSHeaderSize failed: %v", err)
			}

			if got != tt.headerSize {
				t.Errorf("expected header size %d, got %d", tt.headerSize, got)
			}
		})
	}
}

func TestIsLockable(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	// Case 1: LUKS Disk
	diskLUKS, cleanupLUKS := setupTestDisk(t, 32*MB, 16*MB)
	defer cleanupLUKS()

	lockable, err := IsLockable(diskLUKS)
	if err != nil {
		t.Fatalf("IsLockable failed for LUKS disk: %v", err)
	}
	if !lockable {
		t.Errorf("expected LUKS disk to be lockable")
	}

	// Case 2: Non-LUKS Disk (Raw)
	diskRaw, cleanupRaw := setupTestDisk(t, 32*MB, 0)
	defer cleanupRaw()

	lockable, err = IsLockable(diskRaw)
	if err != nil {
		t.Fatalf("IsLockable failed for raw disk: %v", err)
	}
	if lockable {
		t.Errorf("expected raw disk NOT to be lockable")
	}
}

func TestFindDisk(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	disk, cleanup := setupTestDisk(t, 32*MB, 0)
	defer cleanup()

	// Find by Name
	opts := DiskFilterOptions{Name: disk.Name}
	found, err := FindDisk(opts)
	if err != nil {
		t.Fatalf("FindDisk by Name failed: %v", err)
	}
	if found.Name != disk.Name {
		t.Errorf("expected disk name %s, got %s", disk.Name, found.Name)
	}
}

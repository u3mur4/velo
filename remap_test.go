package velo

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestRemapCreateRemove(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	headerSize := int64(16 * MB)
	disk, cleanup := setupTestDisk(t, 64*MB, headerSize)
	defer cleanup()

	// 1. Lock the disk
	if err := Lock(disk, testPassword); err != nil {
		t.Fatalf("Lock failed: %v", err)
	}

	// 2. Create virtual device
	if err := Create(disk, testPassword); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	defer Remove(disk)

	virtualPath := fmt.Sprintf("/dev/mapper/%s", GetVirtualName(disk))

	// Check if virtual device exists (wait for udev)
	if err := waitForFile(virtualPath, 5*time.Second); err != nil {
		t.Fatalf("virtual device %s not found: %v", virtualPath, err)
	}

	// 3. Write data to virtual device
	// Body starts after headerSize on the virtual device too (it's a 2-segment map)
	// Segment 1: Header (0 to headerSize)
	// Segment 2: Body (headerSize to end)
	// Let's write to the body area on the virtual device.
	bodyOffset := headerSize + 1024 // 1KB into the body
	pattern := writePattern(t, virtualPath, bodyOffset, 4096)

	// Verify reading it back from virtual device
	verifyPattern(t, virtualPath, bodyOffset, pattern)

	// 4. Remove virtual device
	if err := Remove(disk); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}

	// 5. Unlock the disk
	if err := Unlock(disk, testPassword); err != nil {
		t.Fatalf("Unlock failed: %v", err)
	}

	// 6. CROSS-VERIFICATION: Verify data on the RAW device
	// On the raw device, the body starts at headerSize.
	// So bodyOffset (which was absolute on virtual) should be the same on raw.
	rawPath := GetDevicePath(disk)
	verifyPattern(t, rawPath, bodyOffset, pattern)
}

func TestRemapHeaderIntegrity(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	headerSize := int64(16 * MB)
	disk, cleanup := setupTestDisk(t, 64*MB, headerSize)
	defer cleanup()

	// Save original header
	originalHeader, err := readRegion(disk, 0, int(headerSize))
	if err != nil {
		t.Fatalf("failed to read original header: %v", err)
	}

	// 1. Lock
	if err := Lock(disk, testPassword); err != nil {
		t.Fatalf("Lock failed: %v", err)
	}

	// 2. Create
	if err := Create(disk, testPassword); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	defer Remove(disk)

	virtualPath := fmt.Sprintf("/dev/mapper/%s", GetVirtualName(disk))

	// 3. Verify header on virtual device matches original LUKS header (wait for udev)
	if err := waitForFile(virtualPath, 5*time.Second); err != nil {
		t.Fatalf("virtual device %s not found: %v", virtualPath, err)
	}
	verifyPattern(t, virtualPath, 0, originalHeader)
}

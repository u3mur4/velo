package velo

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestEndToEnd(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	diskSize := int64(512 * MB)
	headerSize := int64(16 * MB)
	disk, cleanup := setupTestDisk(t, diskSize, headerSize)
	defer cleanup()

	virtualName := GetVirtualName(disk)
	var pattern []byte
	var mountPoint string

	// Phase 1: Write Through Velo
	t.Run("WriteThroughVelo", func(t *testing.T) {
		// 1. Lock the disk (Hiding the LUKS header)
		if err := Lock(disk, testPassword); err != nil {
			t.Fatalf("Lock failed: %v", err)
		}

		// 2. Create virtual device (Exposing the decrypted header)
		if err := Create(disk, testPassword); err != nil {
			t.Fatalf("Create failed: %v", err)
		}
		defer Remove(disk)

		virtualPath := fmt.Sprintf("/dev/mapper/%s", virtualName)
		if err := waitForFile(virtualPath, 5*time.Second); err != nil {
			t.Fatalf("virtual device %s not found: %v", virtualPath, err)
		}

		// 3. Open as LUKS
		decryptedName := virtualName + "_decrypted"
		decryptedPath := "/dev/mapper/" + decryptedName
		luksOpen(t, virtualPath, decryptedName)
		defer luksClose(t, decryptedName)

		if err := waitForFile(decryptedPath, 5*time.Second); err != nil {
			t.Fatalf("decrypted device %s not found: %v", decryptedPath, err)
		}

		// 4. Format and Write
		formatExt4(t, decryptedPath)

		var err error
		mountPoint, err = os.MkdirTemp("", "velo-test-mnt-*")
		if err != nil {
			t.Fatalf("failed to create temp mount point: %v", err)
		}
		defer os.RemoveAll(mountPoint)

		mount(t, decryptedPath, mountPoint)
		defer unmount(t, mountPoint)

		testFile := mountPoint + "/test-data.bin"
		dataSize := int64(100 * MB)
		t.Logf("Writing %d MB of data to %s", dataSize/MB, testFile)
		pattern = writePattern(t, testFile, 0, dataSize)

		verifyPattern(t, testFile, 0, pattern)
	})

	// Phase 2: Verify Direct Access
	t.Run("VerifyDirectAccess", func(t *testing.T) {
		if len(pattern) == 0 {
			t.Fatal("Pattern not generated in previous step")
		}

		// 6. Unlock the raw disk and verify we can open it DIRECTLY
		if err := Unlock(disk, testPassword); err != nil {
			t.Fatalf("Unlock failed: %v", err)
		}

		rawPath := GetDevicePath(disk)
		directName := virtualName + "_direct"
		directPath := "/dev/mapper/" + directName

		t.Log("Verifying raw disk can be opened directly as LUKS after Unlock")
		luksOpen(t, rawPath, directName)
		defer luksClose(t, directName)

		if err := waitForFile(directPath, 5*time.Second); err != nil {
			t.Fatalf("direct decrypted device %s not found: %v", directPath, err)
		}

		// Mount and verify
		mount(t, directPath, mountPoint)
		defer unmount(t, mountPoint)

		t.Log("Verifying data integrity on direct mount")
		verifyPattern(t, mountPoint+"/test-data.bin", 0, pattern)
	})
}

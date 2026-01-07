package velo

import (
	"os"
	"testing"
)

func TestLockUnlock(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	headerSize := int64(16 * MB)
	disk, cleanup := setupTestDisk(t, 64*MB, headerSize)
	defer cleanup()

	// Initial state: Lockable (is LUKS)
	lockable, _ := IsLockable(disk)
	if !lockable {
		t.Fatal("disk should be lockable initially")
	}

	// 1. Lock
	if err := Lock(disk, testPassword); err != nil {
		t.Fatalf("Lock failed: %v", err)
	}

	// Verify locked status
	lockable, _ = IsLockable(disk)
	if lockable {
		t.Error("disk should NOT be lockable after Lock")
	}

	// 2. Unlock
	if err := Unlock(disk, testPassword); err != nil {
		t.Fatalf("Unlock failed: %v", err)
	}

	// Verify unlocked status
	lockable, _ = IsLockable(disk)
	if !lockable {
		t.Error("disk should be lockable again after Unlock")
	}

	// Verify header size is still correct
	gotHeaderSize, err := GetLUKSHeaderSize(GetDevicePath(disk))
	if err != nil {
		t.Fatalf("failed to get header size after unlock: %v", err)
	}
	if gotHeaderSize != headerSize {
		t.Errorf("header size changed after unlock: expected %d, got %d", headerSize, gotHeaderSize)
	}
}

func TestToggle(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	disk, cleanup := setupTestDisk(t, 64*MB, 16*MB)
	defer cleanup()

	// 1. Toggle (should Lock)
	if err := Toggle(disk, testPassword); err != nil {
		t.Fatalf("Toggle(Lock) failed: %v", err)
	}
	lockable, _ := IsLockable(disk)
	if lockable {
		t.Error("expected disk to be locked after Toggle")
	}

	// 2. Toggle (should Unlock)
	if err := Toggle(disk, testPassword); err != nil {
		t.Fatalf("Toggle(Unlock) failed: %v", err)
	}
	lockable, _ = IsLockable(disk)
	if !lockable {
		t.Error("expected disk to be unlocked after Toggle")
	}
}

func TestUnlockWrongPassword(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	disk, cleanup := setupTestDisk(t, 64*MB, 16*MB)
	defer cleanup()

	if err := Lock(disk, testPassword); err != nil {
		t.Fatalf("Lock failed: %v", err)
	}

	// Try to unlock with wrong password
	err := Unlock(disk, "wrong-password")
	if err == nil {
		t.Error("Unlock with wrong password should have failed")
	}
}

func TestLockAlreadyLocked(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	disk, cleanup := setupTestDisk(t, 64*MB, 16*MB)
	defer cleanup()

	// 1. First Lock
	if err := Lock(disk, testPassword); err != nil {
		t.Fatalf("First Lock failed: %v", err)
	}

	// 2. Second Lock (should fail because GetLUKSHeaderSize will fail)
	err := Lock(disk, testPassword)
	if err == nil {
		t.Error("Lock on already locked disk should have failed")
	}

	// 3. INTEGRITY CHECK: Verify it's STILL locked (no LUKS signature)
	lockable, _ := IsLockable(disk)
	if lockable {
		t.Error("disk state corrupted: it should still be locked after failed Lock attempt")
	}
}

func TestUnlockAlreadyUnlocked(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	disk, cleanup := setupTestDisk(t, 64*MB, 16*MB)
	defer cleanup()

	// Disk is already unlocked (it has LUKS signature)
	// Unlock should fail because it won't find the signature in the "decrypted" data (which is already plaintext)
	err := Unlock(disk, testPassword)
	if err == nil {
		t.Error("Unlock on already unlocked disk should have failed")
	}

	// 2. INTEGRITY CHECK: Verify it's STILL unlocked (valid LUKS signature)
	lockable, _ := IsLockable(disk)
	if !lockable {
		t.Error("disk state corrupted: it should still be unlocked after failed Unlock attempt")
	}

	// Verify header size is still readable
	_, err = GetLUKSHeaderSize(GetDevicePath(disk))
	if err != nil {
		t.Errorf("disk state corrupted: failed to read LUKS header after failed Unlock attempt: %v", err)
	}
}

package velo

import (
	"os"
	"testing"
)

func TestVeilState(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("skipping test; must be run as root")
	}

	headerSize := int64(16 * MB)
	disk, cleanup := setupTestDisk(t, 64*MB, headerSize)
	defer cleanup()

	// Initial state check
	t.Run("InitialState", func(t *testing.T) {
		lockable, err := IsLockable(disk)
		if err != nil {
			t.Fatalf("IsLockable failed: %v", err)
		}
		if !lockable {
			t.Fatal("disk should be lockable initially (is LUKS)")
		}
	})

	t.Run("LockUnlockFlow", func(t *testing.T) {
		// 1. Lock
		if err := Lock(disk, testPassword); err != nil {
			t.Fatalf("Lock failed: %v", err)
		}

		// Verify locked status
		lockable, err := IsLockable(disk)
		if err != nil {
			t.Fatalf("IsLockable failed after Lock: %v", err)
		}
		if lockable {
			t.Error("disk should NOT be lockable after Lock (should be raw/hidden)")
		}

		// 2. Unlock
		if err := Unlock(disk, testPassword); err != nil {
			t.Fatalf("Unlock failed: %v", err)
		}

		// Verify unlocked status
		lockable, err = IsLockable(disk)
		if err != nil {
			t.Fatalf("IsLockable failed after Unlock: %v", err)
		}
		if !lockable {
			t.Error("disk should be lockable again after Unlock (should be LUKS)")
		}

		// Verify header size is still correct
		gotHeaderSize, err := GetLUKSHeaderSize(GetDevicePath(disk))
		if err != nil {
			t.Fatalf("failed to get header size after unlock: %v", err)
		}
		if gotHeaderSize != headerSize {
			t.Errorf("header size changed after unlock: expected %d, got %d", headerSize, gotHeaderSize)
		}
	})

	t.Run("ToggleFlow", func(t *testing.T) {
		// Expect unlocked (LUKS) at start of this subtest because previous flow unlocked it
		// 1. Toggle -> Lock
		if err := Toggle(disk, testPassword); err != nil {
			t.Fatalf("Toggle(Lock) failed: %v", err)
		}
		lockable, _ := IsLockable(disk)
		if lockable {
			t.Error("expected disk to be locked after Toggle")
		}

		// 2. Toggle -> Unlock
		if err := Toggle(disk, testPassword); err != nil {
			t.Fatalf("Toggle(Unlock) failed: %v", err)
		}
		lockable, _ = IsLockable(disk)
		if !lockable {
			t.Error("expected disk to be unlocked after Toggle")
		}
	})

	t.Run("NegativeCases", func(t *testing.T) {
		// Case: Unlock with wrong password
		t.Run("UnlockWrongPassword", func(t *testing.T) {
			// Ensure locked first
			if err := Lock(disk, testPassword); err != nil {
				t.Fatalf("setup Lock failed: %v", err)
			}
			defer Unlock(disk, testPassword) // Restore state for other tests if needed

			err := Unlock(disk, "wrong-password")
			if err == nil {
				t.Error("Unlock with wrong password should have failed")
			}
		})

		// Case: Lock already locked
		t.Run("LockAlreadyLocked", func(t *testing.T) {
			// Ensure it is locked (previous defer might have unlocked it, or not if it failed)
			// Let's force a defined state: UNLOCKED first
			if lockable, _ := IsLockable(disk); !lockable {
				Unlock(disk, testPassword)
			}
			// Now Lock it
			if err := Lock(disk, testPassword); err != nil {
				t.Fatalf("Lock setup failed: %v", err)
			}

			// Try to Lock again
			err := Lock(disk, testPassword)
			if err == nil {
				t.Error("Lock on already locked disk should have failed")
			}

			// Restore to Unlocked for next tests/cleanup
			Unlock(disk, testPassword)
		})

		// Case: Unlock already unlocked
		t.Run("UnlockAlreadyUnlocked", func(t *testing.T) {
			// Ensure Unlocked
			if lockable, _ := IsLockable(disk); !lockable {
				Unlock(disk, testPassword)
			}

			err := Unlock(disk, testPassword)
			if err == nil {
				t.Error("Unlock on already unlocked disk should have failed")
			}
		})
	})
}

package diskremap

import (
	"fmt"

	"github.com/jaypipes/ghw"
)

func xorWithIndex(data []byte) []byte {
	Log.Debug("Applying XOR obfuscation")
	out := make([]byte, len(data))
	copy(out, data)
	for i, b := range out {
		out[i] = b ^ uint8(0x22+i)
	}
	return out
}

func Lock(disk *ghw.Disk) error {
	Log.WithField("disk", disk.Name).Info("Locking disk")
	status, err := Status(disk)
	if err != nil {
		Log.WithError(err).Error("Failed to check disk status for lock")
		return err
	}

	if !status.HasSignature {
		err := fmt.Errorf("disk is already locked")
		Log.Error(err)
		return err
	}

	return Toogle(disk)
}

func Unlock(disk *ghw.Disk) error {
	Log.WithField("disk", disk.Name).Info("Unlocking disk")
	status, err := Status(disk)
	if err != nil {
		Log.WithError(err).Error("Failed to check disk status for unlock")
		return err
	}

	if status.HasSignature {
		err := fmt.Errorf("disk is already unlocked")
		Log.Error(err)
		return err
	}

	return Toogle(disk)
}

func Toogle(disk *ghw.Disk) error {
	Log.WithField("disk", disk.Name).Debug("Toggling obfuscation state")
	data, err := readFirstMiB(disk)
	if err != nil {
		Log.WithError(err).Error("Failed to read disk header for toggle")
		return err
	}

	xorData := xorWithIndex(data)

	err = writeFirstMiB(disk, xorData)
	if err != nil {
		Log.WithError(err).Error("Failed to write obfuscated header to disk")
		return err
	}
	Log.WithField("disk", disk.Name).Debug("Disk toggle completed")
	return nil
}

package velo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"fmt"

	"github.com/jaypipes/ghw"
	"github.com/sirupsen/logrus"
)

func transform(disk *ghw.Disk, data []byte, password string) ([]byte, error) {
	if password == "" {
		return nil, fmt.Errorf("password cannot be empty")
	}

	metadataSalt := disk.SerialNumber + disk.WWN
	Log.WithFields(logrus.Fields{
		"disk": disk.Name,
		"algo": "aes",
	}).Debug("Applying data transformation")

	key := sha256.Sum256([]byte(password))
	nonce := sha256.Sum256([]byte(metadataSalt))

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}

	stream := cipher.NewCTR(block, nonce[:aes.BlockSize])
	out := make([]byte, len(data))
	stream.XORKeyStream(out, data)
	return out, nil
}

func Lock(disk *ghw.Disk, password string) error {
	Log.WithFields(logrus.Fields{
		"disk": disk.Name,
	}).Info("Locking disk")

	// Strict Forensic Safety Check
	if err := CheckForensicSafety(disk); err != nil {
		Log.WithError(err).Error("Locking blocked for forensic safety")
		return err
	}

	// 1. Lock Header (4MB)
	headerData, err := prepareRegion(disk, 0, DefaultHeaderSize, password, false)
	if err != nil {
		return err
	}
	return WriteRegion(disk, 0, headerData)
}

func Unlock(disk *ghw.Disk, password string) error {
	Log.WithFields(logrus.Fields{
		"disk": disk.Name,
	}).Info("Unlocking disk")

	// 1. Unlock Header (4MB)
	headerData, err := prepareRegion(disk, 0, DefaultHeaderSize, password, true)
	if err != nil {
		return err
	}
	return WriteRegion(disk, 0, headerData)
}

// Toggle toggles the obfuscation state of the disk.
func Toggle(disk *ghw.Disk, password string) error {
	status, err := Status(disk)
	if err != nil {
		return err
	}

	if status.HasSignature {
		return Lock(disk, password)
	}
	return Unlock(disk, password)
}

// prepareRegion prepares a disk region by reading, transforming, and optionally verifying it.
// reveal: true if we expect a valid signature after transformation (unlocking).
func prepareRegion(disk *ghw.Disk, offset int64, size int, password string, reveal bool) ([]byte, error) {
	data, err := ReadRegion(disk, offset, size)
	if err != nil {
		Log.WithError(err).Error("Failed to read disk region")
		return nil, err
	}

	transformedData, err := transform(disk, data, password)
	if err != nil {
		Log.WithError(err).Error("Failed to transform data")
		return nil, err
	}

	// Verify signature
	hasSig, err := HasSignature(transformedData)
	if err != nil {
		Log.WithError(err).Warn("Signature verification failed")
	} else {
		if reveal && !hasSig {
			err := fmt.Errorf("sanity check failed: de-obfuscated data does NOT contain a valid signature (wrong password?)")
			Log.WithError(err).Warn("Cannot reveal signature")
			return nil, err
		}
		if !reveal && hasSig {
			err := fmt.Errorf("sanity check failed: data STILL contains a valid signature after obfuscation")
			Log.WithError(err).Warn("Cannot hide signature")
			return nil, err
		}
	}

	return transformedData, nil
}

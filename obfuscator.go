package velo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"fmt"
	"os"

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

	// 1. Prepare Header (automatically detects size for locking)
	headerData, err := prepareRegion(disk, 0, password, false)
	if err != nil {
		return err
	}
	return WriteRegion(disk, 0, headerData)
}

func Unlock(disk *ghw.Disk, password string) error {
	Log.WithFields(logrus.Fields{
		"disk": disk.Name,
	}).Info("Unlocking disk")

	headerData, err := GetUnveiledHeader(disk, password)
	if err != nil {
		return err
	}

	return WriteRegion(disk, 0, headerData)
}

// GetUnveiledHeader probes, detects, and returns the de-obfuscated LUKS header.
// It handles headers of any size (probes 16MB first, then re-fetches exact size).
func GetUnveiledHeader(disk *ghw.Disk, password string) ([]byte, error) {
	// 1. Initial Probe (16MB)
	data, err := prepareRegion(disk, DefaultHeaderSize, password, true)
	if err != nil {
		return nil, err
	}

	// 2. Detect Real Header Size from probe data
	tmpPath, err := WriteBytesToDevShm(disk.Name+".probe", data)
	if err != nil {
		return nil, err
	}
	realSize, detectErr := GetLUKSHeaderSize(tmpPath)
	os.Remove(tmpPath)

	if detectErr != nil {
		return nil, detectErr
	}

	// 3. Re-read if necessary
	// If the detected size is larger than our probe, we must re-fetch the whole thing
	if realSize > int64(len(data)) {
		Log.WithFields(logrus.Fields{
			"probe":    len(data),
			"required": realSize,
		}).Info("Header exceeds probe size, re-fetching exact region")
		data, err = prepareRegion(disk, int(realSize), password, true)
		if err != nil {
			return nil, err
		}
	}

	return data[:realSize], nil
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
// size: if 0 and reveal is false, it automatically detects LUKS header size.
// reveal: true if we expect a valid signature after transformation (unlocking).
func prepareRegion(disk *ghw.Disk, size int, password string, reveal bool) ([]byte, error) {
	if size == 0 && !reveal {
		headerSize, err := GetLUKSHeaderSize(fmt.Sprintf("/dev/%s", disk.Name))
		if err != nil {
			return nil, err
		}
		size = int(headerSize)
	}

	data, err := ReadRegion(disk, 0, size)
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
			err := fmt.Errorf("sanity check failed: de-obfuscated data does NOT contain a valid signature (wrong password or not locked?)")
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

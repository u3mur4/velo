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
	logger.WithFields(logrus.Fields{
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
	logger.WithFields(logrus.Fields{
		"disk": disk.Name,
	}).Info("Locking disk")

	// 1. Prepare Header (automatically detects size for locking)
	headerData, err := prepareRegion(disk, 0, password, false)
	if err != nil {
		return err
	}
	return writeRegion(disk, 0, headerData)
}

func Unlock(disk *ghw.Disk, password string) error {
	logger.WithFields(logrus.Fields{
		"disk": disk.Name,
	}).Info("Unlocking disk")

	headerData, err := getUnveiledHeader(disk, password)
	if err != nil {
		return err
	}

	return writeRegion(disk, 0, headerData)
}

// getUnveiledHeader probes, detects, and returns the decrypted LUKS header.
// It handles headers of any size (probes 16MB first, then re-fetches exact size).
func getUnveiledHeader(disk *ghw.Disk, password string) ([]byte, error) {
	// 1. Initial Probe (16MB)
	data, err := prepareRegion(disk, DefaultHeaderSize, password, true)
	if err != nil {
		return nil, err
	}

	// 2. Detect Real Header Size from probe data
	tmpPath, err := writeBytesToDevShm(disk.Name+".probe", data)
	if err != nil {
		return nil, err
	}
	realSize, detectErr := getLUKSHeaderSize(tmpPath)
	os.Remove(tmpPath)

	if detectErr != nil {
		return nil, detectErr
	}

	// 3. Re-read if necessary
	// If the detected size is larger than our probe, we must re-fetch the whole thing
	if realSize > int64(len(data)) {
		logger.WithFields(logrus.Fields{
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

// Toggle toggles the encrypted state of the disk.
func Toggle(disk *ghw.Disk, password string) error {
	hasSig, err := HasLUKS2SignatureOnDisk(disk)
	if err != nil {
		return err
	}

	if hasSig {
		return Lock(disk, password)
	}
	return Unlock(disk, password)
}

// prepareRegion prepares a disk region by reading, transforming, and optionally verifying it.
// size: if 0 and reveal is false, it automatically detects LUKS header size.
// reveal: true if we expect a valid signature after transformation (unlocking).
func prepareRegion(disk *ghw.Disk, size int, password string, reveal bool) ([]byte, error) {
	if size == 0 && !reveal {
		headerSize, err := getLUKSHeaderSize(fmt.Sprintf("/dev/%s", disk.Name))
		if err != nil {
			return nil, err
		}
		size = int(headerSize)
	}

	data, err := readRegion(disk, 0, size)
	if err != nil {
		logger.WithError(err).Error("Failed to read disk region")
		return nil, err
	}

	transformedData, err := transform(disk, data, password)
	if err != nil {
		logger.WithError(err).Error("Failed to transform data")
		return nil, err
	}

	// Verify signature
	hasSig := hasLUKS2Signature(transformedData)
	if reveal && !hasSig {
		err := fmt.Errorf("sanity check failed: decrypted data does NOT contain a valid signature (wrong password or not encrypted?)")
		logger.WithError(err).Warn("Cannot reveal signature")
		return nil, err
	}
	if !reveal && hasSig {
		err := fmt.Errorf("sanity check failed: data STILL contains a valid signature after encryption")
		logger.WithError(err).Warn("Cannot hide signature")
		return nil, err
	}

	return transformedData, nil
}

package velo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"fmt"

	"github.com/jaypipes/ghw"
	"github.com/sirupsen/logrus"
)

func crypt(disk *ghw.Disk, data []byte, password string) ([]byte, error) {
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

// Lock obfuscates the LUKS2 signature on the disk by encrypting the header area.
func Lock(disk *ghw.Disk, password string) error {
	logger.WithFields(logrus.Fields{
		"disk": disk.Name,
	}).Info("Locking disk")

	// 1. Detect Header Size
	headerSize, err := GetLUKSHeaderSize(GetDevicePath(disk))
	if err != nil {
		return err
	}

	// 2. Read
	data, err := readRegion(disk, 0, int(headerSize))
	if err != nil {
		return err
	}

	// 3. Transform (Encrypt)
	encryptedData, err := crypt(disk, data, password)
	if err != nil {
		return err
	}

	// 4. Verify signature is gone
	if hasLUKS2Signature(encryptedData) {
		err := fmt.Errorf("sanity check failed: data STILL contains a valid signature after encryption")
		logger.WithError(err).Warn("Cannot hide signature")
		return err
	}

	// 5. Write
	return writeRegion(disk, 0, encryptedData)
}

// Unlock restores the LUKS2 signature on the disk by decrypting the header area.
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
func getUnveiledHeader(disk *ghw.Disk, password string) ([]byte, error) {
	// 1. Probe (Initial 16MB)
	data, err := readRegion(disk, 0, defaultHeaderSize)
	if err != nil {
		return nil, err
	}

	// 2. Transform (Decrypt)
	decryptedData, err := crypt(disk, data, password)
	if err != nil {
		return nil, err
	}

	// 3. Detect Real Size
	realSize, err := ParseLUKSHeaderSize(decryptedData)
	if err != nil {
		return nil, err
	}

	// 4. Re-read if necessary
	if realSize > int64(len(decryptedData)) {
		logger.WithFields(logrus.Fields{
			"probe":    len(decryptedData),
			"required": realSize,
		}).Info("Header exceeds probe size, re-fetching exact region")

		data, err = readRegion(disk, 0, int(realSize))
		if err != nil {
			return nil, err
		}
		decryptedData, err = crypt(disk, data, password)
		if err != nil {
			return nil, err
		}
	} else {
		decryptedData = decryptedData[:realSize]
	}

	// 5. Verify signature
	if !hasLUKS2Signature(decryptedData) {
		err := fmt.Errorf("sanity check failed: decrypted data does NOT contain a valid signature (wrong password or not encrypted?)")
		logger.WithError(err).Warn("Cannot reveal signature")
		return nil, err
	}

	return decryptedData, nil
}

// Toggle locks or unlocks a disk based on its IsLockable status.
func Toggle(disk *ghw.Disk, password string) error {
	lockable, err := IsLockable(disk)
	if err != nil {
		return err
	}

	if lockable {
		return Lock(disk, password)
	}
	return Unlock(disk, password)
}

package diskremap

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/jaypipes/ghw"
	"github.com/sirupsen/logrus"
)

func transform(disk *ghw.Disk, data []byte, algo, password string) ([]byte, error) {
	if (algo == "xor-keyed" || algo == "aes") && password == "" {
		return nil, fmt.Errorf("password cannot be empty for algorithm %s", algo)
	}

	metadataSalt := disk.SerialNumber + disk.WWN
	Log.WithFields(logrus.Fields{
		"disk": disk.Name,
		"algo": algo,
	}).Debug("Applying data transformation")

	switch algo {
	case "xor-static":
		return xorWithIndex(data), nil
	case "xor-keyed":
		key := sha256.Sum256([]byte(password + metadataSalt))
		out := make([]byte, len(data))
		for i, b := range data {
			out[i] = b ^ key[i%len(key)]
		}
		return out, nil
	case "aes":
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
	default:
		return nil, fmt.Errorf("unsupported algorithm: %s", algo)
	}
}

func xorWithIndex(data []byte) []byte {
	out := make([]byte, len(data))
	copy(out, data)
	for i, b := range out {
		out[i] = b ^ uint8(0x22+i)
	}
	return out
}

func Lock(disk *ghw.Disk, algo, password string) error {
	Log.WithField("disk", disk.Name).Info("Locking disk")
	return toggle(disk, algo, password, false)
}

func Unlock(disk *ghw.Disk, algo, password string) error {
	Log.WithField("disk", disk.Name).Info("Unlocking disk")
	return toggle(disk, algo, password, true)
}

// Toogle toggles the obfuscation state of the disk. It automatically detects
// the current state and expects the opposite state after transformation.
func Toogle(disk *ghw.Disk, algo, password string) error {
	Log.WithField("disk", disk.Name).Debug("Public Toogle called")
	status, err := Status(disk)
	if err != nil {
		return err
	}

	return toggle(disk, algo, password, !status.HasSignature)
}

func toggle(disk *ghw.Disk, algo, password string, expectSignature bool) error {
	// Pre-transformation sanity check: verify current state
	status, err := Status(disk)
	if err != nil {
		return err
	}
	if status.HasSignature == expectSignature {
		msg := "disk is already unlocked"
		if !expectSignature {
			msg = "disk is already locked"
		}
		err := errors.New(msg)
		Log.Error(err)
		return err
	}

	Log.WithFields(logrus.Fields{
		"disk":            disk.Name,
		"expectSignature": expectSignature,
	}).Debug("Internal toggle state transition")

	data, err := readFirstMiB(disk)
	if err != nil {
		Log.WithError(err).Error("Failed to read disk header for toggle")
		return err
	}

	transformedData, err := transform(disk, data, algo, password)
	if err != nil {
		Log.WithError(err).Error("Failed to transform data")
		return err
	}

	// Sanity check: verify the resulting signature
	hasSig, err := HasSignature(transformedData)
	if err != nil {
		Log.WithError(err).Warn("Signature verification failed during toggle")
	} else {
		if expectSignature && !hasSig {
			err := fmt.Errorf("sanity check failed: de-obfuscated data does NOT contain a valid signature (wrong password/algo?)")
			Log.Error(err)
			return err
		}
		if !expectSignature && hasSig {
			err := fmt.Errorf("sanity check failed: data STILL contains a valid signature after obfuscation")
			Log.Error(err)
			return err
		}
	}

	err = writeFirstMiB(disk, transformedData)
	if err != nil {
		Log.WithError(err).Error("Failed to write transformed header to disk")
		return err
	}
	Log.WithField("disk", disk.Name).Debug("Disk toggle completed")
	return nil
}

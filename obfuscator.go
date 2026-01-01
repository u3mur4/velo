package diskremap

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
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
		out := make([]byte, len(data))
		for i, b := range data {
			out[i] = b ^ uint8(0x22+i)
		}
		return out, nil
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

func Lock(disk *ghw.Disk, algo, password string) error {
	Log.WithFields(logrus.Fields{
		"disk": disk.Name,
		"algo": algo,
	}).Info("Locking disk")

	// 1. Lock Header (4MB)
	headerData, err := prepareRegion(disk, 0, DefaultHeaderSize, algo, password, false, true)
	if err != nil {
		return err
	}
	if err := WriteRegion(disk, 0, headerData); err != nil {
		return err
	}

	// 2. Lock Tail (128KB)
	tailOffset := int64(disk.SizeBytes) - int64(DefaultTailSize)
	tailData, err := prepareRegion(disk, tailOffset, DefaultTailSize, algo, password, false, false)
	if err != nil {
		return err
	}
	return WriteRegion(disk, tailOffset, tailData)
}

func Unlock(disk *ghw.Disk, algo, password string) error {
	Log.WithFields(logrus.Fields{
		"disk": disk.Name,
		"algo": algo,
	}).Info("Unlocking disk")

	// 1. Unlock Header (4MB)
	headerData, err := prepareRegion(disk, 0, DefaultHeaderSize, algo, password, true, true)
	if err != nil {
		return err
	}
	if err := WriteRegion(disk, 0, headerData); err != nil {
		return err
	}

	// 2. Unlock Tail (128KB)
	tailOffset := int64(disk.SizeBytes) - int64(DefaultTailSize)
	tailData, err := prepareRegion(disk, tailOffset, DefaultTailSize, algo, password, true, false)
	if err != nil {
		return err
	}
	return WriteRegion(disk, tailOffset, tailData)
}

// Toogle toggles the obfuscation state of the disk.
func Toogle(disk *ghw.Disk, algo, password string) error {
	status, err := Status(disk)
	if err != nil {
		return err
	}

	if status.HasSignature {
		return Lock(disk, algo, password)
	}
	return Unlock(disk, algo, password)
}

// prepareRegion prepares a disk region by reading, transforming, and optionally verifying it.
// reveal: true if we expect a valid signature after transformation (unlocking).
// checkSig: whether to perform blkid signature verification (usually only for header).
func prepareRegion(disk *ghw.Disk, offset int64, size int, algo, password string, reveal, checkSig bool) ([]byte, error) {
	data, err := ReadRegion(disk, offset, size)
	if err != nil {
		Log.WithError(err).Error("Failed to read disk region")
		return nil, err
	}

	transformedData, err := transform(disk, data, algo, password)
	if err != nil {
		Log.WithError(err).Error("Failed to transform data")
		return nil, err
	}

	if checkSig {
		// Verify signature if requested
		hasSig, err := HasSignature(transformedData)
		if err != nil {
			Log.WithError(err).Warn("Signature verification failed")
		} else {
			if reveal && !hasSig {
				return nil, fmt.Errorf("sanity check failed: de-obfuscated data does NOT contain a valid signature (wrong password/algo?)")
			}
			if !reveal && hasSig {
				return nil, fmt.Errorf("sanity check failed: data STILL contains a valid signature after obfuscation")
			}
		}
	}

	return transformedData, nil
}

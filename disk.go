package velo

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/jaypipes/ghw"
	"github.com/sirupsen/logrus"
)

func All() ([]*ghw.Disk, error) {
	info, err := ghw.Block()
	if err != nil {
		return nil, err
	}

	return info.Disks, nil
}

type FilterOptions struct {
	Name         string
	WWN          string
	SerialNumber string
}

func Find(opts FilterOptions) (*ghw.Disk, error) {
	Log.WithField("options", opts).Debug("Searching for disk matching criteria")
	disks, err := All()
	if err != nil {
		Log.WithError(err).Error("Failed to list disks")
		return nil, err
	}

	possibleDisks := []*ghw.Disk{}
	for _, disk := range disks {
		if opts.Name != "" && disk.Name != opts.Name {
			continue
		}
		if opts.WWN != "" && disk.WWN != opts.WWN {
			continue
		}
		if opts.SerialNumber != "" && disk.SerialNumber != opts.SerialNumber {
			continue
		}

		if !slices.Contains(possibleDisks, disk) {
			possibleDisks = append(possibleDisks, disk)
		}
	}

	if len(possibleDisks) == 0 {
		err := fmt.Errorf("no disk found matching criteria")
		Log.Warn(err)
		return nil, err
	} else if len(possibleDisks) > 1 {
		err := fmt.Errorf("no unique disk found")
		Log.Warn(err)
		return nil, err
	}

	Log.WithField("disk", possibleDisks[0].Name).Debug("Found unique disk")
	return possibleDisks[0], nil
}

// HasLUKS2Signature checks if the data starts with the LUKS2 magic string and version.
func HasLUKS2Signature(data []byte) bool {
	if len(data) < 8 {
		return false
	}

	// LUKS magic: 'L', 'U', 'K', 'S', 0xBA, 0xBE
	magic := []byte{0x4C, 0x55, 0x4B, 0x53, 0xBA, 0xBE}
	if !slices.Equal(data[:6], magic) {
		return false
	}

	// Version 2: 0x00, 0x02
	return data[6] == 0x00 && data[7] == 0x02
}

const (
	DefaultHeaderSize = 16 * 1024 * 1024 // 16 MiB (default for modern LUKS2)
)

// GetLUKSHeaderSize runs cryptsetup luksDump and returns the data segment offset (header size).
func GetLUKSHeaderSize(path string) (int64, error) {
	Log.WithField("path", path).Debug("Detecting LUKS header size")

	cmd := exec.Command("cryptsetup", "luksDump", path)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	if err != nil {
		// Check if it's a "too small" error
		// Example: Device /dev/shm/sdd.probe is too small. Need at least 37748736 bytes.
		if strings.Contains(outputStr, "too small") && strings.Contains(outputStr, "Need at least") {
			var required int64
			// Use regex or simple parsing to find the number
			lines := strings.Split(outputStr, "\n")
			for _, line := range lines {
				if strings.Contains(line, "Need at least") {
					parts := strings.Fields(line)
					for i, part := range parts {
						if part == "least" && i+1 < len(parts) {
							_, err := fmt.Sscanf(parts[i+1], "%d", &required)
							if err == nil {
								Log.WithField("required", required).Debug("Device too small, parsed required size")
								return required, nil
							}
						}
					}
				}
			}
		}

		err = fmt.Errorf("cryptsetup luksDump failed: %w, output: %s", err, outputStr)
		Log.WithError(err).Error("Failed to detect LUKS header size")
		return 0, err
	}

	lines := strings.Split(outputStr, "\n")
	inDataSegments := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if trimmed == "Data segments:" {
			inDataSegments = true
			continue
		}

		if inDataSegments && strings.HasPrefix(trimmed, "0: crypt") {
			// Found the first segment, look for offset in following lines
			continue
		}

		if inDataSegments && strings.HasPrefix(trimmed, "offset:") {
			// Format: offset: 16777216 [bytes]
			parts := strings.Fields(trimmed)
			if len(parts) >= 2 {
				var offset int64
				_, err := fmt.Sscanf(parts[1], "%d", &offset)
				if err != nil {
					return 0, fmt.Errorf("failed to parse LUKS offset from: %s", trimmed)
				}
				Log.WithField("offset", offset).Debug("Detected LUKS header size")
				return offset, nil
			}
		}

		// If we hit another top-level section, we might have passed it
		if inDataSegments && len(line) > 0 && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			if trimmed != "Data segments:" && !strings.HasPrefix(trimmed, "0:") {
				// We probably passed the segment info
			}
		}
	}

	return 0, fmt.Errorf("could not find data segment offset in luksDump output")
}

// HasLUKS2SignatureOnDisk reads the first 8 bytes of the disk and checks for LUKS2 signature.
func HasLUKS2SignatureOnDisk(disk *ghw.Disk) (bool, error) {
	data, err := ReadRegion(disk, 0, 8)
	if err != nil {
		return false, err
	}
	return HasLUKS2Signature(data), nil
}

func ReadRegion(disk *ghw.Disk, offset int64, size int) ([]byte, error) {
	Log.WithFields(logrus.Fields{
		"disk":   disk.Name,
		"offset": offset,
		"size":   size,
	}).Debug("Reading region from disk")

	f, err := os.Open("/dev/" + disk.Name)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}

	buf := make([]byte, size)
	total := 0
	for total < size {
		n, err := f.Read(buf[total:])
		if err != nil {
			return nil, err
		}
		total += n
	}
	return buf, nil
}

func WriteRegion(disk *ghw.Disk, offset int64, data []byte) error {
	Log.WithFields(logrus.Fields{
		"disk":   disk.Name,
		"offset": offset,
		"size":   len(data),
	}).Debug("Writing region to disk")

	f, err := os.OpenFile("/dev/"+disk.Name, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}

	written := 0
	for written < len(data) {
		n, err := f.Write(data[written:])
		if err != nil {
			return err
		}
		written += n
	}
	return nil
}

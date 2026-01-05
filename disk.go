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
		Log.Debug(err)
		return nil, err
	} else if len(possibleDisks) > 1 {
		err := fmt.Errorf("no unique disk found")
		Log.Warn(err)
		return nil, err
	}

	Log.WithField("disk", possibleDisks[0].Name).Debug("Found unique disk")
	return possibleDisks[0], nil
}

type DeviceStatus struct {
	HasSignature bool
	Type         string
	Details      string
}

// CheckForensicSafety verifies if a disk is safe for "Total Deniability" locking.
// It only allows raw LUKS2 devices or devices with no known signatures.
// Partitioned disks and regular filesystems are blocked to prevent metadata leakage.
func CheckForensicSafety(disk *ghw.Disk) error {
	status, err := Status(disk)
	if err != nil {
		return err
	}

	// 1. Block Partition Tables (GPT/MBR)
	if strings.Contains(status.Details, "PTTYPE=") {
		ptype := parseBlkidValue(status.Details, "PTTYPE")
		return fmt.Errorf("forensic risk: partition table detected (%s). locking partitioned disks leaks metadata and partition offsets", ptype)
	}

	// 2. Block regular filesystems
	if status.HasSignature {
		if status.Type != "crypto_LUKS" {
			return fmt.Errorf("forensic risk: unencrypted filesystem or signature detected (%s). filesystems leak backup metadata (superblocks) in the middle of the disk", status.Type)
		}
	}

	// 3. Secondary check: ensure ghw doesn't see partitions either
	if len(disk.Partitions) > 0 {
		return fmt.Errorf("forensic risk: device has %d active partitions. only raw (non-partitioned) devices are forensically safe", len(disk.Partitions))
	}

	// 4. Ghost GPT Check: Scan the end of the disk for a Secondary GPT Header
	// The Secondary GPT header is located in the last sector (LBA -1).
	// We read the last 512 bytes to check for the "EFI PART" signature.
	tailSize := 512
	tailOffset := int64(disk.SizeBytes) - int64(tailSize)
	tailData, err := ReadRegion(disk, tailOffset, tailSize)
	if err != nil {
		Log.WithError(err).Warn("Failed to read disk tail for Ghost GPT check")
		// We don't block here because read failures might be due to other reasons,
		// but we log it. In a strict mode, we might want to block.
	} else {
		// "EFI PART" signature in ASCII
		efiPartSig := []byte{0x45, 0x46, 0x49, 0x20, 0x50, 0x41, 0x52, 0x54}
		if len(tailData) >= 8 && slices.Equal(tailData[:8], efiPartSig) {
			return fmt.Errorf("forensic risk: secondary GPT header detected at end of disk. this 'Ghost GPT' reveals the disk was previously partitioned.\n\nTo fix this, wipe the end of the disk:\n  sudo dd if=/dev/zero of=/dev/%s bs=512 seek=$(( $(blockdev --getsz /dev/%s) - 1 )) count=1", disk.Name, disk.Name)
		}
	}

	return nil
}

func Status(disk *ghw.Disk) (DeviceStatus, error) {
	Log.WithField("disk", disk.Name).Debug("Probing device status")
	return runBlkid(fmt.Sprintf("/dev/%s", disk.Name))
}

func runBlkid(path string) (DeviceStatus, error) {
	cmd := exec.Command("blkid", "-p", "-o", "export", path)
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			if exitError.ExitCode() == 2 {
				return DeviceStatus{
					HasSignature: false,
					Type:         "Unknown/Garbage",
					Details:      "No known signatures found",
				}, nil
			}
		}
		return DeviceStatus{}, fmt.Errorf("blkid failed: %w, output: %s", err, outputStr)
	}

	// Parsing the output to find what it is
	// Output looks like: TYPE=ext4 or PTTYPE=gpt
	fsType := "Unknown Signature"
	if strings.Contains(outputStr, "TYPE=") {
		fsType = parseBlkidValue(outputStr, "TYPE")
	} else if strings.Contains(outputStr, "PTTYPE=") {
		fsType = "Partition Table (" + parseBlkidValue(outputStr, "PTTYPE") + ")"
	}

	return DeviceStatus{
		HasSignature: true,
		Type:         fsType,
		Details:      outputStr,
	}, nil
}

// Helper to extract value from KEY=Value string
func parseBlkidValue(output, key string) string {
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, key+"=") {
			return strings.TrimPrefix(line, key+"=")
		}
	}
	return ""
}

const (
	DefaultHeaderSize = 4 * 1024 * 1024 // 4 MiB
)

func HasSignature(data []byte) (bool, error) {
	if len(data) == 0 {
		return false, nil
	}

	// Create a temporary file in shm to check signature
	tmpFile, err := os.CreateTemp("/dev/shm", "velo-verify-*.tmp")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	if _, err := tmpFile.Write(data); err != nil {
		return false, err
	}

	status, err := runBlkid(tmpFile.Name())
	if err != nil {
		return false, err
	}
	return status.HasSignature, nil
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

package velo

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jaypipes/ghw"
	"github.com/sirupsen/logrus"
)

// AllDisk returns a list of all block devices detected on the system.
func AllDisk() ([]*ghw.Disk, error) {
	info, err := ghw.Block()
	if err != nil {
		return nil, err
	}

	return info.Disks, nil
}

// DiskFilterOptions defines criteria for finding a specific disk.
type DiskFilterOptions struct {
	Name         string // Name of the disk (e.g., "sdb")
	WWN          string // World Wide Name of the disk
	SerialNumber string // Serial number of the disk
}

// FindDisk searches for a unique disk that matches the provided filter options.
// It returns an error if no disk or multiple disks match the criteria.
func FindDisk(opts DiskFilterOptions) (*ghw.Disk, error) {
	logger.WithField("options", opts).Debug("Searching for disk matching criteria")
	disks, err := AllDisk()
	if err != nil {
		logger.WithError(err).Error("Failed to list disks")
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
		logger.Warn(err)
		return nil, err
	} else if len(possibleDisks) > 1 {
		err := fmt.Errorf("no unique disk found")
		logger.Warn(err)
		return nil, err
	}

	logger.WithField("disk", possibleDisks[0].Name).Debug("Found unique disk")
	return possibleDisks[0], nil
}

// hasLUKS2Signature checks if the data starts with the LUKS2 magic string and version.
func hasLUKS2Signature(data []byte) bool {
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
	defaultHeaderSize = 16 * 1024 * 1024 // 16 MiB (default for modern LUKS2)
)

// GetLUKSHeaderSize parses the LUKS2 header and returns the data segment offset (header size).
func GetLUKSHeaderSize(path string) (int64, error) {
	logger.WithField("path", path).Debug("Detecting LUKS header size")

	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	// Read binary header (first 4096 bytes)
	hdrBuf := make([]byte, 4096)
	_, err = f.Read(hdrBuf)
	if err != nil && err != io.EOF {
		return 0, err
	}

	if !hasLUKS2Signature(hdrBuf) {
		return 0, fmt.Errorf("not a valid LUKS2 device")
	}

	// LUKS2 header size is at offset 8 (uint64, big-endian)
	hdrSize := binary.BigEndian.Uint64(hdrBuf[8:16])
	logger.WithField("hdrSize", hdrSize).Debug("Parsed LUKS2 header size")

	if hdrSize <= 4096 {
		return 0, fmt.Errorf("invalid LUKS2 header size: %d", hdrSize)
	}

	// Read the whole chunk up to hdrSize.
	data := make([]byte, hdrSize)
	if _, err := f.ReadAt(data, 0); err != nil {
		return 0, fmt.Errorf("failed to read LUKS2 header area: %w", err)
	}

	return ParseLUKSHeaderSize(data)
}

// ParseLUKSHeaderSize parses a LUKS2 header from a byte slice and returns the data segment offset.
func ParseLUKSHeaderSize(data []byte) (int64, error) {
	if !hasLUKS2Signature(data) {
		return 0, fmt.Errorf("not a valid LUKS2 header")
	}

	if len(data) < 4096 {
		return 0, fmt.Errorf("data too small for LUKS2 binary header")
	}

	// LUKS2 header size is at offset 8 (uint64, big-endian)
	hdrSize := binary.BigEndian.Uint64(data[8:16])
	if int(hdrSize) > len(data) {
		return 0, fmt.Errorf("provided data size (%d) is smaller than LUKS2 header size (%d)", len(data), hdrSize)
	}

	// JSON area starts at 4096
	jsonBuf := data[4096:hdrSize]

	// Trim trailing null bytes from JSON
	jsonStr := strings.TrimRight(string(jsonBuf), "\x00")

	var metadata struct {
		Segments map[string]struct {
			Type   string `json:"type"`
			Offset string `json:"offset"`
		} `json:"segments"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &metadata); err != nil {
		return 0, fmt.Errorf("failed to parse LUKS2 JSON metadata: %w", err)
	}

	// Look for the "crypt" segment
	for _, seg := range metadata.Segments {
		if seg.Type == "crypt" {
			offset, err := strconv.ParseInt(seg.Offset, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("failed to parse LUKS2 segment offset: %w", err)
			}
			logger.WithField("offset", offset).Debug("Detected LUKS header size from JSON")
			return offset, nil
		}
	}

	return 0, fmt.Errorf("could not find data segment offset in LUKS2 metadata")
}

// IsLockable checks if the given disk can be locked (i.e., it has a LUKS2 signature).
func IsLockable(disk *ghw.Disk) (bool, error) {
	return hasLUKS2SignatureOnDisk(disk)
}

// GetDevicePath returns the absolute path to the device node (e.g., "/dev/sdb").
func GetDevicePath(disk *ghw.Disk) string {
	return filepath.Join("/dev", disk.Name)
}

// hasLUKS2SignatureOnDisk reads the first 8 bytes of the disk and checks for LUKS2 signature.
func hasLUKS2SignatureOnDisk(disk *ghw.Disk) (bool, error) {
	data, err := readRegion(disk, 0, 8)
	if err != nil {
		return false, err
	}
	return hasLUKS2Signature(data), nil
}

func readRegion(disk *ghw.Disk, offset int64, size int) ([]byte, error) {
	logger.WithFields(logrus.Fields{
		"disk":   disk.Name,
		"offset": offset,
		"size":   size,
	}).Debug("Reading region from disk")

	f, err := os.Open(GetDevicePath(disk))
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

func writeRegion(disk *ghw.Disk, offset int64, data []byte) error {
	logger.WithFields(logrus.Fields{
		"disk":   disk.Name,
		"offset": offset,
		"size":   len(data),
	}).Debug("Writing region to disk")

	f, err := os.OpenFile(GetDevicePath(disk), os.O_WRONLY, 0)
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

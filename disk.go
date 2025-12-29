package diskremap

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"

	"github.com/jaypipes/ghw"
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
	Model        string
	WWN          string
	SerialNumber string
	SizeBytes    uint64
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
		if opts.Model != "" && disk.Model != opts.Model {
			continue
		}
		if opts.SizeBytes != 0 && disk.SizeBytes != opts.SizeBytes {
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

func Status(disk *ghw.Disk) (DeviceStatus, error) {
	Log.WithField("disk", disk.Name).Debug("Probing device status")
	// Command: blkid -p <device>
	// -p: Low-level probing (bypasses cache)
	// -o export: Prints KEY=value format which is easy to parse, though here we just check exit codes mostly.
	cmd := exec.Command("blkid", "-p", "-o", "export", fmt.Sprintf("/dev/%s", disk.Name))

	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	if err != nil {
		// Check if the error is an exit code
		if exitError, ok := err.(*exec.ExitError); ok {
			ws := exitError.Sys().(syscall.WaitStatus)
			exitCode := ws.ExitStatus()

			// blkid returns exit code 2 if no signature is found (Garbage/Empty)
			if exitCode == 2 {
				Log.WithField("disk", disk.Name).Debug("No known signatures found on disk")
				return DeviceStatus{HasSignature: false, Type: "Unknown/Garbage", Details: "No known signatures found"}, nil
			}
		}
		// Real IO error or permission error (requires root)
		err = fmt.Errorf("failed to probe device: %v, output: %s", err, outputStr)
		Log.WithError(err).Error("Device probe failed")
		return DeviceStatus{}, err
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

const blockSize = 1 << 20 // 1MiB

func HasSignature(data []byte) (bool, error) {
	if len(data) == 0 {
		return false, nil
	}

	// Create a temporary file in shm to check signature
	tmpFile, err := os.CreateTemp("/dev/shm", "drmap-verify-*.tmp")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	if _, err := tmpFile.Write(data); err != nil {
		return false, err
	}

	cmd := exec.Command("blkid", "-p", "-o", "export", tmpFile.Name())
	err = cmd.Run()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			if exitError.ExitCode() == 2 {
				return false, nil
			}
		}
		return false, err
	}

	return true, nil
}

func readFirstMiB(disk *ghw.Disk) ([]byte, error) {
	Log.WithField("disk", disk.Name).Debug("Reading first 1MiB from disk")
	f, err := os.Open("/dev/" + disk.Name)
	if err != nil {
		Log.WithError(err).Error("Failed to open disk for reading")
		return nil, err
	}
	defer f.Close()

	buf := make([]byte, blockSize)
	total := 0
	for total < blockSize {
		n, err := f.Read(buf[total:])
		if err != nil {
			Log.WithError(err).Error("Failed to read from disk")
			return nil, err
		}
		total += n
	}
	return buf, nil
}

func writeFirstMiB(disk *ghw.Disk, data []byte) error {
	if len(data) != blockSize {
		err := fmt.Errorf("data must be 1MiB")
		Log.Error(err)
		return err
	}

	Log.WithField("disk", disk.Name).Debug("Writing first 1MiB to disk")
	f, err := os.OpenFile("/dev/"+disk.Name, os.O_WRONLY, 0)
	if err != nil {
		Log.WithError(err).Error("Failed to open disk for writing")
		return err
	}
	defer f.Close()

	written := 0
	for written < len(data) {
		n, err := f.Write(data[written:])
		if err != nil {
			Log.WithError(err).Error("Failed to write to disk")
			return err
		}
		written += n
	}
	if written != len(data) {
		err := fmt.Errorf("wrote %d bytes, expected %d", written, len(data))
		Log.Error(err)
		return err
	}
	return nil
}

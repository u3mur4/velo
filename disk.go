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
	disks, err := All()
	if err != nil {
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
		return nil, fmt.Errorf("no disk found matching criteria")
	} else if len(possibleDisks) > 1 {
		return nil, fmt.Errorf("no unique disk found")
	}

	return possibleDisks[0], nil
}

type DeviceStatus struct {
	HasSignature bool
	Type         string
	Details      string
}

func Status(disk *ghw.Disk) (DeviceStatus, error) {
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
				return DeviceStatus{HasSignature: false, Type: "Unknown/Garbage", Details: "No known signatures found"}, nil
			}
		}
		// Real IO error or permission error (requires root)
		return DeviceStatus{}, fmt.Errorf("failed to probe device: %v, output: %s", err, outputStr)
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

func readFirstMiB(disk *ghw.Disk) ([]byte, error) {
	f, err := os.Open("/dev/" + disk.Name)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	buf := make([]byte, blockSize)
	total := 0
	for total < blockSize {
		n, err := f.Read(buf[total:])
		if err != nil {
			return nil, err
		}
		total += n
	}
	return buf, nil
}

func writeFirstMiB(disk *ghw.Disk, data []byte) error {
	if len(data) != blockSize {
		return fmt.Errorf("data must be 1MiB")
	}

	f, err := os.OpenFile("/dev/"+disk.Name, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()

	written := 0
	for written < len(data) {
		n, err := f.Write(data[written:])
		if err != nil {
			return err
		}
		written += n
	}
	if written != len(data) {
		return fmt.Errorf("wrote %d bytes, expected %d", written, len(data))
	}
	return nil
}

package diskremap

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/freddierice/go-losetup/v2"
	"github.com/jaypipes/ghw"
)

func diskToFileName(disk *ghw.Disk) string {
	return fmt.Sprintf("%s.data", disk.Name)
}

func Create(disk *ghw.Disk) error {
	// 0. Ensure a clean slate by trying to remove any existing partial remaps
	_ = Remove(disk)

	status, err := Status(disk)
	if err != nil {
		return err
	}

	if status.HasSignature {
		return fmt.Errorf("disk is unlocked (signature found)")
	}

	// Read and de-obfuscate the first 1MiB
	data, err := readFirstMiB(disk)
	if err != nil {
		return err
	}
	xorData := xorWithIndex(data)

	// Rollback on failure
	success := false
	defer func() {
		if !success {
			_ = Remove(disk)
		}
	}()

	// 1. Write de-obfuscated data to shm
	filename := diskToFileName(disk)
	dataFilePath, err := WriteBytesToDevShm(filename, xorData)
	if err != nil {
		return fmt.Errorf("failed to write de-obfuscated data to shm: %w", err)
	}

	// 2. Attach loop device
	loopDevice, err := losetup.Attach(dataFilePath, 0, true)
	if err != nil {
		return fmt.Errorf("failed to attach loop device: %w", err)
	}

	// 3. Create device-mapper target
	diskSizeInSectors := disk.SizeBytes / disk.PhysicalBlockSizeBytes
	dataSizeInSectors := uint64(len(data)) / disk.PhysicalBlockSizeBytes
	virtualName := fmt.Sprintf("%s_virtual", disk.Name)

	// <virtual_start> <length> linear <device> <device_offset>
	tableFormat := "%d %d linear %s %d"
	fileTableEntry := fmt.Sprintf(tableFormat, 0, dataSizeInSectors, loopDevice.Path(), 0)
	diskTableEntry := fmt.Sprintf(tableFormat, dataSizeInSectors, diskSizeInSectors-dataSizeInSectors, fmt.Sprintf("/dev/%s", disk.Name), dataSizeInSectors)
	table := fmt.Sprintf("%s\n%s", fileTableEntry, diskTableEntry)

	dmsetupCmd := exec.Command("dmsetup", "create", virtualName, "--table", table)
	if output, err := dmsetupCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("dmsetup create failed: %v, output: %s", err, string(output))
	}

	// 4. Create partition mappings
	kpartxCmd := exec.Command("kpartx", "-av", fmt.Sprintf("/dev/mapper/%s", virtualName))
	if output, err := kpartxCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("kpartx failed: %v, output: %s", err, string(output))
	}

	// 5. Make devices visible in Nautilus/File Manager
	// We create a udev rule to tell udisks NOT to ignore our virtual devices.
	// Using zz- prefix to ensure it runs after default system rules (like 99-z-dm-mpath-late.rules)
	udevRule := fmt.Sprintf(`SUBSYSTEM=="block", KERNEL=="dm-*", ENV{DM_NAME}=="%s*", ENV{UDISKS_IGNORE}:="0", ENV{UDISKS_PRESENTATION_HIDE}:="0", ENV{UDISKS_SYSTEM}:="0", ENV{UDISKS_AUTO}:="1"`, virtualName)
	rulesDir := "/run/udev/rules.d"
	rulePath := fmt.Sprintf("%s/99-zz-disk-remap-%s.rules", rulesDir, disk.Name)

	// Ensure /run/udev/rules.d exists
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		fmt.Printf("Warning: failed to create udev rules directory %s: %v\n", rulesDir, err)
	}

	if err := os.WriteFile(rulePath, []byte(udevRule), 0644); err != nil {
		fmt.Printf("Warning: failed to create udev rule for visibility at %s: %v\n", rulePath, err)
	} else {
		// Reload rules and trigger change
		_ = exec.Command("udevadm", "control", "--reload-rules").Run()
		_ = exec.Command("udevadm", "trigger", "--action=change", "--sysname-match="+virtualName+"*").Run()
		// Also trigger for the mapper device itself if the match above was too specific
		_ = exec.Command("udevadm", "trigger", "--action=change", fmt.Sprintf("/dev/mapper/%s", virtualName)).Run()
	}

	success = true
	return nil
}

func Remove(disk *ghw.Disk) error {
	virtualName := fmt.Sprintf("%s_virtual", disk.Name)
	mapperPath := fmt.Sprintf("/dev/mapper/%s", virtualName)

	// 0. Remove udev rules from volatile storage
	rulePath := fmt.Sprintf("/run/udev/rules.d/99-zz-disk-remap-%s.rules", disk.Name)
	_ = os.Remove(rulePath)

	// 1. Remove partition mappings via kpartx
	// kpartx -d /dev/mapper/sda_virtual
	kcleanupCmd := exec.Command("kpartx", "-d", mapperPath)
	_ = kcleanupCmd.Run()

	// 2. Remove the virtual device-mapper target
	// dmsetup remove sda_virtual
	dmremoveCmd := exec.Command("dmsetup", "remove", virtualName)
	_ = dmremoveCmd.Run()

	// 3. Detach loop devices associated with the shm file
	// Using losetup CLI to find associated devices as the Go library lacks a List function
	filename := diskToFileName(disk)
	dataFilePath := "/dev/shm/" + filename

	// Command: losetup -j <file>
	// Output looks like: /dev/loopX: [0001]:123456 (/dev/shm/sda.data)
	findLoopCmd := exec.Command("losetup", "-j", dataFilePath)
	output, err := findLoopCmd.Output()
	if err == nil {
		outputStr := string(output)
		lines := strings.Split(outputStr, "\n")
		for _, line := range lines {
			if line == "" {
				continue
			}
			// Extract /dev/loopX from the start of the line
			parts := strings.Split(line, ":")
			if len(parts) > 0 {
				loopDevPath := parts[0]
				// losetup -d /dev/loopX
				detachCmd := exec.Command("losetup", "-d", loopDevPath)
				_ = detachCmd.Run()
			}
		}
	}

	// 4. Delete the shm data file
	_ = os.Remove(dataFilePath)

	return nil
}

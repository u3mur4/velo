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

func Create(disk *ghw.Disk, algo, password string) error {
	Log.WithField("disk", disk.Name).Info("Starting virtual disk creation")

	// 0. Ensure a clean slate by trying to remove any existing partial remaps
	_ = Remove(disk)

	status, err := Status(disk)
	if err != nil {
		Log.WithError(err).Error("Failed to check disk status")
		return err
	}

	if status.HasSignature {
		err := fmt.Errorf("disk is unlocked (signature found)")
		Log.Error(err)
		return err
	}

	// Read and de-obfuscate the first 1MiB
	Log.Debug("Reading first 1MiB for de-obfuscation")
	data, err := readFirstMiB(disk)
	if err != nil {
		Log.WithError(err).Error("Failed to read disk header")
		return err
	}
	transformedData, err := transform(disk, data, algo, password)
	if err != nil {
		Log.WithError(err).Error("Failed to de-obfuscate data")
		return err
	}

	// Rollback on failure
	success := false
	defer func() {
		if !success {
			Log.Warn("Creation failed, initiating rollback")
			_ = Remove(disk)
		}
	}()

	// 1. Write de-obfuscated data to shm
	filename := diskToFileName(disk)
	dataFilePath, err := WriteBytesToDevShm(filename, transformedData)
	if err != nil {
		err = fmt.Errorf("failed to write de-obfuscated data to shm: %w", err)
		Log.Error(err)
		return err
	}
	Log.WithField("path", dataFilePath).Debug("Wrote de-obfuscated data to shm")

	// 2. Attach loop device
	Log.Debug("Attaching loop device")
	loopDevice, err := losetup.Attach(dataFilePath, 0, true)
	if err != nil {
		err = fmt.Errorf("failed to attach loop device: %w", err)
		Log.Error(err)
		return err
	}
	Log.WithField("loop", loopDevice.Path()).Debug("Attached loop device")

	// 3. Create device-mapper target
	diskSizeInSectors := disk.SizeBytes / disk.PhysicalBlockSizeBytes
	dataSizeInSectors := uint64(len(data)) / disk.PhysicalBlockSizeBytes
	virtualName := fmt.Sprintf("%s_virtual", disk.Name)

	// <virtual_start> <length> linear <device> <device_offset>
	tableFormat := "%d %d linear %s %d"
	fileTableEntry := fmt.Sprintf(tableFormat, 0, dataSizeInSectors, loopDevice.Path(), 0)
	diskTableEntry := fmt.Sprintf(tableFormat, dataSizeInSectors, diskSizeInSectors-dataSizeInSectors, fmt.Sprintf("/dev/%s", disk.Name), dataSizeInSectors)
	table := fmt.Sprintf("%s\n%s", fileTableEntry, diskTableEntry)

	Log.WithField("table", table).Debug("Creating DM device")
	dmsetupCmd := exec.Command("dmsetup", "create", virtualName, "--table", table)
	if output, err := dmsetupCmd.CombinedOutput(); err != nil {
		err = fmt.Errorf("dmsetup create failed: %v, output: %s", err, string(output))
		Log.Error(err)
		return err
	}

	// 4. Create partition mappings
	Log.Debug("Creating partition mappings via kpartx")
	kpartxCmd := exec.Command("kpartx", "-av", fmt.Sprintf("/dev/mapper/%s", virtualName))
	if output, err := kpartxCmd.CombinedOutput(); err != nil {
		err = fmt.Errorf("kpartx failed: %v, output: %s", err, string(output))
		Log.Error(err)
		return err
	}

	// 5. Make devices visible in Nautilus/File Manager
	Log.Debug("Setting up udev rules for Nautilus visibility")
	udevRule := fmt.Sprintf(`SUBSYSTEM=="block", KERNEL=="dm-*", ENV{DM_NAME}=="%s*", ENV{UDISKS_IGNORE}:="0", ENV{UDISKS_PRESENTATION_HIDE}:="0", ENV{UDISKS_SYSTEM}:="0", ENV{UDISKS_AUTO}:="1"`, virtualName)
	rulesDir := "/run/udev/rules.d"
	rulePath := fmt.Sprintf("%s/99-zz-disk-remap-%s.rules", rulesDir, disk.Name)

	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		Log.WithError(err).Warnf("Failed to create udev rules directory %s", rulesDir)
	}

	if err := os.WriteFile(rulePath, []byte(udevRule), 0644); err != nil {
		Log.WithError(err).Warnf("Failed to create udev rule for visibility at %s", rulePath)
	} else {
		Log.Debug("Reloading udev rules and triggering events")
		_ = exec.Command("udevadm", "control", "--reload-rules").Run()
		_ = exec.Command("udevadm", "trigger", "--action=change", "--sysname-match="+virtualName+"*").Run()
		_ = exec.Command("udevadm", "trigger", "--action=change", fmt.Sprintf("/dev/mapper/%s", virtualName)).Run()
	}

	success = true
	Log.WithField("disk", disk.Name).Info("Virtual disk successfully created and visible")
	return nil
}

func Remove(disk *ghw.Disk) error {
	Log.WithField("disk", disk.Name).Info("Starting virtual disk removal")
	virtualName := fmt.Sprintf("%s_virtual", disk.Name)
	mapperPath := fmt.Sprintf("/dev/mapper/%s", virtualName)

	// 0. Remove udev rules from volatile storage
	rulePath := fmt.Sprintf("/run/udev/rules.d/99-zz-disk-remap-%s.rules", disk.Name)
	Log.WithField("path", rulePath).Debug("Removing udev rule")
	_ = os.Remove(rulePath)

	// 1. Remove partition mappings via kpartx
	Log.Debug("Removing partition mappings via kpartx")
	kcleanupCmd := exec.Command("kpartx", "-d", mapperPath)
	_ = kcleanupCmd.Run()

	// 2. Remove the virtual device-mapper target
	Log.Debug("Removing DM device")
	dmremoveCmd := exec.Command("dmsetup", "remove", virtualName)
	_ = dmremoveCmd.Run()

	// 3. Detach loop devices associated with the shm file
	filename := diskToFileName(disk)
	dataFilePath := "/dev/shm/" + filename
	Log.WithField("file", dataFilePath).Debug("Detaching associated loop devices")

	findLoopCmd := exec.Command("losetup", "-j", dataFilePath)
	output, err := findLoopCmd.Output()
	if err == nil {
		outputStr := string(output)
		lines := strings.Split(outputStr, "\n")
		for _, line := range lines {
			if line == "" {
				continue
			}
			parts := strings.Split(line, ":")
			if len(parts) > 0 {
				loopDevPath := parts[0]
				Log.WithField("loop", loopDevPath).Debug("Detaching loop device")
				detachCmd := exec.Command("losetup", "-d", loopDevPath)
				_ = detachCmd.Run()
			}
		}
	}

	// 4. Delete the shm data file
	Log.WithField("path", dataFilePath).Debug("Deleting shm data file")
	_ = os.Remove(dataFilePath)

	Log.WithField("disk", disk.Name).Info("Virtual disk removal completed")
	return nil
}

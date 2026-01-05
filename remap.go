package velo

import (
	"fmt"
	"os"
	"os/exec"

	"gitea.morix.site/velo/losetup"
	"github.com/jaypipes/ghw"
)

func Create(disk *ghw.Disk, password string) error {
	Log.WithField("disk", disk.Name).Info("Starting virtual disk creation")

	// 0. Ensure a clean slate
	_ = Remove(disk)

	// Prepare de-obfuscated regions
	headerData, err := prepareRegion(disk, 0, DefaultHeaderSize, password, true)
	if err != nil {
		return err
	}

	// Rollback on failure
	success := false
	defer func() {
		if !success {
			_ = Remove(disk)
		}
	}()

	// 1. Write headers to shm and attach loop devices
	headerPath, err := WriteBytesToDevShm(disk.Name+".header", headerData)
	if err != nil {
		return err
	}
	headerLoop, err := losetup.Attach(headerPath, 0, true)
	if err != nil {
		return err
	}

	// 2. Create device-mapper target (2 segments)
	// All sizes/offsets in sectors (512 bytes)
	const sectorSize = 512
	diskSizeInSectors := disk.SizeBytes / sectorSize
	headerSectors := uint64(len(headerData)) / sectorSize
	bodySectors := diskSizeInSectors - headerSectors

	virtualName := getVirtualName(disk.Name)

	// Segment 1: Header (RAM)
	s1 := fmt.Sprintf("0 %d linear %s 0", headerSectors, headerLoop.Path())
	// Segment 2: Body (Physical)
	s2 := fmt.Sprintf("%d %d linear /dev/%s %d", headerSectors, bodySectors, disk.Name, headerSectors)

	table := fmt.Sprintf("%s\n%s", s1, s2)

	dmsetupCmd := exec.Command("dmsetup", "create", virtualName, "--table", table)
	if output, err := dmsetupCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("dmsetup create failed: %v, output: %s", err, string(output))
	}

	udevRule := fmt.Sprintf(`SUBSYSTEM=="block", KERNEL=="dm-*", ENV{DM_NAME}=="%s*", ENV{UDISKS_IGNORE}:="0", ENV{UDISKS_PRESENTATION_HIDE}:="0", ENV{UDISKS_SYSTEM}:="0", ENV{UDISKS_AUTO}:="1"`, virtualName)
	rulePath := fmt.Sprintf("/run/udev/rules.d/99-zz-velo-%s.rules", disk.Name)
	_ = os.WriteFile(rulePath, []byte(udevRule), 0644)
	_ = exec.Command("udevadm", "control", "--reload-rules").Run()
	_ = exec.Command("udevadm", "trigger", "--action=change", "--sysname-match="+virtualName+"*").Run()

	success = true
	return nil
}

func Remove(disk *ghw.Disk) error {
	Log.WithField("disk", disk.Name).Info("Removing virtual disk")
	virtualName := getVirtualName(disk.Name)

	_ = os.Remove(fmt.Sprintf("/run/udev/rules.d/99-zz-velo-%s.rules", disk.Name))

	_ = exec.Command("dmsetup", "remove", virtualName).Run()

	// Detach loops for data
	for _, suffix := range []string{".header"} {
		path := "/dev/shm/" + disk.Name + suffix

		// Use local losetup package to find and detach
		devices, err := losetup.FindAssociatedForFile(path)
		if err == nil {
			for _, dev := range devices {
				_ = dev.Detach()
			}
		}

		_ = os.Remove(path)
	}

	return nil
}

func getVirtualName(diskName string) string {
	return fmt.Sprintf("velo_%s", diskName)
}

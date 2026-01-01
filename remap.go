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

	// 0. Ensure a clean slate
	_ = Remove(disk)

	// Prepare de-obfuscated regions
	headerData, err := prepareRegion(disk, 0, DefaultHeaderSize, algo, password, true, true)
	if err != nil {
		return err
	}

	tailSize := DefaultTailSize
	tailOffset := int64(disk.SizeBytes) - int64(tailSize)
	tailData, err := prepareRegion(disk, tailOffset, tailSize, algo, password, true, false)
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

	tailPath, err := WriteBytesToDevShm(disk.Name+".tail", tailData)
	if err != nil {
		return err
	}
	tailLoop, err := losetup.Attach(tailPath, 0, true)
	if err != nil {
		return err
	}

	// 2. Create device-mapper target (3 segments)
	// All sizes/offsets in sectors (512 bytes)
	const sectorSize = 512
	diskSizeInSectors := disk.SizeBytes / sectorSize
	headerSectors := uint64(len(headerData)) / sectorSize
	tailSectors := uint64(len(tailData)) / sectorSize
	bodySectors := diskSizeInSectors - headerSectors - tailSectors

	virtualName := fmt.Sprintf("%s_virtual", disk.Name)

	// Segment 1: Header (RAM)
	s1 := fmt.Sprintf("0 %d linear %s 0", headerSectors, headerLoop.Path())
	// Segment 2: Body (Physical)
	s2 := fmt.Sprintf("%d %d linear /dev/%s %d", headerSectors, bodySectors, disk.Name, headerSectors)
	// Segment 3: Tail (RAM)
	s3 := fmt.Sprintf("%d %d linear %s 0", headerSectors+bodySectors, tailSectors, tailLoop.Path())

	table := fmt.Sprintf("%s\n%s\n%s", s1, s2, s3)

	dmsetupCmd := exec.Command("dmsetup", "create", virtualName, "--table", table)
	if output, err := dmsetupCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("dmsetup create failed: %v, output: %s", err, string(output))
	}

	// 3. Partition mapping and visibility
	_ = exec.Command("kpartx", "-av", fmt.Sprintf("/dev/mapper/%s", virtualName)).Run()

	udevRule := fmt.Sprintf(`SUBSYSTEM=="block", KERNEL=="dm-*", ENV{DM_NAME}=="%s*", ENV{UDISKS_IGNORE}:="0", ENV{UDISKS_PRESENTATION_HIDE}:="0", ENV{UDISKS_SYSTEM}:="0", ENV{UDISKS_AUTO}:="1"`, virtualName)
	rulePath := fmt.Sprintf("/run/udev/rules.d/99-zz-disk-remap-%s.rules", disk.Name)
	_ = os.WriteFile(rulePath, []byte(udevRule), 0644)
	_ = exec.Command("udevadm", "control", "--reload-rules").Run()
	_ = exec.Command("udevadm", "trigger", "--action=change", "--sysname-match="+virtualName+"*").Run()

	success = true
	return nil
}

func Remove(disk *ghw.Disk) error {
	Log.WithField("disk", disk.Name).Info("Removing virtual disk")
	virtualName := fmt.Sprintf("%s_virtual", disk.Name)
	mapperPath := fmt.Sprintf("/dev/mapper/%s", virtualName)

	_ = os.Remove(fmt.Sprintf("/run/udev/rules.d/99-zz-disk-remap-%s.rules", disk.Name))
	_ = exec.Command("kpartx", "-d", mapperPath).Run()
	_ = exec.Command("dmsetup", "remove", virtualName).Run()

	// Detach loops for both header and tail
	for _, suffix := range []string{".header", ".tail"} {
		path := "/dev/shm/" + disk.Name + suffix
		findLoopCmd := exec.Command("losetup", "-j", path)
		if output, err := findLoopCmd.Output(); err == nil {
			for _, line := range strings.Split(string(output), "\n") {
				if parts := strings.Split(line, ":"); len(parts) > 0 && parts[0] != "" {
					_ = exec.Command("losetup", "-d", parts[0]).Run()
				}
			}
		}
		_ = os.Remove(path)
	}

	return nil
}

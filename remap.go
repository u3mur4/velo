package diskremap

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/freddierice/go-losetup/v2"
	"github.com/jaypipes/ghw"
)

func diskToFileName(disk *ghw.Disk) string {
	return fmt.Sprintf("%s.data", disk.Name)
}

func Create(disk *ghw.Disk) error {
	status, err := Status(disk)
	if err != nil {
		return err
	}

	if status.HasSignature {
		return fmt.Errorf("disk is unlocked")
	}

	data, err := readFirstMiB(disk)
	if err != nil {
		return err
	}
	xorData := xorWithIndex(data)

	filename := diskToFileName(disk)
	dataFilePath, err := WriteBytesToDevShm(filename, xorData)
	if err != nil {
		return err
	}

	loopDevice, err := losetup.Attach(dataFilePath, 0, true)
	if err != nil {
		return err
	}

	diskSizeInSectors := disk.SizeBytes / disk.PhysicalBlockSizeBytes
	dataSizeInSectors := uint64(len(data)) / disk.PhysicalBlockSizeBytes

	// <virtual_start> <length> linear <device> <device_offset>
	tableFormat := "%d %d linear %s %d"

	file_tableEntry := fmt.Sprintf(tableFormat, 0, dataSizeInSectors, loopDevice.Path(), 0)
	disk_tableEntry := fmt.Sprintf(tableFormat, dataSizeInSectors, diskSizeInSectors-dataSizeInSectors, fmt.Sprintf("/dev/%s", disk.Name), dataSizeInSectors)

	table := fmt.Sprintf("%s\n%s", file_tableEntry, disk_tableEntry)
	// tableFilePath, err := WriteBytesToDevShm(fmt.Sprintf("%s.table", disk.Name), []byte(table))
	// if err != nil {
	// 	loopDevice.Remove()
	// 	loopDevice.Detach()
	// 	return err
	// }
	// _ = tableFilePath // suppress unused variable warning

	dmsteupCmd := exec.Command("dmsetup", "create", fmt.Sprintf("%s_virtual", disk.Name), "--table", table)
	dmsteupCmd.Stdout = os.Stdout
	dmsteupCmd.Stderr = os.Stderr
	fmt.Println(dmsteupCmd.String())
	err = dmsteupCmd.Run()
	if err != nil {
		loopDevice.Remove()
		loopDevice.Detach()
		return err
	}

	// kpartx -av /dev/mapper/sdd_virtual
	kpartxCmd := exec.Command("kpartx", "-av", fmt.Sprintf("/dev/mapper/%s_virtual", disk.Name))
	kpartxCmd.Stdout = os.Stdout
	kpartxCmd.Stderr = os.Stderr
	fmt.Println(kpartxCmd.String())
	err = kpartxCmd.Run()
	if err != nil {
		dmremoveCmd := exec.Command("dmsetup", "remove", fmt.Sprintf("%s_virtual", disk.Name))
		dmremoveCmd.Stdout = os.Stdout
		dmremoveCmd.Stderr = os.Stderr
		_ = dmremoveCmd.Run()

		loopDevice.Remove()
		loopDevice.Detach()
		return err
	}

	return nil
}

func Remove(disk *ghw.Disk) error {
	fmt.Println("remove disk remap is not implmeneted yet")
	return nil
}

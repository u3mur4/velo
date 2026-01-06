package velo

import (
	"errors"
	"fmt"
	"os"

	"gitea.morix.site/velo/losetup"
	"github.com/anatol/devmapper.go"
	"github.com/jaypipes/ghw"
)

func Create(disk *ghw.Disk, password string) error {
	logger.WithField("disk", disk.Name).Info("Starting virtual disk creation")

	// 0. Ensure a clean slate
	_ = Remove(disk)

	// Prepare decrypted regions
	headerData, err := getUnveiledHeader(disk, password)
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
	headerPath, err := writeBytesToDevShm(disk.Name+".header", headerData)
	if err != nil {
		return err
	}
	headerLoop, err := losetup.Attach(headerPath, 0, true)
	if err != nil {
		return err
	}

	// 2. Create device-mapper target (2 segments)
	headerSize := uint64(len(headerData))
	bodySize := disk.SizeBytes - headerSize

	virtualName := getVirtualName(disk.Name)

	// Segment 1: Header (RAM)
	s1 := devmapper.LinearTable{
		Start:         0,
		Length:        headerSize,
		BackendDevice: headerLoop.Path(),
		BackendOffset: 0,
	}
	// Segment 2: Body (Physical)
	s2 := devmapper.LinearTable{
		Start:         headerSize,
		Length:        bodySize,
		BackendDevice: "/dev/" + disk.Name,
		BackendOffset: headerSize,
	}

	if err := devmapper.CreateAndLoad(virtualName, "", 0, s1, s2); err != nil {
		return fmt.Errorf("devmapper create failed: %v", err)
	}

	success = true
	return nil
}

func Remove(disk *ghw.Disk) error {
	logger.WithField("disk", disk.Name).Info("Removing virtual disk")
	virtualName := getVirtualName(disk.Name)

	var errs []error

	if err := devmapper.Remove(virtualName); err != nil {
		logger.WithError(err).WithField("disk", disk.Name).Info("devmapper remove failed")
		errs = append(errs, err)
	}

	// Detach loops for data
	for _, suffix := range []string{".header"} {
		path := "/dev/shm/" + disk.Name + suffix

		// Use local losetup package to find and detach
		if devices, err := losetup.FindAssociatedForFile(path); err == nil {
			for _, dev := range devices {
				if err := dev.Detach(); err != nil {
					logger.WithError(err).WithField("disk", disk.Name).Error("losetup detach failed")
					errs = append(errs, err)
				}
			}
		}

		if err := os.Remove(path); err != nil {
			if !os.IsNotExist(err) {
				logger.WithError(err).WithField("disk", disk.Name).Error("os remove failed")
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}

func getVirtualName(diskName string) string {
	return fmt.Sprintf("velo_%s", diskName)
}

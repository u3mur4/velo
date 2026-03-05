package velo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/anatol/devmapper.go"
	"github.com/jaypipes/ghw"
	"github.com/u3mur4/velo/losetup"
)

// Create sets up a virtual device for the given disk by unveiling its LUKS header
// and creating a device-mapper target.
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
	headerPath := getHeaderPath(disk)
	if err := writePrivateFile(headerPath, headerData); err != nil {
		return err
	}
	headerLoop, err := losetup.Attach(headerPath, 0, true)
	if err != nil {
		return err
	}

	// 2. Create device-mapper target (2 segments)
	headerSize := uint64(len(headerData))
	bodySize := disk.SizeBytes - headerSize

	virtualName := GetVirtualName(disk)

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
		BackendDevice: GetDevicePath(disk),
		BackendOffset: headerSize,
	}

	if err := devmapper.CreateAndLoad(virtualName, "", 0, s1, s2); err != nil {
		return fmt.Errorf("devmapper create failed: %v", err)
	}

	success = true
	return nil
}

// Remove tears down the virtual device and cleans up associated resources.
func Remove(disk *ghw.Disk) error {
	logger.WithField("disk", disk.Name).Info("Removing virtual disk")
	virtualName := GetVirtualName(disk)

	var errs []error

	if err := devmapper.Remove(virtualName); err != nil {
		logger.WithError(err).WithField("disk", disk.Name).Info("devmapper remove failed")
		errs = append(errs, err)
	}

	// Detach loops for data
	headerPath := getHeaderPath(disk)
	// Use local losetup package to find and detach
	if devices, err := losetup.FindAssociatedForFile(headerPath); err == nil {
		for _, dev := range devices {
			if err := dev.Detach(); err != nil {
				logger.WithError(err).WithField("disk", disk.Name).Error("losetup detach failed")
				errs = append(errs, err)
			}
		}
	}

	if err := os.Remove(headerPath); err != nil {
		if !os.IsNotExist(err) {
			logger.WithError(err).WithField("disk", disk.Name).Error("os remove failed")
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// GetVirtualName returns the device-mapper name for the virtual device.
func GetVirtualName(disk *ghw.Disk) string {
	return fmt.Sprintf("velo_%s", disk.Name)
}

func getHeaderPath(disk *ghw.Disk) string {
	return filepath.Join("/dev/shm", disk.Name+".header")
}

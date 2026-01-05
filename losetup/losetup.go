package losetup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	LoopControlPath = "/dev/loop-control"

	// ioctl constants
	CtlAdd      = 0x4C80
	CtlRemove   = 0x4C81
	CtlGetFree  = 0x4C82
	SetFd       = 0x4C00
	ClrFd       = 0x4C01
	SetStatus64 = 0x4C04
)

type Device struct {
	number uint64
	flags  int
}

func (d Device) Path() string {
	return fmt.Sprintf("/dev/loop%d", d.number)
}

func (d Device) open() (*os.File, error) {
	return os.OpenFile(d.Path(), d.flags, 0660)
}

// Info struct matching loop_info64 (linux/loop.h)
type Info struct {
	LoDevice         uint64
	LoInode          uint64
	LoRdevice        uint64
	LoOffset         uint64
	LoSizelimit      uint64
	LoNumber         uint32
	LoEncryptType    uint32
	LoEncryptKeySize uint32
	LoFlags          uint32
	FileName         [64]byte
	LoCryptName      [64]byte
	LoEncryptKey     [32]byte
	LoInit           [2]uint64
}

// Add will add a loopback device if it does not exist already.
func (device Device) Add() error {
	ctrl, err := os.OpenFile(LoopControlPath, os.O_RDWR, 0660)
	if err != nil {
		return fmt.Errorf("could not open %v: %v", LoopControlPath, err)
	}
	defer ctrl.Close()
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, ctrl.Fd(), CtlAdd, uintptr(device.number))
	if errno == unix.EEXIST {
		return fmt.Errorf("device already exits")
	}
	if errno != 0 {
		return fmt.Errorf("could not add device (err: %d): %v", errno, errno)
	}
	return nil
}

// Remove will remove a loopback device if it is not busy.
func (device Device) Remove() error {
	ctrl, err := os.OpenFile(LoopControlPath, os.O_RDWR, 0660)
	if err != nil {
		return fmt.Errorf("could not open %v: %v", LoopControlPath, err)
	}
	defer ctrl.Close()
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, ctrl.Fd(), CtlRemove, uintptr(device.number))
	if errno == unix.EBUSY {
		return fmt.Errorf("could not remove, device in use")
	}
	if errno != 0 {
		return fmt.Errorf("could not remove (err: %d): %v", errno, errno)
	}
	return nil
}

// GetFree searches for the first free loopback device. If it cannot find one,
// it will attempt to create one. If anything fails, GetFree will return an
// error.
func GetFree() (Device, error) {
	ctrl, err := os.OpenFile(LoopControlPath, os.O_RDWR, 0660)
	if err != nil {
		return Device{}, fmt.Errorf("could not open %v: %v", LoopControlPath, err)
	}
	defer ctrl.Close()
	dev, _, errno := unix.Syscall(unix.SYS_IOCTL, ctrl.Fd(), CtlGetFree, 0)
	if int(dev) < 0 {
		return Device{}, fmt.Errorf("could not get free device (err: %d): %v", errno, errno)
	}
	return Device{number: uint64(dev), flags: os.O_RDWR}, nil
}

// Attach attaches backingFile to the loopback device starting at offset. If ro
// is true, then the file is attached read only.
func Attach(backingFile string, offset uint64, ro bool) (Device, error) {
	var dev Device

	flags := os.O_RDWR
	if ro {
		flags = os.O_RDONLY
	}

	back, err := os.OpenFile(backingFile, flags, 0660)
	if err != nil {
		return dev, fmt.Errorf("could not open backing file: %v", err)
	}
	defer back.Close()

	dev, err = GetFree()
	if err != nil {
		return dev, err
	}
	dev.flags = flags

	loopFile, err := dev.open()
	if err != nil {
		return dev, fmt.Errorf("could not open loop device: %v", err)
	}
	defer loopFile.Close()

	_, _, errno := unix.Syscall(unix.SYS_IOCTL, loopFile.Fd(), SetFd, back.Fd())
	if errno == 0 {
		info := Info{}
		copy(info.FileName[:], []byte(backingFile))
		info.LoOffset = offset
		if err := setInfo(loopFile.Fd(), info); err != nil {
			unix.Syscall(unix.SYS_IOCTL, loopFile.Fd(), ClrFd, 0)
			return dev, fmt.Errorf("could not set info")
		}
		return dev, nil
	} else {
		return dev, errno
	}
}

// Detach removes the file backing the device.
func (device Device) Detach() error {
	path := device.Path()
	loopFile, err := os.OpenFile(path, os.O_RDONLY, 0660)
	if err != nil {
		return fmt.Errorf("could not open loop device: %v", err)
	}
	defer loopFile.Close()

	_, _, errno := unix.Syscall(unix.SYS_IOCTL, loopFile.Fd(), ClrFd, 0)
	if errno != 0 {
		return fmt.Errorf("error clearing loopfile: %v", errno)
	}

	return nil
}

func setInfo(fd uintptr, info Info) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, SetStatus64, uintptr(unsafe.Pointer(&info)))
	if errno != 0 {
		return fmt.Errorf("ioctl LOOP_SET_STATUS64 failed: %v", errno)
	}
	return nil
}

// FindAssociatedForFile returns a list of loop devices backed by the given file.
// It scans /sys/block/loop*/loop/backing_file.
func FindAssociatedForFile(file string) ([]Device, error) {
	absFile, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}

	// Handle symlinks for the target file
	realFile, err := filepath.EvalSymlinks(absFile)
	if err != nil {
		// Fallback to absFile if it doesn't exist yet (though it should for this usage)
		realFile = absFile
	}

	matches := []Device{}
	glob := "/sys/class/block/loop*"
	paths, err := filepath.Glob(glob)
	if err != nil {
		return nil, err
	}

	for _, p := range paths {
		// p is like /sys/class/block/loop0
		// backing file is in p/loop/backing_file
		bfPath := filepath.Join(p, "loop", "backing_file")
		content, err := os.ReadFile(bfPath)
		if err != nil {
			continue // Not bound or permission error
		}

		backing := strings.TrimSpace(string(content))
		if backing == "" {
			continue
		}

		// Also resolve symlinks for the backing file found in sysfs
		// (though kernel usually stores absolute path)
		if backing == realFile || backing == absFile {
			// Extract number from "loopN"
			base := filepath.Base(p) // "loop0"
			var num uint64
			if _, err := fmt.Sscanf(base, "loop%d", &num); err == nil {
				matches = append(matches, Device{number: num, flags: os.O_RDWR})
			}
		}
	}

	return matches, nil
}

package diskremap

import (
	"fmt"
	"strings"

	"github.com/jaypipes/ghw"
)

func xorWithIndex(data []byte) []byte {
	out := make([]byte, len(data))
	copy(out, data)
	for i, b := range out {
		out[i] = b ^ uint8(0x22+i)
	}
	return out
}

func Lock(disk *ghw.Disk) error {
	status, err := Status(disk)
	if err != nil {
		return err
	}

	if !status.HasSignature {
		return fmt.Errorf("disk is already locked")
	}


	return Toogle(disk)
}

func Unlock(disk *ghw.Disk) error {
	status, err := Status(disk)
	if err != nil {
		return err
	}

	if status.HasSignature && strings.EqualFold(status.Type, "luks") {
		return fmt.Errorf("disk is already locked")
	}

	return Toogle(disk)
}

func Toogle(disk *ghw.Disk) error {
	data, err := readFirstMiB(disk)
	if err != nil {
		return err
	}

	xorData := xorWithIndex(data)

	return writeFirstMiB(disk, xorData)
}

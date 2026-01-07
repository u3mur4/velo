package velo

import (
	"os"
	"path/filepath"
)

func writePrivateFile(filePath string, data []byte) error {
	return os.WriteFile(filePath, data, 0600)
}

func writeBytesToDevShm(name string, data []byte) (string, error) {
	filePath := filepath.Join("/dev/shm", name)
	return filePath, writePrivateFile(filePath, data)
}

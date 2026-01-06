package velo

import (
	"os"
	"path"
)

func writeBytesToDir(file_path string, data []byte) error {
	return os.WriteFile(file_path, data, 0600)
}

func WriteBytesToDevShm(name string, data []byte) (string, error) {
	file_path := path.Join("/dev/shm", name)
	return file_path, writeBytesToDir(file_path, data)
}

func IsRoot() bool {
	return os.Geteuid() == 0
}

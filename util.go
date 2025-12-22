package diskremap

import (
	"os"
	"path"
)

func writeBytesToDir(file_path string, data []byte) error {
	return os.WriteFile(file_path, data, 0600)
}

func WriteBytesToTmp(name string, data []byte) (string, error) {
	file_path := path.Join("/tmp", name)
	return file_path, writeBytesToDir(file_path, data)
}

func WriteBytesToDevShm(name string, data []byte) (string, error) {
	file_path := path.Join("/dev/shm", name)
	return file_path, writeBytesToDir(file_path, data)
}


func WriteBytesToVarTmp(name string, data []byte) (string, error) {
	file_path := path.Join("/var/tmp", name)
	return file_path, writeBytesToDir(file_path, data)
}

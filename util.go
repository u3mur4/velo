package diskremap

import (
	"fmt"
	"os"
)

func writeBytesToDir(name, dir string, data []byte) (string, error) {
	if name == "" {
		return "", fmt.Errorf("device name must be provided")
	}
	pattern := fmt.Sprintf("%s-header.*.data", name)
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	defer file.Close()

	if _, err := file.Write(data); err != nil {
		return "", err
	}
	return file.Name(), nil
}

func WriteBytesToTmp(name string, data []byte) (string, error) {
	return writeBytesToDir(name, "/tmp", data)
}

func WriteBytesToVarTmp(name string, data []byte) (string, error) {
	return writeBytesToDir(name, "/var/tmp", data)
}

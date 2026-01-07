package velo

import (
	"os"
)

func writePrivateFile(filePath string, data []byte) error {
	return os.WriteFile(filePath, data, 0600)
}

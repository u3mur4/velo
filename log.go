package velo

import (
	"os"

	"github.com/sirupsen/logrus"
)

var logger = logrus.New()

// InitLog initializes the global logger with the specified log level.
func InitLog(levelStr string) {
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})
	logger.SetOutput(os.Stderr)

	level, err := logrus.ParseLevel(levelStr)
	if err != nil {
		logger.Warnf("Invalid log level '%s', defaulting to 'warning'", levelStr)
		level = logrus.WarnLevel
	}
	logger.SetLevel(level)
}

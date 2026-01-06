package velo

import (
	"os"

	"github.com/sirupsen/logrus"
)

var logger = logrus.New()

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

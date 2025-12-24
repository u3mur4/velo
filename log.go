package diskremap

import (
	"os"

	"github.com/sirupsen/logrus"
)

var Log = logrus.New()

func InitLog(levelStr string) {
	Log.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})
	Log.SetOutput(os.Stderr)

	level, err := logrus.ParseLevel(levelStr)
	if err != nil {
		Log.Warnf("Invalid log level '%s', defaulting to 'warning'", levelStr)
		level = logrus.WarnLevel
	}
	Log.SetLevel(level)
}

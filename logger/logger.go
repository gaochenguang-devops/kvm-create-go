package logger

import (
	"fmt"
	"io"
	"os"

	"github.com/sirupsen/logrus"
)

// 创建一个新的logger实例。可以创建任意多个。
var Log = logrus.New()

type CustomFormatter struct {
	logrus.TextFormatter
}
type LogOptions struct {
	Verbose bool
}

func (f *CustomFormatter) Format(entry *logrus.Entry) ([]byte, error) {
	// entry.Time = entry.Time.Local() // 使用本地时间
	entry.Message = fmt.Sprintf("[LOG]: [ %s ]", entry.Message)
	return f.TextFormatter.Format(entry)
}

func Init(options LogOptions) error {
	if options.Verbose {
		Log.SetLevel(logrus.DebugLevel)
		Log.SetReportCaller(true)
	} else {
		Log.SetLevel(logrus.InfoLevel)

	}
	Log.Formatter = &CustomFormatter{
		TextFormatter: logrus.TextFormatter{
			ForceColors:      true,
			FullTimestamp:    true,
			TimestampFormat:  "2006-01-02 15:04:05",
			DisableSorting:   true,
			DisableColors:    false,
			QuoteEmptyFields: true,
			DisableTimestamp: false,
		},
	}
	w1 := os.Stdout
	w2, _ := os.OpenFile(".deploy.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	Log.SetOutput(io.MultiWriter(w1, w2))
	return nil
}

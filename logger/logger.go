package logger

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/sirupsen/logrus"
)

// 日志级别常量
const (
	DebugLevel = logrus.DebugLevel
	InfoLevel  = logrus.InfoLevel
	WarnLevel  = logrus.WarnLevel
	ErrorLevel = logrus.ErrorLevel
	FatalLevel = logrus.FatalLevel
	PanicLevel = logrus.PanicLevel
)

// Log 是一个全局日志实例
var Log = logrus.New()

// JSONFormatter 自定义JSON格式
type JSONFormatter struct {
	logrus.JSONFormatter
}

// TextFormatter 自定义文本格式
type CustomFormatter struct {
	logrus.TextFormatter
}

// LogOptions 配置日志选项
type LogOptions struct {
	Verbose        bool         // 是否启用详细日志
	LogDir         string       // 日志目录，默认为当前目录
	LogFilename    string       // 日志文件名，默认为.deploy.log
	EnableRotation bool         // 是否启用日志轮转，默认为false
	JSONFormat     bool         // 是否使用JSON格式，默认为false
	FileLevel      logrus.Level // 文件日志级别，默认为Debug
	ConsoleLevel   logrus.Level // 控制台日志级别，由Verbose决定
}

// Format 自定义格式化输出
func (f *CustomFormatter) Format(entry *logrus.Entry) ([]byte, error) {
	// 根据日志级别设置不同颜色的前缀
	var levelColor, levelText string
	switch entry.Level {
	case logrus.ErrorLevel:
		levelColor = "\033[31m" // 红色
		levelText = "ERROR"
	case logrus.FatalLevel:
		levelColor = "\033[31m" // 红色
		levelText = "FATAL"
	case logrus.PanicLevel:
		levelColor = "\033[31m" // 红色
		levelText = "PANIC"
	case logrus.WarnLevel:
		levelColor = "\033[33m" // 黄色
		levelText = "WARN "
	case logrus.InfoLevel:
		levelColor = "\033[32m" // 绿色
		levelText = "INFO "
	case logrus.DebugLevel:
		levelColor = "\033[36m" // 青色
		levelText = "DEBUG"
	default:
		levelColor = "\033[37m" // 白色
		levelText = "LOG  "
	}

	// 时间格式
	timestamp := entry.Time.Format("2006-01-02 15:04:05.000")

	// 获取调用者信息
	var caller string
	if entry.HasCaller() {
		funcName := filepath.Base(entry.Caller.Function)
		fileName := filepath.Base(entry.Caller.File)
		caller = fmt.Sprintf("%s:%d:%s", fileName, entry.Caller.Line, funcName)
	} else {
		caller = "unknown"
	}

	// 格式化消息
	message := fmt.Sprintf("%s %s[%s]\033[0m [%s] %s",
		timestamp,
		levelColor,
		levelText,
		caller,
		entry.Message)

	// 添加字段信息
	if len(entry.Data) > 0 {
		message += " |"
		for k, v := range entry.Data {
			message += fmt.Sprintf(" %s=%v", k, v)
		}
	}

	return []byte(message + "\n"), nil
}

// Init 初始化日志系统
func Init(options LogOptions) error {
	// 设置日志目录和文件名
	logDir := options.LogDir
	if logDir == "" {
		logDir = "log"
	}

	// 确保日志目录存在
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return fmt.Errorf("无法创建日志目录: %v", err)
	}

	logFilename := options.LogFilename
	if logFilename == "" {
		logFilename = "app.log"
	}

	// 设置日志级别
	fileLevel := options.FileLevel
	if fileLevel == 0 {
		fileLevel = logrus.DebugLevel
	}

	consoleLevel := options.ConsoleLevel
	if consoleLevel == 0 {
		if options.Verbose {
			consoleLevel = logrus.DebugLevel
		} else {
			consoleLevel = logrus.InfoLevel
		}
	}

	// 支持日志轮转
	var logFile string
	if options.EnableRotation {
		// 使用日期作为文件名后缀
		timestamp := time.Now().Format("20060102")
		logFile = filepath.Join(logDir, fmt.Sprintf("%s.%s.log", logFilename, timestamp))
	} else {
		logFile = filepath.Join(logDir, logFilename)
	}

	// 创建文件输出
	fileOutput, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("无法打开日志文件: %v", err)
	}

	// 创建格式化器
	var formatter logrus.Formatter
	if options.JSONFormat {
		formatter = &logrus.JSONFormatter{
			TimestampFormat: "2006-01-02T15:04:05.000Z07:00",
			CallerPrettyfier: func(f *runtime.Frame) (string, string) {
				filename := filepath.Base(f.File)
				return fmt.Sprintf("%s()", filepath.Base(f.Function)), fmt.Sprintf("%s:%d", filename, f.Line)
			},
		}
	} else {
		formatter = &CustomFormatter{
			TextFormatter: logrus.TextFormatter{
				ForceColors:     true,
				FullTimestamp:   true,
				TimestampFormat: "2006-01-02 15:04:05.000",
				DisableSorting:  false,
				DisableColors:   false,
				CallerPrettyfier: func(f *runtime.Frame) (string, string) {
					filename := filepath.Base(f.File)
					return fmt.Sprintf("%s()", filepath.Base(f.Function)), fmt.Sprintf("%s:%d", filename, f.Line)
				},
			},
		}
	}

	// 设置日志格式
	Log.SetFormatter(formatter)

	// 启用调用者信息
	Log.SetReportCaller(true)

	// 清除现有的所有Hook
	Log.Hooks = make(logrus.LevelHooks)

	// 添加新的级别控制Hook
	Log.AddHook(&LevelWriterHook{
		Writers: []LevelWriter{
			{Writer: os.Stdout, MinLevel: consoleLevel}, // 控制台输出
			{Writer: fileOutput, MinLevel: fileLevel},   // 文件输出
		},
		Formatter: formatter,
	})

	// 设置日志级别为Debug（允许所有日志通过）
	Log.SetLevel(logrus.DebugLevel)

	// 设置一个空的Writer，实际输出由Hook处理
	Log.SetOutput(io.Discard)

	return nil
}

// LevelWriter 包含一个io.Writer和最小日志级别
type LevelWriter struct {
	Writer   io.Writer
	MinLevel logrus.Level
}

// LevelWriterHook 自定义Hook，用于根据级别将日志写入不同的输出
type LevelWriterHook struct {
	Writers   []LevelWriter
	Formatter logrus.Formatter
}

// Fire 实现Hook接口
func (h *LevelWriterHook) Fire(entry *logrus.Entry) error {
	line, err := h.Formatter.Format(entry)
	if err != nil {
		return err
	}

	// 根据日志级别写入到不同的输出
	for _, w := range h.Writers {
		if entry.Level <= w.MinLevel {
			if _, err := w.Writer.Write(line); err != nil {
				return err
			}
		}
	}

	return nil
}

// Levels 实现Hook接口，返回所有级别
func (h *LevelWriterHook) Levels() []logrus.Level {
	return logrus.AllLevels
}

// 以下是便捷的日志方法，使代码更简洁

// Debug 记录调试级别的日志
func Debug(args ...interface{}) {
	Log.Debug(args...)
}

// Debugf 记录调试级别的格式化日志
func Debugf(format string, args ...interface{}) {
	Log.Debugf(format, args...)
}

// Info 记录信息级别的日志
func Info(args ...interface{}) {
	Log.Info(args...)
}

// Infof 记录信息级别的格式化日志
func Infof(format string, args ...interface{}) {
	Log.Infof(format, args...)
}

// Warn 记录警告级别的日志
func Warn(args ...interface{}) {
	Log.Warn(args...)
}

// Warnf 记录警告级别的格式化日志
func Warnf(format string, args ...interface{}) {
	Log.Warnf(format, args...)
}

// Error 记录错误级别的日志
func Error(args ...interface{}) {
	Log.Error(args...)
}

// Errorf 记录错误级别的格式化日志
func Errorf(format string, args ...interface{}) {
	Log.Errorf(format, args...)
}

// Fatal 记录致命错误级别的日志
func Fatal(args ...interface{}) {
	Log.Fatal(args...)
}

// Fatalf 记录致命错误级别的格式化日志
func Fatalf(format string, args ...interface{}) {
	Log.Fatalf(format, args...)
}

// Panic 记录引起panic的日志
func Panic(args ...interface{}) {
	Log.Panic(args...)
}

// Panicf 记录引起panic的格式化日志
func Panicf(format string, args ...interface{}) {
	Log.Panicf(format, args...)
}

// WithField 返回一个包含单个字段的Entry
func WithField(key string, value interface{}) *logrus.Entry {
	return Log.WithField(key, value)
}

// WithFields 返回一个包含多个字段的Entry
func WithFields(fields logrus.Fields) *logrus.Entry {
	return Log.WithFields(fields)
}

// WithError 创建一个带错误信息的日志Entry
func WithError(err error) *logrus.Entry {
	return Log.WithError(err)
}

// WithContext 创建一个带上下文信息的日志Entry
func WithContext(ctx map[string]interface{}) *logrus.Entry {
	return Log.WithFields(logrus.Fields(ctx))
}

// WithOperation 创建一个带操作名称的日志Entry
func WithOperation(operation string) *logrus.Entry {
	return Log.WithField("operation", operation)
}

// WithHost 创建一个带主机信息的日志Entry
func WithHost(host string) *logrus.Entry {
	return Log.WithField("host", host)
}

// WithVM 创建一个带虚拟机信息的日志Entry
func WithVM(vmName string) *logrus.Entry {
	return Log.WithField("vm", vmName)
}

// WithComponent 创建一个带组件信息的日志Entry
func WithComponent(component string) *logrus.Entry {
	return Log.WithField("component", component)
}

// WithUser 创建一个带用户信息的日志Entry
func WithUser(user string) *logrus.Entry {
	return Log.WithField("user", user)
}

// WithRequest 创建一个带请求ID的日志Entry
func WithRequest(requestID string) *logrus.Entry {
	return Log.WithField("request_id", requestID)
}

// WithTags 创建一个带标签的日志Entry
func WithTags(tags ...string) *logrus.Entry {
	return Log.WithField("tags", tags)
}

package version

import (
	"fmt"
	"runtime"
)

var (
	version   = "V1.0"
	buildDate = "1970-01-01T00:00:00Z"
	author    = "gcg"
	commit    = "xxxxxxxx"
)

type Info struct {
	Version   string `json:"version"`
	BuildDate string `json:"buildDate"`
	Author    string `json:"author"`
	Commit    string `json:"commit"`
	GoVersion string `json:"goVersion"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

func (info Info) String() string {
	return fmt.Sprintf(
		"版本信息:\n  版本号: %s\n  构建日期: %s\n  作者: %s\n  提交哈希: %s\n  Go版本: %s\n  操作系统: %s\n  架构: %s",
		info.Version,
		info.BuildDate,
		info.Author,
		info.Commit,
		info.GoVersion,
		info.OS,
		info.Arch,
	)
}

func Get() Info {
	return Info{
		Version:   version,
		BuildDate: buildDate,
		Author:    author,
		Commit:    commit,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

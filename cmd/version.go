/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"vm/logger"
	"vm/version"

	"github.com/spf13/cobra"
)

// versionCmd represents the version command
func VersionCmd() *cobra.Command {
	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "version",
		Long:  `虚拟机创建工具脚本版本号`,
		Run: func(cmd *cobra.Command, args []string) {
			logger.Log.Debugf("执行version命令")
			marshalled, err := json.Marshal(version.Get())
			if err != nil {
				logger.Log.Error(err)
				os.Exit(1)
			}
			versionInfo := version.Get()
			logger.Log.Debugf("版本信息: 版本号=%s, 构建日期=%s, 作者=%s",
				versionInfo.Version, versionInfo.BuildDate, versionInfo.Author)
			fmt.Println(string(marshalled))

		},
	}
	return versionCmd
}

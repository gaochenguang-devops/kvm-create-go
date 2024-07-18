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
			marshalled, err := json.Marshal(version.Get())
			if err != nil {
				logger.Log.Error(err)
				os.Exit(1)
			}
			fmt.Println(string(marshalled))

		},
	}
	return versionCmd
}

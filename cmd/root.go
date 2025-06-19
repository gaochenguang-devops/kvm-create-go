/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"os"
	"vm/logger"

	"github.com/spf13/cobra"
)

type rootOpts struct {
	cfgFile     string
	debugModeOn bool
	logToJSON   bool
	logDir      string
	logFile     string
	logRotate   bool
}

var rootOpt rootOpts

var rootCmd = &cobra.Command{
	Use:   "kvm-create-go",
	Short: "虚拟机创建工具",
	Long: `
	这是一个虚拟机创建脚本,可以一键完成kvm虚拟机创建`,
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.AddCommand(VersionCmd(), RunCmd(), DelCmd(), InstallCmd(), ShellCmd(), LocalCreateCmd(), LocalDeleteCmd(), StatsCmd(), CheckCmd())
	rootCmd.PersistentFlags().StringVar(&rootOpt.cfgFile, "config", "", "config file (default is ./parameter.xlsx)")
	rootCmd.PersistentFlags().BoolVarP(&rootOpt.debugModeOn, "debug", "d", false, "turn on debug mode")
	rootCmd.PersistentFlags().BoolVar(&rootOpt.logToJSON, "json-log", false, "output logs in JSON format")
	rootCmd.PersistentFlags().StringVar(&rootOpt.logDir, "log-dir", "log", "directory to store log files")
	rootCmd.PersistentFlags().StringVar(&rootOpt.logFile, "log-file", "app", "base name for log files")
	rootCmd.PersistentFlags().BoolVar(&rootOpt.logRotate, "log-rotate", true, "enable log rotation by date")
}
func initConfig() {
	if rootOpt.cfgFile == "" {
		// Use config file from the flag.
		rootOpt.cfgFile = "./parameter.xlsx"
	}
	if err := logger.Init(logger.LogOptions{
		Verbose:        rootOpt.debugModeOn,
		LogDir:         rootOpt.logDir,
		LogFilename:    rootOpt.logFile,
		EnableRotation: rootOpt.logRotate,
		JSONFormat:     rootOpt.logToJSON,
		FileLevel:      logger.DebugLevel,
	}); err != nil {
		panic(fmt.Sprintf("failed to init logger: %v\n", err))
	}

}

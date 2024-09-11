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
	// logToFile   bool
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
	rootCmd.AddCommand(VersionCmd(), RunCmd(), DelCmd(), InstallCmd(), ShellCmd(), LocalCreateCmd(), LocalDeleteCmd())
	// rootCmd.Flags().BoolP("run", "r", false, "Help message for toggle")
	rootCmd.PersistentFlags().StringVar(&rootOpt.cfgFile, "config", "", "config file (default is ./parameter.xlsx)")
	rootCmd.PersistentFlags().BoolVarP(&rootOpt.debugModeOn, "debug", "d", false, "turn on debug mode")
}
func initConfig() {
	if rootOpt.cfgFile == "" {
		// Use config file from the flag.
		rootOpt.cfgFile = "./parameter.xlsx"
	}
	if err := logger.Init(logger.LogOptions{
		Verbose: rootOpt.debugModeOn,
	}); err != nil {
		panic(fmt.Sprintf("failed to init logger: %v\n", err))
	}
}

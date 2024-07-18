/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"vm/logger"
	"vm/utils"

	"github.com/spf13/cobra"
)

// runCmd represents the run command
func InstallCmd() *cobra.Command {
	var installCmd = &cobra.Command{
		Use:   "install",
		Short: "安装kvm包",
		Long:  `预先安装kvm虚拟化包.`,
		Run: func(cmd *cobra.Command, args []string) {
			if Ok {
				pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
				if err != nil {
					logger.Log.Error(err)
				} else {
					utils.InstallPackage(pms)
				}
			} else {
				fmt.Print("please use kvmcreate install -a  OR  kvmcreate install --all")
			}
		},
	}
	installCmd.Flags().BoolVarP(&Ok, "all", "a", false, "是否开始安装虚拟化环境。默认False")
	return installCmd
}

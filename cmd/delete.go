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
func DelCmd() *cobra.Command {
	var delCmd = &cobra.Command{
		Use:   "delete",
		Short: "删除kvm虚拟机",
		Long:  `通过excel和脚本，实现批量kvm虚拟机删除.`,
		Run: func(cmd *cobra.Command, args []string) {
			option := "delete"
			if Ok {
				pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
				if err != nil {
					logger.Log.Error(err)
				} else {
					utils.VmAllCreate(pms, option, sshFlag.user, sshFlag.password, sshFlag.port)
				}
			} else {
				fmt.Print("please use kvmcreate delete -a  OR  kvmcreate delete --all")
			}
		},
	}
	delCmd.Flags().BoolVarP(&Ok, "all", "a", false, "是否开始全部删除。默认False")
	return delCmd
}

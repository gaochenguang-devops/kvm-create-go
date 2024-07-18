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

type SshFlag struct {
	user     string
	password string
	port     int
}

var Ok bool

var sshFlag SshFlag

// runCmd represents the run command
func RunCmd() *cobra.Command {
	var runCmd = &cobra.Command{
		Use:   "create",
		Short: "运行kvm虚拟机",
		Long:  `通过excel和脚本，实现批量kvm虚拟机创建.  example: ./vm create -a`,
		Run: func(cmd *cobra.Command, args []string) {
			option := "create"
			if Ok {
				pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
				if err != nil {
					logger.Log.Error(err)
				} else {
					utils.VmAllCreate(pms, option, sshFlag.user, sshFlag.password, sshFlag.port)
				}

			} else {
				fmt.Print("please use kvmcreate create -a  OR  kvmcreate create --all")
			}

		},
	}
	runCmd.Flags().StringVarP(&sshFlag.user, "user", "u", "root", "ssh用户名")
	runCmd.Flags().StringVarP(&sshFlag.password, "password", "p", "1", "ssh密码")
	runCmd.Flags().IntVarP(&sshFlag.port, "port", "P", 22, "ssh端口")
	runCmd.Flags().BoolVarP(&Ok, "all", "a", false, "是否开始创建。默认False")
	return runCmd
}

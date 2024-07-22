/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"vm/logger"
	"vm/utils"
	"vm/variable"

	"github.com/spf13/cobra"
)

func ShellCmd() *cobra.Command {
	shellFlags := &variable.RunFlags{}
	com := &variable.Commands{}
	var shellCmd = &cobra.Command{
		Use:   "shell",
		Short: "执行shell命令",
		Long:  `kvm-create-go shell -c "ip a"`,
		Run: func(cmd *cobra.Command, args []string) {
			if com.Command != "" {
				shellWithArgs(shellFlags, com)
			} else {
				fmt.Print("shell命令不能为空")
			}

		},
	}
	shellCmd.Flags().StringVarP(&shellFlags.Hosts, "limit", "l", "", "指定pm")
	shellCmd.Flags().StringVarP(&shellFlags.User, "user", "u", "root", "ssh用户名")
	shellCmd.Flags().StringVarP(&shellFlags.Password, "password", "p", "1", "ssh密码")
	shellCmd.Flags().IntVarP(&shellFlags.Port, "port", "P", 22, "ssh端口")
	shellCmd.Flags().StringVarP(&com.Command, "commond", "c", "", "需要执行的shell命令")
	return shellCmd
}

func shellWithArgs(shellFlags *variable.RunFlags, commond *variable.Commands) error {
	// 获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}
	// 指定主机ip参数不为空
	if len(shellFlags.Hosts) != 0 {
		//正常指定执行
		msg := utils.SingleExecuteCommand(pms, shellFlags, commond)
		fmt.Print(msg)

	} else {
		//否则全量执行
		msg := utils.AllExecuteCommand(pms, shellFlags, commond)
		fmt.Print(msg)
	}
	return nil
}

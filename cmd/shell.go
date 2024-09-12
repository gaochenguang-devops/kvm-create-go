/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"vm/logger"
	utils "vm/pkg"
	"vm/variable"

	"github.com/spf13/cobra"
)

func ShellCmd() *cobra.Command {
	shellFlags := &variable.Flags{}
	com := &variable.Commands{}
	var shellCmd = &cobra.Command{
		Use:   "shell",
		Short: "执行shell命令",
		Long:  `kvm-create-go shell -c "ip a"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if com.Command != "" {
				shellWithArgs(shellFlags, com)
			} else {
				return fmt.Errorf("shell命令不能为空")
			}
			return nil
		},
	}
	shellCmd.Flags().StringVarP(&shellFlags.Hosts, "limit", "l", "", "指定pm")
	shellCmd.Flags().StringVarP(&shellFlags.User, "user", "u", "root", "ssh用户名")
	shellCmd.Flags().StringVarP(&shellFlags.Password, "password", "p", "1", "ssh密码")
	shellCmd.Flags().IntVarP(&shellFlags.Port, "port", "P", 22, "ssh端口")
	shellCmd.Flags().StringVarP(&com.Command, "commond", "c", "", "需要执行的shell命令")
	shellCmd.Flags().IntVarP(&shellFlags.Concurrency, "concurrency", "f", 1, "指定host并发数,默认为1")
	shellCmd.Flags().BoolVarP(&shellFlags.Sf, "Secret", "s", false, "是否免密执行,默认false")
	return shellCmd
}

func shellWithArgs(shellFlags *variable.Flags, commond *variable.Commands) error {
	// 获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}
	// 指定主机ip参数不为空
	if len(shellFlags.Hosts) != 0 {
		//正常指定执行
		utils.SingleExecuteCommand(pms, shellFlags, commond)

	} else {
		//否则全量执行
		utils.AllExecuteCommand(pms, shellFlags, commond)

	}
	return nil
}

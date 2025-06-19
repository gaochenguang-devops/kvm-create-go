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
		Long:  `在远程主机上执行shell命令，支持批量执行和并发控制。例如：kvm-create-go shell -c "ip a"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if com.Command == "" {
				return fmt.Errorf("shell命令不能为空，请使用-c参数指定要执行的命令")
			}
			return runShell(shellFlags, com)
		},
	}
	shellCmd.Flags().StringVarP(&shellFlags.Hosts, "limit", "l", "", "指定单台或多台主机执行，多台用逗号分隔")
	shellCmd.Flags().StringVarP(&shellFlags.User, "user", "u", "root", "ssh用户名")
	shellCmd.Flags().StringVarP(&shellFlags.Password, "password", "p", "1", "ssh密码")
	shellCmd.Flags().IntVarP(&shellFlags.Port, "port", "P", 22, "ssh端口")
	shellCmd.Flags().StringVarP(&com.Command, "command", "c", "", "需要执行的shell命令")
	shellCmd.Flags().IntVarP(&shellFlags.Concurrency, "concurrency", "f", 1, "指定host并发数，默认为1")
	shellCmd.Flags().BoolVarP(&shellFlags.Sf, "Secret", "s", false, "是否免密执行，默认false")

	// 新增功能参数
	shellCmd.Flags().IntVarP(&com.Timeout, "timeout", "t", 30, "命令执行超时时间(秒)")
	shellCmd.Flags().StringVarP(&com.Format, "format", "o", "text", "输出格式: text, json, table")
	shellCmd.Flags().StringVarP(&com.Filter, "filter", "g", "", "过滤输出结果(grep)")
	shellCmd.Flags().BoolVarP(&com.SaveHistory, "save-history", "H", true, "是否保存命令历史")

	return shellCmd
}

func runShell(shellFlags *variable.Flags, command *variable.Commands) error {
	// 获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.WithError(err).Error("读取配置文件失败")
		return err
	}

	// 指定主机ip参数不为空
	if len(shellFlags.Hosts) != 0 {
		// 在指定主机上执行命令
		err = utils.SingleExecuteCommand(pms, shellFlags, command)
		if err != nil {
			logger.Log.WithError(err).Error("在指定主机上执行命令失败")
			return err
		}
	} else {
		// 在所有主机上执行命令
		err = utils.AllExecuteCommand(pms, shellFlags, command)
		if err != nil {
			logger.Log.WithError(err).Error("在所有主机上执行命令失败")
			return err
		}
	}

	return nil
}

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
		Use:   "shell -c \"命令\" [-t 目标IP] [-p 密码]",
		Short: "执行shell命令",
		Long: `在远程主机或虚拟机上执行shell命令，支持批量执行。
详细说明：
  支持批量执行shell命令
  支持指定目标IP或虚拟机
  支持使用密码或密钥认证

使用示例：
  # 在所有主机上执行命令
  kvm-create-go shell -c "ip a" -p password

  # 在所有主机上执行命令，使用密钥认证
  kvm-create-go shell -c "ip a" -s

  # 在指定主机上执行命令
  kvm-create-go shell -c "ip a" -t 192.168.1.100 -p password

  # 在所有虚拟机上执行命令
  kvm-create-go shell -c "ip a" -T vm -p password

  # 指定并发执行数量
  kvm-create-go shell -c "ip a" -C 5 -p password`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if com.Command == "" {
				return fmt.Errorf("shell命令不能为空，请使用-c参数指定要执行的命令")
			}

			// 设置默认值
			if com.Timeout <= 0 {
				com.Timeout = 30
			}
			if com.Format == "" {
				com.Format = "text"
			}

			// 兼容旧参数，如果指定了-l或-v但没有指定-t，则将值赋给Target
			if com.Target == "" && (shellFlags.Hosts != "" || com.LegacyVmTarget != "") {
				if shellFlags.Hosts != "" {
					com.Target = shellFlags.Hosts
					// 标记为主机模式
					com.TargetType = "host"
				} else if com.LegacyVmTarget != "" {
					com.Target = com.LegacyVmTarget
					// 标记为虚拟机模式
					com.TargetType = "vm"
				}
			}

			return runShell(shellFlags, com)
		},
	}

	// 常用核心参数
	shellCmd.Flags().StringVarP(&com.Command, "command", "c", "", "需要执行的shell命令")
	shellCmd.Flags().StringVarP(&com.Target, "target", "t", "", "执行目标的IP地址，多个用逗号分隔")
	shellCmd.Flags().StringVarP(&com.TargetType, "type", "T", "auto", "目标类型: host(主机), vm(虚拟机), auto(自动检测)")
	shellCmd.Flags().StringVarP(&shellFlags.Password, "password", "p", "1", "SSH密码")

	// 次要参数
	shellCmd.Flags().IntVarP(&shellFlags.Concurrency, "concurrency", "C", 3, "并发执行数量")
	shellCmd.Flags().StringVarP(&com.Filter, "filter", "f", "", "过滤输出结果")

	// 隐藏的高级参数
	shellCmd.Flags().StringVarP(&shellFlags.User, "user", "u", "root", "SSH用户名")
	shellCmd.Flags().IntVarP(&shellFlags.Port, "port", "P", 22, "SSH端口")
	shellCmd.Flags().BoolVarP(&shellFlags.Sf, "secret", "s", false, "使用SSH密钥认证")
	shellCmd.Flags().IntVar(&com.Timeout, "timeout", 30, "命令执行超时时间(秒)")
	shellCmd.Flags().StringVar(&com.Format, "format", "text", "输出格式: text, json, table")
	shellCmd.Flags().BoolVar(&com.SaveHistory, "save-history", true, "保存命令历史")

	// 隐藏不常用参数
	shellCmd.Flags().MarkHidden("user")
	shellCmd.Flags().MarkHidden("port")
	shellCmd.Flags().MarkHidden("timeout")
	shellCmd.Flags().MarkHidden("format")
	shellCmd.Flags().MarkHidden("save-history")
	shellCmd.Flags().MarkHidden("limit")
	shellCmd.Flags().MarkHidden("vm")

	// 必需的参数
	shellCmd.MarkFlagRequired("command")

	return shellCmd
}

func runShell(shellFlags *variable.Flags, command *variable.Commands) error {
	// 获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.WithError(err).Error("读取配置文件失败")
		return err
	}

	// 如果指定了Target，则根据类型执行不同的命令
	if command.Target != "" {
		// 判断目标类型
		switch command.TargetType {
		case "vm", "virtual-machine":
			// 在虚拟机上执行
			return utils.ExecuteVMCommand(shellFlags, command)
		case "host", "physical-machine":
			// 设置Hosts参数，使用SingleExecuteCommand
			shellFlags.Hosts = command.Target
			return utils.SingleExecuteCommand(pms, shellFlags, command)
		case "auto":
			// 自动检测目标类型
			// 默认假设为物理机
			isVM := false

			// 检查是否为虚拟机IP
			for _, vms := range pms {
				for _, vm := range vms {
					for _, ip := range vm.Ip {
						if ip.Mip == command.Target {
							isVM = true
							break
						}
					}
					if isVM {
						break
					}
				}
				if isVM {
					break
				}
			}

			if isVM {
				// 是虚拟机IP
				return utils.ExecuteVMCommand(shellFlags, command)
			} else {
				// 假设是物理机IP
				shellFlags.Hosts = command.Target
				return utils.SingleExecuteCommand(pms, shellFlags, command)
			}
		default:
			return fmt.Errorf("未知的目标类型: %s", command.TargetType)
		}
	} else if command.TargetType == "vm" || command.TargetType == "virtual-machine" {
		// 指定了-T vm但没有-t，则在所有虚拟机上执行
		return utils.ExecuteVMCommandAll(pms, shellFlags, command)
	} else if command.TargetType == "host" || command.TargetType == "physical-machine" {
		// 指定了-T host但没有-t，则在所有物理机上执行
		return utils.AllExecuteCommand(pms, shellFlags, command)
	} else if len(shellFlags.Hosts) != 0 {
		// 兼容旧版本，指定主机IP
		return utils.SingleExecuteCommand(pms, shellFlags, command)
	} else {
		// 默认在所有主机上执行命令
		return utils.AllExecuteCommand(pms, shellFlags, command)
	}
}

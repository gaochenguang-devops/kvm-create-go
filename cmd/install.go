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

// installCmd represents the install command
func InstallCmd() *cobra.Command {
	installFlags := variable.Flags{}
	var installCmd = &cobra.Command{
		Use:   "install",
		Short: "安装kvm包",
		Long: `预先安装kvm虚拟化包，包括qemu、libvirt等组件。
支持指定单个或多个物理机安装。

示例:
  # 安装所有物理机
  kvm-create-go install -y -u root -p password

  # 安装，使用密钥认证
  kvm-create-go install -y -s

  # 在指定物理机上安装
  kvm-create-go install -y -l 192.168.1.100,192.168.1.101

  # 指定并发数量
  kvm-create-go install -y -c 5`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !Ok {
				return fmt.Errorf("运行命令错误，命令示例： kvm-create-go install -y -u root -p 1")
			}
			return runInstall(&installFlags)
		},
	}
	installCmd.Flags().StringVarP(&installFlags.User, "user", "u", "root", "ssh用户名")
	installCmd.Flags().StringVarP(&installFlags.Password, "password", "p", "1", "ssh密码")
	installCmd.Flags().IntVarP(&installFlags.Port, "port", "P", 22, "ssh端口")
	installCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "是否开始安装虚拟化环境。默认False")
	installCmd.Flags().IntVarP(&installFlags.Concurrency, "concurrency", "c", 1, "指定host并发数，默认为1")
	installCmd.Flags().BoolVarP(&installFlags.Sf, "Secret", "s", false, "是否免密执行，默认false")
	installCmd.Flags().StringVarP(&installFlags.Hosts, "limit", "l", "", "指定单台或多台主机安装，多台用逗号分隔")

	return installCmd
}

func runInstall(installFlags *variable.Flags) error {
	// 获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.WithError(err).Error("读取配置文件失败")
		return err
	}

	// 执行安装
	return utils.InstallPackage(pms, installFlags)
}

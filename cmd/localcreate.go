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

// localcreateCmd represents the localcreate command
func LocalCreateCmd() *cobra.Command {
	localcreateFlags := variable.LocalFlags{}
	var localcreateCmd = &cobra.Command{
		Use:   "localcreate",
		Short: "本地安装虚拟机",
		Long: `本地安装虚拟机，不使用ssh连接。
需要指定宅主机管理网IP。

示例:
  # 本地安装虚拟机
  kvm-create-go localcreate -I 192.168.10.132 -y

  # 本地安装，强制创建
  kvm-create-go localcreate -I 192.168.10.132 -y -F`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !Ok {
				return fmt.Errorf("运行命令错误,命令示例:kvm-create-go localcreate -I 192.168.10.132 -y ")
			}
			return runLocalCreate(&localcreateFlags)
		},
	}
	localcreateCmd.Flags().StringVarP(&localcreateFlags.Ip, "IP", "I", "", "指定宿主机管理网ip")
	localcreateCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "是否开始本地安装虚拟机。默认False")
	localcreateCmd.Flags().BoolVarP(&localcreateFlags.Force, "force", "F", false, "强制创建虚拟机，即使存在冲突")

	// 标记必需的参数
	localcreateCmd.MarkFlagRequired("IP")

	return localcreateCmd
}

func runLocalCreate(localcreateFlags *variable.LocalFlags) error {
	// 获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}

	// 检查操作系统镜像是否存在
	utils.CheckUniqueOsMirrors(pms, variable.OsMap)

	// 指定主机ip参数不为空
	if len(localcreateFlags.Ip) != 0 {
		// 执行本地创建
		err = utils.LocalCreate(pms, localcreateFlags)
		if err != nil {
			logger.Log.WithError(err).Error("本地创建虚拟机失败")
			return err
		}
		return nil
	} else {
		logger.Log.Error("本地创建必须指定本机管理网ip")
		return fmt.Errorf("运行命令错误,命令示例:kvm-create-go localcreate -I 192.168.10.132 -y ")
	}
}

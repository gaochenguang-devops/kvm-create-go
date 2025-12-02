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

// localdeleteCmd represents the localdelete command
func LocalDeleteCmd() *cobra.Command {
	localDeleteFlags := variable.LocalFlags{}
	var localDeleteCmd = &cobra.Command{
		Use:   "localdelete",
		Short: "本地删除虚拟机",
		Long: `本地删除虚拟机，不使用ssh连接。
需要指定宅主机管理网IP。

示例:
  # 本地删除虚拟机
  kvm-create-go localdelete -I 192.168.10.132 -y

  # 本地删除，强制删除
  kvm-create-go localdelete -I 192.168.10.132 -y -F`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !Ok {
				return fmt.Errorf("运行命令错误,命令示例:kvm-create-go localdelete -I 192.168.10.132 -y ")
			}
			return runLocalDelete(&localDeleteFlags)
		},
	}
	localDeleteCmd.Flags().StringVarP(&localDeleteFlags.Ip, "IP", "I", "", "指定宿主机管理网ip")
	localDeleteCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "是否开始本地删除虚拟机。默认False")
	localDeleteCmd.Flags().BoolVarP(&localDeleteFlags.Force, "force", "F", false, "强制删除虚拟机，即使存在错误")

	// 标记必需的参数
	localDeleteCmd.MarkFlagRequired("IP")

	return localDeleteCmd
}

func runLocalDelete(localDeleteFlags *variable.LocalFlags) error {
	// 获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}

	// 指定主机ip参数不为空
	if len(localDeleteFlags.Ip) != 0 {
		// 执行本地删除
		err = utils.LocalDelete(pms, localDeleteFlags)
		if err != nil {
			logger.Log.WithError(err).Error("本地删除虚拟机失败")
			return err
		}
		return nil
	} else {
		logger.Log.Error("本地删除必须指定本机管理网ip")
		return fmt.Errorf("运行命令错误,命令示例:kvm-create-go localdelete -I 192.168.10.132 -y ")
	}
}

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

// localinstallCmd represents the localinstall command
func LocalDeleteCmd() *cobra.Command {
	localDeleteFlags := variable.LocalFlags{}
	var localDeleteCmd = &cobra.Command{
		Use:   "localdelete",
		Short: "本地删除虚拟机",
		Long:  `本地删除虚拟机,不使用ssh.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !Ok {
				return fmt.Errorf("运行命令错误,命令示例:kvm-create-go localdelete -I 192.168.10.132 -y ")
			}
			return delete(&localDeleteFlags)
		},
	}
	localDeleteCmd.Flags().StringVarP(&localDeleteFlags.Ip, "IP", "I", "", "指定宿主机管理网ip")
	localDeleteCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "是否开始本地删除虚拟机。默认False")
	return localDeleteCmd

}

func delete(localDeleteFlags *variable.LocalFlags) error {
	//获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}
	//指定主机ip参数不为空
	if len(localDeleteFlags.Ip) != 0 {
		//单台创建
		utils.LocalDelete(pms, localDeleteFlags)
	} else {
		logger.Log.Panic("本地删除必须指定本机管理网ip")
		return fmt.Errorf("运行命令错误,命令示例:kvm-Deletego delete -I 192.168.10.132 -y ")
	}
	return err
}

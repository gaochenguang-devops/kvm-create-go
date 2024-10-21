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
func LocalCreateCmd() *cobra.Command {
	localcreateFlags := variable.LocalFlags{}
	var localcreateCmd = &cobra.Command{
		Use:   "localcreate",
		Short: "本地安装虚拟机",
		Long:  `本地安装虚拟机,不使用ssh.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !Ok {
				return fmt.Errorf("运行命令错误,命令示例:kvm-creatego localcreate -y ")
			}
			return run(&localcreateFlags)
		},
	}
	localcreateCmd.Flags().StringVarP(&localcreateFlags.Ip, "IP", "I", "", "指定宿主机管理网ip")
	localcreateCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "是否开始本地安装虚拟机。默认False")
	return localcreateCmd

}

func run(localcreateFlags *variable.LocalFlags) error {
	//获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}
	utils.CheckUniqueOsMirrors(pms, variable.OsMap)
	//指定主机ip参数不为空
	if len(localcreateFlags.Ip) != 0 {
		//单台创建
		utils.LocalCreate(pms, localcreateFlags)
	} else {
		logger.Log.Error("本地创建必须指定本机管理网ip")
		return fmt.Errorf("运行命令错误,命令示例:kvm-creatego create -I 192.168.10.132 -y ")
	}
	return err
}

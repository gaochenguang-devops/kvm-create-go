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

// runCmd represents the run command
func DelCmd() *cobra.Command {
	delFlags := variable.Flags{}
	var delCmd = &cobra.Command{
		Use:   "delete",
		Short: "删除kvm虚拟机",
		Long:  `通过excel和脚本,实现批量kvm虚拟机删除.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !Ok {
				return fmt.Errorf("运行命令错误,命令示例:kvm-create-go delete  -y ")
			}
			return delWithArgs(&delFlags)
		},
	}
	delCmd.Flags().StringVarP(&delFlags.Hosts, "limit", "l", "", "指定pm删除所属的vm")
	delCmd.Flags().StringVarP(&delFlags.User, "user", "u", "root", "ssh用户名")
	delCmd.Flags().StringVarP(&delFlags.Password, "password", "p", "1", "ssh密码")
	delCmd.Flags().IntVarP(&delFlags.Port, "port", "P", 22, "ssh端口")
	delCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "确认是否开始创建。默认False")
	delCmd.Flags().BoolVarP(&delFlags.Sf, "Secret", "s", false, "是否免密执行,默认false")
	delCmd.Flags().IntVarP(&delFlags.Concurrency, "concurrency", "c", 1, "并发删除的主机数量,默认为1")
	return delCmd
}

func delWithArgs(delFlags *variable.Flags) error {
	//获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}

	//指定主机ip参数不为空
	if len(delFlags.Hosts) != 0 {
		//正常则单台删除
		utils.VmSingleDelete(pms, delFlags)
	} else {
		utils.VmAllDelete(pms, delFlags)
	}
	return err
}

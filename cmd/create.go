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

var Ok bool

// runCmd represents the run command
func RunCmd() *cobra.Command {
	runFlags := variable.Flags{}
	var runCmd = &cobra.Command{
		Use:   "create",
		Short: "运行kvm虚拟机",
		Long:  `通过excel和脚本，实现批量kvm虚拟机创建.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !Ok {
				return fmt.Errorf("运行命令错误,命令示例:kvm-create-go create -y ")
			}
			return runWithArgs(&runFlags)
		},
	}
	runCmd.Flags().StringVarP(&runFlags.Hosts, "limit", "l", "", "指定单台pm创建所属的vm")
	runCmd.Flags().StringVarP(&runFlags.User, "user", "u", "root", "ssh用户名")
	runCmd.Flags().StringVarP(&runFlags.Password, "password", "p", "1", "ssh密码")
	runCmd.Flags().IntVarP(&runFlags.Port, "port", "P", 22, "ssh端口")
	runCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "确认是否开始创建。默认False")
	runCmd.Flags().IntVarP(&runFlags.Concurrency, "concurrency", "c", 1, "并发创建的主机数量,默认为1")
	runCmd.Flags().BoolVarP(&runFlags.Sf, "Secret", "s", false, "是否免密执行,默认false")
	runCmd.Flags().BoolVarP(&runFlags.Force, "force", "F", false, "强制创建虚拟机，即使存在冲突")
	return runCmd

}

func runWithArgs(runFlags *variable.Flags) error {
	//获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}

	utils.CheckUniqueOsMirrors(pms, variable.OsMap)

	//指定主机ip参数不为空
	if len(runFlags.Hosts) != 0 {
		//单台创建
		utils.VmSingleCreate(pms, runFlags)
	} else {
		//批量创建

		utils.VmAllCreate(pms, runFlags)
	}

	return err
}

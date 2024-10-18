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
				return fmt.Errorf("运行命令错误,命令示例:kvm-creatego create -y ")
			}
			return runWithArgs(&runFlags)
		},
	}
	runCmd.Flags().StringVarP(&runFlags.Hosts, "limit", "l", "", "指定单台pm创建所属的vm")
	runCmd.Flags().StringVarP(&runFlags.User, "user", "u", "root", "ssh用户名")
	runCmd.Flags().StringVarP(&runFlags.Password, "password", "p", "1", "ssh密码")
	runCmd.Flags().IntVarP(&runFlags.Port, "port", "P", 22, "ssh端口")
	runCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "确认是否开始创建。默认False")
	runCmd.Flags().IntVarP(&runFlags.Concurrency, "concurrency", "f", 1, "指定host并发数,默认为1")
	runCmd.Flags().BoolVarP(&runFlags.Sf, "Secret", "s", false, "是否免密执行,默认false")
	return runCmd

}

func runWithArgs(runFlags *variable.Flags) error {
	//获取pms
	pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
	if err != nil {
		logger.Log.Error(err)
		return err
	}
	//判断虚机镜像是否存在
	uniqueOs := make(map[string]struct{})

	// 遍历虚拟机列表，收集唯一的操作系统
	for _, vms := range pms {
		for _, vm := range vms {
			if vm.Os != "" {
				uniqueOs[vm.Os] = struct{}{}
			}
		}
	}

	// 检查每个唯一操作系统的镜像文件或目录是否存在
	for os := range uniqueOs {
		// 确保OsMap中存在该操作系统对应的镜像路径
		if path, exists := variable.OsMap[os]; exists {
			exists, err := utils.FileOrDirExists(path)
			if err != nil {
				// 这里可以区分错误类型，例如使用os.IsNotExist来判断是否是因为文件不存在
				logger.Log.Errorf("检查镜像时发生错误:%s (路径:%s)", err, path)
			} else if !exists {
				logger.Log.Errorf("当前目录镜像:%s 不存在", path)
			} else {
				logger.Log.Debugf("当前目录镜像:%s 已存在", path)
			}
		} else {
			logger.Log.Errorf("未找到操作系统:%s 对应的镜像路径", os)
		}
	}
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

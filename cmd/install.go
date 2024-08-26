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
func InstallCmd() *cobra.Command {
	installFlags := variable.Flags{}
	var installCmd = &cobra.Command{
		Use:   "install",
		Short: "安装kvm包",
		Long:  `预先安装kvm虚拟化包.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !Ok {
				return fmt.Errorf("运行命令错误，命令示例： kvm-create-go install -y -u root -p 1")
			}
			pms, err := utils.ObtainVmFromExcel(rootOpt.cfgFile)
			if err != nil {
				logger.Log.Error(err)
			} else {
				utils.InstallPackage(pms, &installFlags)
			}
			return nil
		},
	}
	installCmd.Flags().StringVarP(&installFlags.User, "user", "u", "root", "ssh用户名")
	installCmd.Flags().StringVarP(&installFlags.Password, "password", "p", "1", "ssh密码")
	installCmd.Flags().IntVarP(&installFlags.Port, "port", "P", 22, "ssh端口")
	installCmd.Flags().BoolVarP(&Ok, "verify", "y", false, "是否开始安装虚拟化环境。默认False")
	installCmd.Flags().IntVarP(&installFlags.Concurrency, "concurrency", "f", 1, "指定host并发数,默认为1")
	installCmd.Flags().BoolVarP(&installFlags.Sf, "Secret", "s", false, "是否免密执行,默认false")

	return installCmd
}

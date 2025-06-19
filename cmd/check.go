/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"os"
	"vm/logger"
	pkg "vm/pkg"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

type checkFlags struct {
	Hosts       string
	Concurrency int
	CheckPM     bool
	CheckVM     bool
	Format      string
}

var checkOpts checkFlags

// CheckCmd 返回用于检测宿主机和虚拟机存活状态的命令
func CheckCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check",
		Short: "检测宿主机和虚拟机存活状态",
		Long: `使用ICMP协议检测宿主机和虚拟机的存活状态。
可以指定检测所有宿主机或特定宿主机，以及检测宿主机上的虚拟机。

示例:
  # 检测所有宿主机
  kvm-create-go check --pm --hosts all

  # 检测特定宿主机
  kvm-create-go check --pm --hosts 192.168.1.100,192.168.1.101

  # 检测特定宿主机上的虚拟机
  kvm-create-go check --vm --hosts 192.168.1.100

  # 同时检测宿主机和虚拟机
  kvm-create-go check --pm --vm --hosts all`,
		Run: func(cmd *cobra.Command, args []string) {
			// 检查必须指定至少一种检测类型
			if !checkOpts.CheckPM && !checkOpts.CheckVM {
				fmt.Println("错误: 必须指定至少一种检测类型 (--pm 或 --vm)")
				cmd.Help()
				os.Exit(1)
			}

			// 读取参数文件
			logger.Log.Info("读取参数文件...")
			pms, _, err := pkg.GetPmsAndOsMap()
			if err != nil {
				logger.WithError(err).Fatal("读取参数文件失败")
			}

			// 解析主机列表
			hosts, err := pkg.GetHostIPs(pms, checkOpts.Hosts)
			if err != nil {
				logger.WithError(err).Fatal("解析主机列表失败")
			}

			if len(hosts) == 0 {
				logger.Fatal("没有有效的主机IP")
			}

			// 检查主机是否在参数文件中
			validHosts := pkg.CheckHostsInParams(pms, hosts)
			if len(validHosts) == 0 {
				logger.Fatal("没有在参数文件中找到指定的主机")
			}

			var result *pkg.MonitorResult

			// 确定检测类型和输出格式
			showType := "all"
			if checkOpts.CheckPM && !checkOpts.CheckVM {
				showType = "pm"
				logger.WithField("hosts", validHosts).Info("开始检测宿主机存活状态")
				result = pkg.CheckHostsAlive(validHosts, checkOpts.Concurrency)
			} else if !checkOpts.CheckPM && checkOpts.CheckVM {
				showType = "vm"
				logger.WithField("hosts", validHosts).Info("开始检测虚拟机存活状态")
				result = pkg.CheckVMsAlive(pms, validHosts, checkOpts.Concurrency)
			} else {
				logger.WithField("hosts", validHosts).Info("开始检测宿主机和虚拟机存活状态")
				result = pkg.CheckVMsAlive(pms, validHosts, checkOpts.Concurrency)
			}

			// 输出检测结果
			output := pkg.FormatMonitorResult(result, showType)
			fmt.Println(output)

			// 记录检测结果统计
			logger.WithFields(logrus.Fields{
				"total_hosts":  result.TotalHosts,
				"alive_hosts":  result.AliveHosts,
				"dead_hosts":   result.DeadHosts,
				"total_vms":    result.TotalVMs,
				"alive_vms":    result.AliveVMs,
				"dead_vms":     result.DeadVMs,
				"duration_sec": result.Duration.Seconds(),
			}).Info("检测完成")
		},
	}

	// 添加命令行参数
	cmd.Flags().StringVar(&checkOpts.Hosts, "hosts", "all", "要检测的主机IP列表，多个IP用逗号分隔，或使用'all'检测所有主机")
	cmd.Flags().IntVar(&checkOpts.Concurrency, "concurrency", 10, "并发检测数量")
	cmd.Flags().BoolVar(&checkOpts.CheckPM, "pm", false, "检测宿主机存活状态")
	cmd.Flags().BoolVar(&checkOpts.CheckVM, "vm", false, "检测虚拟机存活状态")
	cmd.Flags().StringVar(&checkOpts.Format, "format", "text", "输出格式: text, json (暂未实现)")

	return cmd
}

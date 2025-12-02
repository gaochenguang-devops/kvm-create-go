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
	Type        string // 检测类型: pm, vm, all, created
	Format      string
	Timeout     int    // 超时参数，单位为毫秒
	User        string // SSH用户名
	Password    string // SSH密码
	Port        int    // SSH端口
	Sf          bool   // 是否使用密钥认证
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
  # 检测所有宿主机状态
  kvm-create-go check -t pm -H all

  # 检测特定宿主机状态
  kvm-create-go check -t pm -H 192.168.1.100,192.168.1.101

  # 检测特定宿主机上的虚拟机状态
  kvm-create-go check -t vm -H 192.168.1.100

  # 同时检测宿主机和虚拟机状态
  kvm-create-go check -t all -H all

  # 检测虚拟机是否已创建
  kvm-create-go check -t created -H all -s`,
		Run: func(cmd *cobra.Command, args []string) {
			// 检查检测类型是否有效
			validTypes := map[string]bool{
				"pm":      true,
				"vm":      true,
				"all":     true,
				"created": true,
			}

			if !validTypes[checkOpts.Type] {
				fmt.Printf("错误: 无效的检测类型 '%s'，有效类型为: pm, vm, all, created\n", checkOpts.Type)
				cmd.Help()
				os.Exit(1)
			}

			// 读取参数文件
			logger.Log.Debugf("读取参数文件...")
			configFile := rootOpt.cfgFile
			pms, _, err := pkg.GetPmsAndOsMap(configFile)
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

			var validHosts []string

			// 当指定-t vm时，需要验证-H是虚拟机IP而不是物理机IP
			if checkOpts.Type == "vm" {
				// 检查是否有任何输入是虚拟机IP
				for _, host := range hosts {
					isVMIP := false
					for _, vms := range pms {
						for _, vm := range vms {
							for _, ip := range vm.Ip {
								if ip.Mip == host {
									isVMIP = true
									break
								}
							}
							if isVMIP {
								break
							}
						}
						if isVMIP {
							break
						}
					}
					if !isVMIP {
						logger.Fatalf("错误: 指定-t vm时，-H参数应为虚拟机IP而不是物理机IP [%s]", host)
					}
					validHosts = append(validHosts, host)
				}
			} else {
				// 其他类型，检查主机是否在参数文件中
				validHosts = pkg.CheckHostsInParams(pms, hosts)
				if len(validHosts) == 0 {
					logger.Fatal("没有在参数文件中找到指定的主机")
				}
			}

			var result *pkg.MonitorResult

			// 根据检测类型执行相应的检测
			switch checkOpts.Type {
			case "created":
				logger.WithField("hosts", validHosts).Info("开始检测虚拟机创建状态")

				// 检查SSH连接参数
				if !checkOpts.Sf && checkOpts.Password == "" {
					logger.Fatal("检测虚拟机创建状态需要提供SSH密码或使用密钥认证")
				}

				result = pkg.CheckVMCreated(pms, validHosts, checkOpts.User, checkOpts.Password, checkOpts.Port, checkOpts.Sf, checkOpts.Concurrency, checkOpts.Timeout)
			case "pm":
				logger.WithField("hosts", validHosts).Info("开始检测宿主机存活状态")
				result = pkg.CheckHostsAlive(validHosts, checkOpts.Concurrency, checkOpts.Timeout)
			case "vm":
				logger.WithField("hosts", validHosts).Info("开始检测虚拟机存活状态")
				// 当指定虚拟机IP时，传递空的物理机IP列表
				result = pkg.CheckVMsAliveByVMIP(pms, hosts, checkOpts.Concurrency, checkOpts.Timeout)
			case "all":
				logger.WithField("hosts", validHosts).Info("开始检测宿主机和虚拟机存活状态")
				result = pkg.CheckVMsAlive(pms, validHosts, checkOpts.Concurrency, checkOpts.Timeout)
			}

			// 输出检测结果
			showType := checkOpts.Type
			if showType == "all" {
				showType = "all"
			} else if showType == "created" {
				showType = "vm"
			}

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
	cmd.Flags().StringVarP(&checkOpts.Hosts, "hosts", "H", "all", "要检测的主机IP列表，多个IP用逗号分隔，或使用'all'检测所有主机")
	cmd.Flags().IntVarP(&checkOpts.Concurrency, "concurrency", "c", 20, "并发检测数量")
	cmd.Flags().StringVarP(&checkOpts.Type, "type", "t", "all", "检测类型: pm(仅宿主机), vm(仅虚拟机), all(宿主机和虚拟机), created(检测虚拟机是否已创建)")
	cmd.Flags().StringVar(&checkOpts.Format, "format", "text", "输出格式: text, json (暂未实现)")
	cmd.Flags().IntVar(&checkOpts.Timeout, "timeout", 500, "Ping超时时间(毫秒)")
	cmd.Flags().StringVarP(&checkOpts.User, "user", "u", "root", "SSH用户名(当type=created时使用)")
	cmd.Flags().StringVarP(&checkOpts.Password, "password", "p", "1", "SSH密码(当type=created时使用)")
	cmd.Flags().IntVarP(&checkOpts.Port, "port", "P", 22, "SSH端口(当type=created时使用)")
	cmd.Flags().BoolVarP(&checkOpts.Sf, "Secret", "s", false, "是否免密执行(当type=created时使用)")

	return cmd
}

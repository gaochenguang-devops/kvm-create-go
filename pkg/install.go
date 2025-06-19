package utils

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
	"vm/logger"
	"vm/variable"

	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/ssh"
)

func InstallPackage(pms map[string][]variable.Vm, installFlags *variable.Flags) error {
	startTime := time.Now()
	logger.WithOperation("install").Debug("开始安装虚拟化环境")

	// 统计信息
	taskStats := &variable.TaskStats{
		StartTime:       startTime,
		TotalHosts:      0,
		SuccessVMs:      0,
		FailedVMs:       0,
		SkippedVMs:      0,
		ConflictChecked: false,
	}

	// 确定要处理的主机列表
	hosts := []string{}
	if installFlags.Hosts != "" {
		// 如果指定了特定主机，则只处理这些主机
		specifiedHosts := strings.Split(installFlags.Hosts, ",")
		for _, host := range specifiedHosts {
			host = strings.TrimSpace(host)
			if _, ok := pms[host]; ok {
				hosts = append(hosts, host)
			} else {
				logger.WithField("host", host).Warn("指定的主机不在配置中")
			}
		}
	} else {
		// 否则处理所有主机
		for host := range pms {
			hosts = append(hosts, host)
		}
	}

	if len(hosts) == 0 {
		return fmt.Errorf("没有找到要安装的主机")
	}

	taskStats.TotalHosts = len(hosts)
	logger.WithField("hosts_count", len(hosts)).Info("开始在主机上安装虚拟化环境")

	var limitMaxNum = installFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	var mu sync.Mutex     // 用于保护共享数据的互斥锁
	var errHosts []string // 记录安装失败的主机

	for _, host := range hosts {
		chData <- 1
		jobGroup.Add(1)
		go func(host string) {
			defer func() {
				<-chData
				jobGroup.Done()
			}()

			hostLogger := logger.WithHost(host).WithField("operation", "install")

			// 创建主机级别统计
			hostStats := variable.HostStats{
				HostIP:    host,
				StartTime: time.Now(),
			}

			//创建ssh连接
			ssh_client, msg, err := GetSSHConect(net.ParseIP(host), installFlags.User, installFlags.Port, installFlags.Password, installFlags.Sf)
			if err != nil {
				hostLogger.WithError(err).Error(msg)
				mu.Lock()
				errHosts = append(errHosts, host)
				taskStats.FailedVMs++
				hostStats.FailedVMs++
				hostStats.EndTime = time.Now()
				hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)
				taskStats.HostsStats = append(taskStats.HostsStats, hostStats)
				mu.Unlock()
				return
			}
			defer ssh_client.Close()

			ssftp_client, err := GetSFTPClient(ssh_client)
			if err != nil {
				hostLogger.WithError(err).Error("创建SFTP客户端失败")
				mu.Lock()
				errHosts = append(errHosts, host)
				taskStats.FailedVMs++
				hostStats.FailedVMs++
				hostStats.EndTime = time.Now()
				hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)
				taskStats.HostsStats = append(taskStats.HostsStats, hostStats)
				mu.Unlock()
				return
			}
			defer ssftp_client.Close()

			// 获取主机信息
			hostStats.Hostname = getHostname(ssh_client, net.IP(host))
			hostStats.CPUInfo = getCPUInfo(ssh_client, net.IP(host))
			hostStats.MemInfo = getMemInfo(ssh_client, net.IP(host))
			hostStats.OSInfo = getOSInfo(ssh_client, net.IP(host))

			hostLogger.WithFields(logrus.Fields{
				"hostname": hostStats.Hostname,
				"cpu":      hostStats.CPUInfo,
				"memory":   hostStats.MemInfo,
				"os":       hostStats.OSInfo,
			}).Info("开始安装虚拟化环境")

			// 复制安装文件
			copyErr := Copy(ssh_client, net.ParseIP(host), "files", "/tmp")
			if copyErr != nil {
				hostLogger.WithError(copyErr).Error("复制安装文件失败")
				mu.Lock()
				errHosts = append(errHosts, host)
				taskStats.FailedVMs++
				hostStats.FailedVMs++
				hostStats.EndTime = time.Now()
				hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)
				taskStats.HostsStats = append(taskStats.HostsStats, hostStats)
				mu.Unlock()
				return
			}

			//获取当前系统架构
			os_cmd := "sudo uname -m"
			os, stderr, err := ExecCmdBySSH(ssh_client, net.IP(host), os_cmd)
			if err != nil {
				hostLogger.WithError(err).WithField("stderr", stderr).Error("获取系统架构失败")
				mu.Lock()
				errHosts = append(errHosts, host)
				taskStats.FailedVMs++
				hostStats.FailedVMs++
				hostStats.EndTime = time.Now()
				hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)
				taskStats.HostsStats = append(taskStats.HostsStats, hostStats)
				mu.Unlock()
				return
			}

			x86_install := "sudo yum install -y net-tools genisoimage qemu libvirt libvirt-client bridge-utils rsync"
			arm_install := "sudo yum install -y net-tools genisoimage qemu libvirt libvirt-client bridge-utils rsync"
			arm_qemu := "sudo tar -I zstd -xvf /tmp/edk2-armvirt-202208-1-any.pkg.tar.zst -C /tmp/; sudo cp -ar /tmp/usr/share/* /usr/share/; sudo cp -a /tmp/qemu.conf /etc/libvirt/qemu.conf"

			start := "sudo systemctl enable libvirtd --now"
			x86_tool := "sudo rpm -q bridge-utils || sudo rpm -ivh /tmp/bridge-utils-1.7-1.oe1.x86_64.rpm && sudo rpm -q vconfig || sudo rpm -ivh /tmp/vconfig-1.9-26.oe1.x86_64.rpm"
			arm_tool := "sudo rpm -q bridge-utils || sudo rpm -ivh /tmp/bridge-utils-1.7-1.oe1.aarch64.rpm && sudo rpm -q vconfig || sudo rpm -ivh /tmp/vconfig-1.9-26.oe1.aarch64.rpm"

			var commands []string
			osType := RemoveNewLine(os)
			hostLogger.WithField("arch", osType).Info("检测到系统架构")

			switch osType {
			case "x86_64":
				commands = []string{x86_install, start, x86_tool}
				hostStats.KVMVersion = "x86_64"
			case "aarch64":
				commands = []string{arm_install, arm_qemu, start, arm_tool}
				hostStats.KVMVersion = "aarch64"
			default:
				hostLogger.WithField("detected_os", osType).Error("不支持的操作系统")
				mu.Lock()
				errHosts = append(errHosts, host)
				taskStats.FailedVMs++
				hostStats.FailedVMs++
				hostStats.EndTime = time.Now()
				hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)
				taskStats.HostsStats = append(taskStats.HostsStats, hostStats)
				mu.Unlock()
				return
			}

			hostLogger.Info("安装过程较慢，请耐心等待...")
			success := true

			for _, cmd := range commands {
				_, stderr, err := ExecCmdBySSH(ssh_client, net.IP(host), cmd)
				if err != nil {
					hostLogger.WithError(err).WithField("stderr", stderr).WithField("command", cmd).Error("执行命令失败")
					success = false
				}
			}

			// 验证安装结果
			verifyCmd := "sudo systemctl status libvirtd | grep 'Active: active'"
			_, stderr, err = ExecCmdBySSH(ssh_client, net.IP(host), verifyCmd)
			if err != nil {
				hostLogger.WithError(err).WithField("stderr", stderr).Error("验证libvirtd服务状态失败")
				success = false
			}

			mu.Lock()
			if success {
				taskStats.SuccessVMs++
				hostStats.SuccessVMs++
				hostLogger.Info("虚拟化环境安装完成")
			} else {
				taskStats.FailedVMs++
				hostStats.FailedVMs++
				errHosts = append(errHosts, host)
				hostLogger.Error("虚拟化环境安装失败")
			}

			hostStats.EndTime = time.Now()
			hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)
			taskStats.HostsStats = append(taskStats.HostsStats, hostStats)
			mu.Unlock()
		}(host)
	}

	jobGroup.Wait()

	// 计算任务耗时
	taskStats.EndTime = time.Now()
	taskStats.Duration = taskStats.EndTime.Sub(taskStats.StartTime)

	// 记录总体结果统计
	logger.WithFields(logrus.Fields{
		"total_hosts":   taskStats.TotalHosts,
		"success_hosts": taskStats.SuccessVMs,
		"failed_hosts":  taskStats.FailedVMs,
		"duration":      taskStats.Duration.String(),
		"success_rate":  fmt.Sprintf("%.2f%%", float64(taskStats.SuccessVMs)/float64(taskStats.TotalHosts)*100),
	}).Info("虚拟化环境安装任务结果统计")

	// 将操作记录追加到当天的CSV文件
	if err := AppendVMStatsToCSV(taskStats, "install"); err != nil {
		logger.WithError(err).Error("追加安装统计到CSV文件失败")
	}

	if len(errHosts) > 0 {
		return fmt.Errorf("以下主机安装失败: %s", strings.Join(errHosts, ", "))
	}

	return nil
}

// 获取主机名
func getHostname(client *ssh.Client, host net.IP) string {
	output, _, _ := ExecCmdBySSH(client, host, "hostname")
	return strings.TrimSpace(output)
}

// 获取CPU信息
func getCPUInfo(client *ssh.Client, host net.IP) string {
	output, _, _ := ExecCmdBySSH(client, host, "lscpu | grep 'Model name' | awk -F':' '{print $2}'")
	return strings.TrimSpace(output)
}

// 获取内存信息
func getMemInfo(client *ssh.Client, host net.IP) string {
	output, _, _ := ExecCmdBySSH(client, host, "free -h | grep Mem | awk '{print $2}'")
	return strings.TrimSpace(output)
}

// 获取操作系统信息
func getOSInfo(client *ssh.Client, host net.IP) string {
	output, _, _ := ExecCmdBySSH(client, host, "cat /etc/os-release | grep PRETTY_NAME | awk -F'=\"' '{print $2}' | sed 's/\"$//'")
	return strings.TrimSpace(output)
}

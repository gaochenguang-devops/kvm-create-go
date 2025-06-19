package utils

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"vm/logger"
	"vm/variable"

	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/ssh"
)

// DeleteStats 存储删除任务的统计数据
type DeleteStats struct {
	StartTime     time.Time         // 任务开始时间
	EndTime       time.Time         // 任务结束时间
	Duration      time.Duration     // 任务总耗时
	TotalHosts    int               // 总主机数
	TotalVMs      int               // 总虚拟机数
	SuccessVMs    int               // 成功删除的虚拟机数
	FailedVMs     int               // 删除失败的虚拟机数
	SkippedVMs    int               // 跳过删除的虚拟机数
	BatchDeletion bool              // 是否为批量删除
	Concurrency   int               // 并发数(批量删除时)
	HostsStats    []HostDeleteStats // 各主机的统计数据
}

// HostDeleteStats 存储单个主机的删除统计数据
type HostDeleteStats struct {
	HostIP     string           // 主机IP地址
	Hostname   string           // 主机名称
	OSArch     string           // 系统架构
	TotalVMs   int              // 主机上删除的虚拟机总数
	SuccessVMs int              // 成功删除的虚拟机数
	FailedVMs  int              // 删除失败的虚拟机数
	SkippedVMs int              // 跳过删除的虚拟机数
	StartTime  time.Time        // 删除开始时间
	EndTime    time.Time        // 删除结束时间
	Duration   time.Duration    // 删除耗时
	VMDetails  []VMDeleteDetail // 虚拟机详细信息
}

// VMDeleteDetail 存储单个虚拟机的删除详细信息
type VMDeleteDetail struct {
	Hostname   string        // 虚拟机主机名
	IPAddress  string        // IP地址
	Status     string        // 删除状态：成功/失败/跳过
	ErrorMsg   string        // 错误信息(如果有)
	BackupPath string        // 备份路径(如果有)
	StartTime  time.Time     // 删除开始时间
	EndTime    time.Time     // 删除结束时间
	Duration   time.Duration // 删除耗时
}

// 将DeleteStats转换为TaskStats以便于与CSV记录功能兼容
func ConvertDeleteStatsToTaskStats(deleteStats *DeleteStats) *variable.TaskStats {
	taskStats := &variable.TaskStats{
		StartTime:     deleteStats.StartTime,
		EndTime:       deleteStats.EndTime,
		Duration:      deleteStats.Duration,
		TotalHosts:    deleteStats.TotalHosts,
		TotalVMs:      deleteStats.TotalVMs,
		SuccessVMs:    deleteStats.SuccessVMs,
		FailedVMs:     deleteStats.FailedVMs,
		SkippedVMs:    deleteStats.SkippedVMs,
		Concurrency:   deleteStats.Concurrency,
		BatchCreation: deleteStats.BatchDeletion, // 批量删除对应批量创建
		HostsStats:    make([]variable.HostStats, 0, len(deleteStats.HostsStats)),
	}

	// 转换主机统计数据
	for _, hostDeleteStats := range deleteStats.HostsStats {
		hostStats := variable.HostStats{
			HostIP:     hostDeleteStats.HostIP,
			Hostname:   hostDeleteStats.Hostname,
			OSInfo:     hostDeleteStats.OSArch, // 使用OSArch作为OSInfo
			TotalVMs:   hostDeleteStats.TotalVMs,
			SuccessVMs: hostDeleteStats.SuccessVMs,
			FailedVMs:  hostDeleteStats.FailedVMs,
			SkippedVMs: hostDeleteStats.SkippedVMs,
			StartTime:  hostDeleteStats.StartTime,
			EndTime:    hostDeleteStats.EndTime,
			Duration:   hostDeleteStats.Duration,
			VMDetails:  make([]variable.VMDetail, 0, len(hostDeleteStats.VMDetails)),
		}

		// 转换虚拟机详细信息
		for _, vmDeleteDetail := range hostDeleteStats.VMDetails {
			vmDetail := variable.VMDetail{
				Hostname:  vmDeleteDetail.Hostname,
				Status:    vmDeleteDetail.Status,
				ErrorMsg:  vmDeleteDetail.ErrorMsg,
				StartTime: vmDeleteDetail.StartTime,
				EndTime:   vmDeleteDetail.EndTime,
				Duration:  vmDeleteDetail.Duration,
				// 添加备份路径
				Command: vmDeleteDetail.BackupPath, // 使用Command字段存储备份路径
			}

			// 如果有IP地址，添加到IPAddresses
			if vmDeleteDetail.IPAddress != "" {
				vmDetail.IPAddresses = []variable.Ip{
					{
						Mip: vmDeleteDetail.IPAddress,
					},
				}
			}

			hostStats.VMDetails = append(hostStats.VMDetails, vmDetail)
		}

		taskStats.HostsStats = append(taskStats.HostsStats, hostStats)
	}

	return taskStats
}

// 指定host删除
func VmSingleDelete(pms map[string][]variable.Vm, delFlags *variable.Flags) error {
	startTime := time.Now()
	logger.WithOperation("single_delete").Debug("开始单主机删除流程")

	info, err := TransferToIPList(delFlags.Hosts)
	if err != nil {
		logger.WithError(err).Error("IP格式校验失败")
		return err
	}

	normal, abor := ValidateIPStr(info)
	if len(abor) != 0 {
		logger.WithFields(logrus.Fields{
			"invalid_ip": abor,
			"operation":  "validate_ip",
		}).Error("IP输入异常")
		return fmt.Errorf("IP: %s 输入异常", abor)
	} else {
		logger.WithFields(logrus.Fields{
			"valid_ip":  normal,
			"operation": "validate_ip",
		}).Debug("IP校验通过")
	}

	hosts := strings.Split(info, ",")
	logger.WithFields(logrus.Fields{
		"host_count": len(hosts),
		"hosts":      hosts,
		"operation":  "host_list",
	}).Info("删除目标宿主机信息")

	// 统计信息
	deleteStats := &DeleteStats{
		StartTime:  startTime,
		TotalHosts: len(hosts),
		TotalVMs:   0,
		SuccessVMs: 0,
		FailedVMs:  0,
		SkippedVMs: 0,
	}

	for _, host := range hosts {
		hostLogger := logger.WithHost(host)

		if vms, ok := pms[host]; ok {
			deleteStats.TotalVMs += len(vms)

			// 创建主机级别统计
			hostStats := HostDeleteStats{
				HostIP:    host,
				TotalVMs:  len(vms),
				StartTime: time.Now(),
				VMDetails: make([]VMDeleteDetail, 0, len(vms)),
			}

			// 创建ssh连接
			hostLogger.WithFields(logrus.Fields{
				"user":        delFlags.User,
				"port":        delFlags.Port,
				"secret_free": delFlags.Sf,
			}).Debug("正在建立SSH连接")

			ssh_client, msg, err := GetSSHConect(net.ParseIP(host), delFlags.User, delFlags.Port, delFlags.Password, delFlags.Sf)
			if err != nil {
				hostLogger.WithError(err).Error(msg)
				variable.Info.Failed = append(variable.Info.Failed, msg)
				deleteStats.FailedVMs += len(vms)
				continue
			}

			defer func() {
				ssh_client.Close()
				hostLogger.Debug("SSH连接已关闭")
			}()

			// 获取主机系统架构
			os_cmd := "sudo uname -m"
			osArch, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), os_cmd)
			hostStats.OSArch = RemoveNewLine(osArch)

			// 获取主机名
			hostname_cmd := "hostname"
			hostname, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), hostname_cmd)
			hostStats.Hostname = RemoveNewLine(hostname)

			for _, vm := range vms {
				if vm.Hostname == "" {
					hostLogger.Warn("虚拟机主机名为空，跳过删除")
					deleteStats.SkippedVMs++
					hostStats.SkippedVMs++
					continue
				}

				vmLogger := hostLogger.WithField("vm", vm.Hostname)

				// 虚机数据目录
				remote_vm_dir := "/apps/vmimages/" + vm.Hostname

				// 创建虚拟机删除详情记录
				vmDetail := VMDeleteDetail{
					Hostname:  vm.Hostname,
					StartTime: time.Now(),
				}

				// 添加IP地址（如果有）
				if len(vm.Ip) > 0 {
					vmDetail.IPAddress = vm.Ip[0].Mip
					vmLogger = vmLogger.WithField("ip", vm.Ip[0].Mip)
				}

				// 清除逻辑
				vmLogger.Info("开始删除虚拟机")
				msg, err := DeleteAndDis(ssh_client, host, remote_vm_dir, vm)

				// 记录删除结束时间
				vmDetail.EndTime = time.Now()
				vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

				if err != nil {
					deleteStats.FailedVMs++
					hostStats.FailedVMs++
					vmDetail.Status = "失败"
					vmDetail.ErrorMsg = msg

					vmLogger.WithError(err).Warn(msg)
					variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,删除:%s 失败,原因:%s\n", host, vm.Hostname, msg))
				} else {
					deleteStats.SuccessVMs++
					hostStats.SuccessVMs++
					vmDetail.Status = "成功"

					// 提取备份路径信息
					if strings.Contains(msg, variable.Remote_vm_backup_dir) {
						parts := strings.Split(msg, variable.Remote_vm_backup_dir)
						if len(parts) > 1 {
							backupPath := variable.Remote_vm_backup_dir + strings.Split(parts[1], " ")[0]
							vmDetail.BackupPath = backupPath
							vmLogger.WithField("backup", backupPath).Info("虚拟机已备份")
						}
					}

					vmLogger.Info("虚拟机删除成功")
					variable.Info.Sucess = append(variable.Info.Sucess, msg+"\n")
				}

				// 添加虚拟机详情到主机统计
				hostStats.VMDetails = append(hostStats.VMDetails, vmDetail)
			}

			// 完成主机统计
			hostStats.EndTime = time.Now()
			hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)

			// 记录主机级别的删除结果
			hostLogger.WithFields(logrus.Fields{
				"total_vms":   hostStats.TotalVMs,
				"success_vms": hostStats.SuccessVMs,
				"failed_vms":  hostStats.FailedVMs,
				"skipped_vms": hostStats.SkippedVMs,
				"duration":    hostStats.Duration.String(),
			}).Info("主机删除虚拟机结果统计")

			// 添加主机统计到任务统计
			deleteStats.HostsStats = append(deleteStats.HostsStats, hostStats)
		} else {
			hostLogger.Warn("物理机不在parameter.xlsx清单中的宿主机中,无法删除")
		}
	}

	// 计算任务耗时
	deleteStats.EndTime = time.Now()
	deleteStats.Duration = deleteStats.EndTime.Sub(deleteStats.StartTime)

	// 记录总体结果统计
	logger.WithFields(logrus.Fields{
		"total_hosts":  deleteStats.TotalHosts,
		"total_vms":    deleteStats.TotalVMs,
		"success_vms":  deleteStats.SuccessVMs,
		"failed_vms":   deleteStats.FailedVMs,
		"skipped_vms":  deleteStats.SkippedVMs,
		"duration":     deleteStats.Duration.String(),
		"success_rate": fmt.Sprintf("%.2f%%", float64(deleteStats.SuccessVMs)/float64(deleteStats.TotalVMs)*100),
	}).Info("删除任务结果统计")

	// 将操作记录追加到当天的CSV文件
	taskStats := ConvertDeleteStatsToTaskStats(deleteStats)
	if err := AppendVMStatsToCSV(taskStats, "delete"); err != nil {
		logger.WithError(err).Error("追加VM删除统计到CSV文件失败")
	}

	logger.Info("删除任务完成")

	return nil
}

// 批量删除虚拟机
func VmAllDelete(pms map[string][]variable.Vm, delFlags *variable.Flags) error {
	startTime := time.Now()
	logger.WithOperation("batch_delete").Debug("开始批量删除流程")

	// 确保并发数至少为1
	if delFlags.Concurrency <= 0 {
		delFlags.Concurrency = 1
		logger.WithField("concurrency", delFlags.Concurrency).Info("并发数调整为1")
	}

	var limitMaxNum = delFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	var ips []string
	var totalVMs int

	for ipn, vms := range pms {
		ips = append(ips, ipn)
		totalVMs += len(vms)
	}

	// 统计信息
	deleteStats := &DeleteStats{
		StartTime:     startTime,
		TotalHosts:    len(pms),
		TotalVMs:      totalVMs,
		SuccessVMs:    0,
		FailedVMs:     0,
		SkippedVMs:    0,
		BatchDeletion: true,
		Concurrency:   delFlags.Concurrency,
	}

	// 创建互斥锁用于统计数据更新
	var statsMutex sync.Mutex

	logger.WithFields(logrus.Fields{
		"host_count":  len(pms),
		"hosts":       ips,
		"total_vms":   totalVMs,
		"concurrency": limitMaxNum,
		"operation":   "batch_delete",
	}).Info("批量删除虚拟机信息")

	// 启动所有工作goroutine
	for host, vms := range pms {
		jobGroup.Add(1)
		go BatchHostDeleteVm(host, delFlags, vms, &jobGroup, chData, deleteStats, &statsMutex)
		// 将数据放入通道，控制并发
		chData <- 1
	}

	// 等待所有goroutine完成
	jobGroup.Wait()

	// 计算任务耗时
	deleteStats.EndTime = time.Now()
	deleteStats.Duration = deleteStats.EndTime.Sub(deleteStats.StartTime)

	// 记录总体结果统计
	logger.WithFields(logrus.Fields{
		"total_hosts":  deleteStats.TotalHosts,
		"total_vms":    deleteStats.TotalVMs,
		"success_vms":  deleteStats.SuccessVMs,
		"failed_vms":   deleteStats.FailedVMs,
		"skipped_vms":  deleteStats.SkippedVMs,
		"duration":     deleteStats.Duration.String(),
		"success_rate": fmt.Sprintf("%.2f%%", float64(deleteStats.SuccessVMs)/float64(deleteStats.TotalVMs)*100),
		"concurrency":  deleteStats.Concurrency,
	}).Info("批量删除任务结果统计")

	// 将操作记录追加到当天的CSV文件
	taskStats := ConvertDeleteStatsToTaskStats(deleteStats)
	if err := AppendVMStatsToCSV(taskStats, "delete"); err != nil {
		logger.WithError(err).Error("追加VM删除统计到CSV文件失败")
	}

	logger.Info("批量删除任务完成")

	return nil
}

// 批量删除环境下的主机VM删除
func BatchHostDeleteVm(host string, delFlags *variable.Flags, vms []variable.Vm, jobGroup *sync.WaitGroup, chData chan int, deleteStats *DeleteStats, statsMutex *sync.Mutex) error {
	// 确保在函数返回时释放资源
	defer jobGroup.Done()
	defer func() {
		<-chData
	}()

	hostLogger := logger.WithHost(host)
	hostLogger.Debug("开始为主机删除虚拟机")

	// 主机级别统计
	hostStats := HostDeleteStats{
		HostIP:    host,
		TotalVMs:  len(vms),
		StartTime: time.Now(),
		VMDetails: make([]VMDeleteDetail, 0, len(vms)),
	}

	hostLogger.WithFields(logrus.Fields{
		"user":        delFlags.User,
		"port":        delFlags.Port,
		"secret_free": delFlags.Sf,
		"vm_count":    len(vms),
	}).Debug("正在建立SSH连接")

	ssh_client, msg, err := GetSSHConect(net.ParseIP(host), delFlags.User, delFlags.Port, delFlags.Password, delFlags.Sf)
	if err != nil {
		hostLogger.WithError(err).Error(msg)
		variable.Info.Failed = append(variable.Info.Failed, msg)

		// 更新统计信息
		statsMutex.Lock()
		deleteStats.FailedVMs += len(vms)
		hostStats.FailedVMs = len(vms)
		statsMutex.Unlock()

		return err
	}

	defer func() {
		ssh_client.Close()
		hostLogger.Debug("SSH连接已关闭")
	}()

	// 获取主机系统架构
	os_cmd := "sudo uname -m"
	osArch, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), os_cmd)
	hostStats.OSArch = RemoveNewLine(osArch)

	// 获取主机名
	hostname_cmd := "hostname"
	hostname, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), hostname_cmd)
	hostStats.Hostname = RemoveNewLine(hostname)

	// 确保备份目录存在
	IsDirExistCreate(ssh_client, variable.Remote_vm_backup_dir)

	for _, vm := range vms {
		if vm.Hostname == "" {
			hostLogger.Warn("虚拟机主机名为空，跳过删除")
			statsMutex.Lock()
			deleteStats.SkippedVMs++
			hostStats.SkippedVMs++
			statsMutex.Unlock()
			continue
		}

		vmLogger := hostLogger.WithField("vm", vm.Hostname)

		// 创建虚拟机删除详情记录
		vmDetail := VMDeleteDetail{
			Hostname:  vm.Hostname,
			StartTime: time.Now(),
		}

		// 添加IP地址（如果有）
		if len(vm.Ip) > 0 {
			vmDetail.IPAddress = vm.Ip[0].Mip
			vmLogger = vmLogger.WithField("ip", vm.Ip[0].Mip)
		}

		// 虚机数据目录
		remote_vm_dir := "/apps/vmimages/" + vm.Hostname

		// 清除逻辑
		vmLogger.Info("开始删除虚拟机")
		msg, err := DeleteAndDis(ssh_client, host, remote_vm_dir, vm)

		// 记录删除结束时间
		vmDetail.EndTime = time.Now()
		vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

		if err != nil {
			statsMutex.Lock()
			deleteStats.FailedVMs++
			hostStats.FailedVMs++
			statsMutex.Unlock()

			vmDetail.Status = "失败"
			vmDetail.ErrorMsg = msg

			vmLogger.WithError(err).Warn(msg)
			variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,删除:%s 失败,原因:%s\n", host, vm.Hostname, msg))
		} else {
			statsMutex.Lock()
			deleteStats.SuccessVMs++
			hostStats.SuccessVMs++
			statsMutex.Unlock()

			vmDetail.Status = "成功"

			// 提取备份路径信息
			if strings.Contains(msg, variable.Remote_vm_backup_dir) {
				parts := strings.Split(msg, variable.Remote_vm_backup_dir)
				if len(parts) > 1 {
					backupPath := variable.Remote_vm_backup_dir + strings.Split(parts[1], " ")[0]
					vmDetail.BackupPath = backupPath
					vmLogger.WithField("backup", backupPath).Info("虚拟机已备份")
				}
			}

			vmLogger.Info("虚拟机删除成功")
			variable.Info.Sucess = append(variable.Info.Sucess, msg+"\n")
		}

		// 添加虚拟机详情到主机统计
		hostStats.VMDetails = append(hostStats.VMDetails, vmDetail)
	}

	// 计算主机删除耗时
	hostStats.EndTime = time.Now()
	hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)

	// 记录主机级别的删除结果
	hostLogger.WithFields(logrus.Fields{
		"total_vms":   hostStats.TotalVMs,
		"success_vms": hostStats.SuccessVMs,
		"failed_vms":  hostStats.FailedVMs,
		"skipped_vms": hostStats.SkippedVMs,
		"duration":    hostStats.Duration.String(),
	}).Info("主机删除虚拟机结果统计")

	// 添加主机统计到任务统计
	statsMutex.Lock()
	deleteStats.HostsStats = append(deleteStats.HostsStats, hostStats)
	statsMutex.Unlock()

	return nil
}

// 虚机删除
func DeleteAndDis(sshClient *ssh.Client, host string, path string, vm variable.Vm) (string, error) {
	vmLogger := logger.WithHost(host).WithField("vm", vm.Hostname)

	// 检查虚拟机是否存在
	cmd := fmt.Sprintf("sudo /usr/bin/virsh list --all | grep -w %s | wc -l", vm.Hostname)
	info, _, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)

	// 检查虚拟机目录是否存在
	err = IsFileOrDirExist(sshClient, path)
	if err != nil {
		vmLogger.WithField("path", path).Warn("虚拟机目录不存在，无法清除")
		return fmt.Sprintf("虚拟机目录：%s 不存在，无法清除", path), err
	}

	// 生成备份目录路径
	backupDirName := fmt.Sprintf("%s%s-%s", variable.Remote_vm_backup_dir, vm.Hostname, GetTimestamp())

	// 确保备份目录存在
	IsDirExistCreate(sshClient, variable.Remote_vm_backup_dir)

	// 检查虚拟机是否在virsh中存在
	if RemoveNewLine(info) == "1" {
		vmLogger.Debug("虚拟机在virsh中存在，开始卸载定义")

		// 获取当前系统架构
		os_cmd := "sudo uname -m"
		os, _, _ := ExecCmdBySSH(sshClient, net.IP(host), os_cmd)
		osArch := RemoveNewLine(os)

		// 准备命令
		dis_auto_start := fmt.Sprintf("sudo /usr/bin/virsh autostart --disable %s", vm.Hostname)
		destroy := fmt.Sprintf("sudo /usr/bin/virsh destroy %s", vm.Hostname)
		x86_un_define := fmt.Sprintf("sudo /usr/bin/virsh undefine %s", vm.Hostname)
		arm_un_define := fmt.Sprintf("sudo /usr/bin/virsh undefine %s --nvram", vm.Hostname)

		x86_commands := []string{dis_auto_start, destroy, x86_un_define}
		arm_commands := []string{dis_auto_start, destroy, arm_un_define}

		// 根据架构执行不同的命令
		switch osArch {
		case "x86_64":
			vmLogger.Debug("检测到x86_64架构")
			for _, cmd := range x86_commands {
				cmdLogger := vmLogger.WithField("cmd", cmd)
				_, stderr, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
				if err != nil {
					cmdLogger.WithError(err).WithField("stderr", stderr).Warn("命令执行失败")
				} else {
					cmdLogger.Debug("命令执行成功")
				}
			}
		case "aarch64":
			vmLogger.Debug("检测到aarch64架构")
			for _, cmd := range arm_commands {
				cmdLogger := vmLogger.WithField("cmd", cmd)
				_, stderr, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
				if err != nil {
					cmdLogger.WithError(err).WithField("stderr", stderr).Warn("命令执行失败")
				} else {
					cmdLogger.Debug("命令执行成功")
				}
			}
		default:
			vmLogger.WithField("arch", osArch).Error("不支持的系统架构")
			return fmt.Sprintf("不支持的系统架构: %s", osArch), fmt.Errorf("不支持的系统架构: %s", osArch)
		}

		// 移动虚拟机目录到备份位置
		mv_cmd := fmt.Sprintf("sudo /usr/bin/mv %s %s", path, backupDirName)
		vmLogger.WithFields(logrus.Fields{
			"from": path,
			"to":   backupDirName,
		}).Debug("移动虚拟机目录到备份位置")

		_, stderr, err := ExecCmdBySSH(sshClient, net.ParseIP(host), mv_cmd)
		if err != nil {
			vmLogger.WithError(err).WithField("stderr", stderr).Error("移动虚拟机目录失败")
			return fmt.Sprintf("移动虚拟机目录失败: %s", stderr), err
		}

		return fmt.Sprintf("主机:%s 虚拟机:%s 已删除并备份到 %s", host, vm.Hostname, backupDirName), nil
	} else {
		// 虚拟机在virsh中不存在，但目录存在
		vmLogger.Warn("虚拟机在virsh中不存在，但目录存在，进行备份")

		// 移动虚拟机目录到备份位置
		mv_cmd := fmt.Sprintf("sudo /usr/bin/mv %s %s", path, backupDirName)
		vmLogger.WithFields(logrus.Fields{
			"from": path,
			"to":   backupDirName,
		}).Debug("移动虚拟机目录到备份位置")

		_, stderr, err := ExecCmdBySSH(sshClient, net.ParseIP(host), mv_cmd)
		if err != nil {
			vmLogger.WithError(err).WithField("stderr", stderr).Error("移动虚拟机目录失败")
			return fmt.Sprintf("移动虚拟机目录失败: %s", stderr), err
		}

		return fmt.Sprintf("主机:%s 虚拟机:%s 目录已备份到 %s (虚拟机在virsh中不存在)", host, vm.Hostname, backupDirName), nil
	}
}

// WriteDeleteStatsToFile 将删除任务统计信息写入JSON文件
func WriteDeleteStatsToFile(stats *DeleteStats, filePath string) error {
	// 确定文件后缀是csv还是json
	if strings.HasSuffix(filePath, ".csv") {
		return WriteDeleteStatsToCSV(stats, filePath)
	}

	// 将DeleteStats转换为JSON并写入文件
	data, err := json.MarshalIndent(stats, "", "  ")
	if err != nil {
		logger.WithError(err).Error("序列化删除统计数据失败")
		return err
	}

	// 确保目录存在
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.WithError(err).Error("创建日志目录失败")
		return err
	}

	// 写入文件
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		logger.WithError(err).Error("写入删除统计数据失败")
		return err
	}

	logger.WithField("file", filePath).Info("删除统计数据已保存为JSON格式")
	return nil
}

// WriteDeleteStatsToCSV 将删除任务统计信息写入CSV文件
func WriteDeleteStatsToCSV(stats *DeleteStats, filePath string) error {
	// 确保目录存在
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.WithError(err).Error("创建日志目录失败")
		return err
	}

	// 创建文件
	file, err := os.Create(filePath)
	if err != nil {
		logger.WithError(err).Error("创建CSV文件失败")
		return err
	}
	defer file.Close()

	// 创建CSV写入器
	writer := csv.NewWriter(file)
	defer writer.Flush()

	// 写入任务总体信息
	writer.Write([]string{"任务信息", "", "", "", "", "", "", ""})
	writer.Write([]string{"开始时间", "结束时间", "总耗时(秒)", "总主机数", "总虚拟机数", "成功数", "失败数", "跳过数", "批量删除", "并发数"})
	writer.Write([]string{
		stats.StartTime.Format("2006-01-02 15:04:05"),
		stats.EndTime.Format("2006-01-02 15:04:05"),
		fmt.Sprintf("%.2f", stats.Duration.Seconds()),
		strconv.Itoa(stats.TotalHosts),
		strconv.Itoa(stats.TotalVMs),
		strconv.Itoa(stats.SuccessVMs),
		strconv.Itoa(stats.FailedVMs),
		strconv.Itoa(stats.SkippedVMs),
		strconv.FormatBool(stats.BatchDeletion),
		strconv.Itoa(stats.Concurrency),
	})

	// 写入主机统计信息
	writer.Write([]string{"", "", "", "", "", "", "", ""})
	writer.Write([]string{"主机详细信息", "", "", "", "", "", "", ""})
	writer.Write([]string{"主机IP", "主机名", "系统架构", "总VM数", "成功数", "失败数", "跳过数", "耗时(秒)"})

	for _, host := range stats.HostsStats {
		writer.Write([]string{
			host.HostIP,
			host.Hostname,
			host.OSArch,
			strconv.Itoa(host.TotalVMs),
			strconv.Itoa(host.SuccessVMs),
			strconv.Itoa(host.FailedVMs),
			strconv.Itoa(host.SkippedVMs),
			fmt.Sprintf("%.2f", host.Duration.Seconds()),
		})
	}

	// 写入虚拟机详细信息
	writer.Write([]string{"", "", "", "", "", "", "", ""})
	writer.Write([]string{"虚拟机详细信息", "", "", "", "", "", "", ""})
	writer.Write([]string{"主机IP", "虚拟机名", "IP地址", "状态", "错误信息", "备份路径", "耗时(秒)"})

	for _, host := range stats.HostsStats {
		for _, vm := range host.VMDetails {
			writer.Write([]string{
				host.HostIP,
				vm.Hostname,
				vm.IPAddress,
				vm.Status,
				vm.ErrorMsg,
				vm.BackupPath,
				fmt.Sprintf("%.2f", vm.Duration.Seconds()),
			})
		}
	}

	logger.WithField("file", filePath).Info("删除统计数据已保存为CSV格式")
	return nil
}

package utils

import (
	"fmt"
	"strings"
	"time"
	"vm/logger"
	"vm/variable"

	"github.com/sirupsen/logrus"
)

func LocalDelete(pms map[string][]variable.Vm, localDeleteFlags *variable.LocalFlags) error {
	startTime := time.Now()
	logger.WithOperation("local_delete").Debug("开始本地删除流程")

	// 统计信息
	taskStats := &variable.TaskStats{
		StartTime:       startTime,
		TotalHosts:      0,
		TotalVMs:        0,
		SuccessVMs:      0,
		FailedVMs:       0,
		SkippedVMs:      0,
		ResourceCPU:     0,
		ResourceMem:     0,
		ConflictChecked: false,
	}

	if IsValidIP(localDeleteFlags.Ip) {
		host := localDeleteFlags.Ip
		if _, ok := pms[host]; ok {
			vms := pms[host]

			if len(vms) == 0 {
				logger.WithField("ip", host).Error("指定的IP地址在配置中不存在或没有关联的虚拟机")
				return fmt.Errorf("IP %s 在配置中不存在或没有关联的虚拟机", host)
			}

			taskStats.TotalHosts = 1
			taskStats.TotalVMs = len(vms)

			// 主机级别统计
			hostStats := variable.HostStats{
				HostIP:     host,
				TotalVMs:   len(vms),
				SuccessVMs: 0,
				FailedVMs:  0,
				SkippedVMs: 0,
				StartTime:  time.Now(),
				VMDetails:  make([]variable.VMDetail, 0, len(vms)),
			}

			// 获取本地主机信息
			hostStats.Hostname = getLocalHostname()
			hostStats.CPUInfo = getLocalCPUInfo()
			hostStats.MemInfo = getLocalMemInfo()
			hostStats.OSInfo = getLocalOSInfo()
			hostStats.KVMVersion = getLocalKVMVersion()

			for _, vm := range vms {
				if vm.Hostname == "" {
					continue
				}

				vmLogger := logger.WithFields(logrus.Fields{
					"host": host,
					"vm":   vm.Hostname,
				})

				vmLogger.WithFields(logrus.Fields{
					"cpu":    vm.Cpu,
					"memory": vm.Mem,
					"os":     vm.Os,
					"disk":   vm.Os_disk,
				}).Info("开始删除虚拟机")

				// 创建虚拟机详细信息记录
				vmDetail := variable.VMDetail{
					Hostname:    vm.Hostname,
					OS:          vm.Os,
					CPU:         vm.Cpu,
					Memory:      vm.Mem,
					OSDisk:      vm.Os_disk,
					DataDisk:    vm.Data_disk,
					IPAddresses: vm.Ip,
					StartTime:   time.Now(),
				}

				// 累计资源统计
				taskStats.ResourceCPU += vm.Cpu
				taskStats.ResourceMem += vm.Mem

				//虚机数据目录
				remote_vm_dir := "/apps/vmimages/" + vm.Hostname

				// 删除虚拟机
				msg, err := deleteAndDis(host, remote_vm_dir, vm, localDeleteFlags.Force)
				vmDetail.EndTime = time.Now()
				vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

				if err != nil {
					if strings.Contains(err.Error(), "不存在") {
						taskStats.SkippedVMs++
						hostStats.SkippedVMs++
						vmDetail.Status = "跳过"
						vmDetail.ErrorMsg = err.Error()
						vmLogger.WithError(err).Warn(msg)
					} else {
						taskStats.FailedVMs++
						hostStats.FailedVMs++
						vmDetail.Status = "失败"
						vmDetail.ErrorMsg = err.Error()
						vmLogger.WithError(err).Error(msg)
					}
				} else {
					taskStats.SuccessVMs++
					hostStats.SuccessVMs++
					vmDetail.Status = "成功"
					vmLogger.Info(msg)
				}

				// 添加虚拟机详细信息到主机统计
				hostStats.VMDetails = append(hostStats.VMDetails, vmDetail)
			}

			// 完成主机统计
			hostStats.EndTime = time.Now()
			hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)

			// 记录主机级别的删除结果
			logger.WithFields(logrus.Fields{
				"host":        host,
				"total_vms":   hostStats.TotalVMs,
				"success_vms": hostStats.SuccessVMs,
				"failed_vms":  hostStats.FailedVMs,
				"skipped_vms": hostStats.SkippedVMs,
				"duration":    hostStats.Duration.String(),
			}).Info("本地删除虚拟机结果统计")

			// 添加主机统计到任务统计
			taskStats.HostsStats = append(taskStats.HostsStats, hostStats)

		} else {
			logger.WithField("ip", host).Error("物理机不在配置清单中，无法删除")
			return fmt.Errorf("物理机： %s 不在parameter.xlsx清单中的宿主机中，无法删除", host)
		}

	} else {
		logger.WithField("ip", localDeleteFlags.Ip).Error("IP地址不合法")
		return fmt.Errorf("IP %s 不合法", localDeleteFlags.Ip)
	}

	// 计算任务耗时
	taskStats.EndTime = time.Now()
	taskStats.Duration = taskStats.EndTime.Sub(taskStats.StartTime)

	// 记录总体结果统计
	logger.WithFields(logrus.Fields{
		"total_hosts":  taskStats.TotalHosts,
		"total_vms":    taskStats.TotalVMs,
		"success_vms":  taskStats.SuccessVMs,
		"failed_vms":   taskStats.FailedVMs,
		"skipped_vms":  taskStats.SkippedVMs,
		"total_cpu":    taskStats.ResourceCPU,
		"total_memory": taskStats.ResourceMem,
		"duration":     taskStats.Duration.String(),
		"success_rate": fmt.Sprintf("%.2f%%", float64(taskStats.SuccessVMs)/float64(taskStats.TotalVMs)*100),
	}).Info("本地删除任务结果统计")

	// 将操作记录追加到当天的CSV文件
	if err := AppendVMStatsToCSV(taskStats, "delete"); err != nil {
		logger.WithError(err).Error("追加VM删除统计到CSV文件失败")
	}

	logger.Info("本地删除任务完成")
	return nil
}

// 虚机删除
func deleteAndDis(host string, path string, vm variable.Vm, force bool) (string, error) {
	vmLogger := logger.WithFields(logrus.Fields{
		"host": host,
		"vm":   vm.Hostname,
	})

	cmd := fmt.Sprintf("sudo /usr/bin/virsh list --all  |grep -w   %s  | wc -l", vm.Hostname)
	info, stderr, err := ExecCmdLocally(cmd)
	if err != nil {
		vmLogger.WithError(err).WithField("stderr", stderr).Error("检查虚拟机是否存在失败")
		return "检查虚拟机是否存在失败", err
	}

	err = LocalIsFileOrDirExists(path)
	if err != nil {
		msg := fmt.Sprintf("虚拟机目录：%s 不存在，无法清除", path)
		vmLogger.Warn(msg)
		return msg, fmt.Errorf("虚拟机目录不存在")
	}

	// 确保备份目录存在
	if err := LocalIsDirExistsCreate(variable.Remote_vm_backup_dir); err != nil {
		vmLogger.WithError(err).WithField("dir", variable.Remote_vm_backup_dir).Error("创建备份目录失败")
		return "创建备份目录失败", err
	}

	if RemoveNewLine(info) == "1" {
		vmLogger.Info("虚拟机存在，开始删除")

		//获取当前系统架构
		os_cmd := "sudo uname -m"
		os, stderr, err := ExecCmdLocally(os_cmd)
		if err != nil {
			vmLogger.WithError(err).WithField("stderr", stderr).Error("获取系统架构失败")
			return "获取系统架构失败", err
		}

		// 准备删除命令
		dis_auto_start := fmt.Sprintf("sudo /usr/bin/virsh autostart --disable %s", vm.Hostname)
		destroy := fmt.Sprintf("sudo /usr/bin/virsh destroy %s", vm.Hostname)
		x86_un_define := fmt.Sprintf("sudo /usr/bin/virsh undefine %s", vm.Hostname)
		arm_un_define := fmt.Sprintf("sudo /usr/bin/virsh undefine %s --nvram", vm.Hostname)

		x86_commands := []string{dis_auto_start, destroy, x86_un_define}
		arm_commands := []string{dis_auto_start, destroy, arm_un_define}

		var commands []string
		switch RemoveNewLine(os) {
		case "x86_64":
			commands = x86_commands
		case "aarch64":
			commands = arm_commands
		default:
			msg := fmt.Sprintf("不支持的系统架构: %s", RemoveNewLine(os))
			vmLogger.Error(msg)
			return msg, fmt.Errorf("不支持的系统架构")
		}

		// 执行删除命令
		for _, cmd := range commands {
			_, stderr, err := ExecCmdLocally(cmd)
			if err != nil {
				// 如果是强制删除模式，忽略错误继续执行
				if force {
					vmLogger.WithError(err).WithField("stderr", stderr).Warn("执行命令失败，但因为启用了强制模式，将继续执行")
				} else {
					vmLogger.WithError(err).WithField("stderr", stderr).Error("执行命令失败")
					return fmt.Sprintf("执行命令[%s]失败", cmd), err
				}
			}
		}

		// 移动虚拟机目录到备份目录
		backupPath := fmt.Sprintf("%s%s-%s", variable.Remote_vm_backup_dir, vm.Hostname, GetTimestamp())
		rm_vm := fmt.Sprintf("sudo /usr/bin/mv %s %s", path, backupPath)
		_, stderr, err = ExecCmdLocally(rm_vm)
		if err != nil {
			vmLogger.WithError(err).WithField("stderr", stderr).Error("移动虚拟机目录到备份目录失败")
			return "移动虚拟机目录到备份目录失败", err
		}

		msg := fmt.Sprintf("宿主机IP: %s 虚拟机： %s 管理网ip: %s 删除完成，已备份到 %s", host, vm.Hostname, vm.Ip[0].Mip, backupPath)
		vmLogger.Info(msg)
		return msg, nil

	} else {
		// 虚拟机不存在但目录存在的情况
		vmLogger.Warn("虚拟机不存在，但目录存在，将直接备份目录")

		// 移动虚拟机目录到备份目录
		backupPath := fmt.Sprintf("%s%s-%s", variable.Remote_vm_backup_dir, vm.Hostname, GetTimestamp())
		rm_vm := fmt.Sprintf("sudo /usr/bin/mv %s %s", path, backupPath)
		_, stderr, err = ExecCmdLocally(rm_vm)
		if err != nil {
			vmLogger.WithError(err).WithField("stderr", stderr).Error("移动虚拟机目录到备份目录失败")
			return "移动虚拟机目录到备份目录失败", err
		}

		msg := fmt.Sprintf("虚拟机：%s 不存在，目录：%s 已备份到 %s", vm.Hostname, path, backupPath)
		vmLogger.Info(msg)
		return msg, nil
	}
}

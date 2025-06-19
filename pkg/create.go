package utils

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"vm/logger"
	"vm/variable"

	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/ssh"
)

// 指定host创建
func VmSingleCreate(pms map[string][]variable.Vm, runFlags *variable.Flags) error {
	startTime := time.Now()
	logger.WithOperation("single_create").Debug("开始单主机创建流程")

	info, err := TransferToIPList(runFlags.Hosts)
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
	}).Info("虚拟化宿主机信息")

	// 检查冲突
	conflicts := CheckVMConflicts(pms)

	// 统计信息
	taskStats := &variable.TaskStats{
		StartTime:       startTime,
		TotalHosts:      len(hosts),
		TotalVMs:        0,
		SuccessVMs:      0,
		FailedVMs:       0,
		SkippedVMs:      0,
		ResourceCPU:     0,
		ResourceMem:     0,
		ConflictChecked: true,
		Conflicts:       conflicts,
	}

	// 如果存在冲突，记录并提示用户
	if len(conflicts) > 0 {
		logger.WithFields(logrus.Fields{
			"conflict_count": len(conflicts),
		}).Warn("检测到虚拟机配置冲突")

		for _, conflict := range conflicts {
			logger.Warn(conflict)
		}

		// 询问用户是否继续
		if !runFlags.Force {
			return fmt.Errorf("检测到 %d 个配置冲突，请修复或使用 --force 参数强制创建", len(conflicts))
		}

		logger.Warn("已启用强制模式，将忽略冲突继续创建")
	}

	for _, host := range hosts {
		hostLogger := logger.WithHost(host)

		if vms, ok := pms[host]; ok {
			taskStats.TotalVMs += len(vms)
			//创建ssh连接
			hostLogger.WithFields(logrus.Fields{
				"user":        runFlags.User,
				"port":        runFlags.Port,
				"secret_free": runFlags.Sf,
			}).Debug("正在建立SSH连接")

			ssh_client, msg, err := GetSSHConect(net.ParseIP(host), runFlags.User, runFlags.Port, runFlags.Password, runFlags.Sf)
			if err != nil {
				hostLogger.WithError(err).Error(msg)
				variable.Info.Failed = append(variable.Info.Failed, msg)
				taskStats.FailedVMs += len(vms)
				return err
			}
			defer func() {
				ssh_client.Close()
				hostLogger.Debug("SSH连接已关闭")
			}()

			// 获取主机详细信息
			hostStats, err := GetHostInfo(ssh_client, host)
			if err != nil {
				hostLogger.WithError(err).Warn("获取主机详细信息失败")
			}

			// 设置主机统计信息基本字段
			hostStats.TotalVMs = len(vms)
			hostStats.SuccessVMs = 0
			hostStats.FailedVMs = 0
			hostStats.SkippedVMs = 0
			hostStats.StartTime = time.Now()
			hostStats.VMDetails = make([]variable.VMDetail, 0, len(vms))

			for _, vm := range vms {
				vmLogger := hostLogger.WithField("vm", vm.Hostname)
				vmLogger.WithFields(logrus.Fields{
					"cpu":    vm.Cpu,
					"memory": vm.Mem,
					"os":     vm.Os,
					"disk":   vm.Os_disk,
				}).Info("开始创建虚拟机")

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

				msg, err := singleCreate(ssh_client, host, vm)
				vmDetail.EndTime = time.Now()
				vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

				if err != nil {
					if strings.Contains(err.Error(), "已存在") {
						taskStats.SkippedVMs++
						hostStats.SkippedVMs++
						vmDetail.Status = "跳过"
						vmDetail.ErrorMsg = "虚拟机已存在"
						vmLogger.WithError(err).Warn(msg)
						variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,创建:%s 跳过,原因: 虚拟机已存在\n", host, vm.Hostname))
					} else {
						taskStats.FailedVMs++
						hostStats.FailedVMs++
						vmDetail.Status = "失败"
						vmDetail.ErrorMsg = err.Error()
						vmLogger.WithError(err).Warn(msg)
						variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,创建:%s 失败,原因: %s\n", host, vm.Hostname, msg))
					}
				} else {
					taskStats.SuccessVMs++
					hostStats.SuccessVMs++
					vmDetail.Status = "成功"
					vmLogger.Info("虚拟机创建成功")
					variable.Info.Sucess = append(variable.Info.Sucess, msg+"\n")
				}

				// 添加虚拟机详细信息到主机统计
				hostStats.VMDetails = append(hostStats.VMDetails, vmDetail)
			}

			// 完成主机统计
			hostStats.EndTime = time.Now()
			hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)

			// 记录主机级别的创建结果
			hostLogger.WithFields(logrus.Fields{
				"total_vms":   hostStats.TotalVMs,
				"success_vms": hostStats.SuccessVMs,
				"failed_vms":  hostStats.FailedVMs,
				"skipped_vms": hostStats.SkippedVMs,
				"duration":    hostStats.Duration.String(),
			}).Info("主机创建虚拟机结果统计")

			// 添加主机统计到任务统计
			taskStats.HostsStats = append(taskStats.HostsStats, *hostStats)
		} else {
			hostLogger.Warn("物理机不在parameter.xlsx清单中的宿主机中,无法创建")
		}
	}

	// 计算任务耗时
	taskStats.EndTime = time.Now()
	taskStats.Duration = taskStats.EndTime.Sub(taskStats.StartTime)

	// 记录总体结果统计
	logger.WithFields(logrus.Fields{
		"total_hosts":    taskStats.TotalHosts,
		"total_vms":      taskStats.TotalVMs,
		"success_vms":    taskStats.SuccessVMs,
		"failed_vms":     taskStats.FailedVMs,
		"skipped_vms":    taskStats.SkippedVMs,
		"total_cpu":      taskStats.ResourceCPU,
		"total_memory":   taskStats.ResourceMem,
		"duration":       taskStats.Duration.String(),
		"success_rate":   fmt.Sprintf("%.2f%%", float64(taskStats.SuccessVMs)/float64(taskStats.TotalVMs)*100),
		"conflict_count": len(taskStats.Conflicts),
	}).Info("创建任务结果统计")

	// 将操作记录追加到当天的CSV文件
	if err := AppendVMStatsToCSV(taskStats, "create"); err != nil {
		logger.WithError(err).Error("追加VM创建统计到CSV文件失败")
	}

	logger.Info("创建任务完成")
	return nil
}

// 循环创建虚拟机或删除
func VmAllCreate(pms map[string][]variable.Vm, runFlags *variable.Flags) {
	startTime := time.Now()
	logger.WithOperation("batch_create").Debug("开始批量创建流程")

	var limitMaxNum = runFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	var ips []string
	var totalVMs int

	for ipn, vms := range pms {
		ips = append(ips, ipn)
		totalVMs += len(vms)
	}

	// 检查冲突
	conflicts := CheckVMConflicts(pms)

	// 统计信息
	taskStats := &variable.TaskStats{
		StartTime:       startTime,
		TotalHosts:      len(pms),
		TotalVMs:        totalVMs,
		SuccessVMs:      0,
		FailedVMs:       0,
		SkippedVMs:      0,
		ResourceCPU:     0,
		ResourceMem:     0,
		Concurrency:     runFlags.Concurrency,
		BatchCreation:   true,
		ConflictChecked: true,
		Conflicts:       conflicts,
	}

	// 如果存在冲突，记录并提示用户
	if len(conflicts) > 0 {
		logger.WithFields(logrus.Fields{
			"conflict_count": len(conflicts),
		}).Warn("检测到虚拟机配置冲突")

		for _, conflict := range conflicts {
			logger.Warn(conflict)
		}

		// 询问用户是否继续
		if !runFlags.Force {
			logger.Error("检测到配置冲突，请修复或使用 --force 参数强制创建")
			return
		}

		logger.Warn("已启用强制模式，将忽略冲突继续创建")
	}

	// 创建互斥锁用于统计数据更新
	var statsMutex sync.Mutex

	logger.WithFields(logrus.Fields{
		"host_count":     len(pms),
		"hosts":          ips,
		"total_vms":      totalVMs,
		"concurrency":    limitMaxNum,
		"operation":      "batch_create",
		"conflict_count": len(conflicts),
	}).Info("批量创建虚拟机信息")

	// 计算资源统计
	for _, vms := range pms {
		for _, vm := range vms {
			taskStats.ResourceCPU += vm.Cpu
			taskStats.ResourceMem += vm.Mem
		}
	}

	for host, vms := range pms {
		chData <- 1
		jobGroup.Add(1)
		go BatchHostCreateVm(host, runFlags, vms, &jobGroup, chData, taskStats, &statsMutex)
	}

	jobGroup.Wait()

	// 计算任务耗时
	taskStats.EndTime = time.Now()
	taskStats.Duration = taskStats.EndTime.Sub(taskStats.StartTime)

	// 记录总体结果统计
	logger.WithFields(logrus.Fields{
		"total_hosts":    taskStats.TotalHosts,
		"total_vms":      taskStats.TotalVMs,
		"success_vms":    taskStats.SuccessVMs,
		"failed_vms":     taskStats.FailedVMs,
		"skipped_vms":    taskStats.SkippedVMs,
		"total_cpu":      taskStats.ResourceCPU,
		"total_memory":   taskStats.ResourceMem,
		"duration":       taskStats.Duration.String(),
		"success_rate":   fmt.Sprintf("%.2f%%", float64(taskStats.SuccessVMs)/float64(taskStats.TotalVMs)*100),
		"concurrency":    taskStats.Concurrency,
		"conflict_count": len(taskStats.Conflicts),
	}).Info("批量创建任务结果统计")

	// 将操作记录追加到当天的CSV文件
	if err := AppendVMStatsToCSV(taskStats, "create"); err != nil {
		logger.WithError(err).Error("追加VM创建统计到CSV文件失败")
	}

	logger.Info("批量创建任务完成")
}

// 批量创建环境下的主机VM创建
func BatchHostCreateVm(host string, runFlags *variable.Flags, vms []variable.Vm, jobGroup *sync.WaitGroup, chData chan int, taskStats *variable.TaskStats, statsMutex *sync.Mutex) error {
	hostLogger := logger.WithHost(host)
	hostLogger.Debug("开始为主机创建虚拟机")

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

	hostLogger.WithFields(logrus.Fields{
		"user":        runFlags.User,
		"port":        runFlags.Port,
		"secret_free": runFlags.Sf,
		"vm_count":    len(vms),
	}).Debug("正在建立SSH连接")

	ssh_client, msg, err := GetSSHConect(net.ParseIP(host), runFlags.User, runFlags.Port, runFlags.Password, runFlags.Sf)
	if err != nil {
		hostLogger.WithError(err).Error(msg)
		variable.Info.Failed = append(variable.Info.Failed, msg)

		// 更新统计信息
		statsMutex.Lock()
		taskStats.FailedVMs += len(vms)
		hostStats.FailedVMs = len(vms)
		statsMutex.Unlock()

		<-chData
		defer jobGroup.Done()
		return err
	}
	defer func() {
		ssh_client.Close()
		hostLogger.Debug("SSH连接已关闭")
	}()

	// 获取主机详细信息
	detailedHostStats, err := GetHostInfo(ssh_client, host)
	if err == nil && detailedHostStats != nil {
		hostStats.Hostname = detailedHostStats.Hostname
		hostStats.CPUInfo = detailedHostStats.CPUInfo
		hostStats.MemInfo = detailedHostStats.MemInfo
		hostStats.OSInfo = detailedHostStats.OSInfo
		hostStats.KVMVersion = detailedHostStats.KVMVersion
	} else {
		hostLogger.WithError(err).Warn("获取主机详细信息失败")
	}

	//每台pm都创建/apps/vmimages/.cache目录
	hostLogger.WithField("dir", variable.Remote_vm_cache_dir).Debug("检查并创建缓存目录")
	IsDirExistCreate(ssh_client, variable.Remote_vm_cache_dir)

	for _, vm := range vms {
		vmLogger := hostLogger.WithField("vm", vm.Hostname)
		vmLogger.WithFields(logrus.Fields{
			"cpu":    vm.Cpu,
			"memory": vm.Mem,
			"os":     vm.Os,
			"disk":   vm.Os_disk,
		}).Info("开始创建虚拟机")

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

		msg, err := singleCreate(ssh_client, host, vm)
		vmDetail.EndTime = time.Now()
		vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

		if err != nil {
			if strings.Contains(err.Error(), "已存在") {
				statsMutex.Lock()
				taskStats.SkippedVMs++
				hostStats.SkippedVMs++
				statsMutex.Unlock()

				vmDetail.Status = "跳过"
				vmDetail.ErrorMsg = "虚拟机已存在"
				vmLogger.WithError(err).Warn("虚拟机已存在，跳过创建")
				variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,创建:%s 跳过,原因: 虚拟机已存在\n", host, vm.Hostname))
			} else {
				statsMutex.Lock()
				taskStats.FailedVMs++
				hostStats.FailedVMs++
				statsMutex.Unlock()

				vmDetail.Status = "失败"
				vmDetail.ErrorMsg = err.Error()
				vmLogger.WithError(err).Warn(msg)
				variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,创建:%s 失败,原因: %s\n", host, vm.Hostname, msg))
			}
		} else {
			statsMutex.Lock()
			taskStats.SuccessVMs++
			hostStats.SuccessVMs++
			statsMutex.Unlock()

			vmDetail.Status = "成功"
			vmLogger.Info("虚拟机创建成功")
			variable.Info.Sucess = append(variable.Info.Sucess, msg+"\n")
		}

		// 添加虚拟机详细信息到主机统计
		hostStats.VMDetails = append(hostStats.VMDetails, vmDetail)
	}

	// 计算主机创建耗时
	hostStats.EndTime = time.Now()
	hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)

	// 记录主机级别的创建结果
	hostLogger.WithFields(logrus.Fields{
		"total_vms":   hostStats.TotalVMs,
		"success_vms": hostStats.SuccessVMs,
		"failed_vms":  hostStats.FailedVMs,
		"skipped_vms": hostStats.SkippedVMs,
		"duration":    hostStats.Duration.String(),
	}).Info("主机创建虚拟机结果统计")

	// 添加主机统计到任务统计
	statsMutex.Lock()
	taskStats.HostsStats = append(taskStats.HostsStats, hostStats)
	statsMutex.Unlock()

	<-chData
	defer jobGroup.Done()
	return nil
}

func singleCreate(ssh_client *ssh.Client, host string, vm variable.Vm) (string, error) {
	vmLogger := logger.WithHost(host).WithField("vm", vm.Hostname)

	//系统文件名
	Os := variable.OsMap[vm.Os]
	//虚机数据目录
	remote_vm_dir := "/apps/vmimages/" + vm.Hostname
	remote_vm_deploy_init := remote_vm_dir + "/" + "init/"
	//虚机yaml文件
	remote_vm_deploy := remote_vm_dir + "/" + "deployment.0"
	remote_vm_net := remote_vm_deploy_init + "/" + "context.txt"
	remote_vm_deploy_init_sh := remote_vm_deploy_init + "init.sh"
	remote_vm_deploy_iso_init_sh := remote_vm_dir + "/DISK.1"

	vmLogger.WithFields(logrus.Fields{
		"dir":  remote_vm_dir,
		"yaml": remote_vm_deploy,
		"os":   Os,
	}).Debug("虚拟机配置信息")

	judge := "sudo /usr/bin/virsh list --all |grep -w " + vm.Hostname + " | wc -l"
	info, _, err := ExecCmdBySSH(ssh_client, net.IP(host), judge)
	if err != nil {
		vmLogger.WithError(err).Error("执行查询虚拟机命令失败")
		return "", err
	}

	if RemoveNewLine(info) != "1" {
		vmLogger.WithField("mip", vm.Ip[0].Mip).Info("开始创建虚拟机")
		//创建逻辑
		vmLogger.WithField("dir", remote_vm_dir).Debug("创建虚拟机目录")
		IsDirExistCreate(ssh_client, remote_vm_dir)

		vmLogger.WithField("dir", remote_vm_deploy_init).Debug("创建虚拟机初始化目录")
		IsDirExistCreate(ssh_client, remote_vm_deploy_init)

		vmLogger.WithField("file", remote_vm_deploy).Debug("创建虚拟机部署文件")
		TemplateCreateByFunc(ssh_client, "info", variable.X86_tem, vm, remote_vm_deploy)

		vmLogger.WithField("file", remote_vm_net).Debug("创建虚拟机网络配置文件")
		TemplateCreate(ssh_client, "info", variable.Net_tem, vm, remote_vm_net)

		// 创建初始化脚本
		vmLogger.Debug("创建初始化脚本")
		content, err := os.ReadFile("init/init.sh")
		if err != nil {
			vmLogger.WithError(err).Error("读取初始化脚本模板失败")
			return "", fmt.Errorf("读取初始化脚本失败: %v", err)
		}

		// 将内容转换为字符串并替换 hostname 的值
		newContent := strings.Replace(string(content), "Hostname", vm.Hostname, -1)

		//创建网桥等配置
		vmLogger.Debug("配置网络")
		CreateBrAndnet(ssh_client, net.IP(host), vm)

		vmLogger.WithField("file", remote_vm_deploy_init_sh).Debug("写入初始化脚本")
		IsFileExistCreate(ssh_client, remote_vm_deploy_init_sh, string(newContent))

		//将初始化脚本以及虚机ip信息写入iso
		vmLogger.WithField("iso", remote_vm_deploy_iso_init_sh).Debug("生成ISO镜像")
		GenerateIso(ssh_client, net.ParseIP(host), remote_vm_deploy_iso_init_sh, remote_vm_deploy_init)

		//传输系统盘
		vmLogger.WithFields(logrus.Fields{
			"os":   Os,
			"size": "未知",
		}).Info("检查虚拟机镜像")

		// 获取镜像文件信息
		fileInfo, err := os.Stat(Os)
		if err != nil {
			vmLogger.WithError(err).Error("镜像文件不存在或无法访问")
			return "", fmt.Errorf("镜像文件不存在或无法访问: %v", err)
		}

		// 显示镜像大小信息
		fileSizeGB := float64(fileInfo.Size()) / (1024 * 1024 * 1024)
		vmLogger.WithFields(logrus.Fields{
			"os":      Os,
			"size_gb": fmt.Sprintf("%.2f", fileSizeGB),
		}).Info("开始传输镜像文件")

		// 执行文件传输
		err = Copy(ssh_client, net.ParseIP(host), Os, variable.Remote_vm_cache_dir+Os)
		if err != nil {
			return "", fmt.Errorf("镜像传输失败:%v", err)
		}
		vmLogger.WithField("os", Os).Info("镜像传输完成")
		remote_vm_sys_disk := remote_vm_dir + "/DISK.0"
		err = IsFileOrDirExist(ssh_client, remote_vm_sys_disk)
		if err == nil {
			vmLogger.WithField("disk", remote_vm_sys_disk).Warn("系统盘已存在")
		} else {
			// 创建系统盘
			vmLogger.WithFields(logrus.Fields{
				"disk": remote_vm_sys_disk,
				"base": Os,
				"size": vm.Os_disk,
			}).Info("创建系统盘")

			disk_create := fmt.Sprintf("sudo qemu-img create -f qcow2 -F qcow2 -b %s%s %s %dG", variable.Remote_vm_cache_dir, Os, remote_vm_sys_disk, vm.Os_disk)
			_, stderr, err := ExecCmdBySSH(ssh_client, net.ParseIP(host), disk_create)
			if err != nil {
				vmLogger.WithError(err).Error("创建系统盘失败")
				return "", fmt.Errorf("创建系统盘失败: %v, %s", err, stderr)
			}
		}

		// 判断是否需要数据盘
		if vm.Data_disk != 0 {
			remote_vm_data_disk := remote_vm_dir + "/DISK.2"
			err = IsFileOrDirExist(ssh_client, remote_vm_data_disk)
			if err == nil {
				vmLogger.WithField("disk", remote_vm_data_disk).Info("数据盘已存在")
			} else {
				vmLogger.WithFields(logrus.Fields{
					"disk": remote_vm_data_disk,
					"size": vm.Data_disk,
				}).Info("创建数据盘")

				data_disk_create := fmt.Sprintf("sudo qemu-img create -f qcow2 %s %dG", remote_vm_data_disk, vm.Data_disk)
				_, stderr, err := ExecCmdBySSH(ssh_client, net.ParseIP(host), data_disk_create)
				if err != nil {
					vmLogger.WithError(err).Error("创建数据盘失败")
					return "", fmt.Errorf("创建数据盘失败: %v, %s", err, stderr)
				}
			}
		} else {
			vmLogger.Debug("不需要创建数据盘")
		}

		// 创建虚拟机
		vmLogger.Info("定义虚拟机")
		virsh_define := fmt.Sprintf("sudo virsh define %s", remote_vm_deploy)
		_, stderr, err := ExecCmdBySSH(ssh_client, net.ParseIP(host), virsh_define)
		if err != nil {
			vmLogger.WithError(err).Error("定义虚拟机失败")
			return "", fmt.Errorf("定义虚拟机失败: %v, %s", err, stderr)
		}

		// 启动虚拟机
		vmLogger.Info("启动虚拟机")
		virsh_start := fmt.Sprintf("sudo virsh start %s", vm.Hostname)
		_, stderr, err = ExecCmdBySSH(ssh_client, net.ParseIP(host), virsh_start)
		if err != nil {
			vmLogger.WithError(err).Error("启动虚拟机失败")
			return "", fmt.Errorf("启动虚拟机失败: %v, %s", err, stderr)
		}
		vmLogger.WithField("mip", vm.Ip[0].Mip).Info("虚拟机创建并启动成功")
		return fmt.Sprintf("主机:%s,创建:%s 成功,管理网ip:%s", host, vm.Hostname, vm.Ip[0].Mip), nil
	} else {
		vmLogger.Warn("虚拟机已存在，跳过创建")
		return "", fmt.Errorf("虚拟机已存在")
	}
}

// 虚机启动
func DefineAndStart(sshClient *ssh.Client, host string, path string, depath string, vm variable.Vm) (string, error) {
	vmLogger := logger.WithHost(host).WithField("vm", vm.Hostname)

	chown_qemu := fmt.Sprintf("sudo chown qemu.qemu -R %s", path)
	define := fmt.Sprintf("sudo /usr/bin/virsh define %s", depath)
	start := fmt.Sprintf("sudo /usr/bin/virsh start %s", vm.Hostname)
	auto_start := fmt.Sprintf("sudo /usr/bin/virsh autostart %s", vm.Hostname)

	commands := []string{chown_qemu, define, start, auto_start}
	for _, cmd := range commands {
		_, stderr, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
		if err != nil {
			return fmt.Sprintf("执行失败: %s", stderr), err
		}
	}
	vmLogger.WithField("mip", vm.Ip[0].Mip).Info("虚拟机创建完成")
	return fmt.Sprintf("宿主机IP: %s 虚拟机： %s 管理网ip: %s 创建完成", host, vm.Hostname, vm.Ip[0].Mip), nil
}

// 初始化iso文件
func GenerateIso(sshclient *ssh.Client, host net.IP, dst string, src string) error {
	err := IsFileOrDirExist(sshclient, dst)
	if err != nil {
		cmd := "sudo /usr/bin/genisoimage -J -R -o  " + dst + "  " + src
		_, _, err := ExecCmdBySSH(sshclient, host, cmd)
		return err
	}
	return nil
}

// 创建网桥
func CreateBrAndnet(sshclient *ssh.Client, host net.IP, vm variable.Vm) {
	netLogger := logger.WithHost(host.String()).WithField("vm", vm.Hostname).WithField("operation", "network")

	//生成宿主机网卡配置
	for _, value := range vm.Ip {
		br := "/etc/sysconfig/network-scripts/ifcfg-br" + value.Vlan
		bond := "/etc/sysconfig/network-scripts/ifcfg-" + value.Net + "." + value.Vlan

		err := IsFileOrDirExist(sshclient, br)
		if err != nil {
			fmt.Println(value)
			cmd_br := "sudo /usr/sbin/brctl addbr br" + value.Vlan
			cmd_br_up := "sudo /usr/sbin/ip link set br" + value.Vlan + " up"
			cmd_bond := "sudo /usr/sbin/vconfig add " + value.Net + " " + value.Vlan
			cmd_bond_up := "sudo /usr/sbin/ip link set " + value.Net + "." + value.Vlan + " up"
			cmd_add_br_bond := "sudo /usr/sbin/brctl addif br" + value.Vlan + " " + value.Net + "." + value.Vlan
			commands := []string{cmd_br, cmd_br_up, cmd_bond, cmd_bond_up, cmd_add_br_bond}
			for _, cmd := range commands {
				_, msg, err := ExecCmdBySSH(sshclient, host, cmd)
				if err != nil {
					netLogger.Error(msg)
				}
			}
			TemplateNetCreate(sshclient, "net", variable.Pm_br_net_tem, value, br)
		}
		err = IsFileOrDirExist(sshclient, bond)
		if err != nil {
			TemplateNetCreate(sshclient, "net", variable.Pm_bond_net_tem, value, bond)
		}

	}
}

// 系统盘扩容
func SysdiskExtend(sshclient *ssh.Client, host net.IP, dstsize int, dstfile string) (string, error) {
	cmd := "sudo /usr/bin/qemu-img  info " + dstfile + " |grep virtual|awk '{print $3}'"
	srcsize, msg, err := ExecCmdBySSH(sshclient, host, cmd)
	if err != nil {
		return msg, err
	}
	src_size, _ := strconv.Atoi(strings.TrimSuffix(RemoveNewLine(srcsize), "G"))
	if err != nil {
		return "", err
	}
	if dstsize <= src_size {
		msg := fmt.Sprintf("%s,系统盘大小大于预期或相等，无需处理 大小：%d", host.String(), dstsize)
		return msg, nil
	} else if dstsize > src_size {
		diffsize := dstsize - src_size
		cmd = "sudo /usr/bin/qemu-img  resize " + dstfile + " +" + strconv.Itoa(diffsize) + "G"
		_, msg, err := ExecCmdBySSH(sshclient, host, cmd)
		if err != nil {
			return msg, err
		}

	}
	return "", err
}

// CheckVMConflicts 检查虚拟机名称、IP等是否存在冲突
func CheckVMConflicts(pms map[string][]variable.Vm) []string {
	// 用于检测冲突的映射
	vmNameMap := make(map[string]string) // 虚拟机名称 -> 主机IP
	ipMap := make(map[string]string)     // IP地址 -> 虚拟机名称
	macMap := make(map[string]string)    // MAC地址 -> 虚拟机名称

	var conflicts []string

	// 检查每个主机上的虚拟机
	for hostIP, vms := range pms {
		for _, vm := range vms {
			// 检查虚拟机名称冲突
			if existingHost, exists := vmNameMap[vm.Hostname]; exists {
				conflict := fmt.Sprintf("虚拟机名称冲突: %s 同时出现在主机 %s 和 %s 上",
					vm.Hostname, existingHost, hostIP)
				conflicts = append(conflicts, conflict)
			} else {
				vmNameMap[vm.Hostname] = hostIP
			}

			// 检查IP地址冲突
			for _, ip := range vm.Ip {
				if existingVM, exists := ipMap[ip.Mip]; exists {
					conflict := fmt.Sprintf("IP地址冲突: %s 同时分配给虚拟机 %s 和 %s",
						ip.Mip, existingVM, vm.Hostname)
					conflicts = append(conflicts, conflict)
				} else {
					ipMap[ip.Mip] = vm.Hostname
				}

				// 检查MAC地址冲突
				if ip.Mac != "" {
					if existingVM, exists := macMap[ip.Mac]; exists {
						conflict := fmt.Sprintf("MAC地址冲突: %s 同时分配给虚拟机 %s 和 %s",
							ip.Mac, existingVM, vm.Hostname)
						conflicts = append(conflicts, conflict)
					} else {
						macMap[ip.Mac] = vm.Hostname
					}
				}
			}
		}
	}

	return conflicts
}

// GetHostInfo 获取主机的详细信息
func GetHostInfo(ssh_client *ssh.Client, host string) (*variable.HostStats, error) {
	hostStats := &variable.HostStats{
		HostIP: host,
	}

	// 获取主机名
	output, _, err := ExecCmdBySSH(ssh_client, net.ParseIP(host), "hostname")
	if err == nil {
		hostStats.Hostname = strings.TrimSpace(output)
	}

	// 获取CPU信息
	output, _, err = ExecCmdBySSH(ssh_client, net.ParseIP(host), "lscpu | grep 'Model name' | awk -F':' '{print $2}'")
	if err == nil {
		hostStats.CPUInfo = strings.TrimSpace(output)
	}

	// 获取内存信息
	output, _, err = ExecCmdBySSH(ssh_client, net.ParseIP(host), "free -h | grep Mem | awk '{print $2}'")
	if err == nil {
		hostStats.MemInfo = strings.TrimSpace(output)
	}

	// 获取操作系统信息
	output, _, err = ExecCmdBySSH(ssh_client, net.ParseIP(host), "cat /etc/os-release | grep PRETTY_NAME | awk -F'=\"' '{print $2}' | sed 's/\"$//'")
	if err == nil {
		hostStats.OSInfo = strings.TrimSpace(output)
	}

	// 获取KVM版本
	output, _, err = ExecCmdBySSH(ssh_client, net.ParseIP(host), "virsh --version")
	if err == nil {
		hostStats.KVMVersion = strings.TrimSpace(output)
	}

	return hostStats, nil
}

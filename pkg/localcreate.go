package utils

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"vm/logger"
	"vm/variable"

	"github.com/sirupsen/logrus"
)

func LocalCreate(pms map[string][]variable.Vm, localcreateFlags *variable.LocalFlags) error {
	startTime := time.Now()
	logger.WithOperation("local_create").Debug("开始本地创建流程")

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

	if IsValidIP(localcreateFlags.Ip) {
		host := localcreateFlags.Ip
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

		// 确保缓存目录存在
		LocalIsDirExistsCreate(variable.Remote_vm_cache_dir)
		logger.WithField("dir", variable.Remote_vm_cache_dir).Debug("检查并创建缓存目录")

		// 修改/apps/vmimages目录的权限和所有者
		chownCmd := "sudo chown apps:apps /apps/vmimages && sudo chmod 775 /apps/vmimages"
		_, stderr, err := ExecCmdLocally(chownCmd)
		if err != nil {
			logger.WithFields(logrus.Fields{
				"error":  err,
				"stderr": stderr,
			}).Warn("修改/apps/vmimages目录权限失败")
		} else {
			logger.Debug("已设置/apps/vmimages目录权限为apps:apps/775")
		}

		for _, vm := range vms {
			vmLogger := logger.WithFields(logrus.Fields{
				"host": host,
				"vm":   vm.Hostname,
			})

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

			msg, err := localCreateVM(host, vm)
			vmDetail.EndTime = time.Now()
			vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

			if err != nil {
				if strings.Contains(err.Error(), "已存在") {
					taskStats.SkippedVMs++
					hostStats.SkippedVMs++
					vmDetail.Status = "跳过"
					vmDetail.ErrorMsg = "虚拟机已存在"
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
				vmLogger.Info("虚拟机创建成功")
			}

			// 添加虚拟机详细信息到主机统计
			hostStats.VMDetails = append(hostStats.VMDetails, vmDetail)
		}

		// 完成主机统计
		hostStats.EndTime = time.Now()
		hostStats.Duration = hostStats.EndTime.Sub(hostStats.StartTime)

		// 记录主机级别的创建结果
		logger.WithFields(logrus.Fields{
			"host":        host,
			"total_vms":   hostStats.TotalVMs,
			"success_vms": hostStats.SuccessVMs,
			"failed_vms":  hostStats.FailedVMs,
			"skipped_vms": hostStats.SkippedVMs,
			"duration":    hostStats.Duration.String(),
		}).Info("本地创建虚拟机结果统计")

		// 添加主机统计到任务统计
		taskStats.HostsStats = append(taskStats.HostsStats, hostStats)

	} else {
		logger.WithField("ip", localcreateFlags.Ip).Error("IP地址不合法")
		return fmt.Errorf("IP %s 不合法", localcreateFlags.Ip)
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
	}).Info("本地创建任务结果统计")

	// 将操作记录追加到当天的CSV文件
	if err := AppendVMStatsToCSV(taskStats, "create"); err != nil {
		logger.WithError(err).Error("追加VM创建统计到CSV文件失败")
	}

	logger.Info("本地创建任务完成")
	return nil
}

// 获取本地主机名
func getLocalHostname() string {
	output, _, _ := ExecCmdLocally("hostname")
	return strings.TrimSpace(output)
}

// 获取本地CPU信息
func getLocalCPUInfo() string {
	output, _, _ := ExecCmdLocally("lscpu | grep 'Model name' | awk -F':' '{print $2}'")
	return strings.TrimSpace(output)
}

// 获取本地内存信息
func getLocalMemInfo() string {
	output, _, _ := ExecCmdLocally("free -h | grep Mem | awk '{print $2}'")
	return strings.TrimSpace(output)
}

// 获取本地操作系统信息
func getLocalOSInfo() string {
	output, _, _ := ExecCmdLocally("cat /etc/os-release | grep PRETTY_NAME | awk -F'=\"' '{print $2}' | sed 's/\"$//'")
	return strings.TrimSpace(output)
}

// 获取本地KVM版本
func getLocalKVMVersion() string {
	output, _, _ := ExecCmdLocally("virsh --version")
	return strings.TrimSpace(output)
}

// 虚机启动
func defineAndStart(host string, path string, depath string, vm variable.Vm) (string, error) {
	chown_qemu := fmt.Sprintf("sudo chown qemu.qemu -R %s", path)
	define := fmt.Sprintf("sudo /usr/bin/virsh define %s", depath)
	start := fmt.Sprintf("sudo /usr/bin/virsh start %s", vm.Hostname)
	auto_start := fmt.Sprintf("sudo /usr/bin/virsh autostart %s", vm.Hostname)

	commands := []string{chown_qemu, define, start, auto_start}
	for _, cmd := range commands {
		_, stderr, err := ExecCmdLocally(cmd)
		if err != nil {
			return fmt.Sprintf("执行命令[%s]失败: %s", cmd, stderr), err
		}
	}
	msg := fmt.Sprintf("宿主机IP: %s 虚拟机： %s 管理网ip: %s 创建完成", host, vm.Hostname, vm.Ip[0].Mip)
	return msg, nil
}

// 初始化iso文件
func generateIso(dst string, src string) error {
	err := LocalIsFileOrDirExists(dst)
	if err != nil {
		cmd := "sudo /usr/bin/genisoimage -J -R -o  " + dst + "  " + src
		_, stderr, err := ExecCmdLocally(cmd)
		if err != nil {
			return fmt.Errorf("生成ISO失败: %s, %v", stderr, err)
		}
	}
	return nil
}

// 创建网桥
func createBrAndnet(vm variable.Vm) error {
	netLogger := logger.WithField("vm", vm.Hostname).WithField("operation", "network")

	//生成宿主机网卡配置
	for _, value := range vm.Ip {
		br := "/etc/sysconfig/network-scripts/ifcfg-br" + value.Vlan
		bond := "/etc/sysconfig/network-scripts/ifcfg-" + value.Net + "." + value.Vlan

		err := LocalIsFileOrDirExists(br)
		if err != nil {
			cmd_br := "sudo /usr/sbin/brctl addbr br" + value.Vlan
			cmd_br_up := "sudo /usr/sbin/ip link set br" + value.Vlan + " up"
			cmd_bond := "sudo /usr/sbin/vconfig add " + value.Net + " " + value.Vlan
			cmd_bond_up := "sudo /usr/sbin/ip link set " + value.Net + "." + value.Vlan + " up"
			cmd_add_br_bond := "sudo /usr/sbin/brctl addif br" + value.Vlan + " " + value.Net + "." + value.Vlan
			commands := []string{cmd_br, cmd_br_up, cmd_bond, cmd_bond_up, cmd_add_br_bond}
			for _, cmd := range commands {
				_, stderr, err := ExecCmdLocally(cmd)
				if err != nil {
					netLogger.WithError(err).WithField("stderr", stderr).Error("网络配置命令执行失败")
				}
			}
			_, err := LocalTemplateNetCreate("net", variable.Pm_br_net_tem, value, br)
			if err != nil {
				netLogger.WithError(err).WithField("file", br).Error("创建网桥配置文件失败")
				return err
			}
		} else {
			netLogger.WithField("file", br).Debug("网桥配置文件已存在")
		}

		err = LocalIsFileOrDirExists(bond)
		if err != nil {
			_, err := LocalTemplateNetCreate("net", variable.Pm_bond_net_tem, value, bond)
			if err != nil {
				netLogger.WithError(err).WithField("file", bond).Error("创建网卡配置文件失败")
				return err
			}
		} else {
			netLogger.WithField("file", bond).Debug("网卡配置文件已存在")
		}
	}
	return nil
}

// 系统盘扩容
func sysdiskExtend(host string, dstsize int, dstfile string) (string, error) {
	diskLogger := logger.WithFields(logrus.Fields{
		"host": host,
		"disk": dstfile,
		"size": dstsize,
	})

	cmd := "sudo /usr/bin/qemu-img info " + dstfile + " |grep virtual|awk '{print $3}'"
	srcsize, stderr, err := ExecCmdLocally(cmd)
	if err != nil {
		diskLogger.WithError(err).WithField("stderr", stderr).Error("获取磁盘信息失败")
		return "", fmt.Errorf("获取磁盘信息失败: %s, %v", stderr, err)
	}

	src_size, err := strconv.Atoi(strings.TrimSuffix(RemoveNewLine(srcsize), "G"))
	if err != nil {
		diskLogger.WithError(err).Error("解析磁盘大小失败")
		return "", fmt.Errorf("解析磁盘大小失败: %v", err)
	}

	if dstsize <= src_size {
		msg := fmt.Sprintf("系统盘大小大于预期或相等，无需处理 当前大小：%dG, 目标大小: %dG", src_size, dstsize)
		diskLogger.Info(msg)
		return msg, nil
	} else {
		diffsize := dstsize - src_size
		cmd = "sudo /usr/bin/qemu-img resize " + dstfile + " +" + strconv.Itoa(diffsize) + "G"
		_, stderr, err := ExecCmdLocally(cmd)
		if err != nil {
			diskLogger.WithError(err).WithField("stderr", stderr).Error("扩容系统盘失败")
			return "", fmt.Errorf("扩容系统盘失败: %s, %v", stderr, err)
		}
		diskLogger.Info("系统盘扩容成功")
		return fmt.Sprintf("系统盘从%dG扩容到%dG成功", src_size, dstsize), nil
	}
}

func localCreateVM(host string, vm variable.Vm) (string, error) {
	vmLogger := logger.WithFields(logrus.Fields{
		"host": host,
		"vm":   vm.Hostname,
	})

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

	judge := "sudo /usr/bin/virsh list --all |grep -w " + vm.Hostname + " | wc -l"
	info, stderr, err := ExecCmdLocally(judge)
	if err != nil {
		vmLogger.WithError(err).WithField("stderr", stderr).Error("检查虚拟机是否存在失败")
		return "检查虚拟机是否存在失败", err
	}

	if RemoveNewLine(info) != "1" {
		vmLogger.WithField("mip", vm.Ip[0].Mip).Info("开始创建虚拟机")

		// 创建虚拟机目录
		if err := LocalIsDirExistsCreate(remote_vm_dir); err != nil {
			vmLogger.WithError(err).WithField("dir", remote_vm_dir).Error("创建虚拟机目录失败")
			return "创建虚拟机目录失败", err
		}

		// 创建初始化目录
		if err := LocalIsDirExistsCreate(remote_vm_deploy_init); err != nil {
			vmLogger.WithError(err).WithField("dir", remote_vm_deploy_init).Error("创建初始化目录失败")
			return "创建初始化目录失败", err
		}

		// 创建部署文件
		_, err := LocalTemplateCreateByFunc("info", variable.X86_tem, vm, remote_vm_deploy)
		if err != nil {
			vmLogger.WithError(err).WithField("file", remote_vm_deploy).Error("创建部署文件失败")
			return "创建部署文件失败", err
		}

		// 创建网络配置文件
		_, err = LocalTemplateCreate("info", variable.Net_tem, vm, remote_vm_net)
		if err != nil {
			vmLogger.WithError(err).WithField("file", remote_vm_net).Error("创建网络配置文件失败")
			return "创建网络配置文件失败", err
		}

		// 创建初始化脚本
		content, err := os.ReadFile("init/init.sh")
		if err != nil {
			vmLogger.WithError(err).Error("读取初始化脚本模板失败")
			return "读取初始化脚本模板失败", err
		}

		// 将内容转换为字符串并替换 hostname 的值
		newContent := strings.Replace(string(content), "Hostname", vm.Hostname, -1)

		// 创建网桥等配置
		vmLogger.Debug("配置网络")
		if err := createBrAndnet(vm); err != nil {
			vmLogger.WithError(err).Error("网络配置失败")
			return "网络配置失败", err
		}

		// 写入初始化脚本
		if err := LocalIsFileExistCreate(remote_vm_deploy_init_sh, string(newContent)); err != nil {
			vmLogger.WithError(err).WithField("file", remote_vm_deploy_init_sh).Error("创建初始化脚本失败")
			return "创建初始化脚本失败", err
		}

		// 生成ISO镜像
		if err := generateIso(remote_vm_deploy_iso_init_sh, remote_vm_deploy_init); err != nil {
			vmLogger.WithError(err).WithField("iso", remote_vm_deploy_iso_init_sh).Error("生成ISO镜像失败")
			return "生成ISO镜像失败", err
		}

		// 检查系统盘镜像
		err = LocalIsFileOrDirExists(variable.Remote_vm_cache_dir + Os)
		if err != nil {
			// 复制系统盘镜像到缓存目录
			cmd := fmt.Sprintf("sudo cp -a %s %s%s", Os, variable.Remote_vm_cache_dir, Os)
			_, stderr, err := ExecCmdLocally(cmd)
			if err != nil {
				vmLogger.WithError(err).WithField("stderr", stderr).Error("复制系统盘镜像失败")
				return "复制系统盘镜像失败", err
			}
			vmLogger.WithField("os", Os).Info("系统盘镜像复制完成")
		}

		// 创建系统盘
		remote_vm_sys_disk := remote_vm_dir + "/DISK.0"
		err = LocalIsFileOrDirExists(remote_vm_sys_disk)
		if err != nil {
			cmd := "sudo /usr/bin/cp -a " + variable.Remote_vm_cache_dir + Os + " " + remote_vm_sys_disk
			_, stderr, err := ExecCmdLocally(cmd)
			if err != nil {
				vmLogger.WithError(err).WithField("stderr", stderr).Error("创建系统盘失败")
				return "创建系统盘失败", err
			}

			// 扩容系统盘
			_, err = sysdiskExtend(host, vm.Os_disk, remote_vm_sys_disk)
			if err != nil {
				vmLogger.WithError(err).Error("系统盘扩容失败")
				return "系统盘扩容失败", err
			}
		} else {
			vmLogger.WithField("disk", remote_vm_sys_disk).Info("系统盘已存在")
		}

		// 创建数据盘
		remote_vm_data_disk := remote_vm_dir + "/DISK.2"
		if vm.Data_disk > 0 {
			err = LocalIsFileOrDirExists(remote_vm_data_disk)
			if err != nil {
				data_disk_size := strconv.Itoa(vm.Data_disk) + "G"
				cmd := "sudo /usr/bin/qemu-img create -f qcow2 " + remote_vm_data_disk + " " + data_disk_size
				_, stderr, err := ExecCmdLocally(cmd)
				if err != nil {
					vmLogger.WithError(err).WithField("stderr", stderr).Error("创建数据盘失败")
					return "创建数据盘失败", err
				}
				vmLogger.WithField("disk", remote_vm_data_disk).WithField("size", data_disk_size).Info("数据盘创建成功")
			} else {
				vmLogger.WithField("disk", remote_vm_data_disk).Info("数据盘已存在")
			}
		} else {
			vmLogger.Debug("不需要创建数据盘")
		}

		// 启动虚拟机
		msg, err := defineAndStart(host, remote_vm_dir, remote_vm_deploy, vm)
		if err != nil {
			vmLogger.WithError(err).Error("定义和启动虚拟机失败")
			return "定义和启动虚拟机失败", err
		}
		return msg, nil
	} else {
		vmLogger.WithField("mip", vm.Ip[0].Mip).Warn("虚拟机已存在，跳过创建")
		return "虚拟机已存在", fmt.Errorf("虚拟机已存在")
	}
}

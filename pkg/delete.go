package utils

import (
	"fmt"
	"net"
	"strings"
	"vm/logger"
	"vm/variable"

	"golang.org/x/crypto/ssh"
)

// 指定host删除
func VmSingleDelete(pms map[string][]variable.Vm, delFlags *variable.Flags) error {
	info, err := TransferToIPList(delFlags.Hosts)
	if err != nil {
		logger.Log.Panic(err)
	}
	normal, abor := ValidateIPStr(info)
	if len(abor) != 0 {
		logger.Log.Panicf("IP: %s 输入异常", abor)
	} else {
		logger.Log.Debugf("%s: 校验通过", normal)
	}
	hosts := strings.Split(info, ",")
	logger.Log.Info(fmt.Sprintf("本次删除共 %d 台虚拟化宿主机,主机ip: %s", len(pms), hosts))
	for _, host := range hosts {
		if _, ok := pms[host]; ok {
			vms := pms[host]
			//创建ssh连接
			ssh_client, msg, err := GetSSHConect(net.ParseIP(host), delFlags.User, delFlags.Port, delFlags.Password, delFlags.Sf)
			if err != nil {
				logger.Log.Errorf(msg)
				variable.Info.Failed = append(variable.Info.Failed, msg)
				continue
			}
			defer func() {
				ssh_client.Close()
			}()
			for _, vm := range vms {
				if vm.Hostname != "" {
					//虚机数据目录
					remote_vm_dir := "/apps/vmimages/" + vm.Hostname
					//清除逻辑
					logger.Log.Infof("宿主机IP: %s 虚拟机： %s 管理网ip: %s 开始 删除！！!", host, vm.Hostname, vm.Ip[0].Mip)
					msg, err := DeleteAndDis(ssh_client, host, remote_vm_dir, vm)
					if err != nil {
						logger.Log.Warnf(msg)
						variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,删除：%s 失败，原因:%s \n", host, vm.Hostname, msg))
					} else {
						variable.Info.Sucess = append(variable.Info.Sucess, msg+"\n")
					}
				}
			}
			logger.Log.Info(variable.Info)
			WriteInfoallToFile(variable.Info, "./log/Delete"+GetTimestamp()+".txt")
			logger.Log.Info("完成 ")
		} else {
			logger.Log.Warnf("物理机： %s,不在parameter.xlsx清单中的宿主机中,无法删除, ", host)
		}
	}
	return nil
}

// 循环创建虚拟机或删除
func VmAllDelete(pms map[string][]variable.Vm, delFlags *variable.Flags) error {
	var ips []string
	for ipn := range pms {
		ips = append(ips, ipn)
	}
	logger.Log.Info(fmt.Sprintf("本次删除共 %d 台虚拟化宿主机,主机ip: %s", len(pms), ips))
	for host, vms := range pms {
		//创建ssh连接
		ssh_client, msg, err := GetSSHConect(net.ParseIP(host), delFlags.User, delFlags.Port, delFlags.Password, delFlags.Sf)
		if err != nil {
			logger.Log.Errorf(msg)
			variable.Info.Failed = append(variable.Info.Failed, msg)
			continue
		}
		defer func() {
			ssh_client.Close()
		}()
		IsDirExistCreate(ssh_client, variable.Remote_vm_cache_dir)

		for _, vm := range vms {
			if vm.Hostname != "" {
				//虚机数据目录
				remote_vm_dir := "/apps/vmimages/" + vm.Hostname
				//清除逻辑
				logger.Log.Infof("宿主机IP: %s 虚拟机： %s 管理网ip: %s 开始删除！！!", host, vm.Hostname, vm.Ip[0].Mip)
				msg, err := DeleteAndDis(ssh_client, host, remote_vm_dir, vm)
				if err != nil {
					logger.Log.Warnf(msg)
					variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,删除：%s 失败，原因:%s \n", host, vm.Hostname, msg))
				} else {
					variable.Info.Sucess = append(variable.Info.Sucess, msg+"\n")
				}
			}

		}
		logger.Log.Info(variable.Info)
		WriteInfoallToFile(variable.Info, "./log/AllDelete-"+GetTimestamp()+".txt")
		logger.Log.Info("完成 ")
	}
	return nil
}

// 虚机删除
func DeleteAndDis(sshClient *ssh.Client, host string, path string, vm variable.Vm) (string, error) {
	cmd := fmt.Sprintf("sudo /usr/bin/virsh list --all  |grep -w   %s  | wc -l", vm.Hostname)
	info, _, _ := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
	err := IsFileOrDirExist(sshClient, path)
	if err != nil {
		return fmt.Sprintf("虚拟机目录：%s, 不存在，无法清除", path), err
	} else {
		if RemoveNewLine(info) == "1" {
			//获取当前系统架构
			os_cmd := "sudo uname  -m"
			os, _, _ := ExecCmdBySSH(sshClient, net.IP(host), os_cmd)
			dis_auto_start := fmt.Sprintf("sudo /usr/bin/virsh autostart --disable %s", vm.Hostname)
			destroy := fmt.Sprintf("sudo /usr/bin/virsh destroy %s", vm.Hostname)
			x86_un_define := fmt.Sprintf("sudo /usr/bin/virsh undefine %s", vm.Hostname)
			arm_un_define := fmt.Sprintf("sudo /usr/bin/virsh undefine  %s  --nvram", vm.Hostname)
			x86_commands := []string{dis_auto_start, destroy, x86_un_define}
			arm_commands := []string{dis_auto_start, destroy, arm_un_define}
			switch RemoveNewLine(os) {
			case "x86_64":
				for _, cmd := range x86_commands {
					_, msg, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
					if err != nil {
						logger.Log.Error(msg)
					}
				}
			case "aarch64":
				for _, cmd := range arm_commands {
					_, msg, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
					if err != nil {
						logger.Log.Error(msg)
					}
				}
			default:
				return "不支持的系统架构", err
			}
			// rm_vm := "sudo /usr/bin/rm -rf " + path
			IsDirExistCreate(sshClient, variable.Remote_vm_backup_dir)
			rm_vm := fmt.Sprintf("sudo /usr/bin/mv %s %s%s-%s", path, variable.Remote_vm_backup_dir, vm.Hostname, GetTimestamp())
			// rm_vm := "sudo /usr/bin/mv " + path + " " + variable.Remote_vm_backup_dir + vm.Hostname + "-" + GetTimestamp()
			ExecCmdBySSH(sshClient, net.ParseIP(host), rm_vm)
			// logger.Log.Infof("宿主机IP: %s 虚拟机： %s 管理网ip: %s 删除完成", host, vm.Hostname, vm.Ip[0].Mip)
			return fmt.Sprintf("宿主机IP: %s 虚拟机： %s 管理网ip: %s 删除完成", host, vm.Hostname, vm.Ip[0].Mip), nil
		} else if RemoveNewLine(info) != "1" {
			IsDirExistCreate(sshClient, variable.Remote_vm_backup_dir)
			// rm_vm := "sudo /usr/bin/rm -rf " + path
			rm_vm := fmt.Sprintf("sudo /usr/bin/mv %s %s%s-%s", path, variable.Remote_vm_backup_dir, vm.Hostname, GetTimestamp())
			ExecCmdBySSH(sshClient, net.ParseIP(host), rm_vm)
			// logger.Log.Warnf("虚拟机：%s 不存在，目录：%s 存在，并且已经清理 ", vm.Hostname, path)
			return fmt.Sprintf("虚拟机：%s 不存在，目录：%s 存在，并且已经清理\n", vm.Hostname, path), err
		}
	}
	return "", nil
}

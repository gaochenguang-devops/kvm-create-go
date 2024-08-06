package utils

import (
	"net"
	"strings"
	"vm/logger"
	"vm/variable"

	"golang.org/x/crypto/ssh"
)

// 指定host删除
func VmSingleDelete(pms map[string][]variable.Vm, delFlags *variable.Flags) {
	info, err := TransferToIPList(delFlags.Hosts)
	if err != nil {
		logger.Log.Panic(err)
	}
	normal, abor := ValidateIPStr(info)
	if len(abor) != 0 {
		logger.Log.Panic("IP: ", abor, "输入异常")
	} else {
		logger.Log.Debug(normal, "校验通过")
	}
	hosts := strings.Split(info, ",")
	for _, host := range hosts {
		if _, ok := pms[host]; ok {
			vms := pms[host]
			//创建ssh连接
			ssh_client := GetSSHConect(net.ParseIP(host), delFlags.User, delFlags.Port, delFlags.Password)
			defer func() {
				ssh_client.Close()
			}()
			for _, vm := range vms {
				if vm.Hostname != "" {
					//虚机数据目录
					remote_vm_dir := "/apps/vmimages/" + vm.Hostname
					//虚机yaml文件
					remote_vm_deploy := remote_vm_dir + "/" + "deployment.yaml"
					//清除逻辑
					logger.Log.Info("-----------宿主机IP：", host, " 虚拟机：", vm.Hostname, " 开始删除---------------")
					DeleteAndDis(ssh_client, host, remote_vm_dir, remote_vm_deploy, vm)
				}
			}
		} else {
			logger.Log.Warn("宿主机IP： ", host, " 不在parameter.xlsx清单中的宿主机中，无法删除")
		}
	}

}

// 循环创建虚拟机或删除
func VmAllDelete(pms map[string][]variable.Vm, delFlags *variable.Flags) {
	for host, vms := range pms {
		//创建ssh连接
		ssh_client := GetSSHConect(net.ParseIP(host), delFlags.User, delFlags.Port, delFlags.Password)
		defer func() {
			ssh_client.Close()
		}()
		IsDirExistCreate(ssh_client, variable.Remote_vm_cache_dir)

		for _, vm := range vms {
			if vm.Hostname != "" {
				//虚机数据目录
				remote_vm_dir := "/apps/vmimages/" + vm.Hostname
				//虚机yaml文件
				remote_vm_deploy := remote_vm_dir + "/" + "deployment.yaml"
				//清除逻辑
				logger.Log.Info("-----------宿主机IP: ", host, " 虚拟机：", vm.Hostname, " 管理网IP：", vm.Ip[0].Mip, " 开始删除---------------")
				DeleteAndDis(ssh_client, host, remote_vm_dir, remote_vm_deploy, vm)
			}

		}

	}
}
func DeleteAndDis(sshClient *ssh.Client, host string, path string, depath string, vm variable.Vm) error {
	cmd := "sudo /usr/bin/virsh list --all  |grep -w " + vm.Hostname + " | wc -l"
	info, _, _ := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
	err := IsFileOrDirExist(sshClient, path)
	if err != nil {
		logger.Log.Warn("-----------虚拟机目录：" + path + ":  不存在，无法清除---------")
		return err
	} else {
		if RemoveNewLine(info) == "1" {
			//获取当前系统架构
			os_cmd := "sudo uname  -m"
			os, _, _ := ExecCmdBySSH(sshClient, net.IP(host), os_cmd)
			dis_auto_start := "sudo /usr/bin/virsh autostart --disable " + vm.Hostname
			destroy := "sudo /usr/bin/virsh destroy " + vm.Hostname
			x86_un_define := "sudo /usr/bin/virsh undefine " + vm.Hostname
			arm_un_define := "sudo /usr/bin/virsh undefine " + vm.Hostname + " --nvram"
			x86_commands := []string{dis_auto_start, destroy, x86_un_define}
			arm_commands := []string{dis_auto_start, destroy, arm_un_define}
			switch RemoveNewLine(os) {
			case "x86_64":
				for _, cmd := range x86_commands {
					_, _, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
					if err != nil {
						logger.Log.Error(err)
					}
				}
			case "aarch64":
				for _, cmd := range arm_commands {
					_, _, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
					if err != nil {
						logger.Log.Error(err)
					}
				}
			default:
				logger.Log.Error("Unsupported system architecture")
			}
			// rm_vm := "sudo /usr/bin/rm -rf " + path
			IsDirExistCreate(sshClient, variable.Remote_vm_backup_dir)
			rm_vm := "sudo /usr/bin/mv " + path + " " + variable.Remote_vm_backup_dir + vm.Hostname + "-" + GetTimestamp()
			ExecCmdBySSH(sshClient, net.ParseIP(host), rm_vm)

			logger.Log.Info("-----------宿主机IP: ", host, " 虚拟机：", vm.Hostname, " 管理网IP: ", vm.Ip[0].Mip, " 清理完成---------------")
		} else if RemoveNewLine(info) != "1" {
			// rm_vm := "sudo /usr/bin/rm -rf " + path
			rm_vm := "sudo /usr/bin/mv " + path + " " + variable.Remote_vm_backup_dir + vm.Hostname + "-" + GetTimestamp()
			ExecCmdBySSH(sshClient, net.ParseIP(host), rm_vm)
			logger.Log.Warn("-----------虚拟机："+vm.Hostname+": 不存在，目录", path, " 存在，已清理----")
		}
	}
	return nil
}

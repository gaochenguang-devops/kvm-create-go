package utils

import (
	"net"
	"vm/logger"

	"golang.org/x/crypto/ssh"
)

// 循环创建虚拟机或删除
func VmAllDelete(pms map[string][]Vm, user string, password string, port int) {
	for host, vms := range pms {
		//创建ssh连接
		ssh_client := GetSSHConect(net.ParseIP(host), user, port, password)
		defer ssh_client.Close()

		//每台pm都创建/apps/vmimages/.cache目录
		remote_vm_cache_dir := "/apps/vmimages/.cache/"
		IsDirExistCreate(ssh_client, remote_vm_cache_dir)

		for _, vm := range vms {
			if vm.Hostname != "" {
				//虚机数据目录
				remote_vm_dir := "/apps/vmimages/" + vm.Hostname
				//虚机yaml文件
				remote_vm_deploy := remote_vm_dir + "/" + "deployment.yaml"
				//清除逻辑
				logger.Log.Info("-----------物理机：", host, " 虚拟机：", vm.Hostname, " 开始删除---------------")
				DeleteAndDis(ssh_client, net.IP(host), remote_vm_dir, remote_vm_deploy, vm.Hostname)
			}

		}

	}
}
func DeleteAndDis(sshClient *ssh.Client, host net.IP, path string, depath string, vm string) error {
	cmd := "/usr/bin/virsh list --all  |grep -w " + vm + " | wc -l"
	info, _, _ := ExecCmdBySSH(sshClient, host, cmd)
	err := IsFileOrDirExist(sshClient, path)
	if err != nil {
		logger.Log.Warn("-----------虚拟机目录：" + path + ":  不存在，无法清除---------")
		return err
	}
	if RemoveNewLine(info) == "1" && err == nil {
		dis_auto_start := "/usr/bin/virsh autostart --disable " + vm
		destroy := "/usr/bin/virsh destroy " + vm
		un_define := "/usr/bin/virsh undefine " + vm
		commands := []string{dis_auto_start, destroy, un_define}
		for _, cmd := range commands {
			_, _, err := ExecCmdBySSH(sshClient, host, cmd)
			if err != nil {
				logger.Log.Error(err)
			}
		}
		rm_vm := "/usr/bin/rm -rf " + path
		ExecCmdBySSH(sshClient, host, rm_vm)

		logger.Log.Info("-----------虚拟机：" + vm + ":  清理完成---------")
	} else if RemoveNewLine(info) != "1" && err == nil {
		rm_vm := "/usr/bin/rm -rf " + path
		ExecCmdBySSH(sshClient, host, rm_vm)
		logger.Log.Warn("-----------虚拟机："+vm+": 不存在，目录", path, " 存在，已清理----")
	} else {
		logger.Log.Warn("-----------虚拟机：" + vm + ":  不存在，无法清除---------")
	}

	return nil
}

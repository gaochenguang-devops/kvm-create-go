package utils

import (
	"fmt"
	"vm/logger"
	"vm/variable"
)

func LocalDelete(pms map[string][]variable.Vm, localDeleteFlags *variable.LocalFlags) {
	if isValidIP(localDeleteFlags.Ip) {
		if _, ok := pms[localDeleteFlags.Ip]; ok {
			vms := pms[localDeleteFlags.Ip]

			for _, vm := range vms {
				if vm.Hostname != "" {
					//虚机数据目录
					remote_vm_dir := "/apps/vmimages/" + vm.Hostname
					// //虚机yaml文件
					// remote_vm_deploy := remote_vm_dir + "/" + "deployment.yaml"
					//清除逻辑
					logger.Log.Infof("宿主机IP: %s 虚拟机： %s 管理网ip: %s 开始 删除！！!", localDeleteFlags.Ip, vm.Hostname, vm.Ip[0].Mip)
					deleteAndDis(localDeleteFlags.Ip, remote_vm_dir, vm)
				}
			}
		} else {
			logger.Log.Warnf("物理机： %s,不在parameter.xlsx清单中的宿主机中,无法删除, ", localDeleteFlags)
		}

	} else {
		logger.Log.Errorf("IP %s 不合法", localDeleteFlags.Ip)
	}

}

// 虚机删除
func deleteAndDis(host string, path string, vm variable.Vm) error {
	cmd := fmt.Sprintf("sudo /usr/bin/virsh list --all  |grep -w   %s  | wc -l", vm.Hostname)
	info, _, err := ExecCmdLocally(cmd)
	if err != nil {
		logger.Log.Panic(err)
	}
	err = LocalIsFileOrDirExists(path)
	if err != nil {
		logger.Log.Warnf("虚拟机目录：%s, 不存在，无法清除", path)
		return err
	} else {
		if RemoveNewLine(info) == "1" {
			//获取当前系统架构
			os_cmd := "sudo uname  -m"
			os, _, _ := ExecCmdLocally(os_cmd)
			dis_auto_start := fmt.Sprintf("sudo /usr/bin/virsh autostart --disable %s", vm.Hostname)
			destroy := fmt.Sprintf("sudo /usr/bin/virsh destroy %s", vm.Hostname)
			x86_un_define := fmt.Sprintf("sudo /usr/bin/virsh undefine %s", vm.Hostname)
			arm_un_define := fmt.Sprintf("sudo /usr/bin/virsh undefine  %s  --nvram", vm.Hostname)
			x86_commands := []string{dis_auto_start, destroy, x86_un_define}
			arm_commands := []string{dis_auto_start, destroy, arm_un_define}
			switch RemoveNewLine(os) {
			case "x86_64":
				for _, cmd := range x86_commands {
					_, _, err := ExecCmdLocally(cmd)
					if err != nil {
						logger.Log.Error(err)
					}
				}
			case "aarch64":
				for _, cmd := range arm_commands {
					_, _, err := ExecCmdLocally(cmd)
					if err != nil {
						logger.Log.Error(err)
					}
				}
			default:
				logger.Log.Error("Unsupported system architecture")
			}
			// rm_vm := "sudo /usr/bin/rm -rf " + path
			LocalIsDirExistsCreate(variable.Remote_vm_backup_dir)
			rm_vm := fmt.Sprintf("sudo /usr/bin/mv %s %s%s-%s", path, variable.Remote_vm_backup_dir, vm.Hostname, GetTimestamp())
			// rm_vm := "sudo /usr/bin/mv " + path + " " + variable.Remote_vm_backup_dir + vm.Hostname + "-" + GetTimestamp()
			ExecCmdLocally(rm_vm)
			logger.Log.Infof("宿主机IP: %s 虚拟机： %s 管理网ip: %s 删除完成", host, vm.Hostname, vm.Ip[0].Mip)
		} else if RemoveNewLine(info) != "1" {
			LocalIsDirExistsCreate(variable.Remote_vm_backup_dir)
			// rm_vm := "sudo /usr/bin/rm -rf " + path
			rm_vm := fmt.Sprintf("sudo /usr/bin/mv %s %s%s-%s", path, variable.Remote_vm_backup_dir, vm.Hostname, GetTimestamp())
			ExecCmdLocally(rm_vm)
			logger.Log.Warnf("虚拟机：%s 不存在，目录：%s 存在，并且已经清理 ", vm.Hostname, path)
		}
	}
	return nil
}

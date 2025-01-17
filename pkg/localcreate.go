package utils

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"vm/logger"
	"vm/variable"
)

func LocalCreate(pms map[string][]variable.Vm, localcreateFlags *variable.LocalFlags) {
	if isValidIP(localcreateFlags.Ip) {
		vms := pms[localcreateFlags.Ip]
		for _, vm := range vms {
			create(localcreateFlags.Ip, vm)
		}

	} else {
		logger.Log.Errorf("IP %s 不合法", localcreateFlags.Ip)
	}

}

// 虚机启动
func defineAndStart(host string, path string, depath string, vm variable.Vm) (string, error) {
	chown_qemu := fmt.Sprintf("sudo chown qemu.qemu -R %s", path)
	define := fmt.Sprintf("sudo /usr/bin/virsh define %s", depath)
	start := fmt.Sprintf("sudo /usr/bin/virsh start %s", vm.Hostname)
	auto_start := fmt.Sprintf("sudo /usr/bin/virsh autostart %s", vm.Hostname)

	commands := []string{chown_qemu, define, start, auto_start}
	for _, cmd := range commands {
		_, _, err := ExecCmdLocally(cmd)
		if err != nil {
			return "", err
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
		_, _, err := ExecCmdLocally(cmd)
		if err != nil {
			return err
		}
	}
	return nil
}

// 创建网桥
func createBrAndnet(vm variable.Vm) {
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
				cmd, stderr, err := ExecCmdLocally(cmd)
				if err != nil {
					logger.Log.Error(cmd + stderr)
				}
			}
			LocalTemplateNetCreate("net", variable.Pm_br_net_tem, value, br)
		} else {
			logger.Log.Infof("%s: 已存在", br)
		}
		err = LocalIsFileOrDirExists(bond)
		if err != nil {
			LocalTemplateNetCreate("net", variable.Pm_bond_net_tem, value, bond)
		} else {
			logger.Log.Infof("%s: 已存在", bond)
		}

	}
}

// 系统盘扩容
func sysdiskExtend(host net.IP, dstsize int, dstfile string) (string, error) {
	cmd := "sudo /usr/bin/qemu-img  info " + dstfile + " |grep virtual|awk '{print $3}'"
	srcsize, _, err := ExecCmdLocally(cmd)
	if err != nil {
		return "", err
	}
	src_size, _ := strconv.Atoi(strings.TrimSuffix(RemoveNewLine(srcsize), "G"))
	if err != nil {
		return "", err
	}
	if dstsize <= src_size {
		msg := fmt.Sprintf("%s 系统盘大小大于预期或相等，无需处理 大小：%d", host.String(), dstsize)
		return msg, nil
	} else if dstsize > src_size {
		diffsize := dstsize - src_size
		cmd = "sudo /usr/bin/qemu-img  resize " + dstfile + " +" + strconv.Itoa(diffsize) + "G"
		_, _, err := ExecCmdLocally(cmd)
		if err != nil {
			return "", err
		}

	}
	return "", err
}

func create(host string, vm variable.Vm) {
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
	info, _, err := ExecCmdLocally(judge)
	if err != nil {
		logger.Log.Panic(err)
	}
	if RemoveNewLine(info) != "1" {
		logger.Log.Infof("宿主机IP: %s 虚拟机： %s 管理网ip: %s 开始创建", host, vm.Hostname, vm.Ip[0].Mip)
		//都创建/apps/vmimages/.cache目录
		LocalIsDirExistsCreate(variable.Remote_vm_cache_dir)
		//创建逻辑
		logger.Log.Debugf("虚拟机： %s 目录：%s 开始创建", vm.Hostname, remote_vm_dir)
		LocalIsDirExistsCreate(remote_vm_dir)
		LocalIsDirExistsCreate(remote_vm_deploy_init)
		LocalTemplateCreateByFunc("info", variable.X86_tem, vm, remote_vm_deploy)
		LocalTemplateCreate("info", variable.Net_tem, vm, remote_vm_net)
		// 创建初始化脚本
		content, err := os.ReadFile("init/init.sh")
		if err != nil {
			logger.Log.Error(err)
			return
		}
		// 将内容转换为字符串并替换 hostname 的值
		newContent := strings.Replace(string(content), "Hostname", vm.Hostname, -1)
		//创建网桥等配置
		logger.Log.Debugf("虚拟机： %s 网络开始创建", vm.Hostname)
		createBrAndnet(vm)
		LocalIsFileExistCreate(remote_vm_deploy_init_sh, string(newContent))
		//将初始化脚本以及虚机ip信息写入iso
		generateIso(remote_vm_deploy_iso_init_sh, remote_vm_deploy_init)

		//传输系统盘
		err = LocalIsFileOrDirExists(variable.Remote_vm_cache_dir + Os)
		if err != nil {
			// cmd := "sudo cp -a " + Os + " "+variable.Remote_vm_cache_dir + Os""
			cmd := fmt.Sprintf("sudo cp -a %s %s%s", Os, variable.Remote_vm_cache_dir, Os)
			_, _, err := ExecCmdLocally(cmd)
			if err != nil {
				logger.Log.Error(err)
			}
		}
		remote_vm_sys_disk := remote_vm_dir + "/DISK.0"
		err = LocalIsFileOrDirExists(remote_vm_sys_disk)
		if err != nil {
			cmd := "sudo /usr/bin/cp -a " + variable.Remote_vm_cache_dir + Os + " " + remote_vm_sys_disk
			_, _, err := ExecCmdLocally(cmd)
			if err != nil {
				logger.Log.Error(err)
			}
			sysdiskExtend(net.IP(host), vm.Os_disk, remote_vm_sys_disk)
		} else {
			logger.Log.Infof("系统盘：%s 已存在", remote_vm_sys_disk)
		}
		//创建数据盘
		remote_vm_data_disk := remote_vm_dir + "/DISK.2"
		data_disk_size := strconv.Itoa(vm.Data_disk) + "G"
		if vm.Data_disk > 0 {
			err = LocalIsFileOrDirExists(remote_vm_data_disk)
			if err != nil {
				cmd := "sudo /usr/bin/qemu-img create -f qcow2 " + remote_vm_data_disk + " " + data_disk_size
				_, _, err := ExecCmdLocally(cmd)
				if err != nil {
					logger.Log.Error(err)
				}
			} else {
				logger.Log.Infof("%s: 已存在", remote_vm_sys_disk)
			}
		} else {
			logger.Log.Debugf("%s: 无需数据盘", vm.Hostname)
		}
		//启动
		msg, err := defineAndStart(host, remote_vm_dir, remote_vm_deploy, vm)
		if err != nil {
			logger.Log.Panic(err)
		}
		logger.Log.Info(msg)
	} else {
		logger.Log.Warnf("宿主机IP: %s 虚拟机： %s 管理网ip: %s 已存在，无法创建", host, vm.Hostname, vm.Ip[0].Mip)
	}
}

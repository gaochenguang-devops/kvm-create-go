package utils

import (
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"vm/logger"
	"vm/variable"

	"golang.org/x/crypto/ssh"
)

// 指定host创建
func VmSingleCreate(pms map[string][]variable.Vm, runFlags *variable.RunFlags) error {
	info, err := TransferToIPList(runFlags.Hosts)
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
			ssh_client := GetSSHConect(net.ParseIP(host), runFlags.User, runFlags.Port, runFlags.Password)
			defer func() {
				logger.Log.Info("主机：", host, " 连接关闭")
				ssh_client.Close()
			}()
			for _, vm := range vms {
				singleCreate(vm, ssh_client, host)
			}
		} else {
			logger.Log.Warn("物理机： ", host, " 不在parameter.xlsx清单中的宿主机中，无法创建")
		}
	}

	return nil
}

// 循环创建虚拟机或删除
func VmAllCreate(pms map[string][]variable.Vm, runFlags *variable.RunFlags) {

	for host, vms := range pms {
		//创建ssh连接
		ssh_client := GetSSHConect(net.ParseIP(host), runFlags.User, runFlags.Port, runFlags.Password)
		defer func() {
			logger.Log.Info("主机：", host, " 连接关闭")
			ssh_client.Close()
		}()
		//每台pm都创建/apps/vmimages/.cache目录
		IsDirExistCreate(ssh_client, variable.Remote_vm_cache_dir)
		// for _, vm := range vms {

		// 	//系统文件名
		// 	Os := OsMap[vm.Os]
		// 	//虚机数据目录
		// 	remote_vm_dir := "/apps/vmimages/" + vm.Hostname
		// 	remote_vm_deploy_init := remote_vm_dir + "/" + "init/"
		// 	//虚机yaml文件
		// 	remote_vm_deploy := remote_vm_dir + "/" + "deployment.yaml"
		// 	remote_vm_net := remote_vm_deploy_init + "/" + "context.txt"
		// 	remote_vm_deploy_init_sh := remote_vm_deploy_init + "init.sh"
		// 	remote_vm_deploy_iso_init_sh := remote_vm_dir + "/init.iso"

		// 	judge := "/usr/bin/virsh list --all |grep -w " + vm.Hostname + " | wc -l"
		// 	info, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), judge)
		// 	if RemoveNewLine(info) != "1" {
		// 		logger.Log.Info("-----------物理机：", host, " 虚拟机：", vm.Hostname, "开始创建---------------")
		// 		//创建逻辑

		// 		IsDirExistCreate(ssh_client, remote_vm_dir)
		// 		IsDirExistCreate(ssh_client, remote_vm_deploy_init)
		// 		//TemplateCreate(ssh_client, "info", X86_tem, vm, remote_vm_deploy)
		// 		TemplateCreateByFunc(ssh_client, "info", X86_tem, vm, remote_vm_deploy)
		// 		TemplateCreate(ssh_client, "info", Net_tem, vm, remote_vm_net)

		// 		// 创建初始化脚本
		// 		content, err := os.ReadFile("files/init.sh")
		// 		if err != nil {
		// 			logger.Log.Error(err)
		// 			return
		// 		}
		// 		// 将内容转换为字符串并替换 hostname 的值
		// 		newContent := strings.Replace(string(content), "Hostname", vm.Hostname, 1)
		// 		//创建网桥等配置
		// 		CreateBrAndnet(ssh_client, net.IP(host), vm)
		// 		IsFileExistCreate(ssh_client, remote_vm_deploy_init_sh, string(newContent))
		// 		//将初始化脚本以及虚机ip信息写入iso
		// 		GenerateIso(ssh_client, net.ParseIP(host), remote_vm_deploy_iso_init_sh, remote_vm_deploy_init)

		// 		//传输系统盘
		// 		err = IsFileOrDirExist(ssh_client, remote_vm_cache_dir+Os)
		// 		if err != nil {
		// 			logger.Log.Info("虚拟机镜像传输中，较慢，请耐心等待···")
		// 			err = Copy(ssh_client, net.ParseIP(host), Os, remote_vm_cache_dir+Os)
		// 			if err != nil {
		// 				log.Panic(err)
		// 			}
		// 		}
		// 		remote_vm_sys_disk := remote_vm_dir + "/sys_disk"
		// 		err = IsFileOrDirExist(ssh_client, remote_vm_sys_disk)
		// 		if err != nil {
		// 			cmd := "/usr/bin/cp -a " + remote_vm_cache_dir + Os + " " + remote_vm_sys_disk
		// 			_, _, _ = ExecCmdBySSH(ssh_client, net.ParseIP(host), cmd)
		// 			SysdiskExtend(ssh_client, net.IP(host), vm.Os_disk, remote_vm_sys_disk)
		// 		} else {
		// 			logger.Log.Info(remote_vm_sys_disk, "已存在")
		// 		}

		// 		//创建数据盘
		// 		remote_vm_data_disk := remote_vm_dir + "/data_disk"
		// 		data_disk_size := strconv.Itoa(vm.Data_disk) + "G"
		// 		if vm.Data_disk > 0 {
		// 			err = IsFileOrDirExist(ssh_client, remote_vm_data_disk)
		// 			if err != nil {
		// 				cmd := "/usr/bin/qemu-img create -f qcow2 " + remote_vm_data_disk + " " + data_disk_size
		// 				_, _, _ = ExecCmdBySSH(ssh_client, net.ParseIP(host), cmd)
		// 			} else {
		// 				logger.Log.Info(remote_vm_data_disk, "已存在")
		// 			}

		// 		} else {
		// 			logger.Log.Debug("无数据盘")
		// 		}

		// 		DefineAndStart(ssh_client, net.IP(host), remote_vm_dir, remote_vm_deploy, vm.Hostname)
		// 	} else {
		// 		logger.Log.Info("----------虚拟机：" + vm.Hostname + ":  已存在，无法创建---------")
		// 	}
		// }
		for _, vm := range vms {
			singleCreate(vm, ssh_client, host)
		}
	}

}

// 虚机启动
func DefineAndStart(sshClient *ssh.Client, host string, path string, depath string, vm variable.Vm) error {
	chown_qemu := "sudo chown qemu.qemu -R " + path
	define := "sudo /usr/bin/virsh define " + depath
	start := "sudo /usr/bin/virsh start " + vm.Hostname
	auto_start := "sudo /usr/bin/virsh autostart " + vm.Hostname
	commands := []string{chown_qemu, define, start, auto_start}
	for _, cmd := range commands {
		_, _, err := ExecCmdBySSH(sshClient, net.ParseIP(host), cmd)
		if err != nil {
			logger.Log.Panic(err)
		}

	}
	logger.Log.Info("-----------宿主机IP: ", host, " 虚拟机：", vm.Hostname, " 管理网IP：", vm.Ip[0].Mip, " 创建完成---------------")
	return nil
}

// 初始化iso文件
func GenerateIso(sshclient *ssh.Client, host net.IP, dst string, src string) error {
	err := IsFileOrDirExist(sshclient, dst)
	if err != nil {
		cmd := "sudo /usr/bin/genisoimage -J -R -o  " + dst + "  " + src
		// cmd, _ := fmt.Printf("/usr/bin/genisoimage -J -R -o %s %s", dst, src)
		_, _, err := ExecCmdBySSH(sshclient, host, cmd)
		return err
	}
	return nil
}

// 创建网桥
func CreateBrAndnet(sshclient *ssh.Client, host net.IP, vm variable.Vm) {
	//生成宿主机网卡配置
	for _, value := range vm.Ip {

		// cmd_bond := "/usr/sbin/vconfig add " + value.Net + value.Vlan
		// cmd_bond_up := "/usr/sbin/ip link set " + value.Net + " up"
		// cmd_addbr_bond := "/usr/sbin/brctl addif br" + value.Vlan + value.Net + value.Vlan
		br := "/etc/sysconfig/network-scripts/ifcfg-br" + value.Vlan
		bond := "/etc/sysconfig/network-scripts/ifcfg-" + value.Net + "." + value.Vlan

		err := IsFileOrDirExist(sshclient, br)
		if err != nil {
			cmd_br := "sudo /usr/sbin/brctl addbr br" + value.Vlan
			cmd_br_up := "sudo /usr/sbin/ip link set br" + value.Vlan + " up"
			cmd_bond := "sudo /usr/sbin/vconfig add " + value.Net + "." + value.Vlan
			cmd_bond_up := "sudo /usr/sbin/ip link set " + value.Net + "." + value.Vlan + " up"
			cmd_add_br_bond := "sudo /usr/sbin/brctl addif br" + value.Vlan + " " + value.Net + "." + value.Vlan
			commands := []string{cmd_br, cmd_br_up, cmd_bond, cmd_bond_up, cmd_add_br_bond}
			for _, cmd := range commands {
				_, _, err := ExecCmdBySSH(sshclient, host, cmd)
				if err != nil {
					logger.Log.Error(err)
				}
			}
			TemplateNetCreate(sshclient, "net", variable.Pm_br_net_tem, value, br)
		}
		err = IsFileOrDirExist(sshclient, bond)
		if err != nil {
			TemplateNetCreate(sshclient, "net", variable.Pm_br_net_tem, value, bond)
		}

	}
}

// 系统盘扩容
func SysdiskExtend(sshclient *ssh.Client, host net.IP, dstsize int, dstfile string) {
	cmd := "sudo /usr/bin/qemu-img  info " + dstfile + " |grep virtual|awk '{print $3}'"
	srcsize, _, err := ExecCmdBySSH(sshclient, host, cmd)
	src_size, _ := strconv.Atoi(strings.TrimSuffix(RemoveNewLine(srcsize), "G"))
	logger.Log.Info(srcsize, src_size)
	if err != nil {
		logger.Log.Error(err)
	}
	if dstsize <= src_size {
		logger.Log.Debug("系统盘大小大于预期或相等，无需处理 大小：", dstsize)
	} else if dstsize > src_size {
		logger.Log.Info(dstsize, src_size)
		diffsize := dstsize - src_size
		cmd = "sudo /usr/bin/qemu-img  resize " + dstfile + " +" + strconv.Itoa(diffsize) + "G"
		ExecCmdBySSH(sshclient, host, cmd)
	}
}

func singleCreate(vm variable.Vm, ssh_client *ssh.Client, host string) {

	//系统文件名
	Os := variable.OsMap[vm.Os]
	//虚机数据目录
	remote_vm_dir := "/apps/vmimages/" + vm.Hostname
	remote_vm_deploy_init := remote_vm_dir + "/" + "init/"
	//虚机yaml文件
	remote_vm_deploy := remote_vm_dir + "/" + "deployment.yaml"
	remote_vm_net := remote_vm_deploy_init + "/" + "context.txt"
	remote_vm_deploy_init_sh := remote_vm_deploy_init + "init.sh"
	remote_vm_deploy_iso_init_sh := remote_vm_dir + "/init.iso"

	judge := "sudo /usr/bin/virsh list --all |grep -w " + vm.Hostname + " | wc -l"
	info, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), judge)
	if RemoveNewLine(info) != "1" {
		logger.Log.Info("-----------宿主机IP: ", host, " 虚拟机：", vm.Hostname, " 开始创建---------------")
		//创建逻辑

		IsDirExistCreate(ssh_client, remote_vm_dir)
		IsDirExistCreate(ssh_client, remote_vm_deploy_init)
		//TemplateCreate(ssh_client, "info", X86_tem, vm, remote_vm_deploy)
		TemplateCreateByFunc(ssh_client, "info", variable.X86_tem, vm, remote_vm_deploy)
		TemplateCreate(ssh_client, "info", variable.Net_tem, vm, remote_vm_net)

		// 创建初始化脚本
		content, err := os.ReadFile("files/init.sh")
		if err != nil {
			logger.Log.Error(err)
			return
		}
		// 将内容转换为字符串并替换 hostname 的值
		newContent := strings.Replace(string(content), "Hostname", vm.Hostname, 1)
		//创建网桥等配置
		CreateBrAndnet(ssh_client, net.IP(host), vm)
		IsFileExistCreate(ssh_client, remote_vm_deploy_init_sh, string(newContent))
		//将初始化脚本以及虚机ip信息写入iso
		GenerateIso(ssh_client, net.ParseIP(host), remote_vm_deploy_iso_init_sh, remote_vm_deploy_init)

		//传输系统盘
		err = IsFileOrDirExist(ssh_client, variable.Remote_vm_cache_dir+Os)
		if err != nil {
			logger.Log.Info("虚拟机镜像传输中，较慢，请耐心等待···")
			err = Copy(ssh_client, net.ParseIP(host), Os, variable.Remote_vm_cache_dir+Os)
			if err != nil {
				log.Panic(err)
			}
		}
		remote_vm_sys_disk := remote_vm_dir + "/sys_disk"
		err = IsFileOrDirExist(ssh_client, remote_vm_sys_disk)
		if err != nil {
			cmd := "sudo /usr/bin/cp -a " + variable.Remote_vm_cache_dir + Os + " " + remote_vm_sys_disk
			_, _, _ = ExecCmdBySSH(ssh_client, net.ParseIP(host), cmd)
			SysdiskExtend(ssh_client, net.IP(host), vm.Os_disk, remote_vm_sys_disk)
		} else {
			logger.Log.Info(remote_vm_sys_disk, "已存在")
		}

		//创建数据盘
		remote_vm_data_disk := remote_vm_dir + "/data_disk"
		data_disk_size := strconv.Itoa(vm.Data_disk) + "G"
		if vm.Data_disk > 0 {
			err = IsFileOrDirExist(ssh_client, remote_vm_data_disk)
			if err != nil {
				cmd := "sudo /usr/bin/qemu-img create -f qcow2 " + remote_vm_data_disk + " " + data_disk_size
				_, _, _ = ExecCmdBySSH(ssh_client, net.ParseIP(host), cmd)
			} else {
				logger.Log.Info(remote_vm_data_disk, "已存在")
			}

		} else {
			logger.Log.Debug("无数据盘")
		}

		DefineAndStart(ssh_client, host, remote_vm_dir, remote_vm_deploy, vm)
	} else {
		logger.Log.Info("----------虚拟机：" + vm.Hostname + ":  已存在，无法创建---------")
	}

}

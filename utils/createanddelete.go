package utils

import (
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"vm/logger"

	"golang.org/x/crypto/ssh"
)

// 循环创建虚拟机或删除
func VmAllCreate(pms map[string][]Vm, option string, user string, password string, port int) {

	for host, vms := range pms {
		//创建ssh连接
		ssh_client := GetSSHConect(net.ParseIP(host), user, port, password)
		defer ssh_client.Close()

		//每台pm都创建/apps/vmimages/.cache目录
		remote_vm_cache_dir := "/apps/vmimages/.cache/"
		IsDirExistCreate(ssh_client, remote_vm_cache_dir)

		for _, vm := range vms {

			//系统文件名
			Os := OsMap[vm.Os]
			//虚机数据目录
			remote_vm_dir := "/apps/vmimages/" + vm.Hostname
			remote_vm_deploy_init := remote_vm_dir + "/" + "init/"
			//虚机yaml文件
			remote_vm_deploy := remote_vm_dir + "/" + "deployment.yaml"
			remote_vm_net := remote_vm_deploy_init + "/" + "context.txt"
			remote_vm_deploy_init_sh := remote_vm_deploy_init + "init.sh"
			remote_vm_deploy_iso_init_sh := remote_vm_dir + "/init.iso"

			if option == "create" {
				judge := "/usr/bin/virsh list --all |grep -w " + vm.Hostname + " | wc -l"
				info, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), judge)
				if RemoveNewLine(info) != "1" {
					logger.Log.Info("-----------物理机：", host, " 虚拟机：", vm.Hostname, "开始创建---------------")
					//创建逻辑

					IsDirExistCreate(ssh_client, remote_vm_dir)
					IsDirExistCreate(ssh_client, remote_vm_deploy_init)
					//TemplateCreate(ssh_client, "info", X86_tem, vm, remote_vm_deploy)
					TemplateCreateByFunc(ssh_client, "info", X86_tem, vm, remote_vm_deploy)
					TemplateCreate(ssh_client, "info", Net_tem, vm, remote_vm_net)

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
					err = IsFileExist(ssh_client, remote_vm_cache_dir+Os)
					if err != nil {
						logger.Log.Info("虚拟机镜像传输中，较慢，请耐心等待···")
						err = Copy(ssh_client, net.ParseIP(host), Os, remote_vm_cache_dir+Os)
						if err != nil {
							log.Panic(err)
						}
					}
					remote_vm_sys_disk := remote_vm_dir + "/sys_disk"
					err = IsFileExist(ssh_client, remote_vm_sys_disk)
					if err != nil {
						cmd := "/usr/bin/cp -a " + remote_vm_cache_dir + Os + " " + remote_vm_sys_disk
						_, _, _ = ExecCmdBySSH(ssh_client, net.ParseIP(host), cmd)
						SysdiskExtend(ssh_client, net.IP(host), vm.Os_disk, remote_vm_sys_disk)
					} else {
						logger.Log.Info(remote_vm_sys_disk, "已存在")
					}

					//创建数据盘
					remote_vm_data_disk := remote_vm_dir + "/data_disk"
					data_disk_size := strconv.Itoa(vm.Data_disk) + "G"
					if vm.Data_disk > 0 {
						err = IsFileExist(ssh_client, remote_vm_data_disk)
						if err != nil {
							cmd := "/usr/bin/qemu-img create -f qcow2 " + remote_vm_data_disk + " " + data_disk_size
							_, _, _ = ExecCmdBySSH(ssh_client, net.ParseIP(host), cmd)
						} else {
							logger.Log.Info(remote_vm_data_disk, "已存在")
						}

					} else {
						logger.Log.Debug("无数据盘")
					}

					DefineAndStart(ssh_client, net.IP(host), remote_vm_dir, remote_vm_deploy, vm.Hostname)
				} else {
					logger.Log.Info("----------虚拟机：" + vm.Hostname + ":  已存在，无法创建---------")
				}
			} else if option == "delete" {
				//清除逻辑
				logger.Log.Info("-----------物理机：", host, " 虚拟机：", vm.Hostname, " 开始删除---------------")
				DeleteAndDis(ssh_client, net.IP(host), remote_vm_dir, remote_vm_deploy, vm.Hostname)
			}
		}

	}
}

func DefineAndStart(sshClient *ssh.Client, host net.IP, path string, depath string, vm string) error {
	chown_qemu := "chown qemu.qemu -R " + path
	define := "/usr/bin/virsh define " + depath
	start := "/usr/bin/virsh start " + vm
	auto_start := "/usr/bin/virsh autostart " + vm
	commands := []string{chown_qemu, define, start, auto_start}
	for _, cmd := range commands {
		_, _, err := ExecCmdBySSH(sshClient, host, cmd)
		if err != nil {
			logger.Log.Panic(err)
		}

	}
	logger.Log.Info("----------虚拟机：" + vm + "   创建完成---------")
	return nil
}

func DeleteAndDis(sshClient *ssh.Client, host net.IP, path string, depath string, vm string) error {
	judge := "/usr/bin/virsh list --all  |grep -w " + vm + " | wc -l"
	info, _, _ := ExecCmdBySSH(sshClient, host, judge)
	if RemoveNewLine(info) == "1" {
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
	} else {
		logger.Log.Info("-----------虚拟机：" + vm + ":  不存在，无法清除---------")
	}

	return nil
}

func GenerateIso(sshclient *ssh.Client, host net.IP, dst string, src string) error {
	err := IsFileExist(sshclient, dst)
	if err != nil {
		cmd := "/usr/bin/genisoimage -J -R -o  " + dst + "  " + src
		// cmd, _ := fmt.Printf("/usr/bin/genisoimage -J -R -o %s %s", dst, src)
		_, _, err := ExecCmdBySSH(sshclient, host, cmd)
		return err
	}
	return nil
}
func CreateBrAndnet(sshclient *ssh.Client, host net.IP, vm Vm) {
	//生成宿主机网卡配置
	for _, value := range vm.Ip {

		// cmd_bond := "/usr/sbin/vconfig add " + value.Net + value.Vlan
		// cmd_bond_up := "/usr/sbin/ip link set " + value.Net + " up"
		// cmd_addbr_bond := "/usr/sbin/brctl addif br" + value.Vlan + value.Net + value.Vlan
		br := "/etc/sysconfig/network-scripts/ifcfg-br" + value.Vlan
		bond := "/etc/sysconfig/network-scripts/ifcfg-" + value.Net + "." + value.Vlan

		err := IsFileExist(sshclient, br)
		if err != nil {
			cmd_br := "/usr/sbin/brctl addbr br" + value.Vlan
			cmd_br_up := "/usr/sbin/ip link set br" + value.Vlan + " up"
			commands := []string{cmd_br, cmd_br_up}
			for _, cmd := range commands {
				_, _, err := ExecCmdBySSH(sshclient, host, cmd)
				if err != nil {
					logger.Log.Error(err)
				}
			}
			TemplateNetCreate(sshclient, "net", Pm_br_net_tem, value, br)
		}
		err = IsFileExist(sshclient, bond)
		if err != nil {
			TemplateNetCreate(sshclient, "net", Pm_br_net_tem, value, bond)
		}

	}
}

// 系统盘扩容
func SysdiskExtend(sshclient *ssh.Client, host net.IP, dstsize int, dstfile string) {
	cmd := "/usr/bin/qemu-img  info " + dstfile + " |grep virtual|awk '{print $3}'"
	srcsize, _, err := ExecCmdBySSH(sshclient, host, cmd)
	src_size, _ := strconv.Atoi(RemoveNewLine(srcsize))
	if err != nil {
		logger.Log.Error(err)
	}
	if dstsize <= src_size {
		logger.Log.Debug("系统盘大小大于预期或相等，无需处理 大小：", dstsize)
	} else if dstsize > src_size {
		diffsize := dstsize - src_size
		cmd = "/usr/bin/qemu-img  resize " + dstfile + " +" + strconv.Itoa(diffsize) + "G"
		ExecCmdBySSH(sshclient, host, cmd)
	}
}

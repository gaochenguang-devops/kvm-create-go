package utils

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"vm/logger"
	"vm/variable"

	"golang.org/x/crypto/ssh"
)

// 指定host创建
func VmSingleCreate(pms map[string][]variable.Vm, runFlags *variable.Flags) error {
	info, err := TransferToIPList(runFlags.Hosts)
	if err != nil {
		logger.Log.Error("请检查输入ip")
		logger.Log.Panic(err)
	}
	normal, abor := ValidateIPStr(info)
	if len(abor) != 0 {
		logger.Log.Panicf("IP: %s 输入异常", abor)
	} else {
		logger.Log.Debugf("%s: 校验通过", normal)
	}
	hosts := strings.Split(info, ",")
	logger.Log.Info(fmt.Sprintf("本次创建共 %d 台虚拟化宿主机,主机ip: %s", len(hosts), hosts))

	for _, host := range hosts {
		if _, ok := pms[host]; ok {
			vms := pms[host]
			//创建ssh连接
			ssh_client, msg, err := GetSSHConect(net.ParseIP(host), runFlags.User, runFlags.Port, runFlags.Password, runFlags.Sf)
			if err != nil {
				logger.Log.Errorf(msg)
				variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("ssh异常:%s\n", host))
				return err
			}
			defer func() {
				ssh_client.Close()
			}()
			for _, vm := range vms {
				msg, err := singleCreate(ssh_client, host, vm)
				if err != nil {
					logger.Log.Warnf(msg)
					variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,创建：%s 失败,原因: %s\n", host, vm.Hostname, msg))
				} else {
					variable.Info.Sucess = append(variable.Info.Sucess, msg+"\n")
				}
			}
		} else {
			logger.Log.Warnf("物理机： %s,不在parameter.xlsx清单中的宿主机中,无法创建, ", host)
		}
		logger.Log.Info(variable.Info)
		WriteInfoallToFile(variable.Info, "Create-"+GetTimestamp()+".txt")
		logger.Log.Info("完成")
	}
	return nil
}

// 循环创建虚拟机或删除
func VmAllCreate(pms map[string][]variable.Vm, runFlags *variable.Flags) {
	var limitMaxNum = runFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	var ips []string
	for ipn := range pms {
		ips = append(ips, ipn)
	}
	logger.Log.Info(fmt.Sprintf("本次创建共 %d 台虚拟化宿主机,主机ip: %s", len(pms), ips))
	for host, vms := range pms {
		chData <- 1
		jobGroup.Add(1)
		go HostCreateVm(host, runFlags, vms, &jobGroup, chData)
	}
	jobGroup.Wait()
	logger.Log.Info(variable.Info)
	WriteInfoallToFile(variable.Info, "AllCreate-"+GetTimestamp()+".txt")
	logger.Log.Info("完成")
}

// 封装pm创建vm
func HostCreateVm(host string, runFlags *variable.Flags, vms []variable.Vm, jobGroup *sync.WaitGroup, chData chan int) error {

	ssh_client, msg, err := GetSSHConect(net.ParseIP(host), runFlags.User, runFlags.Port, runFlags.Password, runFlags.Sf)
	if err != nil {
		logger.Log.Errorf(msg)
		variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("ssh异常:%s\n", host))
		<-chData
		defer jobGroup.Done()
		return err
	}
	defer func() {
		ssh_client.Close()
	}()
	//每台pm都创建/apps/vmimages/.cache目录
	IsDirExistCreate(ssh_client, variable.Remote_vm_cache_dir)
	for _, vm := range vms {
		msg, err := singleCreate(ssh_client, host, vm)
		if err != nil {
			logger.Log.Warnf(msg)
			variable.Info.Failed = append(variable.Info.Failed, fmt.Sprintf("主机:%s,创建：%s 失败,原因: %s\n", host, vm.Hostname, msg))
		} else {
			variable.Info.Sucess = append(variable.Info.Sucess, msg+"\n")
		}
	}
	<-chData
	defer jobGroup.Done()
	return nil
}
func singleCreate(ssh_client *ssh.Client, host string, vm variable.Vm) (string, error) {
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
	info, _, err := ExecCmdBySSH(ssh_client, net.IP(host), judge)
	if err != nil {
		return "", err

	}
	if RemoveNewLine(info) != "1" {
		logger.Log.Infof("宿主机IP: %s 虚拟机： %s 管理网ip: %s 开始创建", host, vm.Hostname, vm.Ip[0].Mip)
		//创建逻辑
		IsDirExistCreate(ssh_client, remote_vm_dir)
		IsDirExistCreate(ssh_client, remote_vm_deploy_init)
		TemplateCreateByFunc(ssh_client, "info", variable.X86_tem, vm, remote_vm_deploy)
		TemplateCreate(ssh_client, "info", variable.Net_tem, vm, remote_vm_net)
		// 创建初始化脚本
		content, err := os.ReadFile("init/init.sh")
		if err != nil {
			logger.Log.Error(err)
		}
		// 将内容转换为字符串并替换 hostname 的值
		newContent := strings.Replace(string(content), "Hostname", vm.Hostname, -1)
		//创建网桥等配置
		CreateBrAndnet(ssh_client, net.IP(host), vm)
		IsFileExistCreate(ssh_client, remote_vm_deploy_init_sh, string(newContent))
		//将初始化脚本以及虚机ip信息写入iso
		GenerateIso(ssh_client, net.ParseIP(host), remote_vm_deploy_iso_init_sh, remote_vm_deploy_init)

		//传输系统盘
		err = IsFileOrDirExist(ssh_client, variable.Remote_vm_cache_dir+Os)
		if err != nil {
			logger.Log.Infof("%s,虚拟机镜像传输中，较慢，请耐心等待···", Os)
			err = Copy(ssh_client, net.ParseIP(host), Os, variable.Remote_vm_cache_dir+Os)
			if err != nil {
				return "", fmt.Errorf("镜像传输失败:%v", err)
			}
		}
		remote_vm_sys_disk := remote_vm_dir + "/DISK.0"
		err = IsFileOrDirExist(ssh_client, remote_vm_sys_disk)
		if err != nil {
			cmd := "sudo /usr/bin/cp -a " + variable.Remote_vm_cache_dir + Os + " " + remote_vm_sys_disk
			_, _, _ = ExecCmdBySSH(ssh_client, net.ParseIP(host), cmd)
			SysdiskExtend(ssh_client, net.IP(host), vm.Os_disk, remote_vm_sys_disk)
		} else {
			logger.Log.Warnf("%s,系统盘：%s 已存在", host, remote_vm_sys_disk)
		}
		//创建数据盘
		remote_vm_data_disk := remote_vm_dir + "/DISK.2"
		data_disk_size := strconv.Itoa(vm.Data_disk) + "G"
		if vm.Data_disk > 0 {
			err = IsFileOrDirExist(ssh_client, remote_vm_data_disk)
			if err != nil {
				cmd := "sudo /usr/bin/qemu-img create -f qcow2 " + remote_vm_data_disk + " " + data_disk_size
				_, _, err = ExecCmdBySSH(ssh_client, net.ParseIP(host), cmd)
				if err != nil {
					return "", fmt.Errorf("数据盘创建失败:%v", err)
				}
			} else {
				logger.Log.Infof("%s: 已存在", remote_vm_data_disk)
			}
		} else {
			logger.Log.Debugf("%s: 无需数据盘", vm.Hostname)
		}
		//启动
		msg, err := DefineAndStart(ssh_client, host, remote_vm_dir, remote_vm_deploy, vm)
		if err != nil {
			return msg, err
		}
		return msg, err
	} else {
		// logger.Log.Warnf("宿主机IP: %s 虚拟机： %s 管理网ip: %s 已存在，无法创建", host, vm.Hostname, vm.Ip[0].Mip)
		return fmt.Sprintf("宿主机IP: %s 虚拟机： %s 管理网ip: %s 已存在，无法创建", host, vm.Hostname, vm.Ip[0].Mip), fmt.Errorf("已存在")
	}
}

// 虚机启动
func DefineAndStart(sshClient *ssh.Client, host string, path string, depath string, vm variable.Vm) (string, error) {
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
	logger.Log.Infof("宿主机IP: %s 虚拟机： %s 管理网ip: %s 创建完成", host, vm.Hostname, vm.Ip[0].Mip)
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
					logger.Log.Error(msg)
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

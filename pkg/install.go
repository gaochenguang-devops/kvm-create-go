package utils

import (
	"net"
	"sync"
	"vm/logger"
	"vm/variable"
)

func InstallPackage(pms map[string][]variable.Vm, installflags *variable.Flags) {
	var limitMaxNum = installflags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	for host := range pms {
		chData <- 1
		jobGroup.Add(1)
		go func(host string) {
			//创建ssh连接
			ssh_client := GetSSHConect(net.ParseIP(host), installflags.User, installflags.Port, installflags.Password, installflags.Sf)
			defer func() {
				ssh_client.Close()
			}()
			ssftp_client := Getsftpclient(ssh_client)
			defer ssftp_client.Close()
			logger.Log.Infof("物理机: %s 开始安装虚拟化环境", host)
			Copy(ssh_client, net.IP(host), "files", "/tmp")
			//获取当前系统架构
			os_cmd := "sudo uname  -m"
			os, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), os_cmd)
			x86_install := "sudo  yum install -y qemu* libvirt*  --exclude libvirt-lock-sanlock  net-tools genisoimage virt-viewer libvirt libvirt-client"
			arm_install := "sudo  yum install -y qemu* libvirt* libibverbs --exclude libvirt-lock-sanlock  net-tools genisoimage virt-viewer libvirt libvirt-client"
			arm_qemu := "sudo tar -I zstd -xvf /tmp/edk2-armvirt-202208-1-any.pkg.tar.zst  -C /tmp/; sudo cp -ar /tmp/usr/share/* /usr/share/;sudo cp -a /tmp/qemu.conf /etc/libvirt/qemu.conf"

			start := "sudo systemctl enable libvirtd --now"
			x86_tool := "sudo rpm -q bridge-utils || sudo rpm -ivh /tmp/bridge-utils-1.7-1.oe1.x86_64.rpm &&sudo  rpm -q vconfig ||sudo  rpm -ivh  /tmp/vconfig-1.9-26.oe1.x86_64.rpm"
			arm_tool := "sudo rpm -q bridge-utils || sudo rpm -ivh /tmp/bridge-utils-1.7-1.oe1.aarch64.rpm &&sudo  rpm -q vconfig ||sudo  rpm -ivh  /tmp/vconfig-1.9-26.oe1.aarch64.rpm"
			x86_commands := []string{x86_install, start, x86_tool}
			arm_commands := []string{arm_install, arm_qemu, start, arm_tool}
			logger.Log.Info("安装过程较慢，请耐心等待~~~")
			switch RemoveNewLine(os) {
			case "x86_64":
				for _, cmd := range x86_commands {
					_, _, err := ExecCmdBySSH(ssh_client, net.IP(host), cmd)
					if err != nil {
						logger.Log.Error(err)
					}
				}
				<-chData
				defer jobGroup.Done()
				logger.Log.Infof("物理机: %s 虚拟化环境安装完成", host)
			case "aarch64":
				for _, cmd := range arm_commands {
					_, _, err := ExecCmdBySSH(ssh_client, net.IP(host), cmd)
					if err != nil {
						logger.Log.Error(err)
					}
				}
				<-chData
				defer jobGroup.Done()
				logger.Log.Infof("物理机: %s 虚拟化环境安装完成", host)
			default:
				<-chData
				defer jobGroup.Done()
				logger.Log.Error("不支持的os系统")
			}

		}(host)
	}
	jobGroup.Wait()
}

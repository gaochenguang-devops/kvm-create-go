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
	logger.Log.Info(111)
	for host := range pms {
		chData <- 1
		jobGroup.Add(1)
		logger.Log.Info(222)
		go func(host string) {
			//创建ssh连接
			logger.Log.Info(333)
			ssh_client := GetSSHConect(net.ParseIP(host), installflags.User, installflags.Port, installflags.Password)
			defer func() {
				ssh_client.Close()
			}()
			ssftp_client := Getsftpclient(ssh_client)
			defer ssftp_client.Close()
			logger.Log.Info("物理机: ", host, "···········开始安装虚拟化环境···········")
			Copy(ssh_client, net.IP(host), "files", "/tmp")
			//获取当前系统架构
			os_cmd := "sudo uname  -m"
			os, _, _ := ExecCmdBySSH(ssh_client, net.IP(host), os_cmd)
			install := "sudo  yum install -y qemu* libvirt* --exclude libvirt-lock-sanlock  net-tools genisoimage virt-viewer libvirt libvirt-client"
			start := "sudo systemctl enable libvirtd --now"
			x86_tool := "sudo rpm -q bridge-utils || sudo rpm -ivh /tmp/bridge-utils-1.7-1.oe1.x86_64.rpm &&sudo  rpm -q vconfig ||sudo  rpm -ivh  /tmp/vconfig-1.9-26.oe1.x86_64.rpm"
			arm_tool := "sudo rpm -q bridge-utils || sudo rpm -ivh /tmp/bridge-utils-1.7-1.oe1.aarch64.rpm &&sudo  rpm -q vconfig ||sudo  rpm -ivh  /tmp/vconfig-1.9-26.oe1.aarch64.rpm"
			x86_commands := []string{install, start, x86_tool}
			arm_commands := []string{install, start, arm_tool}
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
				logger.Log.Info("物理机: ", host, "···········KVM安装完成···········")
			case "aarch64":
				for _, cmd := range arm_commands {
					_, _, err := ExecCmdBySSH(ssh_client, net.IP(host), cmd)
					if err != nil {
						logger.Log.Error(err)
					}
				}
				<-chData
				defer jobGroup.Done()
				logger.Log.Info("物理机: ", host, "···········KVM安装完成···········")
			default:
				<-chData
				defer jobGroup.Done()
				logger.Log.Error("Unsupported system architecture")
			}

		}(host)
	}
	jobGroup.Wait()
}

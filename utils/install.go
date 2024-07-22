package utils

import (
	"net"
	"vm/logger"
	"vm/variable"
)

func InstallPackage(pms map[string][]variable.Vm, installflags *variable.RunFlags) {
	for host := range pms {
		//创建ssh连接
		ssh_client := GetSSHConect(net.ParseIP(host), installflags.User, installflags.Port, installflags.Password)
		defer func() {
			logger.Log.Info("主机：", host, " 连接关闭")
			ssh_client.Close()
		}()
		ssftp_client := Getsftpclient(ssh_client)
		defer ssftp_client.Close()
		logger.Log.Info("物理机: ", host, "···········开始安装虚拟化环境···········")
		Copy(ssh_client, net.IP(host), "files", "/tmp")
		install := "sudo  yum install -y qemu* libvirt* --exclude libvirt-lock-sanlock  net-tools genisoimage virt-viewer libvirt libvirt-client   -y"
		start := "sudo systemctl enable libvirtd --now"
		tool := "sudo rpm -q bridge-utils || sudo rpm -ivh /tmp/bridge-utils-1.5-9.el7.x86_64.rpm &&sudo  rpm -q vconfig ||sudo  rpm -ivh  /tmp/vconfig-1.9-16.el7.x86_64.rpm"
		commands := []string{install, start, tool}
		for _, cmd := range commands {
			_, _, err := ExecCmdBySSH(ssh_client, net.IP(host), cmd)
			if err != nil {
				logger.Log.Error(err)
			}

		}
		logger.Log.Info("物理机: ", host, "···········KVM安装完成···········")
	}
}

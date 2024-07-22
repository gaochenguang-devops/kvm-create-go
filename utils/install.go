package utils

import (
	"net"
	"vm/logger"
	"vm/variable"
)

func InstallPackage(pms map[string][]variable.Vm) {
	for host := range pms {
		//创建ssh连接
		ssh_client := GetSSHConect(net.ParseIP(host), "root", 22, "1")
		defer ssh_client.Close()
		ssftp_client := Getsftpclient(ssh_client)
		defer ssftp_client.Close()
		logger.Log.Info("物理机: ", host, "`````````开始安装虚拟化环境···········")
		Copy(ssh_client, net.IP(host), "files", "/tmp")
		install := " yum install -y qemu* libvirt* --exclude libvirt-lock-sanlock  net-tools genisoimage virt-viewer libvirt libvirt-client   -y"
		start := "systemctl enable libvirtd --now"
		tool := "rpm -q bridge-utils || rpm -ivh /tmp/bridge-utils-1.5-9.el7.x86_64.rpm && rpm -q vconfig || rpm -ivh  /tmp/vconfig-1.9-16.el7.x86_64.rpm"
		commands := []string{install, start, tool}
		for _, cmd := range commands {
			_, _, err := ExecCmdBySSH(ssh_client, net.IP(host), cmd)
			if err != nil {
				logger.Log.Error(err)
			}

		}
		logger.Log.Info("物理机: ", host, "`````````KVM安装完成···········")
	}
}

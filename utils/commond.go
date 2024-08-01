package utils

import (
	"fmt"
	"net"
	"strings"
	"vm/logger"
	"vm/variable"
)

func SingleExecuteCommand(pms map[string][]variable.Vm, shellFlags *variable.Flags, commond *variable.Commands) {
	info, err := TransferToIPList(shellFlags.Hosts)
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
			//创建ssh连接
			ssh_client := GetSSHConect(net.ParseIP(host), shellFlags.User, shellFlags.Port, shellFlags.Password)
			defer ssh_client.Close()
			info, _, _ := ExecCmdBySSH(ssh_client, net.ParseIP(host), commond.Command)
			fmt.Println(info)
		} else {
			logger.Log.Warn("物理机： ", host, " 不在parameter.xlsx清单中")
		}
	}

}

func AllExecuteCommand(pms map[string][]variable.Vm, shellFlags *variable.Flags, commond *variable.Commands) {
	for host, _ := range pms {
		//创建ssh连接
		ssh_client := GetSSHConect(net.ParseIP(host), shellFlags.User, shellFlags.Port, shellFlags.Password)
		defer ssh_client.Close()
		info, _, _ := ExecCmdBySSH(ssh_client, net.ParseIP(host), commond.Command)
		fmt.Println(info)
	}
}

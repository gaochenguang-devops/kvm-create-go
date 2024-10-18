package utils

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"vm/logger"
	"vm/variable"
)

func SingleExecuteCommand(pms map[string][]variable.Vm, shellFlags *variable.Flags, commond *variable.Commands) {
	info, err := TransferToIPList(shellFlags.Hosts)
	if err != nil {
		logger.Log.Error("请检查输入ip规范")
		logger.Log.Panic(err)
	}
	normal, abor := ValidateIPStr(info)
	if len(abor) != 0 {
		logger.Log.Panicf("IP: %s 输入异常", abor)
	} else {
		logger.Log.Debugf("%s: 校验通过", normal)
	}
	hosts := strings.Split(info, ",")
	var limitMaxNum = shellFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	for _, host := range hosts {
		if _, ok := pms[host]; ok {
			chData <- 1
			jobGroup.Add(1)
			//创建ssh连接
			go func(host string) {
				ssh_client, msg, err := GetSSHConect(net.ParseIP(host), shellFlags.User, shellFlags.Port, shellFlags.Password, shellFlags.Sf)
				if err != nil {
					logger.Log.Panicf("ssh连接失败: %s", msg)
				}
				defer ssh_client.Close()
				info, msg, err := ExecCmdBySSH(ssh_client, net.ParseIP(host), commond.Command)
				if err != nil {
					logger.Log.Panicf(msg)
				}
				fmt.Printf("主机: %s,执行命令:  %s,命令输出：\n %s\n", host, commond.Command, info)
				logger.Log.Debugf(fmt.Sprintf("主机: %s,执行命令:  %s,命令输出：\n %s\n", host, commond.Command, info))
				<-chData
				defer jobGroup.Done()
			}(host)
		} else {
			logger.Log.Warnf("物理机： %s,不在parameter.xlsx清单中的宿主机中 ", host)
		}
	}
	jobGroup.Wait()

}

func AllExecuteCommand(pms map[string][]variable.Vm, shellFlags *variable.Flags, commond *variable.Commands) {
	var limitMaxNum = shellFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	for host := range pms {
		chData <- 1
		jobGroup.Add(1)
		//匿名函数执行命令
		go func(host string) {
			ssh_client, msg, err := GetSSHConect(net.ParseIP(host), shellFlags.User, shellFlags.Port, shellFlags.Password, shellFlags.Sf)
			if err != nil {
				logger.Log.Panicf("ssh连接失败: %s", msg)
			}
			defer ssh_client.Close()
			info, msg, _ := ExecCmdBySSH(ssh_client, net.ParseIP(host), commond.Command)
			if err != nil {
				logger.Log.Panicf(msg)
			}
			fmt.Printf(" 主机: [%s],执行命令: [ %s ] ,命令输出: \n %s\n", host, commond.Command, info)
			<-chData
			defer jobGroup.Done()
		}(host)

	}
	jobGroup.Wait()
}

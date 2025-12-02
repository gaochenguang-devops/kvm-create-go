package utils

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"vm/logger"
	"vm/variable"

	"github.com/olekukonko/tablewriter"
	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/ssh"
)

// 命令执行结果结构体
type CommandResult struct {
	Host      string    `json:"host"`
	Command   string    `json:"command"`
	Output    string    `json:"output"`
	ExitCode  int       `json:"exit_code"`
	Error     string    `json:"error,omitempty"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Duration  float64   `json:"duration_seconds"`
}

// 保存命令历史记录
func saveCommandHistory(host, command, output string, success bool) error {
	historyDir := filepath.Join("log", "command_history")
	if err := os.MkdirAll(historyDir, 0755); err != nil {
		return err
	}

	// 创建以日期命名的历史记录文件
	today := time.Now().Format("2006-01-02")
	historyFile := filepath.Join(historyDir, fmt.Sprintf("history_%s.log", today))

	// 打开文件用于追加
	f, err := os.OpenFile(historyFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	// 记录命令执行信息
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	status := "成功"
	if !success {
		status = "失败"
	}

	// 不再截断输出，保存完整内容
	entry := fmt.Sprintf("[%s] 主机: %s | 命令: %s | 状态: %s\n输出:\n%s\n\n",
		timestamp, host, command, status, output)

	_, err = f.WriteString(entry)
	return err
}

// 格式化输出结果
func formatOutput(results []CommandResult, format string) string {
	switch format {
	case "json":
		jsonData, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			return fmt.Sprintf("格式化为JSON失败: %v", err)
		}
		return string(jsonData)

	case "table":
		var output strings.Builder
		table := tablewriter.NewWriter(&output)
		// 设置表头
		table.Header([]string{"主机", "命令", "状态", "耗时(秒)", "输出"})

		for _, result := range results {
			status := "成功"
			if result.Error != "" {
				status = "失败: " + result.Error
			}

			// 截断输出以适应表格
			outputText := result.Output
			if len(outputText) > 50 {
				outputText = outputText[:47] + "..."
			}

			table.Append([]string{
				result.Host,
				result.Command,
				status,
				fmt.Sprintf("%.2f", result.Duration),
				outputText,
			})
		}
		table.Render()
		return output.String()

	default: // text
		var output strings.Builder
		for _, result := range results {
			output.WriteString(fmt.Sprintf("主机: [%s], 命令: [%s], 耗时: %.2f秒\n",
				result.Host, result.Command, result.Duration))

			if result.Error != "" {
				output.WriteString(fmt.Sprintf("错误: %s\n", result.Error))
			} else {
				output.WriteString("输出:\n" + result.Output + "\n")
			}
			output.WriteString("\n")
		}
		return output.String()
	}
}

// 过滤命令输出
func filterOutput(output, filter string) string {
	if filter == "" {
		return output
	}

	var filteredLines []string
	scanner := strings.NewReader(output)
	buf := bufio.NewScanner(scanner)

	for buf.Scan() {
		line := buf.Text()
		if strings.Contains(line, filter) {
			filteredLines = append(filteredLines, line)
		}
	}

	return strings.Join(filteredLines, "\n")
}

// ExecuteVMCommandAll 在所有虚拟机上执行命令
func ExecuteVMCommandAll(pms map[string][]variable.Vm, shellFlags *variable.Flags, command *variable.Commands) error {
	// 如果用户没有指定超时，可以设罫一个合理的默认值
	if command.Timeout <= 0 {
		command.Timeout = 60 // 默认60秒
	}

	// 收集所有虚拟机IP
	var allVMIPs []string
	for _, vms := range pms {
		for _, vm := range vms {
			for _, ip := range vm.Ip {
				if ip.Mip != "" {
					allVMIPs = append(allVMIPs, ip.Mip)
				}
			}
		}
	}

	if len(allVMIPs) == 0 {
		logger.Log.Warn("没有找到任何虚拟机")
		return fmt.Errorf("没有找到任何虚拟机")
	}

	// 将收集到的虚拟机IP传递给ExecuteVMCommand
	command.Target = strings.Join(allVMIPs, ",")
	return ExecuteVMCommand(shellFlags, command)
}

// ExecuteVMCommand 在指定虚拟机上执行命令
func ExecuteVMCommand(shellFlags *variable.Flags, command *variable.Commands) error {
	// 如果用户没有指定超时，可以设置一个合理的默认值
	if command.Timeout <= 0 {
		command.Timeout = 60 // 默认60秒
	}

	// 创建任务统计对象
	stats := &variable.TaskStats{
		StartTime:     time.Now(),
		TotalHosts:    0,
		SuccessVMs:    0,
		FailedVMs:     0,
		SkippedVMs:    0,
		Concurrency:   shellFlags.Concurrency,
		BatchCreation: false,
		HostsStats:    make([]variable.HostStats, 0),
	}

	// 解析目标虚拟机IP
	vmIPs := strings.Split(command.Target, ",")
	stats.TotalHosts = len(vmIPs)

	var limitMaxNum = shellFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	var execErrors []string
	var commandResults []CommandResult
	var resultsMutex sync.Mutex

	for _, vmIP := range vmIPs {
		vmIP = strings.TrimSpace(vmIP)
		if vmIP == "" {
			continue
		}

		chData <- 1
		jobGroup.Add(1)

		// 创建统计信息
		hostStat := variable.HostStats{
			HostIP:     vmIP,
			StartTime:  time.Now(),
			TotalVMs:   1,
			SuccessVMs: 0,
			FailedVMs:  0,
		}

		// 创建虚拟机详细信息记录
		vmDetail := variable.VMDetail{
			Hostname:  "vm-command",
			StartTime: time.Now(),
			Command:   command.Command,
		}

		go func(vmIP string, hostStat *variable.HostStats, vmDetail *variable.VMDetail) {
			defer func() {
				<-chData
				hostStat.EndTime = time.Now()
				hostStat.Duration = hostStat.EndTime.Sub(hostStat.StartTime)

				// 完成VM详细信息
				vmDetail.EndTime = time.Now()
				vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

				// 添加VM详细信息到主机统计
				hostStat.VMDetails = append(hostStat.VMDetails, *vmDetail)

				stats.HostsStats = append(stats.HostsStats, *hostStat)
				jobGroup.Done()
			}()

			result := CommandResult{
				Host:      vmIP,
				Command:   command.Command,
				StartTime: time.Now(),
			}

			// 添加重试逻辑
			var sshClient *ssh.Client
			var connectMsg string
			var connectErr error
			maxRetries := 2
			retryDelay := 3 * time.Second

			for retry := 0; retry <= maxRetries; retry++ {
				if retry > 0 {
					logger.Log.Infof("重试 (%d/%d) 连接虚拟机 %s...", retry, maxRetries, vmIP)
					time.Sleep(retryDelay)
				}

				// 设置更短的超时时间用于判断是否为虚拟机
				sshClient, connectMsg, connectErr = GetSSHConect(net.ParseIP(vmIP), shellFlags.User, shellFlags.Port, shellFlags.Password, shellFlags.Sf)
				if connectErr == nil {
					break
				}

				// 如果不是超时错误，不需要重试
				if !strings.Contains(connectMsg, "timeout") && !strings.Contains(connectMsg, "超时") {
					logger.Log.Warnf("连接虚拟机 %s 失败，原因非超时，不再重试: %s", vmIP, connectMsg)
					break
				}

				logger.Log.Warnf("连接虚拟机 %s 超时，将在 %v 后重试", vmIP, retryDelay)
			}

			if connectErr != nil {
				logger.Log.Errorf("SSH连接虚拟机 %s 失败: %s", vmIP, connectMsg)
				hostStat.FailedVMs++
				stats.FailedVMs++
				vmDetail.Status = "失败"
				vmDetail.ErrorMsg = fmt.Sprintf("连接失败: %s", connectMsg)
				execErrors = append(execErrors, fmt.Sprintf("虚拟机 %s 连接失败: %s", vmIP, connectMsg))

				result.Error = fmt.Sprintf("连接失败: %s", connectMsg)
				result.EndTime = time.Now()
				result.Duration = result.EndTime.Sub(result.StartTime).Seconds()

				resultsMutex.Lock()
				commandResults = append(commandResults, result)
				resultsMutex.Unlock()

				return
			}
			defer sshClient.Close()

			// 创建带超时的上下文
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(command.Timeout)*time.Second)
			defer cancel()

			// 使用通道实现超时控制
			resultChan := make(chan struct {
				output string
				errMsg string
				err    error
			}, 1)

			go func() {
				output, errMsg, err := ExecCmdBySSH(sshClient, net.ParseIP(vmIP), command.Command)
				resultChan <- struct {
					output string
					errMsg string
					err    error
				}{output, errMsg, err}
			}()

			var output string
			var cmdErrMsg string
			var cmdErr error

			// 等待命令执行结果或超时
			select {
			case res := <-resultChan:
				output, cmdErrMsg, cmdErr = res.output, res.errMsg, res.err
				if cmdErr == nil && ctx.Err() != nil {
					// 命令成功完成，但已经超时，记录为"延迟完成"而非失败
					logger.Log.Warnf("命令执行超时但最终完成: %s", command.Command)
					// 可以选择将此视为成功或特殊状态
				}
			case <-ctx.Done():
				cmdErr = fmt.Errorf("命令执行超时（%d秒）", command.Timeout)
				cmdErrMsg = "执行超时"
			}

			result.EndTime = time.Now()
			result.Duration = result.EndTime.Sub(result.StartTime).Seconds()

			if cmdErr != nil {
				logger.Log.Errorf("虚拟机 %s 执行命令失败: %s", vmIP, cmdErrMsg)
				hostStat.FailedVMs++
				stats.FailedVMs++
				vmDetail.Status = "失败"
				vmDetail.ErrorMsg = cmdErrMsg
				execErrors = append(execErrors, fmt.Sprintf("虚拟机 %s 执行命令失败: %s", vmIP, cmdErrMsg))

				result.Error = cmdErrMsg
				result.ExitCode = 1

				// 保存命令历史
				if command.SaveHistory {
					saveCommandHistory(vmIP, command.Command, output, false)
				}
			} else {
				// 应用过滤器
				if command.Filter != "" {
					output = filterOutput(output, command.Filter)
				}

				result.Output = output
				result.ExitCode = 0

				logger.WithFields(logrus.Fields{
					"vm":       vmIP,
					"command":  command.Command,
					"duration": fmt.Sprintf("%.2fs", result.Duration),
				}).Info("虚拟机命令执行成功")

				hostStat.SuccessVMs++
				stats.SuccessVMs++
				vmDetail.Status = "成功"

				// 保存命令历史
				if command.SaveHistory {
					saveCommandHistory(vmIP, command.Command, output, true)
				}
			}

			resultsMutex.Lock()
			commandResults = append(commandResults, result)
			resultsMutex.Unlock()

		}(vmIP, &hostStat, &vmDetail)
	}

	jobGroup.Wait()

	// 更新统计信息
	stats.EndTime = time.Now()
	stats.Duration = stats.EndTime.Sub(stats.StartTime)

	// 格式化并输出结果
	formattedOutput := formatOutput(commandResults, command.Format)
	fmt.Println(formattedOutput)

	// 输出统计信息
	logger.Log.Infof("虚拟机命令执行完成，总计 %d 台虚拟机，成功 %d 台，失败 %d 台，跳过 %d 台，总耗时 %.2f 秒",
		stats.TotalHosts, stats.SuccessVMs, stats.FailedVMs, stats.SkippedVMs, stats.Duration.Seconds())

	if len(execErrors) > 0 {
		return fmt.Errorf("部分虚拟机执行命令失败: %s", strings.Join(execErrors, "; "))
	}

	return nil
}

func SingleExecuteCommand(pms map[string][]variable.Vm, shellFlags *variable.Flags, command *variable.Commands) error {
	// 如果指定了虚拟机IP，优先在虚拟机上执行命令
	if command.Target != "" {
		return ExecuteVMCommand(shellFlags, command)
	}

	// 创建任务统计对象
	stats := &variable.TaskStats{
		StartTime:     time.Now(),
		TotalHosts:    0,
		SuccessVMs:    0,
		FailedVMs:     0,
		SkippedVMs:    0,
		Concurrency:   shellFlags.Concurrency,
		BatchCreation: false,
		HostsStats:    make([]variable.HostStats, 0),
	}

	info, err := TransferToIPList(shellFlags.Hosts)
	if err != nil {
		logger.Log.Error("请检查输入ip规范")
		return err
	}
	normal, abor := ValidateIPStr(info)
	if len(abor) != 0 {
		return fmt.Errorf("IP: %s 输入异常", abor)
	} else {
		logger.Log.Debugf("%s: 校验通过", normal)
	}

	hosts := strings.Split(info, ",")
	stats.TotalHosts = len(hosts)

	var limitMaxNum = shellFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	var execErrors []string
	var commandResults []CommandResult
	var resultsMutex sync.Mutex

	for _, host := range hosts {
		if _, ok := pms[host]; ok {
			chData <- 1
			jobGroup.Add(1)

			// 创建主机统计信息
			hostStat := variable.HostStats{
				HostIP:     host,
				StartTime:  time.Now(),
				TotalVMs:   1, // 执行一个命令算作一个VM
				SuccessVMs: 0,
				FailedVMs:  0,
				SkippedVMs: 0,
			}

			// 创建虚拟机详细信息记录 - 用于保存命令执行结果
			vmDetail := variable.VMDetail{
				Hostname:  "shell-command",
				StartTime: time.Now(),
				Command:   command.Command, // 保存执行的命令
			}

			//创建ssh连接
			go func(host string, hostStat *variable.HostStats, vmDetail *variable.VMDetail) {
				defer func() {
					<-chData
					hostStat.EndTime = time.Now()
					hostStat.Duration = hostStat.EndTime.Sub(hostStat.StartTime)

					// 完成VM详细信息
					vmDetail.EndTime = time.Now()
					vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

					// 添加VM详细信息到主机统计
					hostStat.VMDetails = append(hostStat.VMDetails, *vmDetail)

					stats.HostsStats = append(stats.HostsStats, *hostStat)
					jobGroup.Done()
				}()

				result := CommandResult{
					Host:      host,
					Command:   command.Command,
					StartTime: time.Now(),
				}

				// 添加重试逻辑
				var sshClient *ssh.Client
				var connectMsg string
				var connectErr error
				maxRetries := 2
				retryDelay := 3 * time.Second

				for retry := 0; retry <= maxRetries; retry++ {
					if retry > 0 {
						logger.Log.Infof("重试 (%d/%d) 连接主机 %s...", retry, maxRetries, host)
						time.Sleep(retryDelay)
					}

					sshClient, connectMsg, connectErr = GetSSHConect(net.ParseIP(host), shellFlags.User, shellFlags.Port, shellFlags.Password, shellFlags.Sf)
					if connectErr == nil {
						break
					}

					// 如果不是超时错误，不需要重试
					if !strings.Contains(connectMsg, "timeout") && !strings.Contains(connectMsg, "超时") {
						logger.Log.Warnf("连接主机 %s 失败，原因非超时，不再重试: %s", host, connectMsg)
						break
					}

					logger.Log.Warnf("连接主机 %s 超时，将在 %v 后重试", host, retryDelay)
				}

				if connectErr != nil {
					logger.Log.Errorf("SSH连接主机 %s 失败: %s", host, connectMsg)
					hostStat.FailedVMs++
					stats.FailedVMs++
					vmDetail.Status = "失败"
					vmDetail.ErrorMsg = fmt.Sprintf("连接失败: %s", connectMsg)
					execErrors = append(execErrors, fmt.Sprintf("主机 %s 连接失败: %s", host, connectMsg))

					result.Error = fmt.Sprintf("连接失败: %s", connectMsg)
					result.EndTime = time.Now()
					result.Duration = result.EndTime.Sub(result.StartTime).Seconds()

					resultsMutex.Lock()
					commandResults = append(commandResults, result)
					resultsMutex.Unlock()

					return
				}
				defer sshClient.Close()

				// 创建带超时的上下文
				ctx, cancel := context.WithTimeout(context.Background(), time.Duration(command.Timeout)*time.Second)
				defer cancel()

				// 使用通道实现超时控制
				resultChan := make(chan struct {
					output string
					errMsg string
					err    error
				}, 1)

				go func() {
					output, errMsg, err := ExecCmdBySSH(sshClient, net.ParseIP(host), command.Command)
					resultChan <- struct {
						output string
						errMsg string
						err    error
					}{output, errMsg, err}
				}()

				var output string
				var cmdErrMsg string
				var cmdErr error

				// 等待命令执行结果或超时
				select {
				case res := <-resultChan:
					output, cmdErrMsg, cmdErr = res.output, res.errMsg, res.err
				case <-ctx.Done():
					cmdErr = fmt.Errorf("命令执行超时（%d秒）", command.Timeout)
					cmdErrMsg = "执行超时"
				}

				result.EndTime = time.Now()
				result.Duration = result.EndTime.Sub(result.StartTime).Seconds()

				if cmdErr != nil {
					logger.Log.Errorf("主机 %s 执行命令失败: %s", host, cmdErrMsg)
					hostStat.FailedVMs++
					stats.FailedVMs++
					vmDetail.Status = "失败"
					vmDetail.ErrorMsg = cmdErrMsg
					execErrors = append(execErrors, fmt.Sprintf("主机 %s 执行命令失败: %s", host, cmdErrMsg))

					result.Error = cmdErrMsg
					result.ExitCode = 1

					// 保存命令历史
					if command.SaveHistory {
						saveCommandHistory(host, command.Command, output, false)
					}
				} else {
					// 应用过滤器
					if command.Filter != "" {
						output = filterOutput(output, command.Filter)
					}

					result.Output = output
					result.ExitCode = 0

					logger.WithFields(logrus.Fields{
						"host":     host,
						"command":  command.Command,
						"duration": fmt.Sprintf("%.2fs", result.Duration),
					}).Info("命令执行成功")

					hostStat.SuccessVMs++
					stats.SuccessVMs++
					vmDetail.Status = "成功"

					// 保存命令历史
					if command.SaveHistory {
						saveCommandHistory(host, command.Command, output, true)
					}
				}

				resultsMutex.Lock()
				commandResults = append(commandResults, result)
				resultsMutex.Unlock()

			}(host, &hostStat, &vmDetail)
		} else {
			logger.Log.Warnf("物理机： %s,不在parameter.xlsx清单中的宿主机中 ", host)
			stats.SkippedVMs++
		}
	}
	jobGroup.Wait()

	// 更新统计信息
	stats.EndTime = time.Now()
	stats.Duration = stats.EndTime.Sub(stats.StartTime)

	// 格式化并输出结果
	formattedOutput := formatOutput(commandResults, command.Format)
	fmt.Println(formattedOutput)

	// 输出统计信息
	logger.Log.Infof("命令执行完成，总计 %d 台主机，成功 %d 台，失败 %d 台，跳过 %d 台，总耗时 %.2f 秒",
		stats.TotalHosts, stats.SuccessVMs, stats.FailedVMs, stats.SkippedVMs, stats.Duration.Seconds())

	if len(execErrors) > 0 {
		return fmt.Errorf("部分主机执行命令失败: %s", strings.Join(execErrors, "; "))
	}

	return nil
}

func AllExecuteCommand(pms map[string][]variable.Vm, shellFlags *variable.Flags, command *variable.Commands) error {
	// 如果指定了虚拟机IP，优先在虚拟机上执行命令
	if command.Target != "" {
		return ExecuteVMCommand(shellFlags, command)
	}

	// 创建任务统计对象
	stats := &variable.TaskStats{
		StartTime:     time.Now(),
		TotalHosts:    len(pms),
		SuccessVMs:    0,
		FailedVMs:     0,
		SkippedVMs:    0,
		Concurrency:   shellFlags.Concurrency,
		BatchCreation: true,
		HostsStats:    make([]variable.HostStats, 0),
	}

	var limitMaxNum = shellFlags.Concurrency
	var chData = make(chan int, limitMaxNum)
	var jobGroup sync.WaitGroup
	var execErrors []string
	var commandResults []CommandResult
	var resultsMutex sync.Mutex

	for host := range pms {
		chData <- 1
		jobGroup.Add(1)

		// 创建主机统计信息
		hostStat := variable.HostStats{
			HostIP:     host,
			StartTime:  time.Now(),
			TotalVMs:   1, // 执行一个命令算作一个VM
			SuccessVMs: 0,
			FailedVMs:  0,
			SkippedVMs: 0,
		}

		// 创建虚拟机详细信息记录 - 用于保存命令执行结果
		vmDetail := variable.VMDetail{
			Hostname:  "shell-command",
			StartTime: time.Now(),
			Command:   command.Command, // 保存执行的命令
		}

		//匿名函数执行命令
		go func(host string, hostStat *variable.HostStats, vmDetail *variable.VMDetail) {
			defer func() {
				<-chData
				hostStat.EndTime = time.Now()
				hostStat.Duration = hostStat.EndTime.Sub(hostStat.StartTime)

				// 完成VM详细信息
				vmDetail.EndTime = time.Now()
				vmDetail.Duration = vmDetail.EndTime.Sub(vmDetail.StartTime)

				// 添加VM详细信息到主机统计
				hostStat.VMDetails = append(hostStat.VMDetails, *vmDetail)

				stats.HostsStats = append(stats.HostsStats, *hostStat)
				jobGroup.Done()
			}()

			result := CommandResult{
				Host:      host,
				Command:   command.Command,
				StartTime: time.Now(),
			}

			// 添加重试逻辑
			var sshClient *ssh.Client
			var connectMsg string
			var connectErr error
			maxRetries := 2
			retryDelay := 3 * time.Second

			for retry := 0; retry <= maxRetries; retry++ {
				if retry > 0 {
					logger.Log.Infof("重试 (%d/%d) 连接主机 %s...", retry, maxRetries, host)
					time.Sleep(retryDelay)
				}

				sshClient, connectMsg, connectErr = GetSSHConect(net.ParseIP(host), shellFlags.User, shellFlags.Port, shellFlags.Password, shellFlags.Sf)
				if connectErr == nil {
					break
				}

				// 如果不是超时错误，不需要重试
				if !strings.Contains(connectMsg, "timeout") && !strings.Contains(connectMsg, "超时") {
					logger.Log.Warnf("连接主机 %s 失败，原因非超时，不再重试: %s", host, connectMsg)
					break
				}

				logger.Log.Warnf("连接主机 %s 超时，将在 %v 后重试", host, retryDelay)
			}

			if connectErr != nil {
				logger.Log.Errorf("SSH连接主机 %s 失败: %s", host, connectMsg)
				hostStat.FailedVMs++
				stats.FailedVMs++
				vmDetail.Status = "失败"
				vmDetail.ErrorMsg = fmt.Sprintf("连接失败: %s", connectMsg)
				execErrors = append(execErrors, fmt.Sprintf("主机 %s 连接失败: %s", host, connectMsg))

				result.Error = fmt.Sprintf("连接失败: %s", connectMsg)
				result.EndTime = time.Now()
				result.Duration = result.EndTime.Sub(result.StartTime).Seconds()

				resultsMutex.Lock()
				commandResults = append(commandResults, result)
				resultsMutex.Unlock()

				return
			}
			defer sshClient.Close()

			// 创建带超时的上下文
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(command.Timeout)*time.Second)
			defer cancel()

			// 使用通道实现超时控制
			resultChan := make(chan struct {
				output string
				errMsg string
				err    error
			}, 1)

			go func() {
				output, errMsg, err := ExecCmdBySSH(sshClient, net.ParseIP(host), command.Command)
				resultChan <- struct {
					output string
					errMsg string
					err    error
				}{output, errMsg, err}
			}()

			var output string
			var cmdErrMsg string
			var cmdErr error

			// 等待命令执行结果或超时
			select {
			case res := <-resultChan:
				output, cmdErrMsg, cmdErr = res.output, res.errMsg, res.err
			case <-ctx.Done():
				cmdErr = fmt.Errorf("命令执行超时（%d秒）", command.Timeout)
				cmdErrMsg = "执行超时"
			}

			result.EndTime = time.Now()
			result.Duration = result.EndTime.Sub(result.StartTime).Seconds()

			if cmdErr != nil {
				logger.Log.Errorf("主机 %s 执行命令失败: %s", host, cmdErrMsg)
				hostStat.FailedVMs++
				stats.FailedVMs++
				vmDetail.Status = "失败"
				vmDetail.ErrorMsg = cmdErrMsg
				execErrors = append(execErrors, fmt.Sprintf("主机 %s 执行命令失败: %s", host, cmdErrMsg))

				result.Error = cmdErrMsg
				result.ExitCode = 1

				// 保存命令历史
				if command.SaveHistory {
					saveCommandHistory(host, command.Command, output, false)
				}
			} else {
				// 应用过滤器
				if command.Filter != "" {
					output = filterOutput(output, command.Filter)
				}

				result.Output = output
				result.ExitCode = 0

				logger.WithFields(logrus.Fields{
					"host":     host,
					"command":  command.Command,
					"duration": fmt.Sprintf("%.2fs", result.Duration),
				}).Info("命令执行成功")

				hostStat.SuccessVMs++
				stats.SuccessVMs++
				vmDetail.Status = "成功"

				// 保存命令历史
				if command.SaveHistory {
					saveCommandHistory(host, command.Command, output, true)
				}
			}

			resultsMutex.Lock()
			commandResults = append(commandResults, result)
			resultsMutex.Unlock()
		}(host, &hostStat, &vmDetail)
	}
	jobGroup.Wait()

	// 更新统计信息
	stats.EndTime = time.Now()
	stats.Duration = stats.EndTime.Sub(stats.StartTime)

	// 格式化并输出结果
	formattedOutput := formatOutput(commandResults, command.Format)
	fmt.Println(formattedOutput)

	// 输出统计信息
	logger.Log.Infof("命令执行完成，总计 %d 台主机，成功 %d 台，失败 %d 台，跳过 %d 台，总耗时 %.2f 秒",
		stats.TotalHosts, stats.SuccessVMs, stats.FailedVMs, stats.SkippedVMs, stats.Duration.Seconds())

	if len(execErrors) > 0 {
		return fmt.Errorf("部分主机执行命令失败: %s", strings.Join(execErrors, "; "))
	}

	return nil
}

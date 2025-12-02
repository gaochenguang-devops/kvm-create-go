package utils

import (
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
	"vm/logger"
	"vm/variable"

	"github.com/sirupsen/logrus"
)

// 主机状态结构体
type HostStatus struct {
	IP        string
	IsAlive   bool
	Latency   time.Duration
	ErrorMsg  string
	Timestamp time.Time
}

// 虚拟机状态结构体
type VMStatus struct {
	HostIP    string
	Hostname  string
	IP        string
	IsAlive   bool
	IsCreated bool   // 是否已在宿主机上创建
	VMState   string // 虚拟机状态: running, shut off, paused等
	Latency   time.Duration
	ErrorMsg  string
	Timestamp time.Time
}

// 检测结果汇总
type MonitorResult struct {
	TotalHosts   int
	AliveHosts   int
	DeadHosts    int
	TotalVMs     int
	AliveVMs     int
	DeadVMs      int
	CreatedVMs   int // 已创建的虚拟机数量
	UncreatedVMs int // 未创建的虚拟机数量
	HostsStatus  []HostStatus
	VMsStatus    []VMStatus
	StartTime    time.Time
	EndTime      time.Time
	Duration     time.Duration
}

// 使用ICMP ping检测主机是否存活
func pingHost(ip string, timeoutMs int) (bool, time.Duration, error) {
	// 根据操作系统选择ping命令参数
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// Windows系统下的ping命令 - 使用传入的超时值
		cmd = exec.Command("ping", "-n", "1", "-w", fmt.Sprintf("%d", timeoutMs), ip)
	} else {
		// Linux/Unix系统下的ping命令 - 使用传入的超时值(毫秒)
		cmd = exec.Command("ping", "-c", "1", "-W", fmt.Sprintf("%d", timeoutMs), ip)
	}

	// 记录开始时间
	start := time.Now()

	// 执行ping命令
	output, err := cmd.CombinedOutput()

	// 计算耗时
	latency := time.Since(start)

	// 检查ping命令是否成功执行
	if err != nil {
		return false, 0, fmt.Errorf("ping失败: %v", err)
	}

	// 检查输出中是否包含成功的响应
	outputStr := string(output)
	if runtime.GOOS == "windows" {
		return strings.Contains(outputStr, "TTL="), latency, nil
	} else {
		return strings.Contains(outputStr, "0% packet loss"), latency, nil
	}
}

// 检测宿主机是否存活
func CheckHostsAlive(hosts []string, concurrency int, timeoutMs int) *MonitorResult {
	result := &MonitorResult{
		TotalHosts:  len(hosts),
		StartTime:   time.Now(),
		HostsStatus: make([]HostStatus, 0, len(hosts)),
	}

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, concurrency)
	var resultMutex sync.Mutex

	for _, host := range hosts {
		wg.Add(1)
		semaphore <- struct{}{} // 获取信号量

		go func(ip string) {
			defer func() {
				<-semaphore // 释放信号量
				wg.Done()
			}()

			status := HostStatus{
				IP:        ip,
				Timestamp: time.Now(),
			}

			isAlive, latency, err := pingHost(ip, timeoutMs)
			status.IsAlive = isAlive
			status.Latency = latency

			if err != nil {
				status.ErrorMsg = err.Error()
				logger.WithFields(logrus.Fields{
					"host":  ip,
					"error": err,
				}).Debug("主机检测失败")
			}

			resultMutex.Lock()
			if status.IsAlive {
				result.AliveHosts++
				logger.WithFields(logrus.Fields{
					"host":    ip,
					"latency": latency,
				}).Info("主机在线")
			} else {
				result.DeadHosts++
				logger.WithFields(logrus.Fields{
					"host": ip,
				}).Warn("主机离线")
			}
			result.HostsStatus = append(result.HostsStatus, status)
			resultMutex.Unlock()
		}(host)
	}

	wg.Wait()
	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)

	return result
}

// 检测特定宿主机下的所有虚拟机是否存活
func CheckVMsAlive(pms map[string][]variable.Vm, hosts []string, concurrency int, timeoutMs int) *MonitorResult {
	result := &MonitorResult{
		TotalHosts:  len(hosts),
		StartTime:   time.Now(),
		HostsStatus: make([]HostStatus, 0, len(hosts)),
		VMsStatus:   make([]VMStatus, 0),
	}

	var resultMutex sync.Mutex
	var wg sync.WaitGroup

	// 第一步：先并发检测所有宿主机状态
	hostStatusMap := make(map[string]HostStatus)
	hostSemaphore := make(chan struct{}, concurrency)

	for _, host := range hosts {
		wg.Add(1)
		hostSemaphore <- struct{}{} // 获取信号量

		go func(hostIP string) {
			defer func() {
				<-hostSemaphore // 释放信号量
				wg.Done()
			}()

			hostStatus := HostStatus{
				IP:        hostIP,
				Timestamp: time.Now(),
			}

			isAlive, latency, err := pingHost(hostIP, timeoutMs)
			hostStatus.IsAlive = isAlive
			hostStatus.Latency = latency

			if err != nil {
				hostStatus.ErrorMsg = err.Error()
			}

			resultMutex.Lock()
			hostStatusMap[hostIP] = hostStatus // 保存宿主机状态以供后续使用
			if hostStatus.IsAlive {
				result.AliveHosts++
				logger.WithFields(logrus.Fields{
					"host":    hostIP,
					"latency": latency,
				}).Info("宿主机在线")
			} else {
				result.DeadHosts++
				logger.WithFields(logrus.Fields{
					"host": hostIP,
				}).Warn("宿主机离线")
			}
			result.HostsStatus = append(result.HostsStatus, hostStatus)
			resultMutex.Unlock()
		}(host)
	}

	// 等待所有宿主机检测完成
	wg.Wait()

	// 第二步：并发检测虚拟机状态
	vmSemaphore := make(chan struct{}, concurrency*2) // 虚拟机检测可以用更高的并发

	for hostIP, hostStatus := range hostStatusMap {
		if vms, ok := pms[hostIP]; ok {
			for _, vm := range vms {
				if len(vm.Ip) > 0 {
					vmIP := vm.Ip[0].Mip

					// 如果宿主机已离线，直接标记VM为离线
					if !hostStatus.IsAlive {
						resultMutex.Lock()
						result.TotalVMs++
						result.DeadVMs++

						vmStatus := VMStatus{
							HostIP:    hostIP,
							Hostname:  vm.Hostname,
							IP:        vmIP,
							IsAlive:   false,
							ErrorMsg:  "宿主机离线",
							Timestamp: time.Now(),
						}

						result.VMsStatus = append(result.VMsStatus, vmStatus)
						logger.WithFields(logrus.Fields{
							"host":  hostIP,
							"vm":    vm.Hostname,
							"vm_ip": vmIP,
						}).Debug("虚拟机离线(宿主机离线)")
						resultMutex.Unlock()
						continue
					}

					// 宿主机在线，检测虚拟机
					wg.Add(1)
					vmSemaphore <- struct{}{} // 获取信号量

					go func(hostIP, vmHostname, vmIP string) {
						defer func() {
							<-vmSemaphore // 释放信号量
							wg.Done()
						}()

						resultMutex.Lock()
						result.TotalVMs++
						resultMutex.Unlock()

						// 检测虚拟机是否存活
						vmIsAlive, vmLatency, vmErr := pingHost(vmIP, timeoutMs)

						vmStatus := VMStatus{
							HostIP:    hostIP,
							Hostname:  vmHostname,
							IP:        vmIP,
							IsAlive:   vmIsAlive,
							Latency:   vmLatency,
							Timestamp: time.Now(),
						}

						if vmErr != nil {
							vmStatus.ErrorMsg = vmErr.Error()
						}

						resultMutex.Lock()
						if vmStatus.IsAlive {
							result.AliveVMs++
							logger.WithFields(logrus.Fields{
								"host":    hostIP,
								"vm":      vmHostname,
								"vm_ip":   vmIP,
								"latency": vmLatency,
							}).Info("虚拟机在线")
						} else {
							result.DeadVMs++
							logger.WithFields(logrus.Fields{
								"host":  hostIP,
								"vm":    vmHostname,
								"vm_ip": vmIP,
							}).Warn("虚拟机离线")
						}

						result.VMsStatus = append(result.VMsStatus, vmStatus)
						resultMutex.Unlock()
					}(hostIP, vm.Hostname, vmIP)
				}
			}
		}
	}

	wg.Wait()
	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)

	return result
}

// 根据虚拟机IP直接检测虚拟机是否存活
func CheckVMsAliveByVMIP(pms map[string][]variable.Vm, vmIPs []string, concurrency int, timeoutMs int) *MonitorResult {
	result := &MonitorResult{
		StartTime:   time.Now(),
		HostsStatus: make([]HostStatus, 0),
		VMsStatus:   make([]VMStatus, 0),
	}

	var resultMutex sync.Mutex
	var wg sync.WaitGroup

	// 构建虚拟机IP到虚拟机信息的映射
	vmIPToVMInfo := make(map[string]struct {
		hostIP   string
		hostname string
	})

	for hostIP, vms := range pms {
		for _, vm := range vms {
			for _, ip := range vm.Ip {
				if ip.Mip != "" {
					vmIPToVMInfo[ip.Mip] = struct {
						hostIP   string
						hostname string
					}{
						hostIP:   hostIP,
						hostname: vm.Hostname,
					}
				}
			}
		}
	}

	result.TotalVMs = len(vmIPs)

	// 并发检测虚拟机
	vmSemaphore := make(chan struct{}, concurrency)

	for _, vmIP := range vmIPs {
		wg.Add(1)
		vmSemaphore <- struct{}{} // 获取信号量

		go func(vmIP string) {
			defer func() {
				<-vmSemaphore // 释放信号量
				wg.Done()
			}()

			vmInfo, ok := vmIPToVMInfo[vmIP]
			if !ok {
				// 虚拟机IP不在配置中
				resultMutex.Lock()
				result.DeadVMs++
				vmStatus := VMStatus{
					IP:        vmIP,
					IsAlive:   false,
					ErrorMsg:  "虚拟机IP不在配置中",
					Timestamp: time.Now(),
				}
				result.VMsStatus = append(result.VMsStatus, vmStatus)
				resultMutex.Unlock()
				return
			}

			// 检测虚拟机是否存活
			vmIsAlive, vmLatency, vmErr := pingHost(vmIP, timeoutMs)

			vmStatus := VMStatus{
				HostIP:    vmInfo.hostIP,
				Hostname:  vmInfo.hostname,
				IP:        vmIP,
				IsAlive:   vmIsAlive,
				Latency:   vmLatency,
				Timestamp: time.Now(),
			}

			if vmErr != nil {
				vmStatus.ErrorMsg = vmErr.Error()
			}

			resultMutex.Lock()
			if vmStatus.IsAlive {
				result.AliveVMs++
				logger.WithFields(logrus.Fields{
					"host":    vmInfo.hostIP,
					"vm":      vmInfo.hostname,
					"vm_ip":   vmIP,
					"latency": vmLatency,
				}).Info("虚拟机在线")
			} else {
				result.DeadVMs++
				logger.WithFields(logrus.Fields{
					"host":  vmInfo.hostIP,
					"vm":    vmInfo.hostname,
					"vm_ip": vmIP,
				}).Warn("虚拟机离线")
			}

			result.VMsStatus = append(result.VMsStatus, vmStatus)
			resultMutex.Unlock()
		}(vmIP)
	}

	wg.Wait()
	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)

	return result
}

// 检测特定宿主机上虚拟机是否已创建，并检测虚拟机是否存活
func CheckVMCreated(pms map[string][]variable.Vm, hosts []string, user string, password string, port int, sf bool, concurrency int, timeoutMs int) *MonitorResult {
	result := &MonitorResult{
		TotalHosts:  len(hosts),
		StartTime:   time.Now(),
		HostsStatus: make([]HostStatus, 0, len(hosts)),
		VMsStatus:   make([]VMStatus, 0),
	}

	var resultMutex sync.Mutex
	var wg sync.WaitGroup
	hostSemaphore := make(chan struct{}, concurrency)

	// 首先检测所有宿主机SSH连接
	for _, hostIP := range hosts {
		wg.Add(1)
		hostSemaphore <- struct{}{} // 获取信号量

		go func(hostIP string) {
			defer func() {
				<-hostSemaphore // 释放信号量
				wg.Done()
			}()

			hostStatus := HostStatus{
				IP:        hostIP,
				Timestamp: time.Now(),
			}

			// 建立SSH连接
			sshClient, errMsg, err := GetSSHConect(net.ParseIP(hostIP), user, port, password, sf)
			if err != nil {
				hostStatus.IsAlive = false
				hostStatus.ErrorMsg = fmt.Sprintf("SSH连接失败: %s, %v", errMsg, err)

				resultMutex.Lock()
				result.DeadHosts++
				result.HostsStatus = append(result.HostsStatus, hostStatus)
				logger.WithFields(logrus.Fields{
					"host":  hostIP,
					"error": err,
				}).Warn("宿主机SSH连接失败")
				resultMutex.Unlock()
				return
			}
			defer sshClient.Close()

			// SSH连接成功，宿主机在线
			hostStatus.IsAlive = true
			resultMutex.Lock()
			result.AliveHosts++
			result.HostsStatus = append(result.HostsStatus, hostStatus)
			resultMutex.Unlock()
			logger.WithFields(logrus.Fields{
				"host": hostIP,
			}).Info("宿主机SSH连接成功")

			// 查询所有虚拟机状态 (virsh list --all)
			cmd := "virsh list --all --name"
			createdVMs, stderr, err := ExecCmdBySSH(sshClient, net.ParseIP(hostIP), cmd)
			if err != nil {
				logger.WithFields(logrus.Fields{
					"host":   hostIP,
					"error":  err,
					"stderr": stderr,
				}).Warn("获取虚拟机列表失败")
				return
			}

			// 将创建的虚拟机名转换为map，便于快速查找
			createdVMMap := make(map[string]bool)
			for _, vmName := range strings.Split(strings.TrimSpace(createdVMs), "\n") {
				if vmName != "" {
					createdVMMap[vmName] = true
				}
			}

			// 获取虚拟机状态详情
			cmd = "virsh list --all"
			vmListOutput, stderr, err := ExecCmdBySSH(sshClient, net.ParseIP(hostIP), cmd)
			if err != nil {
				logger.WithFields(logrus.Fields{
					"host":   hostIP,
					"error":  err,
					"stderr": stderr,
				}).Warn("获取虚拟机状态失败")
				return
			}

			// 解析虚拟机状态输出，提取状态信息
			vmStateMap := parseVirshListOutput(vmListOutput)

			// 创建虚拟机ping检测的信号量
			vmPingSemaphore := make(chan struct{}, concurrency*2)
			var vmPingWg sync.WaitGroup

			// 检查参数文件中每一台虚拟机是否已创建
			if vms, ok := pms[hostIP]; ok {
				for _, vm := range vms {
					vmStatus := VMStatus{
						HostIP:    hostIP,
						Hostname:  vm.Hostname,
						Timestamp: time.Now(),
					}

					if len(vm.Ip) > 0 {
						vmStatus.IP = vm.Ip[0].Mip
					}

					// 检查是否已创建
					if _, exists := createdVMMap[vm.Hostname]; exists {
						vmStatus.IsCreated = true

						// 获取虚拟机状态
						if state, ok := vmStateMap[vm.Hostname]; ok {
							vmStatus.VMState = state
						}

						// 如果虚拟机有IP且状态为running，进行ping测试
						if vmStatus.IP != "" && vmStatus.VMState == "running" {
							// 创建一个本地副本用于goroutine
							statusCopy := vmStatus

							// 在新的goroutine中执行ping测试
							vmPingWg.Add(1)
							vmPingSemaphore <- struct{}{}

							go func() {
								defer func() {
									<-vmPingSemaphore
									vmPingWg.Done()
								}()

								// 进行ping测试
								isAlive, latency, pingErr := pingHost(statusCopy.IP, timeoutMs)

								resultMutex.Lock()
								defer resultMutex.Unlock()

								// 找到原始VM Status并更新
								for i := range result.VMsStatus {
									if result.VMsStatus[i].HostIP == statusCopy.HostIP &&
										result.VMsStatus[i].Hostname == statusCopy.Hostname {
										result.VMsStatus[i].IsAlive = isAlive
										result.VMsStatus[i].Latency = latency

										if pingErr != nil {
											result.VMsStatus[i].ErrorMsg = pingErr.Error()
										}

										if isAlive {
											result.AliveVMs++
											logger.WithFields(logrus.Fields{
												"host":    statusCopy.HostIP,
												"vm":      statusCopy.Hostname,
												"vm_ip":   statusCopy.IP,
												"latency": latency,
											}).Info("虚拟机在线")
										} else {
											result.DeadVMs++
											logger.WithFields(logrus.Fields{
												"host":  statusCopy.HostIP,
												"vm":    statusCopy.Hostname,
												"vm_ip": statusCopy.IP,
											}).Warn("虚拟机离线")
										}
										break
									}
								}
							}()
						} else {
							// 虚拟机没有IP或状态不是running，标记为离线
							vmStatus.IsAlive = false
							vmStatus.ErrorMsg = "虚拟机无IP或未运行"

							resultMutex.Lock()
							result.DeadVMs++
							resultMutex.Unlock()
						}

						resultMutex.Lock()
						result.CreatedVMs++
						resultMutex.Unlock()

						logger.WithFields(logrus.Fields{
							"host":     hostIP,
							"vm":       vm.Hostname,
							"vm_state": vmStatus.VMState,
						}).Info("虚拟机已创建")
					} else {
						vmStatus.IsCreated = false
						vmStatus.IsAlive = false
						vmStatus.ErrorMsg = "虚拟机未创建"

						resultMutex.Lock()
						result.UncreatedVMs++
						result.DeadVMs++
						resultMutex.Unlock()

						logger.WithFields(logrus.Fields{
							"host": hostIP,
							"vm":   vm.Hostname,
						}).Warn("虚拟机未创建")
					}

					resultMutex.Lock()
					result.TotalVMs++
					result.VMsStatus = append(result.VMsStatus, vmStatus)
					resultMutex.Unlock()
				}
			}

			// 等待所有虚拟机ping检测完成
			vmPingWg.Wait()

		}(hostIP)
	}

	wg.Wait()
	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)

	return result
}

// 解析virsh list --all命令的输出，提取虚拟机状态
func parseVirshListOutput(output string) map[string]string {
	result := make(map[string]string)
	lines := strings.Split(output, "\n")

	// 跳过表头 (前两行)
	for i := 2; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}

		// 解析行内容，提取ID、名称和状态
		// 格式示例: " 1     test-vm               running"
		//          " -     another-vm             shut off"
		fields := strings.Fields(line)
		if len(fields) >= 3 {
			vmName := fields[1]
			vmState := strings.Join(fields[2:], " ") // 状态可能包含空格
			result[vmName] = vmState
		}
	}

	return result
}

// 格式化输出监控结果，添加虚拟机创建状态
func FormatMonitorResult(result *MonitorResult, showType string) string {
	var output strings.Builder

	// 输出总体统计信息
	output.WriteString(fmt.Sprintf("检测开始时间: %s\n", result.StartTime.Format("2006-01-02 15:04:05")))
	output.WriteString(fmt.Sprintf("检测结束时间: %s\n", result.EndTime.Format("2006-01-02 15:04:05")))
	output.WriteString(fmt.Sprintf("检测总耗时: %.2f秒\n\n", result.Duration.Seconds()))

	if showType == "pm" || showType == "all" {
		// 输出宿主机状态
		output.WriteString("宿主机状态统计:\n")
		output.WriteString(fmt.Sprintf("总数: %d, 在线: %d, 离线: %d\n\n", result.TotalHosts, result.AliveHosts, result.DeadHosts))
		output.WriteString(fmt.Sprintf("%-16s | %-8s | %-12s | %s\n", "宿主机IP", "状态", "延迟", "错误信息"))
		output.WriteString(strings.Repeat("-", 90) + "\n")

		for _, host := range result.HostsStatus {
			status := "离线"
			latency := "-"
			if host.IsAlive {
				status = "在线"
				latency = fmt.Sprintf("%.2fms", float64(host.Latency.Microseconds())/1000.0)
			}
			output.WriteString(fmt.Sprintf("%-16s | %-8s | %-12s | %s\n",
				host.IP, status, latency, host.ErrorMsg))
		}
		output.WriteString("\n")
	}

	if showType == "vm" || showType == "all" {
		// 输出虚拟机状态
		output.WriteString("虚拟机状态统计:\n")
		// 增加虚拟机创建状态统计
		if result.CreatedVMs > 0 || result.UncreatedVMs > 0 {
			output.WriteString(fmt.Sprintf("总数: %d, 在线: %d, 离线: %d, 已创建: %d, 未创建: %d\n\n",
				result.TotalVMs, result.AliveVMs, result.DeadVMs, result.CreatedVMs, result.UncreatedVMs))
			output.WriteString(fmt.Sprintf("%-16s | %-22s | %-16s | %-6s | %-8s | %-12s | %-12s | %s\n",
				"宿主机IP", "虚拟机名", "虚拟机IP", "存活", "已创建", "状态", "延迟", "错误信息"))
			output.WriteString(strings.Repeat("-", 120) + "\n")
		} else {
			output.WriteString(fmt.Sprintf("总数: %d, 在线: %d, 离线: %d\n\n",
				result.TotalVMs, result.AliveVMs, result.DeadVMs))
			output.WriteString(fmt.Sprintf("%-16s | %-22s | %-16s | %-6s | %-12s | %s\n",
				"宿主机IP", "虚拟机名", "虚拟机IP", "状态", "延迟", "错误信息"))
			output.WriteString(strings.Repeat("-", 100) + "\n")
		}

		for _, vm := range result.VMsStatus {
			aliveStatus := "离线"
			createdStatus := "-"
			vmState := "-"
			latency := "-"

			if vm.IsAlive {
				aliveStatus = "在线"
				latency = fmt.Sprintf("%.2fms", float64(vm.Latency.Microseconds())/1000.0)
			}

			// 显示虚拟机创建状态和虚拟机状态
			if vm.IsCreated {
				createdStatus = "是"
				vmState = vm.VMState
				if vmState == "" {
					vmState = "-"
				}
			} else {
				createdStatus = "否"
			}

			if result.CreatedVMs > 0 || result.UncreatedVMs > 0 {
				output.WriteString(fmt.Sprintf("%-16s | %-22s | %-16s | %-6s | %-8s | %-12s | %-12s | %s\n",
					vm.HostIP, vm.Hostname, vm.IP, aliveStatus, createdStatus, vmState, latency, vm.ErrorMsg))
			} else {
				output.WriteString(fmt.Sprintf("%-16s | %-22s | %-16s | %-6s | %-12s | %s\n",
					vm.HostIP, vm.Hostname, vm.IP, aliveStatus, latency, vm.ErrorMsg))
			}
		}
	}

	return output.String()
}

// 获取指定主机的IP列表
func GetHostIPs(pms map[string][]variable.Vm, hosts string) ([]string, error) {
	if hosts == "all" {
		// 返回所有宿主机IP
		var allHosts []string
		for host := range pms {
			allHosts = append(allHosts, host)
		}
		return allHosts, nil
	} else {
		// 解析指定的主机IP列表
		ipList, err := TransferToIPList(hosts)
		if err != nil {
			return nil, err
		}

		// 验证IP格式
		normal, abor := ValidateIPStr(ipList)
		if len(abor) > 0 {
			return nil, fmt.Errorf("无效的IP地址: %s", strings.Join(abor, ", "))
		}

		return normal, nil
	}
}

// 检查指定IP地址是否在参数文件中
func CheckHostsInParams(pms map[string][]variable.Vm, hosts []string) []string {
	var validHosts []string

	for _, host := range hosts {
		if _, ok := pms[host]; ok {
			validHosts = append(validHosts, host)
		} else {
			logger.WithField("host", host).Warn("主机不在参数文件中")
		}
	}

	return validHosts
}

// 获取参数文件中的宿主机信息
func GetPmsAndOsMap(configFile string) (map[string][]variable.Vm, map[string]string, error) {
	// 读取参数文件
	pms, err := ObtainVmFromExcel(configFile)
	if err != nil {
		return nil, nil, fmt.Errorf("读取参数文件失败: %v", err)
	}

	// 返回空的OS映射，因为监控功能不需要它
	osMap := make(map[string]string)
	return pms, osMap, nil
}

package utils

import (
	"fmt"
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
	Latency   time.Duration
	ErrorMsg  string
	Timestamp time.Time
}

// 检测结果汇总
type MonitorResult struct {
	TotalHosts  int
	AliveHosts  int
	DeadHosts   int
	TotalVMs    int
	AliveVMs    int
	DeadVMs     int
	HostsStatus []HostStatus
	VMsStatus   []VMStatus
	StartTime   time.Time
	EndTime     time.Time
	Duration    time.Duration
}

// 使用ICMP ping检测主机是否存活
func pingHost(ip string) (bool, time.Duration, error) {
	// 根据操作系统选择ping命令参数
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// Windows系统下的ping命令
		cmd = exec.Command("ping", "-n", "3", "-w", "1000", ip)
	} else {
		// Linux/Unix系统下的ping命令
		cmd = exec.Command("ping", "-c", "3", "-W", "1", ip)
	}

	// 记录开始时间
	start := time.Now()

	// 执行ping命令
	output, err := cmd.CombinedOutput()

	// 计算耗时
	latency := time.Since(start) / 3 // 平均延迟

	// 检查ping命令是否成功执行
	if err != nil {
		return false, 0, fmt.Errorf("ping失败: %v", err)
	}

	// 检查输出中是否包含成功的响应
	outputStr := string(output)
	if runtime.GOOS == "windows" {
		return strings.Contains(outputStr, "TTL="), latency, nil
	} else {
		return strings.Contains(outputStr, " 0% packet loss"), latency, nil
	}
}

// 检测宿主机是否存活
func CheckHostsAlive(hosts []string, concurrency int) *MonitorResult {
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

			isAlive, latency, err := pingHost(ip)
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
func CheckVMsAlive(pms map[string][]variable.Vm, hosts []string, concurrency int) *MonitorResult {
	result := &MonitorResult{
		TotalHosts:  len(hosts),
		StartTime:   time.Now(),
		HostsStatus: make([]HostStatus, 0, len(hosts)),
		VMsStatus:   make([]VMStatus, 0),
	}

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, concurrency)
	var resultMutex sync.Mutex

	// 首先检测宿主机是否存活
	for _, host := range hosts {
		wg.Add(1)
		semaphore <- struct{}{} // 获取信号量

		go func(hostIP string) {
			defer func() {
				<-semaphore // 释放信号量
				wg.Done()
			}()

			hostStatus := HostStatus{
				IP:        hostIP,
				Timestamp: time.Now(),
			}

			isAlive, latency, err := pingHost(hostIP)
			hostStatus.IsAlive = isAlive
			hostStatus.Latency = latency

			resultMutex.Lock()
			if hostStatus.IsAlive {
				result.AliveHosts++
				logger.WithFields(logrus.Fields{
					"host":    hostIP,
					"latency": latency,
				}).Info("宿主机在线")

				// 如果宿主机存活，检测其上的虚拟机
				if vms, ok := pms[hostIP]; ok {
					for _, vm := range vms {
						// 只检测有IP的虚拟机
						if len(vm.Ip) > 0 {
							vmIP := vm.Ip[0].Mip
							result.TotalVMs++

							// 检测虚拟机是否存活
							vmIsAlive, vmLatency, vmErr := pingHost(vmIP)

							vmStatus := VMStatus{
								HostIP:    hostIP,
								Hostname:  vm.Hostname,
								IP:        vmIP,
								IsAlive:   vmIsAlive,
								Latency:   vmLatency,
								Timestamp: time.Now(),
							}

							if vmErr != nil {
								vmStatus.ErrorMsg = vmErr.Error()
							}

							if vmStatus.IsAlive {
								result.AliveVMs++
								logger.WithFields(logrus.Fields{
									"host":    hostIP,
									"vm":      vm.Hostname,
									"vm_ip":   vmIP,
									"latency": vmLatency,
								}).Info("虚拟机在线")
							} else {
								result.DeadVMs++
								logger.WithFields(logrus.Fields{
									"host":  hostIP,
									"vm":    vm.Hostname,
									"vm_ip": vmIP,
								}).Warn("虚拟机离线")
							}

							result.VMsStatus = append(result.VMsStatus, vmStatus)
						}
					}
				}
			} else {
				result.DeadHosts++
				if err != nil {
					hostStatus.ErrorMsg = err.Error()
				}
				logger.WithFields(logrus.Fields{
					"host": hostIP,
				}).Warn("宿主机离线")

				// 如果宿主机不存活，其上的虚拟机也标记为不存活
				if vms, ok := pms[hostIP]; ok {
					for _, vm := range vms {
						if len(vm.Ip) > 0 {
							vmIP := vm.Ip[0].Mip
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
							}).Warn("虚拟机离线(宿主机离线)")
						}
					}
				}
			}

			result.HostsStatus = append(result.HostsStatus, hostStatus)
			resultMutex.Unlock()
		}(host)
	}

	wg.Wait()
	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)

	return result
}

// 格式化输出监控结果
func FormatMonitorResult(result *MonitorResult, showType string) string {
	var output strings.Builder

	// 输出总体统计信息
	output.WriteString("检测开始时间: " + result.StartTime.Format("2006-01-02 15:04:05") + "\n")
	output.WriteString("检测结束时间: " + result.EndTime.Format("2006-01-02 15:04:05") + "\n")
	output.WriteString("检测总耗时: " + fmt.Sprintf("%.2f秒\n\n", result.Duration.Seconds()))

	if showType == "pm" || showType == "all" {
		// 输出宿主机状态
		output.WriteString("宿主机状态统计:\n")
		output.WriteString(fmt.Sprintf("总数: %d, 在线: %d, 离线: %d\n\n", result.TotalHosts, result.AliveHosts, result.DeadHosts))
		output.WriteString(fmt.Sprintf("%-15s %-6s %-10s %s\n", "宿主机IP", "状态", "延迟", "错误信息"))
		output.WriteString(strings.Repeat("-", 60) + "\n")

		for _, host := range result.HostsStatus {
			status := "离线"
			latency := "-"
			if host.IsAlive {
				status = "在线"
				latency = fmt.Sprintf("%.2fms", float64(host.Latency.Microseconds())/1000.0)
			}
			output.WriteString(fmt.Sprintf("%-15s %-6s %-10s %s\n", host.IP, status, latency, host.ErrorMsg))
		}
		output.WriteString("\n")
	}

	if showType == "vm" || showType == "all" {
		// 输出虚拟机状态
		output.WriteString("虚拟机状态统计:\n")
		output.WriteString(fmt.Sprintf("总数: %d, 在线: %d, 离线: %d\n\n", result.TotalVMs, result.AliveVMs, result.DeadVMs))
		output.WriteString(fmt.Sprintf("%-15s %-20s %-15s %-6s %-10s %s\n", "宿主机IP", "虚拟机名", "虚拟机IP", "状态", "延迟", "错误信息"))
		output.WriteString(strings.Repeat("-", 80) + "\n")

		for _, vm := range result.VMsStatus {
			status := "离线"
			latency := "-"
			if vm.IsAlive {
				status = "在线"
				latency = fmt.Sprintf("%.2fms", float64(vm.Latency.Microseconds())/1000.0)
			}
			output.WriteString(fmt.Sprintf("%-15s %-20s %-15s %-6s %-10s %s\n", vm.HostIP, vm.Hostname, vm.IP, status, latency, vm.ErrorMsg))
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
func GetPmsAndOsMap() (map[string][]variable.Vm, map[string]string, error) {
	// 读取参数文件
	pms, err := ObtainVmFromExcel("./parameter.xlsx")
	if err != nil {
		return nil, nil, fmt.Errorf("读取参数文件失败: %v", err)
	}

	// 返回空的OS映射，因为监控功能不需要它
	osMap := make(map[string]string)
	return pms, osMap, nil
}

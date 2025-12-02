package utils

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"time"
	"vm/logger"
	"vm/variable"

	"github.com/360EntSecGroup-Skylar/excelize"
	"github.com/mitchellh/go-homedir"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const (
	Md5sumCmd = "sudo md5sum %s | cut -d\" \" -f1"
)

// RemoveNewLine 从字符串中移除所有换行符
// 用于格式化命令输出结果或清理文本数据
// input: 输入字符串
// 返回: 不包含换行符的字符串
func RemoveNewLine(input string) string {
	return strings.ReplaceAll(input, "\n", "")
}

// MD5 计算输入字节切片的MD5哈希值
// 常用于计算文件内容或数据的校验和
// body: 输入字节数组
// 返回: MD5哈希值的十六进制字符串表示
func MD5(body []byte) string {
	bytes := md5.Sum(body) // #nosec
	return hex.EncodeToString(bytes[:])
}

// FileMD5 计算指定文件的MD5校验和
// path: 文件路径
// 返回: 文件的MD5哈希值(字符串)和可能的错误
func FileMD5(path string) (string, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("打开文件失败: %w", err)
	}
	defer file.Close()

	m := md5.New() // #nosec
	if _, err := io.Copy(m, file); err != nil {
		return "", fmt.Errorf("计算MD5时发生错误: %w", err)
	}

	fileMd5 := fmt.Sprintf("%x", m.Sum(nil))
	return fileMd5, nil
}

// localMd5Sum 获取本机文件的MD5校验和
// 使用FileMD5函数计算文件哈希值并去除换行符
// localPath: 本地文件路径
// 返回: MD5校验和(字符串)和可能的错误
func localMd5Sum(localPath string) (string, error) {
	md5, err := FileMD5(localPath)
	if err != nil {
		logger.Log.Errorf("计算本地文件MD5失败: %v", err)
		return "", fmt.Errorf("计算本地文件[%s]MD5失败: %w", localPath, err)
	}
	return RemoveNewLine(md5), nil
}

// remoteMd5Sum 获取远程服务器上文件的MD5校验和
// 通过SSH执行md5sum命令获取远程文件的哈希值
// sshClient: SSH客户端连接
// host: 远程主机IP
// remoteFilePath: 远程文件路径
// 返回: MD5校验和字符串，如果出错则返回空字符串
func remoteMd5Sum(sshClient *ssh.Client, host net.IP, remoteFilePath string) string {
	cmd := fmt.Sprintf(Md5sumCmd, remoteFilePath)
	remoteMD5, stderr, err := ExecCmdBySSH(sshClient, host, cmd)
	if err != nil {
		logger.Log.Errorf("无法获取远端文件md5 (%s) on host[%s]: %v, stderr: %s",
			remoteFilePath, host, err, stderr)
		return ""
	}
	return strings.ReplaceAll(remoteMD5, "\n", "")
}

// ExecCmdBySSH 通过SSH连接在远程服务器上执行命令
// 创建SSH会话并执行命令，捕获标准输出和错误输出
// sshClient: SSH客户端连接
// host: 远程主机IP
// cmd: 要执行的命令
// 返回:
//   - stdout: 命令的标准输出
//   - stderr: 命令的错误输出
//   - err: 执行中遇到的错误
func ExecCmdBySSH(sshClient *ssh.Client, host net.IP, cmd string) (stdout, stderr string, err error) {
	session, err := sshClient.NewSession()
	if err != nil {
		errMsg := fmt.Sprintf("SSH会话创建失败: %v", err)
		logger.Log.Error(errMsg)
		return "", errMsg, err
	}
	defer session.Close()

	var stdoutBuf, stderrBuf bytes.Buffer
	session.Stdout = &stdoutBuf
	session.Stderr = &stderrBuf

	err = session.Run(cmd)
	if err != nil {
		stderr = strings.TrimSpace(stderrBuf.String())
		logger.Log.Errorf("执行命令[%v]失败: %v\n错误输出: %v", cmd, err, stderr)
		return stdoutBuf.String(), stderr, err
	} else {
		logger.Log.Debugf("命令[%s]执行成功", cmd)
	}

	return stdoutBuf.String(), stderrBuf.String(), nil
}

// ExecCmdLocally 在本地执行Shell命令
// 使用本地shell执行命令并捕获输出
// cmd: 要执行的命令
// 返回:
//   - stdout: 命令的标准输出
//   - stderr: 命令的错误输出
//   - err: 执行中遇到的错误
func ExecCmdLocally(cmd string) (stdout string, stderr string, err error) {
	// 根据操作系统选择适当的shell
	var shell, flag string
	if runtime.GOOS == "windows" {
		shell = "cmd"
		flag = "/c"
	} else {
		shell = "bash"
		flag = "-c"
	}

	// 创建命令对象
	cmds := exec.Command(shell, flag, cmd)
	var stdoutBuf, stderrBuf bytes.Buffer
	cmds.Stdout = &stdoutBuf
	cmds.Stderr = &stderrBuf

	// 执行命令
	err = cmds.Run()
	if err != nil {
		stderr = stderrBuf.String()
		logger.Log.Errorf("本地命令[%s]执行失败: %v\n错误输出: %s", cmd, err, stderr)
		return stdoutBuf.String(), stderr, err
	}

	logger.Log.Debugf("本地命令[%s]执行成功", cmd)
	return stdoutBuf.String(), stderrBuf.String(), nil
}

// CountDirFiles 统计目录下所有文件的数量
// 使用filepath.Walk递归遍历目录计算文件数量
// dirName: 目标目录路径
// 返回: 目录中的文件总数
func CountDirFiles(dirName string) int {
	var count int
	err := filepath.Walk(dirName, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			logger.Log.Warnf("访问路径[%s]时出错: %v", path, err)
			return nil // 继续遍历其他文件
		}
		if info != nil && !info.IsDir() {
			count++
		}
		return nil
	})
	if err != nil {
		logger.Log.Warnf("获取目录[%s]文件数量失败: %v", dirName, err)
		return 0
	}
	return count
}

// IsFileOrDirExist 通过SSH检查远程文件或目录是否存在
// 使用SFTP客户端查询文件状态
// sshClient: SSH客户端连接
// remoteFilePath: 远程文件或目录路径
// 返回: 如果文件不存在则返回error，存在则返回nil
func IsFileOrDirExist(sshClient *ssh.Client, remoteFilePath string) error {
	sftpClient, err := GetSFTPClient(sshClient)
	if err != nil {
		return fmt.Errorf("创建SFTP客户端失败: %w", err)
	}
	defer sftpClient.Close()

	_, err = sftpClient.Stat(remoteFilePath)
	if err != nil {
		logger.Log.Debugf("远程路径[%s]不存在: %v", remoteFilePath, err)
	} else {
		logger.Log.Debugf("远程路径[%s]存在", remoteFilePath)
	}
	return err
}

// IsDirExistCreate 检查远程目录是否存在，不存在则创建
// 使用SFTP客户端创建目录结构
// sshClient: SSH客户端连接
// remoteFilePath: 远程目录路径
// 返回: 可能发生的错误
func IsDirExistCreate(sshClient *ssh.Client, remoteFilePath string) error {
	sftpClient, err := GetSFTPClient(sshClient)
	if err != nil {
		return fmt.Errorf("创建SFTP客户端失败: %w", err)
	}
	defer sftpClient.Close()

	_, err = sftpClient.Stat(remoteFilePath)
	if err != nil {
		// 目录不存在，创建它
		if err := sftpClient.MkdirAll(remoteFilePath); err != nil {
			logger.Log.Errorf("创建远程目录[%s]失败: %v", remoteFilePath, err)
			return fmt.Errorf("创建远程目录失败: %w", err)
		} else {
			logger.Log.Debugf("目录[%s]创建成功", remoteFilePath)
		}
	} else {
		logger.Log.Debugf("目录[%s]已存在", remoteFilePath)
	}
	return nil
}

// IsFileExistCreate 检查远程文件是否存在，不存在则创建并写入内容
// 使用SFTP客户端创建文件并写入数据
// sshClient: SSH客户端连接
// remoteFilePath: 远程文件路径
// text: 要写入文件的内容
// 返回: 可能发生的错误
func IsFileExistCreate(sshClient *ssh.Client, remoteFilePath string, text string) error {
	sftpClient, err := GetSFTPClient(sshClient)
	if err != nil {
		return fmt.Errorf("创建SFTP客户端失败: %w", err)
	}
	defer sftpClient.Close()

	_, err = sftpClient.Stat(remoteFilePath)
	if err != nil {
		// 文件不存在，创建它
		f, err := sftpClient.Create(remoteFilePath)
		if err != nil {
			logger.Log.Errorf("创建远程文件[%s]失败: %v", remoteFilePath, err)
			return fmt.Errorf("创建远程文件失败: %w", err)
		}
		defer f.Close()

		logger.Log.Debugf("文件[%s]创建成功", remoteFilePath)

		if _, err := f.Write([]byte(text)); err != nil {
			logger.Log.Errorf("写入远程文件[%s]失败: %v", remoteFilePath, err)
			return fmt.Errorf("写入远程文件失败: %w", err)
		}
	} else {
		logger.Log.Debugf("文件[%s]已存在", remoteFilePath)
	}
	return nil
}

// LocalIsDirExistsCreate 检查本地目录是否存在，不存在则创建
// 使用os.MkdirAll创建目录及其父目录
// path: 本地目录路径
// 返回: 可能发生的错误
func LocalIsDirExistsCreate(path string) error {
	// 检查目录是否存在
	if _, err := os.Stat(path); os.IsNotExist(err) {
		// 目录不存在，创建它
		err := os.MkdirAll(path, 0755) // 0755是目录的权限
		if err != nil {
			logger.Log.Errorf("创建本地目录[%s]失败: %v", path, err)
			return fmt.Errorf("创建本地目录失败: %w", err)
		}
		logger.Log.Debugf("目录[%s]创建成功", path)
	} else if err != nil {
		logger.Log.Errorf("检查目录[%s]状态失败: %v", path, err)
		return fmt.Errorf("检查目录状态失败: %w", err)
	} else {
		logger.Log.Debugf("目录[%s]已存在", path)
	}
	return nil
}

// LocalIsFileOrDirExists 检查本地文件或目录是否存在
// 使用os.Stat检查路径状态
// filePath: 检查的文件或目录路径
// 返回: 如果文件或目录不存在则返回错误，否则返回nil
func LocalIsFileOrDirExists(filePath string) error {
	_, err := os.Stat(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			logger.Log.Debugf("路径[%s]不存在", filePath)
		} else {
			logger.Log.Errorf("检查路径[%s]状态失败: %v", filePath, err)
		}
		return err
	}
	logger.Log.Debugf("路径[%s]存在", filePath)
	return nil
}

// LocalIsFileExistCreate 检查本地文件是否存在，不存在则创建并写入内容
// path: 本地文件路径
// text: 要写入文件的内容
// 返回: 可能发生的错误
func LocalIsFileExistCreate(localFilePath string, text string) error {
	// 检查文件是否存在
	if _, err := os.Stat(localFilePath); os.IsNotExist(err) {
		// 确保目录存在
		dir := filepath.Dir(localFilePath)
		if err := LocalIsDirExistsCreate(dir); err != nil {
			return fmt.Errorf("创建文件所在目录[%s]失败: %w", dir, err)
		}

		// 文件不存在，创建文件
		f, err := os.Create(localFilePath)
		if err != nil {
			logger.Log.Errorf("创建本地文件[%s]失败: %v", localFilePath, err)
			return fmt.Errorf("创建本地文件失败: %w", err)
		}
		defer f.Close()

		// 写入内容到文件
		if _, err := f.Write([]byte(text)); err != nil {
			logger.Log.Errorf("写入本地文件[%s]失败: %v", localFilePath, err)
			return fmt.Errorf("写入文件失败: %w", err)
		}
		logger.Log.Debugf("文件[%s]创建并写入内容成功", localFilePath)
	} else if err != nil {
		logger.Log.Errorf("检查文件[%s]状态失败: %v", localFilePath, err)
		return fmt.Errorf("检查文件状态失败: %w", err)
	} else {
		logger.Log.Debugf("文件[%s]已存在", localFilePath)
	}
	return nil
}

// IsValidIP 检查字符串是否是有效的IP地址
// ip: 要检查的IP地址字符串
// 返回: 如果是有效IP地址则返回true，否则返回false
func IsValidIP(ip string) bool {
	parsedIP := net.ParseIP(ip)
	return parsedIP != nil
}

// FileOrDirExists 检查给定的路径是否为一个文件或目录
// 使用os.Stat函数获取文件或目录信息
// path: 检查的本地文件或目录路径
// 返回:
//   - bool: 如果路径存在则返回true，否则返回false
//   - error: 如果因为权限等问题无法确定路径状态则返回错误
func FileOrDirExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil // 路径不存在，但这不是一个错误
		}
		// 其他错误(如权限问题)，返回给调用者处理
		logger.Log.Warnf("检查路径[%s]状态时发生错误: %v", path, err)
		return false, fmt.Errorf("检查路径状态失败: %w", err)
	}
	return true, nil // 路径存在
}

// ValidateIPStr 验证IP字符串列表，分离有效和无效IP
// inputStr: 逗号分隔的IP地址字符串列表
// 返回:
//   - []string: 有效IP地址列表
//   - []string: 无效IP地址列表
func ValidateIPStr(inputStr string) ([]string, []string) {
	var normal []string // 有效IP地址
	var abor []string   // 无效IP地址
	if len(inputStr) == 0 {
		return normal, abor
	}

	// 解析逗号分隔的IP列表
	for _, ip := range strings.Split(inputStr, ",") {
		ip = strings.TrimSpace(ip)
		if ip == "" {
			continue
		}

		if net.ParseIP(ip) == nil {
			logger.Log.Debugf("检测到无效IP格式: %s", ip)
			abor = append(abor, ip)
		} else {
			logger.Log.Debugf("检测到有效IP: %s", ip)
			normal = append(normal, ip)
		}
	}

	logger.Log.Infof("IP验证结果: %d个有效, %d个无效", len(normal), len(abor))
	return normal, abor
}

// IPStrsToIPs 将IP字符串列表转换为net.IP对象列表
// ipStrs: IP地址字符串列表
// 返回: IP对象列表
func IPStrsToIPs(ipStrs []string) []net.IP {
	if ipStrs == nil {
		return nil
	}

	var result []net.IP
	for _, ipStr := range ipStrs {
		ipStr = strings.TrimSpace(ipStr)
		if ipStr == "" {
			continue
		}

		ip := net.ParseIP(ipStr)
		if ip == nil {
			logger.Log.Warnf("忽略无法解析的IP: %s", ipStr)
			continue
		}

		result = append(result, ip)
	}

	return result
}

// TransferToIPList 将IP范围表示法转换为IP列表
// 例如: "192.168.1.1-5" 会转换为 "192.168.1.1,192.168.1.2,192.168.1.3,192.168.1.4,192.168.1.5"
// ipStr: IP范围表示字符串
// 返回:
//   - string: 逗号分隔的IP列表
//   - error: 处理过程中可能发生的错误
func TransferToIPList(ipStr string) (string, error) {
	// 如果不包含"-"或包含","，直接返回
	if ipStr == "" || !strings.Contains(ipStr, "-") || strings.Contains(ipStr, ",") {
		return ipStr, nil
	}

	// 拆分IP范围字符串
	var ips = strings.Split(ipStr, "-")
	if len(ips) != 2 {
		return "", fmt.Errorf("无效的IP范围格式[%s]，IP范围格式必须是 xxx.xxx.xxx.1-xxx.xxx.xxx.2", ipStr)
	}

	// 验证起始和结束IP
	startIP := net.ParseIP(ips[0])
	if startIP == nil {
		return "", fmt.Errorf("无法解析起始IP[%s]", ips[0])
	}

	endIP := net.ParseIP(ips[1])
	if endIP == nil {
		// 尝试构建完整的结束IP（例如，"192.168.1.1-5" 中的 "5"）
		endIPParts := strings.Split(ips[0], ".")
		if len(endIPParts) == 4 {
			endIPParts[3] = ips[1]
			fullEndIP := strings.Join(endIPParts, ".")
			endIP = net.ParseIP(fullEndIP)
			if endIP == nil {
				return "", fmt.Errorf("无法解析结束IP[%s]", ips[1])
			}
			ips[1] = fullEndIP
		} else {
			return "", fmt.Errorf("无法解析结束IP[%s]", ips[1])
		}
	}

	// 生成IP列表
	var result []string
	for res := CompareIP(ips[0], ips[1]); res <= 0; {
		result = append(result, ips[0])
		ips[0] = NextIP(ips[0]).String()
		res = CompareIP(ips[0], ips[1])
	}

	if len(result) == 0 {
		return "", fmt.Errorf("IP范围[%s]无效，没有生成任何IP", ipStr)
	}

	resultStr := strings.Join(result, ",")
	logger.Log.Debugf("IP范围[%s]转换为[%s]", ipStr, resultStr)
	return resultStr, nil
}

// CompareIP 比较两个IP地址的大小
// v1, v2: 两个IP地址的字符串表示
// 返回:
//   - 小于0: 如果v1小于v2
//   - 0: 如果v1等于v2
//   - 大于0: 如果v1大于v2
//   - 2: 如果有任何IP解析错误
func CompareIP(v1, v2 string) int {
	i := IPToInt(v1)
	j := IPToInt(v2)

	if i == nil || j == nil {
		logger.Log.Warnf("无法比较IP: %s 与 %s (至少一个无法转换为整数)", v1, v2)
		return 2
	}

	return i.Cmp(j)
}

// IPToInt 将IP地址转换为大整数表示
// v: IP地址字符串
// 返回: IP地址的大整数表示，或者在解析失败时返回nil
func IPToInt(v string) *big.Int {
	ip := net.ParseIP(v)
	if ip == nil {
		logger.Log.Warnf("无法解析IP: %s", v)
		return nil
	}

	// 尝试转换为IPv4
	ipv4 := ip.To4()
	if ipv4 != nil {
		return big.NewInt(0).SetBytes(ipv4)
	}

	// 如果不是IPv4，则作为IPv6处理
	return big.NewInt(0).SetBytes(ip.To16())
}

// NextIP 获取指定IP的下一个IP地址
// ip: 当前IP地址字符串
// 返回: 下一个IP地址
func NextIP(ip string) net.IP {
	i := IPToInt(ip)
	if i == nil {
		logger.Log.Errorf("无法获取IP[%s]的下一个地址:无法解析IP", ip)
		return nil
	}

	// 整数加1表示下一个IP地址
	next := i.Add(i, big.NewInt(1))
	return next.Bytes()
}

// CleanField 清理字符串，移除无关字符
// 去除字符串中的首尾空格、换行符和所有空格
// str: 输入字符串
// 返回: 清理后的字符串
func CleanField(str string) string {
	if str == "" {
		return str
	}

	// 去除首尾空格
	str = strings.TrimSpace(str)
	// 去除换行符
	str = strings.ReplaceAll(str, "\n", "")
	// 去除所有空格
	str = strings.ReplaceAll(str, " ", "")

	return str
}

// GetTimestamp 获取当前时间戳字符串
// 根据指定格式返回当前时间的格式化字符串，用于日志文件名等场景
// 格式参考Go的时间格式: 2006-01-02 15:04:05
//
// 参数:
//   - format: 可选的时间格式参数，如果不提供则使用默认格式"2006-01-02-15-04-05"
//
// 返回: 格式化的时间字符串
func GetTimestamp(format ...string) string {
	now := time.Now()
	// 默认时间格式
	timeFormat := "2006-01-02-15-04-05"

	// 如果提供了自定义格式，则使用自定义格式
	if len(format) > 0 && format[0] != "" {
		timeFormat = format[0]
	}

	// 使用指定格式格式化时间
	formatted := now.Format(timeFormat)
	return formatted
}

// WriteInfoallToFile 将任务执行结果写入到指定的文本文件中
// info: 包含成功和失败信息的结构体
// filePath: 输出文件路径
func WriteInfoallToFile(info variable.Infoall, filePath string) error {
	// 确保目录存在
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.WithError(err).Error("创建日志目录失败")
		return err
	}

	// 打开或创建文件
	file, err := os.Create(filePath)
	if err != nil {
		logger.WithError(err).Error("创建日志文件失败")
		return err
	}
	defer file.Close()

	// 写入成功信息
	if len(info.Sucess) > 0 {
		file.WriteString("=== 成功记录 ===\n")
		for _, s := range info.Sucess {
			file.WriteString("成功: " + s)
		}
		file.WriteString("\n")
	}

	// 写入失败信息
	if len(info.Failed) > 0 {
		file.WriteString("=== 失败记录 ===\n")
		for _, f := range info.Failed {
			file.WriteString("失败: " + f)
		}
		file.WriteString("\n")
	}

	// 写入统计信息
	file.WriteString(fmt.Sprintf("=== 统计信息 ===\n"))
	file.WriteString(fmt.Sprintf("总记录数: %d\n", len(info.Sucess)+len(info.Failed)))
	file.WriteString(fmt.Sprintf("成功数量: %d\n", len(info.Sucess)))
	file.WriteString(fmt.Sprintf("失败数量: %d\n", len(info.Failed)))
	file.WriteString(fmt.Sprintf("完成时间: %s\n", time.Now().Format("2006-01-02 15:04:05")))

	logger.WithField("file", filePath).Info("任务日志已保存")
	return nil
}

// WriteStatsToFile 将任务统计信息写入文件
// stats: 任务统计数据结构
// filePath: 输出文件路径
func WriteStatsToFile(stats *variable.TaskStats, filePath string) error {
	// 确定文件后缀是csv还是json
	if strings.HasSuffix(filePath, ".csv") {
		return WriteStatsToCSV(stats, filePath)
	}

	// 确保目录存在
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.WithError(err).Error("创建日志目录失败")
		return err
	}

	// 将统计数据转换为JSON
	jsonData, err := json.MarshalIndent(stats, "", "  ")
	if err != nil {
		logger.WithError(err).Error("统计数据序列化失败")
		return err
	}

	// 写入文件
	if err := os.WriteFile(filePath, jsonData, 0644); err != nil {
		logger.WithError(err).Error("写入统计数据失败")
		return err
	}

	logger.WithField("file", filePath).Info("详细统计数据已保存为JSON格式")
	return nil
}

// WriteStatsToCSV 将任务统计信息写入CSV文件
func WriteStatsToCSV(stats *variable.TaskStats, filePath string) error {
	// 确保目录存在
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.WithError(err).Error("创建日志目录失败")
		return err
	}

	// 创建文件
	file, err := os.Create(filePath)
	if err != nil {
		logger.WithError(err).Error("创建CSV文件失败")
		return err
	}
	defer file.Close()

	// 创建CSV写入器
	writer := csv.NewWriter(file)
	defer writer.Flush()

	// 写入任务总体信息
	writer.Write([]string{"任务信息", "", "", "", "", "", "", "", "", ""})
	writer.Write([]string{"开始时间", "结束时间", "总耗时(秒)", "总主机数", "总虚拟机数", "成功数", "失败数", "跳过数", "批量创建", "并发数"})
	writer.Write([]string{
		stats.StartTime.Format("2006-01-02 15:04:05"),
		stats.EndTime.Format("2006-01-02 15:04:05"),
		fmt.Sprintf("%.2f", stats.Duration.Seconds()),
		strconv.Itoa(stats.TotalHosts),
		strconv.Itoa(stats.TotalVMs),
		strconv.Itoa(stats.SuccessVMs),
		strconv.Itoa(stats.FailedVMs),
		strconv.Itoa(stats.SkippedVMs),
		strconv.FormatBool(stats.BatchCreation),
		strconv.Itoa(stats.Concurrency),
	})

	// 写入资源信息
	writer.Write([]string{"", "", "", "", "", "", "", "", "", ""})
	writer.Write([]string{"资源统计", "", "", "", "", "", "", "", "", ""})
	writer.Write([]string{"总CPU核心数", "总内存(MB)", "总内存(GB)", "", "", "", "", "", "", ""})
	writer.Write([]string{
		strconv.Itoa(stats.ResourceCPU),
		strconv.Itoa(stats.ResourceMem),
		fmt.Sprintf("%.2f", float64(stats.ResourceMem)/1024),
		"", "", "", "", "", "", "",
	})

	// 写入冲突信息
	if stats.ConflictChecked && len(stats.Conflicts) > 0 {
		writer.Write([]string{"", "", "", "", "", "", "", "", "", ""})
		writer.Write([]string{"配置冲突", "", "", "", "", "", "", "", "", ""})
		for _, conflict := range stats.Conflicts {
			writer.Write([]string{conflict, "", "", "", "", "", "", "", "", ""})
		}
	}

	// 写入各主机统计信息
	writer.Write([]string{"", "", "", "", "", "", "", "", "", ""})
	writer.Write([]string{"主机详细信息", "", "", "", "", "", "", "", "", ""})
	writer.Write([]string{"主机IP", "主机名", "CPU信息", "内存信息", "操作系统", "KVM版本", "总VM数", "成功数", "失败数", "跳过数", "耗时(秒)"})

	for _, host := range stats.HostsStats {
		writer.Write([]string{
			host.HostIP,
			host.Hostname,
			host.CPUInfo,
			host.MemInfo,
			host.OSInfo,
			host.KVMVersion,
			strconv.Itoa(host.TotalVMs),
			strconv.Itoa(host.SuccessVMs),
			strconv.Itoa(host.FailedVMs),
			strconv.Itoa(host.SkippedVMs),
			fmt.Sprintf("%.2f", host.Duration.Seconds()),
		})
	}

	// 写入虚拟机详细信息
	writer.Write([]string{"", "", "", "", "", "", "", "", "", ""})
	writer.Write([]string{"虚拟机详细信息", "", "", "", "", "", "", "", "", ""})
	writer.Write([]string{"主机IP", "虚拟机名", "操作系统", "CPU核心", "内存(MB)", "系统盘(GB)", "数据盘(GB)", "状态", "IP地址", "错误信息", "耗时(秒)"})

	for _, host := range stats.HostsStats {
		for _, vm := range host.VMDetails {
			ipAddr := ""
			if len(vm.IPAddresses) > 0 {
				ipAddr = vm.IPAddresses[0].Mip
			}

			writer.Write([]string{
				host.HostIP,
				vm.Hostname,
				vm.OS,
				strconv.Itoa(vm.CPU),
				strconv.Itoa(vm.Memory),
				strconv.Itoa(vm.OSDisk),
				strconv.Itoa(vm.DataDisk),
				vm.Status,
				ipAddr,
				vm.ErrorMsg,
				fmt.Sprintf("%.2f", vm.Duration.Seconds()),
			})
		}
	}

	logger.WithField("file", filePath).Info("详细统计数据已保存为CSV格式")
	return nil
}

// CheckUniqueOsMirrors 检查每个唯一操作系统的镜像是否存在，并在找到不存在的镜像时退出。
func CheckUniqueOsMirrors(pms map[string][]variable.Vm, osMap map[string]string) {
	uniqueOs := make(map[string]struct{})

	// 收集所有唯一的操作系统
	for _, vms := range pms {
		for _, vm := range vms {
			if vm.Os != "" {
				uniqueOs[vm.Os] = struct{}{}
			}
		}
	}

	var is_ex []bool

	// 检查每个唯一操作系统的镜像文件或目录是否存在
	for os := range uniqueOs {
		// 确保OsMap中存在该操作系统对应的镜像路径
		if path, exists := osMap[os]; exists {
			exists, err := FileOrDirExists(path)
			if err != nil {
				// 这里可以区分错误类型，例如使用os.IsNotExist来判断是否是因为文件不存在
				logger.Log.Errorf("检查镜像时发生错误:%s (路径:%s)", err, path)
				is_ex = append(is_ex, false)
			} else if !exists {
				logger.Log.Errorf("当前目录镜像:%s 不存在", path)
				is_ex = append(is_ex, false)
			} else {
				logger.Log.Infof("当前目录镜像:%s 存在", path)
				is_ex = append(is_ex, true)
			}
		} else {
			logger.Log.Errorf("ERROR: 未找到操作系统:%s 对应的镜像路径", os)
			is_ex = append(is_ex, false)
		}
	}

	// 检查is_ex中是否有false，如果有则退出脚本
	for _, exists := range is_ex {
		if !exists {
			logger.Log.Error("镜像检查异常,退出脚本。")
			os.Exit(1)
		}
	}
}

// AppendVMStatsToCSV 将VM操作统计追加到CSV文件中
// 为每个操作写入一行记录，指明是创建、删除或安装操作
func AppendVMStatsToCSV(stats interface{}, operation string) error {
	// 获取当前日期作为文件名
	currentDate := time.Now().Format("2006-01-02")
	filePath := fmt.Sprintf("./log/VMStats-%s.csv", currentDate)

	// 确保目录存在
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.WithError(err).Error("创建日志目录失败")
		return err
	}

	// 检查文件是否已存在
	fileExists := false
	if _, err := os.Stat(filePath); err == nil {
		fileExists = true
	}

	// 打开文件用于追加
	file, err := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		logger.WithError(err).Error("打开CSV文件失败")
		return err
	}
	defer file.Close()

	// 创建CSV写入器
	writer := csv.NewWriter(file)
	defer writer.Flush()

	// 如果文件不存在，写入标题行
	if !fileExists {
		headers := []string{
			"操作类型", "执行时间", "主机IP", "主机名", "CPU信息",
			"内存信息", "操作系统", "KVM版本", "虚拟机名称", "操作系统类型",
			"CPU核心", "内存(MB)", "系统盘(GB)", "数据盘(GB)",
			"状态", "IP地址", "备份路径", "耗时(秒)", "错误信息", "执行命令",
		}
		if err := writer.Write(headers); err != nil {
			logger.WithError(err).Error("写入CSV标题失败")
			return err
		}
	}

	// 根据不同的操作类型处理数据
	timestamp := time.Now().Format("2006-01-02 15:04:05")

	// 处理创建操作
	if operation == "create" {
		createStats, ok := stats.(*variable.TaskStats)
		if !ok {
			return fmt.Errorf("创建操作的统计数据类型不匹配")
		}

		// 为每个主机上的每个VM写入一行
		for _, host := range createStats.HostsStats {
			for _, vm := range host.VMDetails {
				ipAddr := ""
				if len(vm.IPAddresses) > 0 {
					ipAddr = vm.IPAddresses[0].Mip
				}

				record := []string{
					"创建",
					timestamp,
					host.HostIP,
					host.Hostname,
					host.CPUInfo,
					host.MemInfo,
					host.OSInfo,
					host.KVMVersion,
					vm.Hostname,
					vm.OS,
					strconv.Itoa(vm.CPU),
					strconv.Itoa(vm.Memory),
					strconv.Itoa(vm.OSDisk),
					strconv.Itoa(vm.DataDisk),
					vm.Status,
					ipAddr,
					"", // 创建操作没有备份路径
					fmt.Sprintf("%.2f", vm.Duration.Seconds()),
					vm.ErrorMsg,
					"", // 创建操作没有执行命令
				}

				if err := writer.Write(record); err != nil {
					logger.WithError(err).Error("写入CSV记录失败")
					return err
				}
			}
		}
	} else if operation == "delete" {
		// 处理删除操作
		deleteStats, ok := stats.(*variable.TaskStats)
		if !ok {
			return fmt.Errorf("删除操作的统计数据类型不匹配")
		}

		// 为每个主机上的每个VM写入一行
		for _, host := range deleteStats.HostsStats {
			for _, vm := range host.VMDetails {
				ipAddr := ""
				if len(vm.IPAddresses) > 0 {
					ipAddr = vm.IPAddresses[0].Mip
				}

				// 使用Command字段作为备份路径
				backupPath := vm.Command

				record := []string{
					"删除",
					timestamp,
					host.HostIP,
					host.Hostname,
					host.CPUInfo,
					host.MemInfo,
					host.OSInfo,
					host.KVMVersion,
					vm.Hostname,
					vm.OS,
					strconv.Itoa(vm.CPU),
					strconv.Itoa(vm.Memory),
					strconv.Itoa(vm.OSDisk),
					strconv.Itoa(vm.DataDisk),
					vm.Status,
					ipAddr,
					backupPath, // 备份路径
					fmt.Sprintf("%.2f", vm.Duration.Seconds()),
					vm.ErrorMsg,
					"", // 删除操作没有执行命令
				}

				if err := writer.Write(record); err != nil {
					logger.WithError(err).Error("写入CSV记录失败")
					return err
				}
			}
		}
	} else if operation == "install" {
		// 处理安装操作
		installStats, ok := stats.(*variable.TaskStats)
		if !ok {
			return fmt.Errorf("安装操作的统计数据类型不匹配")
		}

		// 为每个主机写入一行
		for _, host := range installStats.HostsStats {
			status := "成功"
			errorMsg := ""

			if host.FailedVMs > 0 {
				status = "失败"
				errorMsg = "安装过程中出现错误"
			} else if host.SkippedVMs > 0 {
				status = "部分成功"
				errorMsg = "部分组件安装失败"
			}

			record := []string{
				"安装",
				timestamp,
				host.HostIP,
				host.Hostname,
				host.CPUInfo,
				host.MemInfo,
				host.OSInfo,
				host.KVMVersion,
				"", // 安装操作没有VM名称
				"", // 安装操作没有OS类型
				"", // 安装操作没有CPU核心数
				"", // 安装操作没有内存大小
				"", // 安装操作没有系统盘大小
				"", // 安装操作没有数据盘大小
				status,
				"", // 安装操作没有IP地址
				"", // 安装操作没有备份路径
				fmt.Sprintf("%.2f", host.Duration.Seconds()),
				errorMsg,
				"", // 安装操作没有执行命令
			}

			if err := writer.Write(record); err != nil {
				logger.WithError(err).Error("写入CSV记录失败")
				return err
			}
		}
	} else {
		return fmt.Errorf("未知的操作类型: %s", operation)
	}

	logger.WithField("file", filePath).Info("虚拟机操作统计已追加到CSV文件")
	return nil
}

// getPublicKeyAuth 从SSH私钥文件创建公钥认证方法
func getPublicKeyAuth(keyPath string) (ssh.AuthMethod, error) {
	expandedPath, err := homedir.Expand(keyPath)
	if err != nil {
		return nil, fmt.Errorf("展开SSH密钥路径失败: %v", err)
	}

	key, err := os.ReadFile(expandedPath)
	if err != nil {
		return nil, fmt.Errorf("读取SSH密钥文件失败: %v", err)
	}

	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("解析SSH私钥失败: %v", err)
	}

	return ssh.PublicKeys(signer), nil
}

// GetSSHConect 建立SSH连接
// 参数:
//   - host: 目标主机IP
//   - user: 用户名
//   - port: SSH端口
//   - password: 密码(如果使用密码认证)
//   - useKeyAuth: 是否使用密钥认证
//
// 返回:
//   - *ssh.Client: SSH客户端连接
//   - string: 错误消息
//   - error: 错误对象
func GetSSHConect(host net.IP, user string, port int, password string, useKeyAuth bool) (*ssh.Client, string, error) {
	logger.Log.Debugf("开始连接主机 %s:%d，用户名: %s, 认证方式: %s", host, port, user,
		map[bool]string{true: "密钥", false: "密码"}[useKeyAuth])

	config := &ssh.ClientConfig{
		Timeout:         10 * time.Second, // 增加超时时间到10秒
		User:            user,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 安全警告：生产环境应使用验证主机密钥的回调
	}

	// 确定SSH密钥路径
	homeDir, err := os.UserHomeDir()
	if err != nil {
		errMsg := fmt.Sprintf("获取用户主目录失败: %v", err)
		logger.Log.Error(errMsg)
		return nil, errMsg, err
	}

	var sshKeyPath string
	switch runtime.GOOS {
	case "windows":
		sshKeyPath = filepath.Join(homeDir, ".ssh", "id_rsa")
	case "linux", "darwin":
		sshKeyPath = filepath.Join(homeDir, ".ssh", "id_rsa")
	default:
		errMsg := fmt.Sprintf("不支持的操作系统: %s", runtime.GOOS)
		logger.Log.Error(errMsg)
		return nil, errMsg, fmt.Errorf(errMsg)
	}

	// 设置认证方式
	if useKeyAuth {
		keyAuth, err := getPublicKeyAuth(sshKeyPath)
		if err != nil {
			errMsg := fmt.Sprintf("SSH密钥认证设置失败: %v", err)
			logger.Log.Error(errMsg)
			return nil, errMsg, err
		}
		config.Auth = []ssh.AuthMethod{keyAuth}
		logger.Log.Debugf("使用密钥认证连接主机 %s，密钥路径: %s", host, sshKeyPath)
	} else {
		config.Auth = []ssh.AuthMethod{ssh.Password(password)}
		logger.Log.Debugf("使用密码认证连接主机 %s", host)
	}

	// 添加连接超时控制
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 创建错误通道
	errorChan := make(chan error, 1)
	clientChan := make(chan *ssh.Client, 1)

	// 在goroutine中建立SSH连接
	go func() {
		// 建立SSH连接
		addr := fmt.Sprintf("%s:%d", host, port)
		logger.Log.Debugf("尝试连接到 %s", addr)
		sshClient, err := ssh.Dial("tcp", addr, config)
		if err != nil {
			errorChan <- err
			return
		}
		clientChan <- sshClient
	}()

	// 等待连接完成或超时
	select {
	case err := <-errorChan:
		errMsg := fmt.Sprintf("主机 %s 连接失败: %v", host, err)
		logger.Log.Error(errMsg)
		return nil, errMsg, err
	case sshClient := <-clientChan:
		logger.Log.Infof("主机 %s 连接成功", host)
		return sshClient, "", nil
	case <-ctx.Done():
		errMsg := fmt.Sprintf("连接主机 %s 超时 (15秒)", host)
		logger.Log.Error(errMsg)
		return nil, errMsg, fmt.Errorf("connection timeout")
	}
}

// GetSFTPClient 从SSH连接创建SFTP客户端
func GetSFTPClient(client *ssh.Client) (*sftp.Client, error) {
	if client == nil {
		return nil, fmt.Errorf("SSH客户端为空")
	}

	ftpClient, err := sftp.NewClient(client)
	if err != nil {
		return nil, fmt.Errorf("创建SFTP客户端失败: %v", err)
	}

	return ftpClient, nil
}

// CopyLocalDirToRemote 将本地目录复制到远程服务器
func CopyLocalDirToRemote(sshClient *ssh.Client, host net.IP, localPath, remotePath string) error {
	// 读取本地目录
	localFiles, err := os.ReadDir(localPath)
	if err != nil {
		return fmt.Errorf("读取本地目录 %s 失败: %v", localPath, err)
	}

	// 创建SFTP客户端
	sftpClient, err := GetSFTPClient(sshClient)
	if err != nil {
		return fmt.Errorf("创建SFTP客户端失败: %v", err)
	}
	defer sftpClient.Close()

	// 创建远程目录
	if err = sftpClient.MkdirAll(remotePath); err != nil {
		return fmt.Errorf("创建远程目录 %s 失败: %v", remotePath, err)
	}

	// 递归复制文件和子目录
	for _, file := range localFiles {
		localFilePath := path.Join(localPath, file.Name())
		remoteFilePath := path.Join(remotePath, file.Name())

		if file.IsDir() {
			// 如果是目录，递归复制
			if err = sftpClient.MkdirAll(remoteFilePath); err != nil {
				return fmt.Errorf("创建远程目录 %s 失败: %v", remoteFilePath, err)
			}

			if err = CopyLocalDirToRemote(sshClient, host, localFilePath, remoteFilePath); err != nil {
				return err
			}
		} else {
			// 如果是文件，直接复制
			if err = CopyLocalFileToRemote(sshClient, host, localFilePath, remoteFilePath); err != nil {
				return fmt.Errorf("复制文件 %s 到 %s 失败: %v", localFilePath, remoteFilePath, err)
			}
		}
	}

	return nil
}

// TransferProgress 保存文件传输的进度信息
type TransferProgress struct {
	FileName        string     // 文件名
	TotalSize       int64      // 文件总大小
	TransferredSize int64      // 已传输大小
	StartTime       time.Time  // 开始时间
	LastUpdateTime  time.Time  // 最后更新时间
	Speed           float64    // 传输速度 (bytes/s)
	Percentage      float64    // 完成百分比
	mutex           sync.Mutex // 互斥锁用于保护并发访问
	lastBytes       int64      // 上次更新时的字节数
}

// NewTransferProgress 创建新的传输进度对象
func NewTransferProgress(fileName string, totalSize int64) *TransferProgress {
	now := time.Now()
	return &TransferProgress{
		FileName:        fileName,
		TotalSize:       totalSize,
		TransferredSize: 0,
		StartTime:       now,
		LastUpdateTime:  now,
		Speed:           0,
		Percentage:      0,
		lastBytes:       0,
	}
}

// Update 更新传输进度
func (tp *TransferProgress) Update(n int) {
	tp.mutex.Lock()
	defer tp.mutex.Unlock()

	tp.TransferredSize += int64(n)
	now := time.Now()

	// 更新进度和速度信息
	elapsed := now.Sub(tp.LastUpdateTime).Seconds()
	bytesTransferredSinceLastUpdate := tp.TransferredSize - tp.lastBytes

	// 降低更新频率，改为每250ms更新一次
	if elapsed >= 0.25 || tp.TransferredSize == tp.TotalSize {
		if elapsed > 0 {
			tp.Speed = float64(bytesTransferredSinceLastUpdate) / elapsed
		}
		tp.LastUpdateTime = now
		tp.lastBytes = tp.TransferredSize

		// 计算百分比
		if tp.TotalSize > 0 {
			tp.Percentage = float64(tp.TransferredSize) * 100 / float64(tp.TotalSize)
		}

		// 显示进度
		tp.Display()
	}
}

// Display 显示传输进度
func (tp *TransferProgress) Display() {
	// 强制每次调用时显示进度

	// 计算预计剩余时间
	var eta string
	if tp.Speed > 0 {
		remainingBytes := tp.TotalSize - tp.TransferredSize
		remainingSeconds := int(float64(remainingBytes) / tp.Speed)
		if remainingSeconds > 0 {
			eta = fmt.Sprintf("%02d:%02d", remainingSeconds/60, remainingSeconds%60)
		} else {
			eta = "00:00"
		}
	} else {
		eta = "计算中..."
	}

	// 格式化速度显示
	var speedStr string
	if tp.Speed < 1024 {
		speedStr = fmt.Sprintf("%.1f B/s", tp.Speed)
	} else if tp.Speed < 1024*1024 {
		speedStr = fmt.Sprintf("%.1f KB/s", tp.Speed/1024)
	} else if tp.Speed < 1024*1024*1024 {
		speedStr = fmt.Sprintf("%.1f MB/s", tp.Speed/1024/1024)
	} else {
		speedStr = fmt.Sprintf("%.1f GB/s", tp.Speed/1024/1024/1024)
	}

	// 格式化传输大小显示
	transferredStr := formatSize(tp.TransferredSize)
	totalStr := formatSize(tp.TotalSize)

	// 进度条宽度 - 确保进度不会超过100%
	width := 30
	percentage := tp.Percentage
	if percentage > 100 {
		percentage = 100
	}

	completed := int(percentage * float64(width) / 100)
	if completed > width {
		completed = width
	}
	if completed < 0 {
		completed = 0
	}

	remaining := width - completed
	if remaining < 0 {
		remaining = 0
	}

	bar := strings.Repeat("=", completed)
	if completed < width {
		bar += ">"
		remaining--
	}
	if remaining > 0 {
		bar += strings.Repeat(" ", remaining)
	}

	// 使用简单的回车符而不是ANSI转义序列
	progressText := fmt.Sprintf("\r传输: %s [%s] %.1f%% %s/%s %s ETA: %s",
		filepath.Base(tp.FileName),
		bar,
		percentage,
		transferredStr,
		totalStr,
		speedStr,
		eta)

	// 直接写入标准输出
	fmt.Fprint(os.Stdout, progressText)

	// 传输完成后换行
	if tp.TransferredSize >= tp.TotalSize {
		fmt.Fprintln(os.Stdout, "")
	}
}

// formatSize 将字节大小格式化为人类可读的格式
func formatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// ResumableWriter 实现断点续传的io.Writer
type ResumableWriter struct {
	sftpFile   *sftp.File        // sftp文件
	progress   *TransferProgress // 进度
	checksum   string            // 源文件的MD5校验和
	remoteFile string            // 远程文件路径
	sshClient  *ssh.Client       // SSH客户端
	host       net.IP            // 主机IP
}

// NewResumableWriter 创建新的断点续传写入器
func NewResumableWriter(sshClient *ssh.Client, host net.IP, sftpFile *sftp.File, remoteFile string, totalSize int64, checksum string) *ResumableWriter {
	return &ResumableWriter{
		sftpFile:   sftpFile,
		progress:   NewTransferProgress(remoteFile, totalSize),
		checksum:   checksum,
		remoteFile: remoteFile,
		sshClient:  sshClient,
		host:       host,
	}
}

// Write 实现io.Writer接口
func (rw *ResumableWriter) Write(p []byte) (n int, err error) {
	// 对于大数据块，分段写入以获得更频繁的进度更新
	const chunkSize = 1024 * 1024 // 1MB的分块大小

	if len(p) > chunkSize {
		// 分块写入大文件
		for offset := 0; offset < len(p); offset += chunkSize {
			// 计算当前块大小
			end := offset + chunkSize
			if end > len(p) {
				end = len(p)
			}

			// 写入当前块
			chunkN, chunkErr := rw.sftpFile.Write(p[offset:end])
			n += chunkN

			// 更新进度
			if chunkErr == nil {
				rw.progress.Update(chunkN)
			} else {
				return n, chunkErr
			}
		}
		return n, nil
	} else {
		// 小文件直接写入
		n, err = rw.sftpFile.Write(p)
		if err == nil {
			rw.progress.Update(n)
		}
		return n, err
	}
}

// CopyLocalFileToRemote 将本地文件复制到远程服务器，支持断点续传
func CopyLocalFileToRemote(sshClient *ssh.Client, host net.IP, localPath, remotePath string) error {
	// 获取源文件MD5
	srcMd5, err := localMd5Sum(localPath)
	if err != nil {
		return fmt.Errorf("计算本地文件MD5失败: %v", err)
	}

	// 获取源文件信息
	srcFile, err := os.Open(filepath.Clean(localPath))
	if err != nil {
		return fmt.Errorf("打开本地文件失败: %v", err)
	}
	defer func() {
		if closeErr := srcFile.Close(); closeErr != nil {
			logger.Log.Warnf("关闭本地文件失败: %v", closeErr)
		}
	}()

	srcFileInfo, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("获取本地文件信息失败: %v", err)
	}
	totalSize := srcFileInfo.Size()

	// 创建SFTP客户端
	sftpClient, err := GetSFTPClient(sshClient)
	if err != nil {
		return fmt.Errorf("创建SFTP客户端失败: %v", err)
	}
	defer sftpClient.Close()

	// 检查远程文件是否存在，确定断点续传的起始位置
	var offset int64 = 0
	remoteFileInfo, err := sftpClient.Stat(remotePath)
	if err == nil {
		// 远程文件已存在
		remoteSize := remoteFileInfo.Size()

		// 检查远程文件是否已经完整
		dstMd5 := remoteMd5Sum(sshClient, host, remotePath)
		if srcMd5 == dstMd5 {
			logger.Log.Infof("远程文件 %s 已存在且是最新版本，跳过复制", remotePath)
			fmt.Printf("文件 %s 已存在且是最新版本，跳过复制\n", filepath.Base(remotePath))
			return nil
		}

		// 文件不完整，尝试断点续传
		if remoteSize > 0 && remoteSize < totalSize {
			offset = remoteSize
			logger.Log.Infof("从偏移量 %d (%s) 继续传输文件", offset, formatSize(offset))
		}
	}

	// 根据offset打开或创建远程文件
	var dstFile *sftp.File
	if offset > 0 {
		// 打开现有文件进行追加
		dstFile, err = sftpClient.OpenFile(remotePath, os.O_WRONLY|os.O_APPEND)
	} else {
		// 创建新文件
		dstFile, err = sftpClient.Create(remotePath)
	}

	if err != nil {
		return fmt.Errorf("创建/打开远程文件失败: %v", err)
	}
	defer func() {
		if closeErr := dstFile.Close(); closeErr != nil {
			logger.Log.Warnf("关闭远程文件失败: %v", closeErr)
		}
	}()

	// 设置远程文件权限
	if err := dstFile.Chmod(srcFileInfo.Mode()); err != nil {
		logger.Log.Warnf("设置远程文件权限失败: %v", err)
	}

	// 如果需要断点续传，移动本地文件指针到对应位置
	if offset > 0 {
		_, err = srcFile.Seek(offset, io.SeekStart)
		if err != nil {
			return fmt.Errorf("设置本地文件偏移量失败: %v", err)
		}
	}

	// 创建带进度的文件写入器
	resumableWriter := NewResumableWriter(sshClient, host, dstFile, remotePath, totalSize, srcMd5)

	// 使用更小的缓冲区进行复制，强制更频繁更新进度
	buf := make([]byte, 32*1024) // 32KB缓冲区
	_, err = io.CopyBuffer(resumableWriter, srcFile, buf)
	if err != nil {
		return fmt.Errorf("复制文件内容失败: %v", err)
	}

	// 完成后验证MD5
	dstMd5 := remoteMd5Sum(sshClient, host, remotePath)
	if srcMd5 != dstMd5 {
		return fmt.Errorf("MD5校验失败: 本地(%s) != 远程(%s)", srcMd5, dstMd5)
	}

	return nil
}

// Copy 自动判断并复制文件或目录
func Copy(sshClient *ssh.Client, host net.IP, localPath, remotePath string) error {
	logger.Log.Debugf("复制文件: 从 %s 到 [%s]:%s", localPath, host.String(), remotePath)

	// 获取本地文件/目录信息
	fileInfo, err := os.Stat(localPath)
	if err != nil {
		return fmt.Errorf("获取本地文件信息失败: %v", err)
	}

	// 创建SFTP客户端
	sftpClient, err := GetSFTPClient(sshClient)
	if err != nil {
		return fmt.Errorf("创建SFTP客户端失败: %v", err)
	}
	defer sftpClient.Close()

	// 如果是文件且大于10MB，在开始前输出提示
	if !fileInfo.IsDir() && fileInfo.Size() > 10*1024*1024 {
		fmt.Fprintf(os.Stdout, "开始传输文件: %s (%.2f MB) 到 %s...\n",
			filepath.Base(localPath),
			float64(fileInfo.Size())/(1024*1024),
			host.String())

		// 简单初始化进度显示
		fmt.Fprintf(os.Stdout, "准备传输中...\r")

		// 注：已移除独立进度线程，改为依赖TransferProgress更新进度
	}

	// 确保远程目标目录存在
	remoteDir := filepath.Dir(remotePath)
	if _, err = sftpClient.Stat(remoteDir); err != nil {
		if err = sftpClient.MkdirAll(remoteDir); err != nil {
			return fmt.Errorf("创建远程目录 %s 失败: %v", remoteDir, err)
		}
	}

	// 根据源是文件还是目录执行不同的复制操作
	if fileInfo.IsDir() {
		return CopyLocalDirToRemote(sshClient, host, localPath, remotePath)
	} else {
		err := CopyLocalFileToRemote(sshClient, host, localPath, remotePath)
		if err == nil && fileInfo.Size() > 10*1024*1024 {
			// 传输完成后清空进度行并显示完成信息
			fmt.Fprintf(os.Stdout, "\r                                                                    \r")
			fmt.Fprintf(os.Stdout, "文件 %s 传输完成!\n", filepath.Base(localPath))
		}
		return err
	}
}

func TemplateCreate(ssh_client *ssh.Client, name string, tem string, vm variable.Vm, path string) (string, error) {
	tmp, err := template.New(name).Parse(tem)
	if err != nil {
		return "创建虚机模板失败", err

	}
	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err = tmp.Execute(&buffer, vm)
	if err != nil {
		return "创建虚机模板失败", err
	}
	result := buffer.String()
	IsFileExistCreate(ssh_client, path, result)
	return result, nil
}

func TemplateNetCreate(ssh_client *ssh.Client, name string, tem string, ip variable.Ip, path string) (string, error) {

	tmp, err := template.New(name).Parse(tem)
	if err != nil {
		return "创建虚机模板失败", err
	}
	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err = tmp.Execute(&buffer, ip)
	if err != nil {
		return "创建虚机模板失败", err
	}
	result := buffer.String()
	IsFileExistCreate(ssh_client, path, result)
	return result, nil
}

func TemplateCreateByFunc(ssh_client *ssh.Client, name string, tem string, vm variable.Vm, path string) (string, error) {

	tmp := template.Must(template.New(name).Funcs(template.FuncMap{
		"contains": containsFunc,
	}).Parse(tem))

	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err := tmp.Execute(&buffer, vm)
	if err != nil {
		return "创建虚机模板失败", err
	}
	result := buffer.String()
	IsFileExistCreate(ssh_client, path, result)
	return result, nil
}

func LocalTemplateCreate(name string, tem string, vm variable.Vm, path string) (string, error) {
	tmp, err := template.New(name).Parse(tem)
	if err != nil {
		return "创建虚机模板失败", err

	}
	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err = tmp.Execute(&buffer, vm)
	if err != nil {
		return "创建虚机模板失败", err
	}
	result := buffer.String()
	LocalIsFileExistCreate(path, result)
	return result, nil
}
func LocalTemplateNetCreate(name string, tem string, ip variable.Ip, path string) (string, error) {
	tmp, err := template.New(name).Parse(tem)
	if err != nil {
		return "创建虚机模板失败", err
	}

	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err = tmp.Execute(&buffer, ip)
	if err != nil {
		return "创建虚机模板失败", err
	}
	result := buffer.String()
	LocalIsFileExistCreate(path, result)
	return result, nil
}

// containsFunc 是一个自定义函数，用于检查一个字符串是否包含另一个字符串。
var containsFunc = func(s, substr string) bool {
	return strings.Contains(s, substr)
}

func LocalTemplateCreateByFunc(name string, tem string, vm variable.Vm, path string) (string, error) {
	tmp := template.Must(template.New(name).Funcs(template.FuncMap{
		"contains": containsFunc,
	}).Parse(tem))
	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err := tmp.Execute(&buffer, vm)
	if err != nil {
		return "创建虚机模板失败", err
	}
	result := buffer.String()
	LocalIsFileExistCreate(path, result)
	return result, nil
}

// 通过excel获取pm以及vm信息
func ObtainVmFromExcel(excel string) (map[string][]variable.Vm, error) {
	xlsx, err := excelize.OpenFile(excel)
	if err != nil {
		logger.Log.Errorf("打开Excel文件[%s]失败: %v", excel, err)
		return make(map[string][]variable.Vm), err
	}

	rows := xlsx.GetRows("Sheet1")
	pms := make(map[string][]variable.Vm)

	// 检查是否有数据行
	if len(rows) < 3 {
		logger.Log.Warn("Excel文件中没有数据行")
		return pms, nil
	}

	for i, row := range rows {
		// 跳过前两行
		if i < 2 {
			continue
		}

		// 检查行数据是否完整
		if len(row) < 7 {
			logger.Log.Warnf("第%d行数据不完整，跳过", i+1)
			continue
		}

		var pm variable.Pm
		var vm variable.Vm
		pm.Pm_manage_ip = CleanField(row[0])
		vm.Hostname = CleanField(row[1])
		vm.Os = CleanField(row[2])

		// 解析CPU配置
		cpuValue, err := strconv.Atoi(CleanField(row[3]))
		if err != nil {
			logger.Log.Warnf("第%d行CPU配置无效: %s，跳过该行", i+1, row[3])
			continue
		}
		vm.Cpu = cpuValue

		// 解析内存配置（单位：GB，需要转换为KB）
		memValue, err := strconv.Atoi(CleanField(row[4]))
		if err != nil {
			logger.Log.Warnf("第%d行内存配置无效: %s，跳过该行", i+1, row[4])
			continue
		}
		// 1GB = 1024MB = 1048576KB
		vm.Mem = memValue * 1024 * 1024

		// 解析系统盘配置
		osDiskValue, err := strconv.Atoi(CleanField(row[5]))
		if err != nil {
			logger.Log.Warnf("第%d行系统盘配置无效: %s，跳过该行", i+1, row[5])
			continue
		}
		vm.Os_disk = osDiskValue

		// 解析数据盘配置（不包含单位默认为T，包含单位按实际单位G或T处理）
		dataDiskStr := CleanField(row[6])
		if dataDiskStr != "" {
			// 检查是否包含单位
			if strings.Contains(strings.ToUpper(dataDiskStr), "T") {
				// 包含T单位，移除"T"字符并转换为浮点数
				dataDiskStr = strings.ToUpper(strings.ReplaceAll(dataDiskStr, "T", ""))
				dataDiskFloat, err := strconv.ParseFloat(dataDiskStr, 64)
				if err != nil {
					logger.Log.Warnf("第%d行数据盘配置无效: %s，跳过该行", i+1, row[6])
					continue
				}
				// 将T转换为G (1T = 1024G)
				vm.Data_disk = int(dataDiskFloat * 1024)
			} else if strings.Contains(strings.ToUpper(dataDiskStr), "G") {
				// 包含G单位，直接使用G为单位
				dataDiskStr = strings.ToUpper(strings.ReplaceAll(dataDiskStr, "G", ""))
				dataDiskFloat, err := strconv.ParseFloat(dataDiskStr, 64)
				if err != nil {
					logger.Log.Warnf("第%d行数据盘配置无效: %s，跳过该行", i+1, row[6])
					continue
				}
				vm.Data_disk = int(dataDiskFloat)
			} else {
				// 不包含单位，默认单位为T
				dataDiskFloat, err := strconv.ParseFloat(dataDiskStr, 64)
				if err != nil {
					logger.Log.Warnf("第%d行数据盘配置无效: %s，跳过该行", i+1, row[6])
					continue
				}
				// 将T转换为G (1T = 1024G)
				vm.Data_disk = int(dataDiskFloat * 1024)
				logger.Log.Debugf("第%d行数据盘未指定单位，默认为T，值[%s]转换为[%dG]", i+1, dataDiskStr, vm.Data_disk)
			}
		} else {
			vm.Data_disk = 0
		}

		// 解析IP配置
		// 每台虚拟机最多支持3个网卡
		vmIp := make([]variable.Ip, 0, 3)
		for j := 0; j < 3; j++ {
			startIndex := 7 + (j * 9)
			// 确保行有足够的列
			if len(row) <= startIndex {
				break
			}

			ip := variable.Ip{
				Mip:       CleanField(row[startIndex]),
				Vlan:      CleanField(row[startIndex+1]),
				Gateway:   CleanField(row[startIndex+2]),
				Netmask:   CleanField(row[startIndex+3]),
				V6:        CleanField(row[startIndex+4]),
				V6Netmask: CleanField(row[startIndex+5]),
				V6Gateway: CleanField(row[startIndex+6]),
				Mac:       CleanField(row[startIndex+7]),
				Net:       CleanField(row[startIndex+8]),
			}

			if IsValidIP(ip.Mip) {
				vmIp = append(vmIp, ip)
			} else {
				// 如果IP无效且是首个网卡，记录警告
				if j == 0 {
					logger.Log.Warnf("第%d行首个IP[%s]无效", i+1, ip.Mip)
				}
				// 无效IP跳过此网卡
				break
			}
		}

		vm.Ip = vmIp

		// 检查必要的虚拟机配置是否完整
		if vm.Hostname == "" || vm.Os == "" || vm.Cpu == 0 || vm.Mem == 0 || vm.Os_disk == 0 {
			logger.Log.Warnf("第%d行虚拟机配置不完整，跳过", i+1)
			continue
		}

		// 检查物理机IP是否有效
		if !IsValidIP(pm.Pm_manage_ip) {
			logger.Log.Warnf("第%d行物理机IP[%s]无效，跳过", i+1, pm.Pm_manage_ip)
			continue
		}

		pms[pm.Pm_manage_ip] = append(pms[pm.Pm_manage_ip], vm)
		logger.Log.Debugf("解析虚拟机配置: 主机[%s] VM[%s] OS[%s] CPU[%d] 内存[%d] 系统盘[%d] 数据盘[%d]",
			pm.Pm_manage_ip, vm.Hostname, vm.Os, vm.Cpu, vm.Mem, vm.Os_disk, vm.Data_disk)
	}

	logger.Log.Debugf("从Excel解析了%d个物理机, 共%d台虚拟机", len(pms), countTotalVMs(pms))
	return pms, nil
}

// countTotalVMs 计算所有物理机上虚拟机总数
func countTotalVMs(pms map[string][]variable.Vm) int {
	total := 0
	for _, vms := range pms {
		total += len(vms)
	}
	return total
}

package utils

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"vm/logger"
	"vm/variable"

	"golang.org/x/crypto/ssh"
)

const (
	Md5sumCmd = "sudo md5sum %s | cut -d\" \" -f1"
)

// 删除换行
func RemoveNewLine(input string) string {
	return strings.ReplaceAll(input, "\n", "")
}

// 获取md5
func MD5(body []byte) string {
	bytes := md5.Sum(body) // #nosec
	return hex.EncodeToString(bytes[:])
}

// FileMD5 count file md5
func FileMD5(path string) (string, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}

	m := md5.New() // #nosec
	if _, err := io.Copy(m, file); err != nil {
		return "", err
	}

	fileMd5 := fmt.Sprintf("%x", m.Sum(nil))
	return fileMd5, nil
}

// 获取本机文件md5
func localMd5Sum(localPath string) (string, error) {
	md5, err := FileMD5(localPath)
	if err != nil {
		logger.Log.Errorf("failed to get file md5: %v", err)
		return "", err
	}
	return RemoveNewLine(md5), nil
}

// 获取远端文件md5
func remoteMd5Sum(sshClient *ssh.Client, host net.IP, remoteFilePath string) string {
	cmd := fmt.Sprintf(Md5sumCmd, remoteFilePath)
	remoteMD5, _, err := ExecCmdBySSH(sshClient, host, cmd)
	if err != nil {
		logger.Log.Errorf("无法获取远端文件md5 (%s) on host[%s]: %v", remoteFilePath, host, err)
	}
	return strings.ReplaceAll(remoteMD5, "\n", "")
}

// ExecCmdBySSH 通过 sshClient 执行 cmd 命令
func ExecCmdBySSH(sshClient *ssh.Client, host net.IP, cmd string) (stdout, stderr string, err error) {
	session, err := sshClient.NewSession()
	var stdoutBuf, stderrBuf bytes.Buffer
	session.Stdout = &stdoutBuf
	session.Stderr = &stderrBuf
	if err != nil {

		logger.Log.Info("ssh会话创建失败:", err.Error())
		return "", "ssh会话创建失败", err
	}
	defer session.Close()

	err = session.Run(cmd)
	if err != nil {
		stderr = strings.TrimSpace(stderrBuf.String())
		logger.Log.Errorf("Execute cmd[%v] failed: %v\n", cmd, stderr)
		return "", stderr, err
	} else {
		logger.Log.Debugf("%s 执行成功", cmd)

	}
	return stdoutBuf.String(), stderrBuf.String(), err
}

// 本地执行shell命令
func ExecCmdLocally(cmd string) (stdout string, stderr string, err error) {
	// 使用 exec 包执行本地命令
	cmds := exec.Command("bash", "-c", cmd) // 或者使用其他shell，比如cmd.exe在Windows上
	var stdoutBuf, stderrBuf bytes.Buffer
	cmds.Stdout = &stdoutBuf
	cmds.Stderr = &stderrBuf
	err = cmds.Run() // 执行命令
	if err != nil {
		stderr = stderrBuf.String()
		return cmd, stderr, err
	}
	logger.Log.Debugf("本地命令[%s]执行成功", cmd)             // 可选，仅在调试时使用
	return stdoutBuf.String(), stderrBuf.String(), nil // 返回标准输出和错误输出
}

// 统计目录下所有文件数量
func CountDirFiles(dirName string) int {
	var count int
	err := filepath.Walk(dirName, func(path string, info os.FileInfo, err error) error {
		if info.IsDir() {
			return nil
		}
		count++
		return nil
	})
	if err != nil {
		logger.Log.Warnf("无法获取目录文件夹下文件数量: %v", err)
		return 0
	}
	return count
}

// ssh判断文件或者目录是否存在
func IsFileOrDirExist(sshClient *ssh.Client, remoteFilePath string) error {
	sftpClient := Getsftpclient(sshClient)
	defer sftpClient.Close()
	_, err := sftpClient.Stat(remoteFilePath)
	if err != nil {
		logger.Log.Debugf("%s 不存在", remoteFilePath)
	} else {
		logger.Log.Debugf("%s 存在", remoteFilePath)
	}
	return err
}

// ssh判断目录是否存在，不存在则创建
func IsDirExistCreate(sshClient *ssh.Client, remoteFilePath string) error {
	sftpClient := Getsftpclient(sshClient)
	defer sftpClient.Close()
	_, err := sftpClient.Stat(remoteFilePath)
	if err != nil {
		if err := sftpClient.MkdirAll(remoteFilePath); err != nil {
			logger.Log.Fatal(remoteFilePath, err)
		} else {
			logger.Log.Debugf("目录：%s 创建完成", remoteFilePath)
		}
	} else {
		logger.Log.Debugf("目录：%s 已存在", remoteFilePath)
	}
	return err
}

// ssh判断文件是否存在，不存在则创建
func IsFileExistCreate(sshClient *ssh.Client, remoteFilePath string, text string) error {
	sftpClient := Getsftpclient(sshClient)
	defer sftpClient.Close()
	_, err := sftpClient.Stat(remoteFilePath)
	if err != nil {
		f, err := sftpClient.Create(remoteFilePath)
		if err != nil {
			logger.Log.Fatal(err)
		} else {
			logger.Log.Debugf("%s 创建完成", remoteFilePath)
		}
		if _, err := f.Write([]byte(text)); err != nil {

			logger.Log.Fatal(err)
		}
		f.Close()
	} else {
		logger.Log.Debugf("%s 已存在", remoteFilePath)
	}
	return err
}

// 本地指定的目录是否存在，如果不存在则创建它
func LocalIsDirExistsCreate(path string) error {
	// 检查目录是否存在
	if _, err := os.Stat(path); os.IsNotExist(err) {
		// 如果目录不存在，则创建它
		err := os.MkdirAll(path, 0755) // 0755是目录的权限
		if err != nil {
			return err // 返回错误
		}
	}
	return nil // 返回nil表示目录存在或已成功创建
}

// 本地判断文件是否存在
func LocalIsFileOrDirExists(filePath string) error {
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return err
	}
	return nil
}

// 本地判断文件是否存在，不存在则创建并写入内容
func LocalIsFileExistCreate(localFilePath string, text string) error {
	// 检查文件是否存在
	if _, err := os.Stat(localFilePath); os.IsNotExist(err) {
		// 文件不存在，创建文件
		f, err := os.Create(localFilePath)
		if err != nil {
			logger.Log.Fatal("创建文件失败:", err)
		}
		defer f.Close()

		// 写入内容到文件
		if _, err := f.Write([]byte(text)); err != nil {
			logger.Log.Error("写入文件失败:", err)
		}
		logger.Log.Debugf("%s 创建完成", localFilePath)
	} else {
		// 文件已存在
		logger.Log.Debugf("%s 已存在", localFilePath)
	}
	return nil
}

// 判断ip格式
func isValidIP(ip string) bool {
	parsedIP := net.ParseIP(ip)
	return parsedIP != nil
}

// FileOrDirExists 检查给定的路径是否为一个文件或目录
func FileOrDirExists(path string) (bool, error) {
	// 使用os.Stat函数获取文件或目录的信息
	// 如果路径不存在，os.Stat会返回一个错误
	_, err := os.Stat(path)
	if err != nil {
		// 使用os.IsNotExist判断错误是否因为路径不存在
		if os.IsNotExist(err) {
			return false, nil // 路径不存在，但这不是一个真正的“错误”，所以返回nil
		}
		return false, err // 其他错误，返回给调用者处理
	}
	return true, nil // 路径存在，没有错误
}

// 判断ip段 ip格式
func ValidateIPStr(inputStr string) ([]string, []string) {
	var normal []string
	var abor []string
	if len(inputStr) == 0 {
		return normal, abor
	}
	// 2. validate if it is IP list, like 192.168.0.5,192.168.0.6,192.168.0.7
	for _, ip := range strings.Split(inputStr, ",") {
		if net.ParseIP(ip) == nil {
			abor = append(abor, ip)
		} else {
			normal = append(normal, ip)
		}
	}
	return normal, abor
}

func IPStrsToIPs(ipStrs []string) []net.IP {
	if ipStrs == nil {
		return nil
	}
	var result []net.IP
	for _, ipStr := range ipStrs {
		if ipStr == "" {
			continue
		}
		result = append(result, net.ParseIP(ipStr))
	}
	return result
}

// 192.168.1.1-2转换成192.168.1.1，192.168.1.2
func TransferToIPList(ipStr string) (string, error) {
	var result []string
	var ips = strings.Split(ipStr, "-")
	if ipStr == "" || !strings.Contains(ipStr, "-") || strings.Contains(ipStr, ",") {
		return ipStr, nil
	}
	if len(ips) != 2 {
		return "", fmt.Errorf("input IP(%s) is invalid, IP range format must be xxx.xxx.xxx.1-xxx.xxx.xxx.2", ipStr)
	}
	if returnedIP := net.ParseIP(ips[0]); returnedIP == nil {
		return "", fmt.Errorf("failed tp parse IP(%s)", ips[0])
	}
	if returnedIP := net.ParseIP(ips[1]); returnedIP == nil {
		return "", fmt.Errorf("failed tp parse IP(%s)", ips[1])
	}

	//ips[0],ips[1] = 192.168.56.3, 192.168.56.7;  result = [192.168.56.3, 192.168.56.4, 192.168.56.5, 192.168.56.6, 192.168.56.7]
	for res := CompareIP(ips[0], ips[1]); res <= 0; {
		result = append(result, ips[0])
		ips[0] = NextIP(ips[0]).String()
		res = CompareIP(ips[0], ips[1])
	}
	if len(result) == 0 {
		return "", fmt.Errorf("input IP(%s) is invalid", ipStr)
	}
	return strings.Join(result, ","), nil
}

func CompareIP(v1, v2 string) int {
	i := IPToInt(v1)
	j := IPToInt(v2)

	if i == nil {
		return 2
	}
	if j == nil {
		return 2
	}

	return i.Cmp(j)
}

func IPToInt(v string) *big.Int {
	ip := net.ParseIP(v).To4()
	if val := ip.To4(); val != nil {
		return big.NewInt(0).SetBytes(val)
	}
	return big.NewInt(0).SetBytes(ip.To16())
}

func NextIP(ip string) net.IP {
	i := IPToInt(ip)
	return i.Add(i, big.NewInt(1)).Bytes()
}

// 清理字符串，包括去除首尾空格、去除换行符和去除所有空格
func CleanField(str string) string {
	// 去除首尾空格
	str = strings.TrimSpace(str)
	// 去除换行符
	str = strings.ReplaceAll(str, "\n", "")
	// 去除所有空格
	str = strings.ReplaceAll(str, " ", "")

	return str
}

// 获取时间戳
func GetTimestamp() string {
	now := time.Now()
	formatted := now.Format("2006-01-02-15-04-05")
	return formatted
}

// WriteInfoallToGobFile 将 Infoall 结构体写入到指定的 gob 文件中
func WriteInfoallToFile(info variable.Infoall, filePath string) error {
	successStr := fmt.Sprintf("Success:\n%v\n", info.Sucess)
	failedStr := fmt.Sprintf("Failed:\n%v\n", info.Failed)
	content := successStr + failedStr

	file, err := os.Create(filePath)
	if err != nil {
		logger.Log.Error(err)
		return err
	}
	defer file.Close()

	_, err = file.WriteString(content)
	if err != nil {
		logger.Log.Error(err)
	}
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

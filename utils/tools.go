package utils

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"vm/logger"

	"golang.org/x/crypto/ssh"
)

func RemoveNewLine(input string) string {
	return strings.ReplaceAll(input, "\n", "")
}

// ExecCmdBySSH 通过 sshClient 执行 cmd 命令
func ExecCmdBySSH(sshClient *ssh.Client, host net.IP, cmd string) (stdout, stderr string, err error) {
	session, err := sshClient.NewSession()
	var stdoutBuf, stderrBuf bytes.Buffer
	session.Stdout = &stdoutBuf
	session.Stderr = &stderrBuf
	if err != nil {
		logger.Log.Info("New ssh session failed:", err.Error())
		return "", "New ssh session failed", err
	}
	defer session.Close()

	err = session.Run(cmd)
	if err != nil {
		logger.Log.Printf("Execute cmd[%v] failed: %v\n", cmd, err)
		return stdoutBuf.String(), stderrBuf.String(), err
	} else {
		logger.Log.Debug(cmd, " 执行成功")
	}
	return stdoutBuf.String(), "", err
}

const (
	Md5sumCmd = "md5sum %s | cut -d\" \" -f1"
)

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
func localMd5Sum(localPath string) string {
	md5, err := FileMD5(localPath)
	if err != nil {
		logger.Log.Errorf("failed to get file md5: %v", err)
		return ""
	}
	return RemoveNewLine(md5)
}

// 获取远端文件md5
func remoteMd5Sum(sshClient *ssh.Client, host net.IP, remoteFilePath string) string {
	cmd := fmt.Sprintf(Md5sumCmd, remoteFilePath)
	remoteMD5, _, err := ExecCmdBySSH(sshClient, host, cmd)
	if err != nil {
		logger.Log.Errorf("failed to count md5 of remote file(%s) on host[%s]: %v", remoteFilePath, host, err)
	}
	return strings.ReplaceAll(remoteMD5, "\n", "")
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
		logger.Log.Warnf("failed to count dir files: %v", err)
		return 0
	}
	return count
}

// 判断文件或者目录是否存在
func IsFileOrDirExist(sshClient *ssh.Client, remoteFilePath string) error {
	sftpClient := Getsftpclient(sshClient)
	defer sftpClient.Close()
	_, err := sftpClient.Stat(remoteFilePath)
	if err != nil {
		logger.Log.Debug(remoteFilePath, " 不存在")
	} else {
		logger.Log.Debug(remoteFilePath + " 已存在")
	}
	return err
}

// 判断目录是否存在，不存在则创建
func IsDirExistCreate(sshClient *ssh.Client, remoteFilePath string) error {
	sftpClient := Getsftpclient(sshClient)
	defer sftpClient.Close()
	_, err := sftpClient.Stat(remoteFilePath)
	if err != nil {
		if err := sftpClient.MkdirAll(remoteFilePath); err != nil {
			logger.Log.Fatal(err)
		} else {
			logger.Log.Debug(remoteFilePath + " 创建完成")
		}
	} else {
		logger.Log.Debug(remoteFilePath + " 已存在")
	}
	return err
}

// 判断文件是否存在，不存在则创建
func IsFileExistCreate(sshClient *ssh.Client, remoteFilePath string, text string) error {
	sftpClient := Getsftpclient(sshClient)
	defer sftpClient.Close()
	_, err := sftpClient.Stat(remoteFilePath)
	if err != nil {
		f, err := sftpClient.Create(remoteFilePath)
		if err != nil {
			logger.Log.Fatal(err)
		} else {
			logger.Log.Debug(remoteFilePath + " 文件创建完成")
		}
		if _, err := f.Write([]byte(text)); err != nil {

			logger.Log.Fatal(err)
		}
		f.Close()
	} else {
		logger.Log.Info(remoteFilePath + "已存在")
	}
	return err
}

// 判断ip格式
func isValidIP(ip string) bool {
	parsedIP := net.ParseIP(ip)
	return parsedIP != nil
}

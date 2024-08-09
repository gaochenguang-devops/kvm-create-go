package utils

import (
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"vm/logger"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// 获取sftp连接
func Getsftpclient(client *ssh.Client) *sftp.Client {
	ftpclient, err := sftp.NewClient(client)
	if err != nil {
		logger.Log.Panic("创建sftp客户端失败", err)
	}
	return ftpclient
}

// 获取ssh连接
func GetSSHConect(host net.IP, user string, port int, password string) *ssh.Client {
	con := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
		},
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			return nil
		},
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	sshClient, err := ssh.Dial("tcp", addr, con)
	if err != nil {
		logger.Log.Error("主机：", host, " ssh连接建立失败，请检查端口或者密码")
		logger.Log.Panic(err)
	} else {
		logger.Log.Info("主机：", host, " 连接建立完成")
	}
	return sshClient
}

// 目录传输
func CopyLocalDirToRemote(sshclient *ssh.Client, host net.IP, localPath, remotePath string) {
	localFiles, err := os.ReadDir(localPath)
	sftpClient := Getsftpclient(sshclient)
	defer sftpClient.Close()
	if err != nil {
		logger.Log.Errorf("failed to read local path dir(%s) on host(%s): %s", localPath, host, err)
		return
	}
	if err = sftpClient.MkdirAll(remotePath); err != nil {
		logger.Log.Errorf("failed to create remote path %s: %v", remotePath, err)
		return
	}
	for _, file := range localFiles {
		lfp := path.Join(localPath, file.Name())
		rfp := path.Join(remotePath, file.Name())
		if file.IsDir() {
			if err = sftpClient.MkdirAll(rfp); err != nil {
				logger.Log.Errorf("failed to create remote path %s: %v", rfp, err)
				return
			}
			CopyLocalDirToRemote(sshclient, host, lfp, rfp)
		} else {
			err := CopyLocalFileToRemote(sshclient, host, lfp, rfp)
			if err != nil {
				errMsg := fmt.Sprintf("failed to copy local file(%s) to remote(%s) on host(%s): %v", lfp, rfp, host, err)
				logger.Log.Error(errMsg)
				return
			}
		}
	}
}

// 文件传输
func CopyLocalFileToRemote(sshclient *ssh.Client, host net.IP, localPath, remotePath string) error {
	var (
		srcMd5, dstMd5 string
	)
	srcMd5 = localMd5Sum(localPath)
	sftpclient := Getsftpclient(sshclient)
	defer sftpclient.Close()
	if _, err := sftpclient.Stat(remotePath); err != nil {
	} else {
		dstMd5 = remoteMd5Sum(sshclient, host, remotePath)
		if srcMd5 == dstMd5 {
			logger.Log.Debugf("remote dst %s already exists and is the latest version , skip copying process", remotePath)
			return nil
		}
	}
	srcFile, err := os.Open(filepath.Clean(localPath))
	if err != nil {
		return err
	}
	defer func() {
		if err := srcFile.Close(); err != nil {
			logger.Log.Errorf("failed to close file: %v", err)
		}
	}()
	ftpclient := Getsftpclient(sshclient)
	defer ftpclient.Close()
	dstFile, err := ftpclient.Create(remotePath)
	if err != nil {
		return err
	}
	fileStat, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("failed to get file stat: %v", err)
	}
	// TODO seems not work
	if err := dstFile.Chmod(fileStat.Mode()); err != nil {
		return fmt.Errorf("failed to chmod remote file: %v", err)
	}
	defer func() {
		if err := dstFile.Close(); err != nil {
			logger.Log.Errorf("failed to close file: %v", err)
		}
	}()
	_, err = io.Copy(dstFile, srcFile)
	if err != nil {
		return err
	}
	dstMd5 = remoteMd5Sum(sshclient, host, remotePath)
	if srcMd5 != dstMd5 {
		return fmt.Errorf("[ssh] failed to validate md5sum: (%s != %s)", srcMd5, dstMd5)
	}
	return nil
}

// 自动判断文件或者目录传输
func Copy(sshclient *ssh.Client, host net.IP, localPath, remotePath string) error {
	logger.Log.Debugf("remote copy files src %s to dst [%s]:%s", localPath, host.String(), remotePath)
	f, err := os.Stat(localPath)
	if err != nil {
		return fmt.Errorf("failed to get file stat of path(%s): %s", localPath, err)
	}

	sftpClient := Getsftpclient(sshclient)
	defer sftpClient.Close()
	baseRemoteFilePath := filepath.Dir(remotePath)
	_, err = sftpClient.ReadDir(baseRemoteFilePath)
	if err != nil {
		if err = sftpClient.MkdirAll(baseRemoteFilePath); err != nil {
			return err
		}
	}

	if f.IsDir() {
		CopyLocalDirToRemote(sshclient, host, localPath, remotePath)
	} else {
		err = CopyLocalFileToRemote(sshclient, host, localPath, remotePath)
		if err != nil {
			logger.Log.Error(err)
		}
	}
	return nil
}

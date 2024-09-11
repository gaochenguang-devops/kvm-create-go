package utils

import (
	"bytes"
	"strings"
	"text/template"
	"vm/logger"
	"vm/variable"

	"golang.org/x/crypto/ssh"
)

func TemplateCreate(ssh_client *ssh.Client, name string, tem string, vm variable.Vm, path string) string {
	tmp, err := template.New(name).Parse(tem)
	if err != nil {
		logger.Log.Panic(err)

	}
	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err = tmp.Execute(&buffer, vm)
	if err != nil {
		logger.Log.Panic(err)
	}
	result := buffer.String()
	IsFileExistCreate(ssh_client, path, result)
	return result
}

func LocalTemplateCreate(name string, tem string, vm variable.Vm, path string) string {
	tmp, err := template.New(name).Parse(tem)
	if err != nil {
		logger.Log.Panic(err)

	}
	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err = tmp.Execute(&buffer, vm)
	if err != nil {
		logger.Log.Panic(err)
	}
	result := buffer.String()
	LocalIsFileExistCreate(path, result)
	return result
}

func TemplateNetCreate(ssh_client *ssh.Client, name string, tem string, ip variable.Ip, path string) string {

	tmp, err := template.New(name).Parse(tem)
	if err != nil {
		logger.Log.Panic(err)
	}
	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err = tmp.Execute(&buffer, ip)
	if err != nil {
		logger.Log.Panic(err)
	}
	result := buffer.String()
	IsFileExistCreate(ssh_client, path, result)
	return result
}

func LocalTemplateNetCreate(name string, tem string, ip variable.Ip, path string) string {
	tmp, err := template.New(name).Parse(tem)
	if err != nil {
		logger.Log.Panic(err)
	}

	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err = tmp.Execute(&buffer, ip)
	if err != nil {
		logger.Log.Panic(err)
	}
	result := buffer.String()
	LocalIsFileExistCreate(path, result)
	return result
}

// containsFunc 是一个自定义函数，用于检查一个字符串是否包含另一个字符串。
var containsFunc = func(s, substr string) bool {
	logger.Log.Info("虚机系统为: ", s)
	return strings.Contains(s, substr)
}

func TemplateCreateByFunc(ssh_client *ssh.Client, name string, tem string, vm variable.Vm, path string) string {

	tmp := template.Must(template.New(name).Funcs(template.FuncMap{
		"contains": containsFunc,
	}).Parse(tem))

	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err := tmp.Execute(&buffer, vm)
	if err != nil {
		logger.Log.Panic(err)
	}
	result := buffer.String()
	IsFileExistCreate(ssh_client, path, result)
	return result
}

func LocalTemplateCreateByFunc(name string, tem string, vm variable.Vm, path string) string {

	tmp := template.Must(template.New(name).Funcs(template.FuncMap{
		"contains": containsFunc,
	}).Parse(tem))

	//获取替换后的yaml模板
	var buffer bytes.Buffer
	err := tmp.Execute(&buffer, vm)
	if err != nil {
		logger.Log.Panic(err)
	}
	result := buffer.String()
	LocalIsFileExistCreate(path, result)
	return result
}

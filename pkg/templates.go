package utils

import (
	"bytes"
	"strings"
	"text/template"
	"vm/variable"

	"golang.org/x/crypto/ssh"
)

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

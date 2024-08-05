package variable

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type Pm struct {
	Pm_manage_ip string
	Vm           []Vm
}

type Ip struct {
	Mip     string
	Vlan    string
	Gateway string
	Netmask string
	Mac     string
	Net     string
}
type Vm struct {
	Hostname  string
	Os        string
	Cpu       int
	Mem       int
	Os_disk   int
	Data_disk int
	Ip        []Ip
}
type Flags struct {
	User        string
	Password    string
	Port        int
	Hosts       string
	Concurrency int
}

type Commands struct {
	Command string
}

const X86_tem = `{{if contains .Os "arm"}}
<domain type='kvm'>
    <name>{{.Hostname}}</name>
    <vcpu>{{.Cpu}}</vcpu>
    <memory>{{.Mem}}</memory>
    <os>
	    <type arch='aarch64' machine='virt-4.1'>hvm</type>
		<loader readonly='yes' type='pflash'>/usr/share/edk2-armvirt/aarch64/QEMU_CODE.fd</loader>
        <boot dev='hd'/>
    </os>
    <features>
        <acpi/>
    </features>
    <cpu mode='host-passthrough' check='none'/>
    <clock offset='utc'/>
    <on_poweroff>destroy</on_poweroff>
    <on_reboot>restart</on_reboot>
    <on_crash>destroy</on_crash>
    <devices>
        <emulator>/usr/libexec/qemu-kvm</emulator>
        <disk type='file' device='disk'>
            <source file='/apps/vmimages/{{.Hostname}}/sys_disk'/>
            <target dev='sda' bus='scsi'/>
            <driver name='qemu' type='qcow2' cache='none'/>
        </disk>
        <disk type='file' device='cdrom'>
            <source file='/apps/vmimages/{{.Hostname}}/init.iso'/>
            <target dev='hdc' bus='scsi'/>
            <readonly/>
            <driver name='qemu' type='raw'/>
        </disk>
		{{if .Data_disk}}
        <disk type='file' device='disk'>
            <source file='/apps/vmimages/{{.Hostname}}/data_disk'/>
            <target dev='sdb' bus='scsi'/>
            <driver name='qemu' type='qcow2' cache='none'/>
        </disk>
		{{end}}
        {{range .Ip}}<interface type='bridge'>
        <source bridge='br{{.Vlan}}'/>
        <mac address='{{.Mac}}'/>
        <model type='virtio'/>
        </interface>{{end}}
	    <serial type='pty'><target port='0'/></serial>
	    <console type='pty'><target type='serial' port='0'/></console>
        <controller type='scsi' index='0' model='virtio-scsi'/>
        <controller type='usb' model='qemu-xhci'/>
        <input type='tablet' bus='usb'/>
		<input type='keyboard' bus='usb'/>
        <graphics type='vnc' listen='0.0.0.0' port='-1' passwd='Gl_#9uzh'/>
    </devices>
</domain>
 {{else}}
<domain type='kvm'>
<name>{{.Hostname}}</name>
<vcpu>{{.Cpu}}</vcpu>
<memory>{{.Mem}}</memory>
<os>
	<type arch='x86_64'>hvm</type>
	<boot dev='hd'/>
</os>
<devices>
	<emulator>/usr/libexec/qemu-kvm</emulator>
	<disk type='file' device='disk'>
		<source file='/apps/vmimages/{{.Hostname}}/sys_disk'/>
		<target dev='vda'/>
		<driver name='qemu' type='qcow2' cache='none'/>
	</disk>
	<disk type='file' device='cdrom'>
		<source file='/apps/vmimages/{{.Hostname}}/init.iso'/>
		<target dev='hdc'/>
		<readonly/>
		<driver name='qemu' type='raw'/>
	</disk>
	{{if .Data_disk}}
        <disk type='file' device='disk'>
            <source file='/apps/vmimages/{{.Hostname}}/data_disk'/>
            <target dev='vdb'/>
            <driver name='qemu' type='qcow2' cache='none'/>
        </disk>
	{{end}}
	<controller type='scsi' index='0' model='virtio-scsi'>
		<address type='pci' domain='0x0000' bus='0x00' slot='0x09' function='0x0'/>
	</controller>
	{{range .Ip}}<interface type='bridge'>
    <source bridge='br{{.Vlan}}'/>
    <mac address='{{.Mac}}'/>
    <model type='virtio'/>
    </interface>{{end}}
	<graphics type='vnc' listen='0.0.0.0' port='-1' passwd='Gl_#9uzh'/>
	<input type='tablet' bus='usb'/>
	<serial type='pty'>
	<target port='0'/>
	</serial>
	<console type='pty'>
		<target type='serial' port='0'/>
	</console>
	</devices>
	<features>
		<acpi/>
	</features>
	<clock offset='localtime'/>
	</domain>
{{end}}
`
const Net_tem = `HOSTNAME={{.Hostname}}{{range $index,$item:= .Ip}}
ETH{{$index}}_IP={{index .Mip}}
ETH{{$index}}_NETMASK={{index .Netmask}}
ETH{{$index}}_GATEWAY={{index .Gateway}}{{end}}
`

const Pm_br_net_tem = `TYPE=Bridge
BOOTPROTO=static
ONBOOT=yes
DEVICE=br{{.Vlan}}
`
const Pm_bond_net_tem = `VLAN=yes
BOOTPROTO=static
DEVICE={{.Net}}{{.Vlan}}
ONBOOT=yes
BRIDGE=br{{.Vlan}}
`
const Remote_vm_cache_dir = "/apps/vmimages/.cache/"

const Remote_vm_backup_dir = "/apps/vmimages/backup/"

// 声明一个全局的map变量
var OsMap map[string]string
var Init_sh string

// bclinux_qcow2	bclinux7.6-200G.qcow2
// bclinux_ldk_qcow2	bclinux7-6-LDK-500G.qcow2
// bclinux_hg_qcow2	bclinux7.6_ForHygon-200G.qcow2
// bclinux_hg_ldk_qcow2	bclinux7.6LDK_ForHygon-200G.qcow2
// windows_server_qcow2	Windows-Server-2016-standard-zh_CN-NoKMS-Pagingfile-8G-virto-scsi-20190917-new.qcow2
// bclinux8_qcow2	bclinux8-2-500G.qcow2
// bclinux_euler21_qcow2	bclinux-for-Euler-21.10-200G.x86_64.qcow2
// bclinux_euler21_arm_qcow2	bclinux-for-Euler-21.10-200G.aarch64.qcow2

func init() {
	// 初始化map，在这里也可以预先填充map的初始值
	// OsMap["bclinux_euler21_qcow2"] = "bclinux-for-Euler-21.10-200G.x86_64.qcow2"
	// OsMap["bclinux_euler21_arm_qcow2"] = "bclinux-for-Euler-21.10-200G.aarch64.qcow2"
	// OsMap["bclinux_qcow2"] = "bclinux7.6-200G.qcow2"
	// OsMap["bclinux_hg_qcow2"] = "bclinux7.6_ForHygon-200G.qcow2"
	// OsMap["bclinux_hg_ldk_qcow2"] = "bclinux7.6LDK_ForHygon-200G.qcow2"
	// OsMap["windows_server_qcow2"] = "Windows-Server-2016-standard-zh_CN-NoKMS-Pagingfile-8G-virto-scsi-20190917-new.qcow2"
	// OsMap["bclinux8_qcow2"] = "bclinux8-2-500G.qcow2"
	// OsMap["bclinux_ldk_qcow2"] = "bclinux7-6-LDK-500G.qcow2"

	// 创建一个空的map来存储文件路径
	OsMap = make(map[string]string)
	// 打开文件
	file, err := os.Open("init/map.txt")
	if err != nil {
		fmt.Println("无法打开文件:", err)
		return
	}
	defer file.Close()

	// 创建一个扫描器来读取文件内容
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		// 假设每一行的格式为 key=value，使用等号分隔键和值
		parts := strings.Split(line, "=")
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])   // 去除键名前后的空格
			value := strings.TrimSpace(parts[1]) // 去除值前后的空格
			OsMap[key] = value                   // 将键值对存入map中
		} else {
			fmt.Println("无法解析的行:", line)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Println("读取文件时出错:", err)
	}

}

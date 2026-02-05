package variable

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"time"
	"vm/logger"
)

type Pm struct {
	Pm_manage_ip string
	Vm           []Vm
}

type Ip struct {
	Mip       string
	Vlan      string
	Gateway   string
	Netmask   string
	V6        string
	V6Netmask string
	V6Gateway string
	Mac       string
	Net       string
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
	Sf          bool
	Force       bool // 强制创建，即使存在冲突
}

type LocalFlags struct {
	Ip    string
	Force bool // 强制创建，即使存在冲突
}

type Commands struct {
	Command        string
	Timeout        int    // 命令执行超时时间(秒)
	Format         string // 输出格式: text, json, table
	Filter         string // 过滤输出结果(grep)
	SaveHistory    bool   // 是否保存命令历史
	Target         string // 目标主机或虚拟机IP，多个用逗号分隔
	TargetType     string // 目标类型: host, vm, auto
	LegacyVmTarget string // 旧版本的虚拟机目标IP参数（兼容性）
}

const X86_tem = `{{if contains .Os "arm"}}
<domain type='kvm' xmlns:qemu='http://libvirt.org/schemas/domain/qemu/1.0'>
    <name>{{.Hostname}}</name>
    <vcpu>{{.Cpu}}</vcpu>
	<cputune>
        <shares>16384</shares>
    </cputune>
    <memory>{{.Mem}}</memory>
    <os>
        <type arch='aarch64' machine='virt-4.1'>hvm</type>
        <loader readonly='yes' type='pflash'>/usr/share/edk2-armvirt/aarch64/QEMU_CODE.fd</loader>
        <boot dev='hd'/>
    </os>
    <cpu mode='host-passthrough' check='none'/>
    <devices>
        <emulator>/usr/libexec/qemu-kvm</emulator>
        <disk type='file' device='disk'>
            <source file='/apps/vmimages/{{.Hostname}}/disk.0'/>
            <target dev='vda'/>
            <driver name='qemu' type='qcow2' cache='none'/>
        </disk>
        <disk type='file' device='cdrom'>
            <source file='/apps/vmimages/{{.Hostname}}/disk.1'/>
            <target dev='hdc' bus='scsi'/>
            <readonly/>
            <driver name='qemu' type='raw'/>
        </disk>
        {{if .Data_disk}}
        <disk type='file' device='disk'>
            <source file='/apps/vmimages/{{.Hostname}}/disk.2'/>
            <target dev='vdb'/>
            <driver name='qemu' type='qcow2' cache='none'/>
        </disk>
        {{end}}
        <controller type='scsi' index='0' model='virtio-scsi'/>
        <controller type='usb' model='qemu-xhci'/>
        <input type='tablet' bus='usb'/>
        <input type='keyboard' bus='usb'/>
        {{range .Ip}}<interface type='bridge'>
            <source bridge='br{{.Vlan}}'/>
            <mac address='{{.Mac}}'/>
            <model type='virtio'/>
        </interface>{{end}}
        <serial type='pty'><target port='0'/></serial>
        <console type='pty'><target type='serial' port='0'/></console>
        <graphics type='vnc' listen='0.0.0.0' port='-1' passwd='Gly_#9uzh'/>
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
 {{else}}
<domain type='kvm' xmlns:qemu='http://libvirt.org/schemas/domain/qemu/1.0'>
    <name>{{.Hostname}}</name>
    <vcpu>{{.Cpu}}</vcpu>
    <cputune>
        <shares>16384</shares>
    </cputune>
    <memory>{{.Mem}}</memory>
    <os>
        <type arch='x86_64'>hvm</type>
        <boot dev='hd'/>
    </os>
    <cpu mode='host-passthrough' check='none'/>
    <devices>
        <emulator>/usr/libexec/qemu-kvm</emulator>
        <disk type='file' device='disk'>
            <source file='/apps/vmimages/{{.Hostname}}/disk.0'/>
            <target dev='vda'/>
            <driver name='qemu' type='qcow2' cache='none'/>
        </disk>
        <disk type='file' device='cdrom'>
            <source file='/apps/vmimages/{{.Hostname}}/disk.1'/>
            <target dev='hdc'/>
            <readonly/>
            <driver name='qemu' type='raw'/>
        </disk>
        {{if .Data_disk}}
        <disk type='file' device='disk'>
            <source file='/apps/vmimages/{{.Hostname}}/disk.2'/>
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
ETH{{$index}}_GATEWAY={{index .Gateway}}{{if .V6}}
ETH{{$index}}_IPV6={{index .V6}}
ETH{{$index}}_IPV6NETMASK={{index .V6Netmask}}
ETH{{$index}}_IPV6GATEWAY={{index .V6Gateway}}{{end}}{{end}}
`

const Pm_br_net_tem = `TYPE=Bridge
BOOTPROTO=static
ONBOOT=yes
DEVICE=br{{.Vlan}}
`
const Pm_bond_net_tem = `VLAN=yes
BOOTPROTO=static
DEVICE={{.Net}}.{{.Vlan}}
ONBOOT=yes
BRIDGE=br{{.Vlan}}
`
const Remote_vm_cache_dir = "/apps/vmimages/.cache/"

const Remote_vm_backup_dir = "/apps/vmimages/backup/"

// 声明一个全局的map变量
var OsMap map[string]string
var Init_sh string

type Infoall struct {
	Sucess []string
	Failed []string
}

// HostStats 存储单个主机的虚拟机创建统计数据
type HostStats struct {
	HostIP     string        // 主机IP地址
	Hostname   string        // 主机名称
	CPUInfo    string        // CPU信息
	MemInfo    string        // 内存信息
	OSInfo     string        // 操作系统信息
	KVMVersion string        // KVM版本
	TotalVMs   int           // 主机上创建的虚拟机总数
	SuccessVMs int           // 成功创建的虚拟机数
	FailedVMs  int           // 创建失败的虚拟机数
	SkippedVMs int           // 跳过创建的虚拟机数
	StartTime  time.Time     // 创建开始时间
	EndTime    time.Time     // 创建结束时间
	Duration   time.Duration // 创建耗时
	VMDetails  []VMDetail    // 虚拟机详细信息
}

// VMDetail 存储单个虚拟机的详细信息
type VMDetail struct {
	Hostname    string        // 虚拟机主机名
	OS          string        // 操作系统类型
	CPU         int           // CPU核心数
	Memory      int           // 内存大小(MB)
	OSDisk      int           // 系统盘大小(GB)
	DataDisk    int           // 数据盘大小(GB)
	IPAddresses []Ip          // IP地址信息
	Status      string        // 创建状态：成功/失败/跳过
	ErrorMsg    string        // 错误信息(如果有)
	StartTime   time.Time     // 创建开始时间
	EndTime     time.Time     // 创建结束时间
	Duration    time.Duration // 创建耗时
	Command     string        // 执行的命令(shell命令执行时使用)
}

// TaskStats 存储整个创建任务的统计数据
type TaskStats struct {
	StartTime       time.Time     // 任务开始时间
	EndTime         time.Time     // 任务结束时间
	Duration        time.Duration // 任务总耗时
	TotalHosts      int           // 总主机数
	TotalVMs        int           // 总虚拟机数
	SuccessVMs      int           // 成功创建的虚拟机数
	FailedVMs       int           // 创建失败的虚拟机数
	SkippedVMs      int           // 跳过创建的虚拟机数
	ResourceCPU     int           // 分配的总CPU核心数
	ResourceMem     int           // 分配的总内存(MB)
	Concurrency     int           // 并发数(批量创建时)
	BatchCreation   bool          // 是否为批量创建
	HostsStats      []HostStats   // 各主机的统计数据
	ConflictChecked bool          // 是否进行了冲突检查
	Conflicts       []string      // 检测到的冲突信息
}

var Info Infoall

func init() {
	// 检查当前工作目录是否正确
	checkWorkingDirectory()

	// 初始化操作系统映射表
	initOSMap()
}

// checkWorkingDirectory 检查当前工作目录是否包含必要的子目录
func checkWorkingDirectory() {
	requiredDirs := []string{"files", "init"}

	for _, dir := range requiredDirs {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			logger.Log.Error("错误: 执行目录错误，请确保在kvm-create-go脚本目录中执行")
			os.Exit(1)
		}
	}

	// 检查通过，输出当前工作目录
	workDir, err := os.Getwd()
	if err != nil {
		logger.Log.Warnf("无法获取当前工作目录: %v", err)
	} else {
		logger.Log.Debugf("当前工作目录: %s", workDir)
	}
}

// initOSMap 从map.txt文件加载操作系统映射信息
func initOSMap() {
	mapFilePath := "init/map.txt"
	logger.Log.Debugf("正在加载操作系统映射文件: %s", mapFilePath)

	// 初始化空map
	OsMap = make(map[string]string)

	// 检查文件是否存在
	if _, err := os.Stat(mapFilePath); os.IsNotExist(err) {
		logger.Log.Errorf("操作系统映射文件不存在: %s", mapFilePath)
		return
	}

	// 打开文件
	file, err := os.Open(mapFilePath)
	if err != nil {
		logger.Log.Errorf("无法打开操作系统映射文件: %v", err)
		return
	}
	defer file.Close()

	// 创建一个扫描器来读取文件内容
	scanner := bufio.NewScanner(file)
	lineNum := 0

	// 逐行读取并解析
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		line = strings.TrimSpace(line)

		// 跳过空行和注释行
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// 解析键值对
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			logger.Log.Warnf("第%d行格式不正确，已跳过: %s", lineNum, line)
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		// 检查键和值是否为空
		if key == "" {
			logger.Log.Warnf("第%d行键名为空，已跳过", lineNum)
			continue
		}

		// 使用filepath.Clean处理路径
		if value != "" {
			value = filepath.Clean(value)
			OsMap[key] = value
			logger.Log.Debugf("已加载映射: %s -> %s", key, value)
		} else {
			logger.Log.Warnf("第%d行值为空，已跳过: %s", lineNum, key)
		}
	}

	// 检查扫描过程中是否出错
	if err := scanner.Err(); err != nil {
		logger.Log.Errorf("读取操作系统映射文件出错: %v", err)
		return
	}

	// 输出加载结果
	if len(OsMap) > 0 {
		logger.Log.Debugf("成功加载%d个操作系统映射", len(OsMap))
	} else {
		logger.Log.Warnf("未加载任何操作系统映射，请检查文件内容")
	}
}

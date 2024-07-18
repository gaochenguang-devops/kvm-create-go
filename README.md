### 1 脚本目录

```
.
├── bclinux-for-Euler-21.10-200G.x86_64.qcow2   //虚机镜像
├── files
│   ├── bridge-utils-1.5-9.el7.x86_64.rpm       //网桥安装包
│   ├── init.sh                                 //虚机初始化脚本
│   └── vconfig-1.9-16.el7.x86_64.rpm           //vlan工具
├── kvmcreate                                   //虚机创建脚本
├── parameter.xlsx                              //虚机信息
└── README                                      //说明文档

1 directory, 6 files

```

### 2 镜像对照表

```
缺省操作系统qcow2缩写         缺省操作系统qcow2完整名称
bclinux_qcow2	           bclinux7.6-200G.qcow2
bclinux_ldk_qcow2	       bclinux7-6-LDK-500G.qcow2
bclinux_hg_qcow2	       bclinux7.6_ForHygon-200G.qcow2
bclinux_hg_ldk_qcow2	   bclinux7.6LDK_ForHygon-200G.qcow2
windows_server_qcow2	   Windows-Server-2016-standard-zh_CN-NoKMS-Pagingfile-8G-virto-scsi-20190917-new.qcow2
bclinux8_qcow2	            bclinux8-2-500G.qcow2
bclinux_euler21_qcow2	    bclinux-for-Euler-21.10-200G.x86_64.qcow2
bclinux_euler21_arm_qcow2	bclinux-for-Euler-21.10-200G.aarch64.qcow2

```

### 3 使用

```
[root@k8s-master-2 vm-create]# kvmcreate --help

	这是一个虚拟机创建脚本，可以一键完成kvm虚拟机创建

Usage:
  kvmcreate [command]

Available Commands:
  completion  Generate the autocompletion script for the specified shell
  create      运行kvm虚拟机
  delete      删除kvm虚拟机
  help        Help about any command
  install     安装kvm包
  version     version

Flags:
      --config string   config file (default is ./parameter.xlsx)
  -d, --debug           turn on debug mode
  -h, --help            help for kvmcreate

Use "kvmcreate [command] --help" for more information about a command.
```

**脚本使用**

```
cd vm-create && chmod +x kvmcreate && mv kvmcreate /usr/bin/
```



#### 1）安装虚拟化环境

```
[root@k8s-master-3 vm-create]# kvmcreate install -a
time="2024-07-18 17:33:29" level=info msg="SSH 连接建立完成" line="utils/sshsftp.go:42"
time="2024-07-18 17:33:29" level=info msg="物理机: 192.168.10.202`````````开始安装虚拟化环境···········" line="utils/install.go:15"
time="2024-07-18 17:33:30" level=info msg="物理机: 192.168.10.202`````````KVM安装完成···········" line="utils/install.go:28"

```



#### 2）创建虚机

```
[root@k8s-master-2 vm-create]# kvmcreate create --help
通过excel和脚本，实现批量kvm虚拟机创建.  example: ./vm create -a

Usage:
  kvmcreate create [flags]

Flags:
  -a, --all               是否开始创建。默认False
  -h, --help              help for create
  -p, --password string   ssh密码 (default "1")
  -P, --port int          ssh端口 (default 22)
  -u, --user string       ssh用户名 (default "root")

Global Flags:
      --config string   config file (default is ./parameter.xlsx)
  -d, --debug           turn on debug mode

可选密码、端口

[root@k8s-master-3 vm-create]# kvmcreate create -a
time="2024-07-18 17:33:44" level=info msg="SSH 连接建立完成" line="utils/sshsftp.go:42"
time="2024-07-18 17:33:44" level=info msg="-----------物理机：192.168.10.202 虚拟机：EULER-TEST-3开始创建---------------" line="utils/createanddelete.go:43"
time="2024-07-18 17:33:45" level=info msg="----------虚拟机：EULER-TEST-3   创建完成---------" line="utils/createanddelete.go:128"


```



#### **3）删除虚机（危险操作）**

```
[root@k8s-master-3 vm-create]# kvmcreate delete  -a
time="2024-07-18 17:33:54" level=info msg="SSH 连接建立完成" line="utils/sshsftp.go:42"
time="2024-07-18 17:33:54" level=info msg="-----------物理机：192.168.10.202 虚拟机：EULER-TEST-3 开始删除---------------" line="utils/createanddelete.go:107"
time="2024-07-18 17:33:54" level=info msg="-----------虚拟机：EULER-TEST-3:  清理完成---------" line="utils/createanddelete.go:148

```


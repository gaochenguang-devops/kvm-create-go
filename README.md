

v1.4: 优化虚拟机删除方式，将rm改为mv

v1.5: 支持虚拟机初始化ipv6

v1.5.3: 新增支持免密执行

v1.5.4 新增本地创建和删除，用于无法ssh的场景

v1.5.5 修改init.sh，新增默认网关注释

v1.5.7 更新init.sh，新增数据盘挂载，仅支持ecs/ecso，其他项目请注释相应脚本内容

v1.5.10 更新template以及修复宿主机网卡配置bug

v1.5.12 更新虚机系统盘、数据盘、初始化脚本的命名规范

V1.5.13 新增本地镜像校验，确保镜像存在，优化并发创建，避免由于部分宿主机不通导致的创建停止，新增日志记录

v1.5.14 修复bond网卡配置

v1.5.15 更新x86虚机的cpu模式

v1.5.16 优化系统盘传输

v1.5.17 新增mac地址生成脚本，可以在linux服务器执行，命令：sh mac.sh 10  ，如果在windows，请执行mac.exe,然后交互输入需要的mac地址数量

v1.5.18 修改创建以及删除日志保存目录


### 1 脚本目录

```
.
├── bclinux-for-Euler-21.10-200G.x86_64.qcow2   //虚机镜像
├── files
│   ├── bridge-utils-1.7-1.oe1.aarch64.rpm       //网桥安装包
│   ├── bridge-utils-1.7-1.oe1.x86_64.rpm       //网桥安装包
│   └── vconfig-1.9-26.oe1.aarch64.rpm           //vlan工具
│   └── vconfig-1.9-26.oe1.x86_64.rpm           //vlan工具
├── init
│   ├── init.sh                                 //虚机初始化脚本
│   ├── map.txt                                 //镜像映射，可修改
├── kvm-create-go                                   //虚机创建脚本
├── parameter.xlsx                              //虚机信息
└── README                                      //说明文档

1 directory, 10 files

注意：
1 、init.sh中的echo root:'GcmTy2o2+vHaWzn1h1E=' | chpasswd可自行修改，此为虚拟机密码设置
2、map.txt中为镜像到镜像文件的名称映射，第二列可自行修改为实际的qcow2,第一列不要动
3、虚拟机镜像要放到脚本目录中
4、parameter.xlsx中的数据盘大小单位为G，1T则为1024G，不要写1000G，避免导致挂载不生效

```

### 2 镜像对照表

```
缺省操作系统qcow2缩写         缺省操作系统qcow2完整名称
bclinux_qcow2=bclinux7.6-200G.qcow2
bclinux_ldk_qcow2=bclinux7-6-LDK-500G.qcow2
bclinux_hg_qcow2=bclinux7.6_ForHygon-200G.qcow2
bclinux_hg_ldk_qcow2=bclinux7.6LDK_ForHygon-200G.qcow2
windows_server_qcow2=Windows-Server-2016-standard-zh_CN-NoKMS-Pagingfile-8G-virto-scsi-20190917-new.qcow2
bclinux8_qcow2=bclinux8-2-500G.qcow2
bclinux_euler21_qcow2=bclinux-for-euler_x86_500g-20240119.qcow2
bclinux_euler21_arm_qcow2=bclinux-for-Euler-21.10-500G.arm64.qcow2

```

### 3 使用

```
[root@k8s-master-3 kvm-create-go_1.2.0_linux_x86_64]# ./kvm-create-go --help
通过excel和脚本，实现批量kvm虚拟机创建.

Usage:
  kvmcreate create [flags]

Flags:
  -f, --concurrency int   指定host并发数，默认为1 (default 1)
  -h, --help              help for create
  -l, --limit string      指定单台pm创建所属的vm
  -p, --password string   ssh密码 (default "1")
  -P, --port int          ssh端口 (default 22)
  -u, --user string       ssh用户名 (default "root")
  -y, --verify            确认是否开始创建。默认False

Global Flags:
      --config string   config file (default is ./parameter.xlsx)
  -d, --debug           turn on debug mode
```

**脚本使用**

```
cd kvm-create-go_1.2.0_linux_x86_64 && chmod +x kvm-create-go && mv kvm-create-go /usr/bin/
```

#### 1）按照parameter.xlsx  说明填写需要创建的虚拟机信息

 将镜像放入脚本目录

#### 2）安装虚拟化环境

```
kvm-create-go help install

预先安装kvm虚拟化包.

Usage:
  kvm-create-go install [flags]

Flags:
  -h, --help              help for install
  -p, --password string   ssh密码 (default "1")
  -P, --port int          ssh端口 (default 22)
  -u, --user string       ssh用户名 (default "root")
  -y, --verify            是否开始安装虚拟化环境。默认False

Global Flags:
      --config string   config file (default is ./parameter.xlsx)
  -d, --debug           turn on debug mode


[root@xxxxxxxxxx kvm-create-go_1.4.1_linux_x86_64]# kvm-create-go install -y -p "xxxxx" -f5
time="2024-07-18 17:33:29" level=info msg="SSH 连接建立完成" line="utils/sshsftp.go:42"
time="2024-07-18 17:33:29" level=info msg="物理机: 192.168.10.202`````````开始安装虚拟化环境···········" line="utils/install.go:15"  
time="2024-07-18 17:33:30" level=info msg="物理机: 192.168.10.202`````````KVM安装完成···········" line="utils/install.go:28"

```

#### 3）创建虚机

```
[root@xxxxxxxxxx kvm-create-go_1.4.1_linux_x86_64]# kvm-create-go create --help
通过excel和脚本，实现批量kvm虚拟机创建.

Usage:
  kvmcreate create [flags]

Flags:
  -f, --concurrency int   指定host并发数，默认为1 (default 1)
  -h, --help              help for create
  -l, --limit string      指定单台pm创建所属的vm
  -p, --password string   ssh密码 (default "1")
  -P, --port int          ssh端口 (default 22)
  -u, --user string       ssh用户名 (default "root")
  -y, --verify            确认是否开始创建。默认False

Global Flags:
      --config string   config file (default is ./parameter.xlsx)
  -d, --debug           turn on debug mode

-p 指定密码，-f 指定并发，-y确认创建


[root@xxxxxxxxxx kvm-create-go_1.4.1_linux_x86_64]# kvm-create-go create  -y  -p'xxxx'  -f3
time="2024-08-01 13:55:38" level=info msg="主机：10.125.23.14 连接建立完成" line="utils/sshsftp.go:42"
time="2024-08-01 13:55:38" level=info msg="主机：10.125.23.15 连接建立完成" line="utils/sshsftp.go:42"
time="2024-08-01 13:55:38" level=info msg="主机：10.125.23.13 连接建立完成" line="utils/sshsftp.go:42"
time="2024-08-01 13:55:39" level=info msg="-----------宿主机IP: 10.125.23.15 虚拟机：EULER-TEST-3 开始创建---------------" line="utils/create.go:190"
time="2024-08-01 13:55:39" level=info msg="-----------宿主机IP: 10.125.23.13 虚拟机：EULER-TEST-1 开始创建---------------" line="utils/create.go:190"
time="2024-08-01 13:55:39" level=info msg="-----------宿主机IP: 10.125.23.14 虚拟机：EULER-TEST-2 开始创建---------------" line="utils/create.go:190"
time="2024-08-01 13:55:42" level=info msg="-----------宿主机IP: 10.125.23.15 虚拟机：EULER-TEST-3 管理网IP：10.125.61.102 创建完成---------------" line="utils/create.go:106"
time="2024-08-01 13:55:42" level=info msg="主机：10.125.23.15 连接关闭" line="utils/create.go:79"
time="2024-08-01 13:55:43" level=info msg="-----------宿主机IP: 10.125.23.13 虚拟机：EULER-TEST-1 管理网IP：10.125.61.100 创建完成---------------" line="utils/create.go:106"
time="2024-08-01 13:55:43" level=info msg="主机：10.125.23.13 连接关闭" line="utils/create.go:79"
time="2024-08-01 13:55:43" level=info msg="-----------宿主机IP: 10.125.23.14 虚拟机：EULER-TEST-2 管理网IP：10.125.61.101 创建完成---------------" line="utils/create.go:106"
time="2024-08-01 13:55:43" level=info msg="主机：10.125.23.14 连接关闭" line="utils/create.go:79"
time="2024-08-01 13:55:43" level=info msg="所有宿主机完成创建~~~" line="utils/create.go:72"
[root@HLJHEB2-PSC-ZS3F1-MCORE-PM-OS01-VMHOST-15 kvm-create-go_1.4.1_linux_x86_64]#
```



#### **4）删除虚机（危险操作）**

```
[root@xxxxxxxxxx kvm-create-go_1.4.1_linux_x86_64]# kvm-create-go help delete          
通过excel和脚本，实现批量kvm虚拟机删除.

Usage:
  kvmcreate delete [flags]

Flags:
  -h, --help              help for delete
  -l, --limit string      指定pm删除所属的vm
  -p, --password string   ssh密码 (default "1")
  -P, --port int          ssh端口 (default 22)
  -u, --user string       ssh用户名 (default "root")
  -y, --verify            确认是否开始删除。默认False

Global Flags:
      --config string   config file (default is ./parameter.xlsx)
  -d, --debug           turn on debug mode


[root@xxxxxxxxxx kvm-create-go_1.4.1_linux_x86_64]# kvm-create-go delete   -y  -p'xxxx'
time="2024-08-01 13:56:38" level=info msg="主机：10.125.23.13 连接建立完成" line="utils/sshsftp.go:42"
time="2024-08-01 13:56:38" level=info msg="-----------宿主机IP: 10.125.23.13 虚拟机：EULER-TEST-1 管理网IP：10.125.61.100 开始删除---------------" line="utils/delete.go:68"
time="2024-08-01 13:56:39" level=info msg="-----------宿主机IP: 10.125.23.13 虚拟机：EULER-TEST-1 管理网IP: 10.125.61.100 清理完成---------------" line="utils/delete.go:116"
time="2024-08-01 13:56:39" level=info msg="主机：10.125.23.14 连接建立完成" line="utils/sshsftp.go:42"
time="2024-08-01 13:56:39" level=info msg="-----------宿主机IP: 10.125.23.14 虚拟机：EULER-TEST-2 管理网IP：10.125.61.101 开始删除---------------" line="utils/delete.go:68"
time="2024-08-01 13:56:41" level=info msg="-----------宿主机IP: 10.125.23.14 虚拟机：EULER-TEST-2 管理网IP: 10.125.61.101 清理完成---------------" line="utils/delete.go:116"
time="2024-08-01 13:56:41" level=info msg="主机：10.125.23.15 连接建立完成" line="utils/sshsftp.go:42"
time="2024-08-01 13:56:41" level=info msg="-----------宿主机IP: 10.125.23.15 虚拟机：EULER-TEST-3 管理网IP：10.125.61.102 开始删除---------------" line="utils/delete.go:68"
time="2024-08-01 13:56:42" level=info msg="-----------宿主机IP: 10.125.23.15 虚拟机：EULER-TEST-3 管理网IP: 10.125.61.102 清理完成---------------" line="utils/delete.go:116"


```

#### 5) 执行shell命令

```shell
[root@xxxxxxxxxx kvm-create-go_1.4.1_linux_x86_64]# kvm-create-go help shell
kvm-create-go shell -c "ip a"

Usage:
  kvmcreate shell [flags]

Flags:
  -c, --commond string    需要执行的shell命令
  -h, --help              help for shell
  -l, --limit string      指定pm
  -p, --password string   ssh密码 (default "1")
  -P, --port int          ssh端口 (default 22)
  -u, --user string       ssh用户名 (default "root")

Global Flags:
      --config string   config file (default is ./parameter.xlsx)
  -d, --debug           turn on debug mode

[root@xxxxxxxxxx kvm-create-go_1.4.1_linux_x86_64]# kvm-create-go shell -c 'ip a'
time="2024-07-22 12:32:46" level=info msg="主机：192.168.10.202 连接建立完成" line="utils/sshsftp.go:42"
1: lo: <LOOPBACK,UP,LOWER_UP> mtu 65536 qdisc noqueue state UNKNOWN group default qlen 1000
    link/loopback 00:00:00:00:00:00 brd 00:00:00:00:00:00
    inet 127.0.0.1/8 scope host lo
       valid_lft forever preferred_lft forever
    inet6 ::1/128 scope host
       valid_lft forever preferred_lft forever
2: ens33: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 qdisc pfifo_fast state UP group default qlen 1000
    link/ether 00:0c:29:33:70:91 brd ff:ff:ff:ff:ff:ff
    inet 192.168.10.202/24 brd 192.168.10.255 scope global ens33
       valid_lft forever preferred_lft forever
    inet6 fe80::20c:29ff:fe33:7091/64 scope link
       valid_lft forever preferred_lft forever
3: bond0: <NO-CARRIER,BROADCAST,MULTICAST,MASTER,UP> mtu 1500 qdisc noqueue state DOWN group default qlen 1000
    link/ether ca:91:97:a4:59:80 brd ff:ff:ff:ff:ff:ff
4: bond1: <NO-CARRIER,BROADCAST,MULTICAST,MASTER,UP> mtu 1500 qdisc noqueue state DOWN group default qlen 1000
    link/ether fa:74:74:81:90:94 brd ff:ff:ff:ff:ff:ff
5: bond2: <NO-CARRIER,BROADCAST,MULTICAST,MASTER,UP> mtu 1500 qdisc noqueue state DOWN group default qlen 1000
    link/ether 1e:4d:00:ff:fc:97 brd ff:ff:ff:ff:ff:ff
6: br100: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 qdisc noqueue state UNKNOWN group default qlen 1000
    link/ether be:c8:9b:c5:8d:e7 brd ff:ff:ff:ff:ff:ff
    inet6 fe80::bcc8:9bff:fec5:8de7/64 scope link
       valid_lft forever preferred_lft forever
7: br200: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 qdisc noqueue state UNKNOWN group default qlen 1000
    link/ether be:08:d9:2c:88:bf brd ff:ff:ff:ff:ff:ff
    inet6 fe80::bc08:d9ff:fe2c:88bf/64 scope link
       valid_lft forever preferred_lft forever
8: br300: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 qdisc noqueue state UNKNOWN group default qlen 1000
    link/ether e2:b1:9a:1c:a6:48 brd ff:ff:ff:ff:ff:ff
    inet6 fe80::e0b1:9aff:fe1c:a648/64 scope link
       valid_lft forever preferred_lft forever
```

6） 免密执行

```
kvm-create-go  shell -c 'ip a' -s 
INFO[2024-08-26 16:44:39] [LOG]: [ 主机: 192.168.10.132 连接建立完成 ]
 主机: [192.168.10.132],执行命令: [ ip a ] ,命令输出: 
 1: lo: <LOOPBACK,UP,LOWER_UP> mtu 65536 qdisc noqueue state UNKNOWN group default qlen 1000
    link/loopback 00:00:00:00:00:00 brd 00:00:00:00:00:00
    inet 127.0.0.1/8 scope host lo
       valid_lft forever preferred_lft forever
```



6）新增本地删除和创建，无需ssh

```
kvm-create-go  localcreate  -I 192.168.10.132 -y
INFO[2024-09-11 18:15:49] [LOG]: [ 宿主机IP: 192.168.10.132 虚拟机： EULER-TEST-3 管理网ip: 192.168.101.204 开始创建 ]
INFO[2024-09-11 18:15:49] [LOG]: [ 虚机系统为: bclinux_euler21_qcow2 ]
INFO[2024-09-11 18:15:54] [LOG]: [ 宿主机IP: 192.168.10.132 虚拟机： EULER-TEST-3 管理网ip: 192.168.101.204 创建完成 ]


kvm-create-go  localdelete  -I 192.168.10.132 -y
INFO[2024-09-11 18:16:01] [LOG]: [ 宿主机IP: 192.168.10.132 虚拟机： EULER-TEST-3 管理网ip: 192.168.101.204 开始 删除！！! ]
INFO[2024-09-11 18:16:02] [LOG]: [ 宿主机IP: 192.168.10.132 虚拟机： EULER-TEST-3 管理网ip: 192.168.101.204 删除完成 ]



```


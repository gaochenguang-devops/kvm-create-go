# KVM虚拟机创建与管理工具

![版本](https://img.shields.io/badge/版本-V2.0-blue)

一个强大的KVM虚拟机批量创建和管理工具，基于Go语言开发，提供命令行界面，支持多主机并发操作、虚拟机创建、删除以及环境设置。

#### 功能特性

- **批量创建/删除虚拟机**：通过Excel配置文件批量管理虚拟机
- **多主机并发操作**：支持在多台宿主机上并行创建虚拟机，提高效率
- **资源智能调度**：自动检测配置冲突和资源约束
- **详细日志与统计**：提供创建/删除任务详细的统计报告
- **多种网络配置**：支持多网卡、VLAN、IPv4/IPv6等配置
- **跨平台支持**：提供Windows和Linux版本，支持x86和ARM架构
- **命令批量执行**：批量在宿主机上执行shell命令，无需ansible

#### 系统要求

- **控制机器**：
  - Windows 10/11 或 Linux 系统
  - 能够通过SSH连接到目标Linux服务器

- **目标服务器(KVM宿主机)**：
  - bclinuxEuler等Linux发行版
  - 安装KVM虚拟化环境（可通过工具自动安装）
  - 支持虚拟化扩展(VT-x/AMD-V)
  - 用于存储虚拟机镜像的足够磁盘空间

## 一、前置准备

### 1、**下载工具包**

从Release页面下载适合您平台的版本

### 2、**准备配置文件**

#### 1）配置说明

工作目录需要包含以下文件和目录：

```
.
├── kvm-create-go.exe       # Windows可执行文件
├── kvm-create-go           # Linux可执行文件（根据平台选择）
├── bceuler-21.10_x86_300g-20241107.qcow2  # 镜像文件示例
├── parameter.xlsx          # 虚拟机配置信息
├── files/                  # 依赖文件目录
│   ├── bridge-utils-*.rpm  # 网桥工具包
│   └── vconfig-*.rpm       # VLAN工具包
├── init/                   # 初始化文件目录
│   ├── init.sh             # 虚机初始化脚本（可自定义修改）
│   └── map.txt             # 镜像映射配置（可修改，os与镜像名称的映射）
└── log/                    # 日志目录（自动创建）
```

#### 2）镜像映射配置

`init/map.txt`文件定义了Excel中使用的操作系统标识与实际镜像文件的对应关系：

```

修改系统与镜像文件的映射
kvm-create-go_2.6.6_linux_x86_64]# cat init/map.txt 
bclinux_qcow2=bclinux7.6-500G.x86_64.qcow2
bclinux_ldk_qcow2=bclinux7-6-LDK-500G.qcow2
bclinux_hg_qcow2=bclinux7.6_ForHygon-200G.qcow2
bclinux_hg_ldk_qcow2=bclinux7.6LDK_ForHygon-200G.qcow2
windows_server_qcow2=Windows-Server-2016-standard-zh_CN-NoKMS-Pagingfile-8G-virto-scsi-20190917-new.qcow2
bclinux8_qcow2=bclinux8-2-500G.qcow2
bclinux_euler21_qcow2=bclinux-for-euler_x86_500g-20240119.qcow2
bclinux_euler21_arm_qcow2=bclinux-for-Euler-21.10-500G.arm64.qcow2
**格式说明**：

- 左侧为在Excel中填写的操作系统标识
- 右侧为实际镜像文件名称
- 镜像文件应位于工具的工作目录中

**添加新镜像**：

1. 将新的镜像文件复制到工作目录
2. 在map.txt中添加对应的映射关系
3. 在Excel中使用新添加的操作系统标识
```

#### 3）参数Excel填写指南

`parameter.xlsx`是配置虚拟机最重要的文件，包含以下字段：

| 字段                          | 说明                              | 示例值                |
| ----------------------------- | --------------------------------- | --------------------- |
| 物理机管理IP                  | 物理机IP地址                      | 192.168.10.100        |
| 虚拟机主机名                  | 虚拟机的主机名                    | vm-test-01            |
| 虚拟机操作系统版本            | 操作系统标识(要与map.txt匹配)     | bclinux_euler21_qcow2 |
| CPU                           | CPU核心数                         | 4                     |
| 内存(GB)                      | 内存大小(GB)                      | 8                     |
| 系统盘(GB)                    | 系统盘大小(GB)                    | 100                   |
| 数据盘(TB，按1T=1024GB计算，) | 数据盘大小，单位为TB，0表示不创建 | 0.5                   |
| IPV4                          | 虚拟机IPv4地址                    | 192.168.20.10         |
| VLAN                          | VLAN ID                           | 20                    |
| 网关                          | 网关地址                          | 192.168.20.1          |
| 子网掩码                      | 子网掩码                          | 255.255.255.0         |
| IPv6                          | IPv6地址(可选)                    | 2001:db8::1           |
| IPv6掩码                      | IPv6前缀长度                      | 64                    |
| IPv6网关                      | IPv6网关地址                      | 2001:db8::1           |
| MAC                           | MAC地址                           | 52:54:00:11:22:33     |
| 网卡主接口                    | 网络设备名称                      | bond0/bond1/bond2     |

**提示**：

- 可以在同一个Excel中配置多台虚拟机
- 每行代表一台虚拟机的配置
- 可以为一台虚拟机配置多个网卡，只需增加额外的IP行
- 第一行必须是表头，与上表中的字段名称一致

### 3、准备工作环境

```bash 
tar -xavf  kvm-create-go_2.6.6_linux_x86_64.tar.gz
kvm-create-go_2.6.6_linux_x86_64]# ls -l
total 24169904
drwxr-x--- 2 root     root             226 Feb 11 13:26 files
drwxr-x--- 2 root     root              36 Feb 11 13:32 init
-rwxr-xr-x 1 root     root         7774208 Feb  5 13:07 kvm-create-go
-rw-r--r-- 1 root     root           0 Feb  5 13:06 LICENSE
drwxr-x--- 3 root     root              83 Feb 11 13:59 log
-rw-r--r-- 1 root     root     7242853 Feb  5 13:06 mac.exe
-rw-r--r-- 1 root     root         642 Feb  5 13:06 mac.sh
-rw-r--r-- 1 root     root           13126 Feb 11 13:31 parameter.xlsx
-rw-r--r-- 1 root     root       14265 Feb  5 13:06 README.md
-rw-r--r-- 1 root     root      6824263680 Aug 31 03:55 linux.qcow2

```

### 4、确认工具可用

需要确保命令执行目录在kvm-create-go_2.6.6_linux_x86_64

```bash
kvm-create-go_2.6.6_linux_x86_64]# ./kvm-create-go  -h
	这是一个虚拟机创建脚本,可以一键完成kvm虚拟机创建
Usage:
  kvm-create-go [command]

Available Commands:
  check       检测宿主机和虚拟机存活状态
  completion  Generate the autocompletion script for the specified shell
  create      运行kvm虚拟机
  delete      删除kvm虚拟机
  help        Help about any command
  install     安装kvm包
  localcreate 本地安装虚拟机
  localdelete 本地删除虚拟机
  shell       执行shell命令
  stats       查看虚拟机操作的统计信息
  version     version

Flags:
      --config string     config file (default is ./parameter.xlsx)
  -d, --debug             turn on debug mode
  -h, --help              help for kvm-create-go
      --json-log          output logs in JSON format
      --log-dir string    directory to store log files (default "log")
      --log-file string   base name for log files (default "app")
      --log-rotate        enable log rotation by date (default true)

Use "kvm-create-go [command] --help" for more information about a command.

```

## 二、虚拟机创建

### 1、安装KVM环境

为宿主机自动安装KVM环境：

```bash
# Linux
./kvm-create-go install -y -p "密码"
或者
./kvm-create-go install -y -s //免密
```

### 2、创建虚拟机（两种方式）

#### 创建前确认项

1）qcow2是否放置于脚本执行目录

2）parameter.xlsx是否已经按照要求填写完成并放置于执行目录

3）确认init/map.txt文件内系统映射与parameter.xlsx填写对应，与qcow2文件名称对应

4）arm架构虚拟机务必使用带arm的os映射，如bclinux_euler21_arm_qcow2

#### 1）create创建虚拟机（会调用ssh，适用于可以ssh的环境）

准备好`parameter.xlsx`配置文件后，执行以下命令创建虚拟机：

```bash
# Linux系统
./kvm-create-go create -y -p "您的密码" -c 2
或者
./kvm-create-go create -y -s -c 2   //免密
```

常用参数：
- `-y, --yes`：自动确认，无需交互
- `-p, --password`：SSH密码（必需）
- `-c, --concurrency`：并发数量，默认为1
- `-l, --limit`：限定特定主机IP（可选）
- `-F, --force`：强制创建，忽略冲突检查（可选）
- `--config`：指定配置文件路径，默认为`./parameter.xlsx`（可选）
- `-s, --secret`：使用SSH密钥认证（可选）

#### 2）localcreate本地创建

本地创建不调用ssh，适用于现网创建虚拟机使用

如果您直接在KVM宿主机上运行本工具，可以使用本地模式：

```bash
# 本地创建虚拟机
./kvm-create-go localcreate -I "192.168.10.132" -y

# 本地删除虚拟机
./kvm-create-go localdelete -I "192.168.10.132" -y
```

### 3、**查看创建结果**

创建过程会显示实时进度，完成后可查看统计信息：
```bash
kvm-create-go_2.6.6_linux_x86_64]# ./kvm-create-go stats
=== 2026-02-11 虚拟机操作统计 ===

操作详情:
-------------------------------------------------------------------------------------------------------------------------
操作     时间                  主机IP            虚拟机名            状态     耗时(秒)      CPU      内存(MB)  
-------------------------------------------------------------------------------------------------------------------------
创建     2026-02-11 13:49:20 192.168.100.33     VM-OS01-VOA-01 成功     131.39     8        33554432
创建     2026-02-11 13:49:20 192.168.100.33     VM-OS01-VOA-03 成功     347.49     16       67108864
创建     2026-02-11 13:49:20 192.168.100.34     VM-OS01-VOA-02 成功     122.89     8        33554432
创建     2026-02-11 13:49:20 192.168.100.34     VM-OS01-VOA-04 成功     321.15     16       67108864
-------------------------------------------------------------------------------------------------------------------------

统计信息:
总操作数: 4 (创建: 4, 删除: 0)
成功: 4 (100.00%)
失败: 0 (0.00%)
跳过: 0 (0.00%)
平均耗时: 230.73 秒

```

## 三、虚拟机清除

参照Excel文件中的配置删除虚拟机：

```bash
# Linux
./kvm-create-go delete -y -p "您的密码"

# Windows
./kvm-create-go delete -y -p "您的密码"
```

可以使用`-l`参数限定特定主机，或使用`--config`指定配置文件：
```bash
./kvm-create-go delete -y -p "密码" -l "192.168.10.100"

# 使用自定义配置文件删除
./kvm-create-go delete -y -p "密码" --config "parameter2.xlsx"
```

## 四、其他功能

### 1）执行Shell命令

在主机或虚拟机上执行命令：

```bash
需要指定密码或者免密
./kvm-create-go shell -c "ip a" -p123456
或者
./kvm-create-go shell -c "ip a" -s

# 在所有主机上执行命令
./kvm-create-go shell -c "ip a" -s

# 在特定主机上执行命令
./kvm-create-go shell -c "cat /etc/os-release" -t "192.168.10.100" -s

# 在特定虚拟机上执行命令
./kvm-create-go shell -c "uname -a" -t "192.168.20.10" -T vm -s

# 带过滤条件的命令
./kvm-create-go shell -c "ip a" -f "inet" -s

# 指定并发数量
./kvm-create-go shell -c "df -h" -C 5 -s
```

常用参数：
- `-c, --command`：要执行的shell命令（必需）
- `-t, --target`：目标IP地址，可以是主机或虚拟机，多个IP用逗号分隔
- `-T, --type`：目标类型，可选值：host(主机)、vm(虚拟机)、auto(自动检测，默认)
- `-p, --password`：SSH密码
- `-C, --concurrency`：并发执行数量
- `-f, --filter`：过滤输出结果

高级参数（使用--help查看）：
- `--user`：SSH用户名
- `--port`：SSH端口
- `--secret`：使用SSH密钥认证
- `--timeout`：命令执行超时时间
- `--format`：输出格式（text/json/table）

### 2）查看统计信息

```bash
# 查看最新统计
./kvm-create-go stats

# 列出所有统计文件
./kvm-create-go stats -l

# 查看特定统计文件
./kvm-create-go stats -f "log/Create-Stats-20240619123456.json"
```

### 3）检查主机状态

检查宿主机和虚拟机的存活状态：

```bash
# 检查所有宿主机状态
./kvm-create-go check -t pm -H all --timeout=1

# 检查特定宿主机状态
./kvm-create-go check -t pm -H 192.168.1.100,192.168.1.101 --timeout=1

# 检查特定宿主机上的虚拟机状态
./kvm-create-go check -t vm -H 192.168.1.100 --timeout=1

# 同时检查宿主机和虚拟机状态 
./kvm-create-go check -t all -H all --timeout=1

# 检查虚拟机是否已创建
./kvm-create-go check -t created -H all -u root -p password --timeout=1

# 使用自定义配置文件检查
./kvm-create-go check -t all -H all --config "parameter2.xlsx" --timeout=1
```

命令参数说明：
- `-t, --type`：指定检测类型
  - `pm`：仅检测宿主机
  - `vm`：仅检测虚拟机
  - `all`：同时检测宿主机和虚拟机
  - `created`：检测虚拟机是否已创建（需要SSH连接）
- `-H, --hosts`：要检测的主机列表，用逗号分隔，或使用`all`检测所有主机
- `-c, --concurrency`：并发检测数量，默认为20
- `-u, --user`：SSH用户名（当`-t created`时需要）
- `-p, --password`：SSH密码（当`-t created`时需要）
- `-P, --port`：SSH端口（当`-t created`时需要）
- `-s, --Secret`：是否使用SSH密钥认证（当`-t created`时需要）
- `--config`：指定配置文件路径，默认为`./parameter.xlsx`（可选）



### 4）多主机并发创建

同时在多台宿主机上创建虚拟机，提高创建效率：

```bash
# 使用5个并发线程创建
./kvm-create-go create -y -p "密码" -c 5
```

根据宿主机数量和性能调整合适的并发值。

### 5）资源冲突检测

工具会自动检测以下冲突：
- 主机名冲突
- IP地址冲突
- MAC地址冲突
- 资源不足问题

如果需要忽略冲突检查，可使用`-F`参数：
```bash
./kvm-create-go create -y -p "密码" -F
```

### 6）免密码访问

配置SSH密钥认证后，可以不输入密码执行操作：

1. **生成SSH密钥**：
   ```bash
   ssh-keygen -t rsa
   ```

2. **部署密钥到目标服务器**：
   ```bash
   ssh-copy-id root@目标服务器IP
   ```

3. **使用免密码模式**：
   ```bash
   ./kvm-create-go create -y -s
   ```

### 7）MAC地址生成

如果需要为虚拟机准备MAC地址，可以使用内置的MAC生成工具：

```bash
# Windows系统
./mac.exe
# 然后根据提示输入需要生成的MAC地址数量

# Linux系统
sh mac.sh 10  # 生成10个MAC地址
```

生成的MAC地址将保存到当前目录的`mac.txt`文件中。

## 常见问题

1. **问题**：执行命令时提示找不到parameter.xlsx
   **解决方法**：确认当前目录下有parameter.xlsx文件。如果配置文件名称不同，可使用`--config`参数指定：
   ```bash
   ./kvm-create-go create -y -p "password" --config "parameter2.xlsx"
   ```

2. **问题**：SSH连接失败
   **解决方法**：检查IP地址、用户名、密码是否正确，确认SSH服务是否正常运行，以及端口是否开放

3. **问题**：无法找到指定的镜像文件
   **解决方法**：确认镜像文件位于工作目录，且map.txt中的映射关系正确

4. **问题**：创建虚拟机时出现权限错误
   **解决方法**：确保SSH用户具有创建虚拟机的权限，通常需要root权限

5. **问题**：Windows下执行命令提示"无法识别的命令"
   **解决方法**：确保在命令前添加`./`，例如`./kvm-create-go`而不是`kvm-create-go`

6. **问题**：日志文件未生成或为空
   **解决方法**：确保`log`目录存在且有写权限，使用`-d`参数开启调试模式查看更多信息

7. **问题**：创建虚拟机后无法连接网络
   **解决方法**：检查VLAN配置和网络参数，确保宿主机上有对应的网桥


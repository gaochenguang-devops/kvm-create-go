# KVM虚拟机创建与管理工具

![版本](https://img.shields.io/badge/版本-V1.5.18-blue)

一个强大的KVM虚拟机批量创建和管理工具，基于Go语言开发，提供命令行界面，支持多主机并发操作、虚拟机创建、删除以及环境设置。

## 目录

- [KVM虚拟机创建与管理工具](#kvm虚拟机创建与管理工具)
  - [目录](#目录)
  - [功能特性](#功能特性)
  - [系统要求](#系统要求)
    - [宿主机要求](#宿主机要求)
    - [软件依赖](#软件依赖)
  - [安装指南](#安装指南)
  - [基本使用](#基本使用)
    - [创建虚拟机](#创建虚拟机)
    - [删除虚拟机](#删除虚拟机)
    - [安装KVM环境](#安装kvm环境)
    - [本地操作](#本地操作)
    - [执行Shell命令](#执行shell命令)
    - [查看统计信息](#查看统计信息)
  - [配置说明](#配置说明)
    - [目录结构](#目录结构)
    - [参数Excel说明](#参数excel说明)
    - [镜像配置](#镜像配置)
    - [网络配置](#网络配置)
  - [高级功能](#高级功能)
    - [多宿主机并发创建](#多宿主机并发创建)
    - [资源冲突检测](#资源冲突检测)
    - [任务统计](#任务统计)
    - [免密码访问](#免密码访问)
    - [MAC地址生成](#mac地址生成)
  - [性能优化建议](#性能优化建议)
    - [宿主机优化](#宿主机优化)
    - [虚拟机调优](#虚拟机调优)
  - [贡献指南](#贡献指南)
  - [开发指南](#开发指南)
  - [版本历史](#版本历史)
  - [常见问题](#常见问题)
    - [创建虚拟机失败](#创建虚拟机失败)
    - [网络配置问题](#网络配置问题)
    - [虚拟机无法启动](#虚拟机无法启动)
    - [磁盘空间不足](#磁盘空间不足)
    - [性能问题](#性能问题)
    - [多网卡配置](#多网卡配置)
  - [许可证](#许可证)

## 功能特性

- **批量创建/删除虚拟机**：通过Excel配置文件批量管理虚拟机
- **多主机并发操作**：支持在多台宿主机上并行创建虚拟机，提高效率
- **完整生命周期管理**：创建、删除、监控虚拟机
- **智能资源调度**：自动检测配置冲突和资源约束
- **详细统计信息**：提供创建/删除任务详细的统计报告
- **灵活网络配置**：支持多网卡、VLAN、IPv4/IPv6等配置
- **本地/远程模式**：支持SSH远程操作或本地直接操作
- **跨平台支持**：支持x86和ARM架构
- **命令批量执行**：批量在宿主机上执行shell命令
- **多种操作系统支持**：支持多种Linux发行版镜像

## 系统要求

### 宿主机要求

- **操作系统**：支持CentOS 7、RHEL、OpenEuler等主流Linux发行版
- **内核版本**：3.10或更高版本
- **CPU**：支持虚拟化扩展(VT-x/AMD-V)
- **内存**：建议8GB以上
- **存储**：足够存储虚拟机镜像的空间
- **网络**：稳定的网络连接，支持配置网桥

### 软件依赖

- KVM虚拟化环境
- qemu-kvm
- libvirt
- bridge-utils
- vconfig（VLAN支持）

## 安装指南

1. **下载最新版本**

```bash
# 下载最新版本的工具包
wget https://github.com/yourorg/kvm-create-go/releases/download/v1.5.18/kvm-create-go_1.5.18_linux_x86_64.tar.gz

# 解压工具包
tar -xzvf kvm-create-go_1.5.18_linux_x86_64.tar.gz
cd kvm-create-go_1.5.18_linux_x86_64
```

2. **安装到系统**

```bash
chmod +x kvm-create-go
mv kvm-create-go /usr/bin/
```

3. **准备工作**

```bash
# 确保目录结构正确
mkdir -p files init

# 复制镜像到工作目录
cp /path/to/your/image.qcow2 ./
```

## 基本使用

### 创建虚拟机

1. 首先编辑`parameter.xlsx`文件，填写虚拟机配置信息
2. 执行创建命令：

```bash
kvm-create-go create -y -p "您的密码" -f 3
```

参数说明：
- `-y`：确认创建，无需交互确认
- `-p`：指定SSH密码
- `-f`：指定并发数（同时创建的主机数）
- `-l`：限定特定主机（可选）

### 删除虚拟机

```bash
kvm-create-go delete -y -p "您的密码"
```

参数说明：
- `-y`：确认删除，无需交互确认
- `-p`：指定SSH密码
- `-l`：限定特定主机（可选）

### 安装KVM环境

在宿主机上一键安装KVM虚拟化环境：

```bash
kvm-create-go install -y -p "您的密码"
```

### 本地操作

无需SSH连接，直接在本地宿主机上操作：

```bash
# 本地创建
kvm-create-go localcreate -I "192.168.10.132" -y

# 本地删除
kvm-create-go localdelete -I "192.168.10.132" -y
```

### 执行Shell命令

批量在宿主机上执行命令：

```bash
kvm-create-go shell -c "ip a" -p "您的密码"

# 免密码执行（需配置SSH密钥）
kvm-create-go shell -c "ip a" -s
```

### 查看统计信息

```bash
# 查看最新统计
kvm-create-go stats

# 列出所有统计文件
kvm-create-go stats -l

# 查看特定统计文件
kvm-create-go stats -f "log/Create-Stats-20240725123456.json"
```

## 配置说明

### 目录结构

```
.
├── bclinux-for-euler_x86_500g.qcow2     # 虚机镜像
├── files
│   ├── bridge-utils-1.7-1.oe1.aarch64.rpm # 网桥安装包(ARM)
│   ├── bridge-utils-1.7-1.oe1.x86_64.rpm  # 网桥安装包(x86)
│   └── vconfig-1.9-26.oe1.aarch64.rpm     # VLAN工具(ARM)
│   └── vconfig-1.9-26.oe1.x86_64.rpm      # VLAN工具(x86)
├── init
│   ├── init.sh                           # 虚机初始化脚本
│   └── map.txt                           # 镜像映射配置
├── kvm-create-go                         # 主程序
├── parameter.xlsx                        # 虚机配置信息
└── README.md                             # 使用文档
```

### 参数Excel说明

`parameter.xlsx`文件包含以下字段：

| 字段 | 说明 |
|------|------|
| 宿主机IP | 物理机IP地址 |
| 主机名 | 虚拟机的主机名 |
| 操作系统 | 虚拟机的操作系统类型(参考镜像配置) |
| CPU | 虚拟机的CPU核心数 |
| 内存(MB) | 虚拟机的内存大小 |
| 系统盘(GB) | 系统盘大小 |
| 数据盘(GB) | 数据盘大小(可选) |
| IP地址 | 虚拟机的IP地址 |
| VLAN | 网络VLAN ID |
| 网关 | 网关地址 |
| 子网掩码 | 子网掩码 |
| IPv6 | IPv6地址(可选) |
| IPv6掩码 | IPv6子网前缀长度(可选) |
| IPv6网关 | IPv6网关(可选) |
| MAC | MAC地址(可选) |
| 网络设备 | 网卡设备名称 |

**注意**：数据盘大小单位为GB，1TB则为1024GB。

### 镜像配置

`init/map.txt`文件配置了操作系统标识与实际镜像文件的映射：

```
bclinux_qcow2=bclinux7.6-200G.qcow2
bclinux_ldk_qcow2=bclinux7-6-LDK-500G.qcow2
bclinux_hg_qcow2=bclinux7.6_ForHygon-200G.qcow2
bclinux_hg_ldk_qcow2=bclinux7.6LDK_ForHygon-200G.qcow2
windows_server_qcow2=Windows-Server-2016-standard-zh_CN-NoKMS-Pagingfile-8G-virto-scsi-20190917-new.qcow2
bclinux8_qcow2=bclinux8-2-500G.qcow2
bclinux_euler21_qcow2=bclinux-for-euler_x86_500g-20240119.qcow2
bclinux_euler21_arm_qcow2=bclinux-for-Euler-21.10-500G.arm64.qcow2
```

**注意**：
1. 左侧为Excel中填写的操作系统标识
2. 右侧为实际的镜像文件名，可以根据需要修改
3. 镜像文件需放置在工具目录下

### 网络配置

虚拟机网络配置通过`init.sh`脚本在虚拟机首次启动时应用，可以根据需要修改此脚本内容，如：

```bash
# 在init.sh中设置默认密码
echo root:'GcmTy2o2+vHaWzn1h1E=' | chpasswd
```

## 高级功能

### 多宿主机并发创建

通过`-f`参数控制并发数：

```bash
kvm-create-go create -y -p "password" -f 5  # 5个主机并发创建
```

### 资源冲突检测

系统会自动检测配置冲突，如IP地址冲突、MAC地址冲突等：

```bash
# 忽略冲突并强制创建
kvm-create-go create -y -p "password" --force
```

### 任务统计

每次创建和删除操作会生成详细的统计报告，包括：

- 总计虚拟机数
- 成功/失败/跳过数量
- 资源使用情况
- 操作耗时
- 每台主机的详细情况
- 每台虚拟机的创建/删除状态

### 免密码访问

配置SSH密钥后，可使用`-s`参数启用免密码访问：

```bash
# 生成SSH密钥
ssh-keygen -t rsa

# 配置到目标主机
ssh-copy-id root@target-host

# 使用免密码模式
kvm-create-go shell -c "uptime" -s
```

### MAC地址生成

提供MAC地址生成工具：

```bash
# 在Linux系统生成10个MAC地址
sh mac.sh 10

# 在Windows系统生成MAC地址
mac.exe
# 然后按提示输入所需数量
```

生成的MAC地址遵循以下规则：
- 前三段固定为合法的厂商代码
- 保证在同一批次中唯一
- 遵循标准MAC地址格式（xx:xx:xx:xx:xx:xx）
- 生成结果保存到当前目录下的mac.txt文件中

## 性能优化建议

### 宿主机优化

- **磁盘I/O优化**：
  - 使用SSD存储虚拟机镜像
  - 启用磁盘缓存：`virsh edit <vm名称>` 修改磁盘驱动为 `cache='writeback'`
  - 考虑使用ZFS或LVM作为存储后端

- **内存优化**：
  - 启用KSM（Kernel Samepage Merging）：`echo 1 > /sys/kernel/mm/ksm/run`
  - 合理设置Hugepages：`echo 1024 > /proc/sys/vm/nr_hugepages`

- **网络优化**：
  - 使用virtio网卡驱动
  - 考虑开启vhost-net：`modprobe vhost_net`
  - 调整MTU大小适应网络环境

### 虚拟机调优

- **CPU调度**：
  - 在负载较高的场景，考虑使用CPU固定（CPU pinning）
  - 设置合理的vCPU数量，避免过度分配

- **网络**：
  - 多网卡场景下考虑使用bonding或team提高带宽和可靠性
  - 根据实际需求选择网络模式：NAT、Bridge或Direct

## 贡献指南

我们欢迎社区贡献，无论是功能增强、Bug修复还是文档改进。贡献流程如下：

1. Fork项目仓库
2. 创建您的功能分支 (`git checkout -b feature/amazing-feature`)
3. 提交您的更改 (`git commit -m 'Add some amazing feature'`)
4. 推送到分支 (`git push origin feature/amazing-feature`)
5. 开启Pull Request

## 开发指南

如果您想参与开发，以下是一些提示：

1. 项目使用Go语言开发，请确保您的环境已安装Go 1.16+
2. 项目结构：
   - `cmd/`: 命令行入口
   - `pkg/`: 核心功能包
   - `internal/`: 内部使用的库
   - `templates/`: 虚拟机XML模板

3. 构建项目：
```bash
go build -o kvm-create-go main.go
```

## 版本历史

- **v1.5.18**: 修改创建以及删除日志保存目录
- **v1.5.17**: 新增mac地址生成脚本
- **v1.5.16**: 优化系统盘传输
- **v1.5.15**: 更新x86虚机的cpu模式
- **v1.5.14**: 修复bond网卡配置
- **v1.5.13**: 新增本地镜像校验，优化并发创建
- **v1.5.12**: 更新虚机系统盘、数据盘、初始化脚本的命名规范
- **v1.5.10**: 更新template以及修复宿主机网卡配置bug
- **v1.5.7**: 更新init.sh，新增数据盘挂载
- **v1.5.5**: 修改init.sh，新增默认网关注释
- **v1.5.4**: 新增本地创建和删除，用于无法ssh的场景
- **v1.5.0**: 支持虚拟机初始化ipv6
- **v1.4.0**: 优化虚拟机删除方式，将rm改为mv

## 常见问题

### 创建虚拟机失败

- 检查宿主机是否已安装KVM环境，可使用`kvm-create-go install`命令
- 验证物理机IP地址是否可达
- 确认SSH连接信息（用户名/密码）是否正确
- 检查磁盘空间是否充足
- 验证镜像文件是否存在且路径正确

### 网络配置问题

- 确认VLAN ID是否正确配置
- 检查宿主机是否已创建对应的网桥
- 验证IP地址没有冲突
- 检查网关和子网掩码配置是否正确

### 虚拟机无法启动

- 查看libvirt日志: `tail -f /var/log/libvirt/libvirtd.log`
- 检查虚拟机定义: `virsh dumpxml <vm名称>`
- 验证镜像文件权限是否正确
- 确认宿主机CPU是否支持虚拟化扩展

### 磁盘空间不足

- 运行`df -h`检查宿主机磁盘使用情况
- 清理旧的虚拟机镜像和未使用的卷
- 考虑使用瘦置备（thin provisioning）节省空间
- 检查`/var/lib/libvirt/images/`目录是否有未删除的镜像

### 性能问题

- 虚拟机性能低下可能由以下原因导致：
  - 宿主机资源过度分配
  - 磁盘I/O瓶颈
  - 网络拥塞
  - 虚拟化开销
- 使用以下工具诊断：
  - `virt-top`监控虚拟机资源使用
  - `iotop`检查磁盘I/O
  - `iftop`或`nethogs`分析网络流量

### 多网卡配置

- 确保在parameter.xlsx中正确配置多网卡信息
- 检查宿主机上是否已创建对应的网桥
- 多网卡环境需要在虚拟机内部正确配置路由表
- 可以通过修改init.sh脚本自定义网络配置

## 许可证

本项目采用MIT许可证 - 详见[LICENSE](LICENSE)文件


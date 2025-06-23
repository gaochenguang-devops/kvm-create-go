#!/bin/bash
#
# KVM虚拟机初始化脚本
# 功能：设置主机名、密码、网络配置、挂载数据盘
#


# 定义常量
LOG_FILE="/var/log/init.log"
CONTEXT_FILE="/misc/cd/context.txt"
NETWORK_PATH="/etc/sysconfig/network-scripts"
MAX_NETWORK_INTERFACES=3

# 日志函数
log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') $1" >> "$LOG_FILE"
}

# 从配置文件获取值
get_value() {
    if [[ -z "$1" ]]; then
        log "错误: get_value函数未提供参数"
        return 1
    fi
    grep -w "$1" "$CONTEXT_FILE" | awk -F"=" '{print $2}'
}

# 设置密码
set_password() {
    # 建议使用更安全的密码存储方式
    log "设置root密码"
    if ! echo root:'GcmTy2o2+vHaWzn1h1E=' | chpasswd; then
        log "密码设置失败"
        return 1
    fi
    
    # 设置密码策略（可选）
    # chage -M 90 -m 7 -W 7 root
    
    log "密码设置成功"
    return 0
}

# 设置主机名
set_hostname() {
    local var_hostname
    var_hostname=$(get_value HOSTNAME)
    
    if [[ -z "$var_hostname" ]]; then
        log "警告: 未设置主机名，使用默认主机名"
        return 0
    fi
    
    log "设置主机名=$var_hostname"
    
    if ! echo "$var_hostname" > /etc/hostname; then
        log "写入/etc/hostname失败"
        return 1
    fi
    
    if ! /bin/hostname "$var_hostname"; then
        log "设置当前主机名失败"
        return 1
    fi
     
    log "主机名设置成功"
    return 0
}

# 设置主机名
set_dns() {
    echo nameserver 8.8.8.8 > /etc/resolv.conf
     
    log "dns设置成功"
    return 0
}

# 写入网络配置文件
write_ifcfg() {
    local ifcfg_file="$1"
    local device_name="$2"
    local ip="$3"
    local netmask="$4"
    local def_gateway="$5"
    local gateway="$6"
    local ipv6="$7"
    local ipv6netmask="$8"
    local ipv6gateway="$9"
    
    # 创建配置文件
    cat > "$ifcfg_file" << EOF
DEVICE=$device_name
BOOTPROTO=static
ONBOOT=yes
EOF
    
    # IPv4配置
    if [[ -n "$ip" ]]; then
        cat >> "$ifcfg_file" << EOF
IPADDR=$ip
NETMASK=$netmask
EOF
        if [[ "$def_gateway" != "nogw" ]]; then
            echo "GATEWAY=$gateway" >> "$ifcfg_file"
        else
            echo "#GATEWAY=$gateway" >> "$ifcfg_file"
        fi
    fi
    
    # IPv6配置
    if [[ -n "$ipv6" ]]; then
        cat >> "$ifcfg_file" << EOF
IPV6INIT=yes
IPV6_AUTOCONF=no
IPV6_DEFROUTE=yes
IPV6_FAILURE_FATAL=no
IPV6ADDR=${ipv6}/${ipv6netmask}
EOF
        if [[ "$def_gateway" != "nogw" ]]; then
            echo "IPV6_DEFAULTGW=$ipv6gateway" >> "$ifcfg_file"
        else
            echo "#IPV6_DEFAULTGW=$ipv6gateway" >> "$ifcfg_file"
        fi
    fi
    
    log "网络配置文件 $ifcfg_file 创建成功"
    return 0
}

# 设置网络
set_network() {
    local udev_rules="/etc/udev/rules.d/70-persistent-ipoib.rules"
    local ifcfg_path="$NETWORK_PATH/ifcfg-eth"
    local default_gw
    
    # 清理已有配置
    [[ -f "$udev_rules" ]] && rm -f "$udev_rules"
    rm -f "${ifcfg_path}"*
    
    log "开始配置网络接口"
    
    # 最多配置3个网卡
    for ((i=0; i<$MAX_NETWORK_INTERFACES; i++)); do
        local var_eth_ip
        local var_eth_netmask
        local var_eth_gateway
        local var_eth_ipv6
        local var_eth_ipv6netmask
        local var_eth_ipv6gateway
        
        var_eth_ip=$(get_value "ETH${i}_IP")
        var_eth_netmask=$(get_value "ETH${i}_NETMASK")
        var_eth_gateway=$(get_value "ETH${i}_GATEWAY")
        var_eth_ipv6=$(get_value "ETH${i}_IPV6")
        var_eth_ipv6netmask=$(get_value "ETH${i}_IPV6NETMASK")
        var_eth_ipv6gateway=$(get_value "ETH${i}_IPV6GATEWAY")
        
        # 只有第一个网卡配置默认网关
        if [[ $i -eq 0 ]]; then
            default_gw="$var_eth_gateway"
        else
            default_gw="nogw"
        fi
        
        # 如果没有配置子网掩码，则跳出循环
        if [[ -z "$var_eth_netmask" ]]; then
            break
        fi
        
        log "配置网络接口eth$i"
        log "eth${i}_ip=$var_eth_ip"
        log "eth${i}_netmask=$var_eth_netmask"
        log "eth${i}_gateway=$var_eth_gateway"
        log "eth${i}_ipv6=$var_eth_ipv6"
        log "eth${i}_ipv6netmask=$var_eth_ipv6netmask"
        log "eth${i}_ipv6gateway=$var_eth_ipv6gateway"
        
        write_ifcfg "${ifcfg_path}${i}" "eth${i}" "$var_eth_ip" "$var_eth_netmask" \
                    "$default_gw" "$var_eth_gateway" "$var_eth_ipv6" "$var_eth_ipv6netmask" \
                    "$var_eth_ipv6gateway"
    done
    
    log "网络配置完成"
    return 0
}

# 路由添加函数（预留）
route_add() {
    log "添加自定义路由"
    # 在此添加自定义路由配置
    # 例如: ip route add 192.168.100.0/24 via 192.168.1.1
    return 0
}

# 初始化数据盘挂载
init_mount() {
    log "开始挂载数据盘"
    
    # 获取主机名用于判断虚拟机类型
    local host
    host=$(/bin/hostname)
    
    # 初始化类型为默认
    local vm_type="default"
    
    # 获取数据盘大小
    local disk_size
    disk_size=$(/usr/bin/lsblk | grep -E "vdb|sdb" | awk '{print $4}')
    
    if [[ -z "$disk_size" ]]; then
        log "未检测到数据盘，跳过挂载"
        return 0
    fi
    
    # 定义不同类型虚拟机的磁盘大小
    local MYSQL_SIZE="3T"
    local BCEC_SIZE="3T"
    local BCDW_SIZE="5T"
    
    # 根据主机名和磁盘大小确定虚拟机类型
    for keyword in "MYSQL" "BCEC" "BCDW"; do
        local size_var="${keyword}_SIZE"
        if echo "$host" | grep -q "$keyword" && [[ "$disk_size" == "${!size_var}" ]]; then
            vm_type="$keyword"
            break
        fi
    done
    
    log "虚拟机类型: $vm_type, 数据盘大小: $disk_size"
    
    # 定义可能的设备名
    local DEVICES=("sdb" "vdb")
    local VG_NAME="vg1"
    local device_found=false
    
    # 检查可用设备
    for DEVICE in "${DEVICES[@]}"; do
        if [[ -e "/dev/$DEVICE" ]]; then
            device_found=true
            log "$DEVICE 设备存在，开始初始化"
            
            # 创建分区
            log "创建GPT分区表和分区"
            if ! yes | /usr/sbin/parted /dev/"$DEVICE" mklabel gpt; then
                log "创建GPT分区表失败"
                continue
            fi
            
            if ! echo Ignore | /usr/sbin/parted /dev/"$DEVICE" mkpart primary 2048s 100%; then
                log "创建分区失败"
                continue
            fi
            
            /usr/sbin/parted /dev/"$DEVICE" p
            
            # 等待分区表更新
            log "等待分区表更新"
            if ! partprobe "/dev/$DEVICE"; then
                log "更新分区表失败"
                continue
            fi
            
            # 获取新分区名
            local PARTITION="${DEVICE}1"
            
            # 创建物理卷
            log "创建物理卷 /dev/$PARTITION"
            if ! pvcreate "/dev/$PARTITION"; then
                log "创建物理卷失败"
                continue
            fi
            
            # 检查卷组是否已存在
            if vgdisplay "$VG_NAME" &>/dev/null; then
                log "卷组 $VG_NAME 已存在，添加物理卷"
                vgextend "$VG_NAME" "/dev/$PARTITION"
            else
                log "创建卷组 $VG_NAME"
                if ! vgcreate "$VG_NAME" "/dev/$PARTITION"; then
                    log "创建卷组失败"
                    continue
                fi
            fi
            
            # 根据虚拟机类型创建逻辑卷和文件系统
            log "根据虚拟机类型($vm_type)创建逻辑卷"
            case $vm_type in
                MYSQL)
                    log "MySQL 虚拟机开始挂载"
                    
                    # 创建应用逻辑卷
                    if ! lvcreate -L 1T -n lv_apps "$VG_NAME"; then
                        log "创建lv_apps失败"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps; then
                        log "格式化lv_apps失败"
                        continue
                    fi
                    
                    # 创建共享存储逻辑卷
                    if ! lvcreate -l 100%FREE -n lv_sharedstorage "$VG_NAME"; then
                        log "创建lv_sharedstorage失败"
                        continue
                    fi
                    
                    if ! mkfs.ext4 /dev/"$VG_NAME"/lv_sharedstorage; then
                        log "格式化lv_sharedstorage失败"
                        continue
                    fi
                    
                    # 添加挂载点到fstab
                    echo "/dev/mapper/${VG_NAME}-lv_apps /apps xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps
                    
                    # 先挂载应用目录
                    if ! mount -a; then
                        log "挂载/apps失败"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_sharedstorage /apps/sharedstorage ext4 defaults 0 0" >> /etc/fstab
                    mkdir -p /apps/sharedstorage
                    
                    # 重载系统服务和挂载
                    systemctl daemon-reload
                    if ! mount -a; then
                        log "挂载/apps/sharedstorage失败"
                        continue
                    fi
                    
                    log "MySQL 虚拟机挂载完成"
                    ;;
                    
                BCEC)
                    log "EC 虚拟机开始挂载"
                    
                    # 创建应用逻辑卷
                    if ! lvcreate -L 1T -n lv_apps "$VG_NAME"; then
                        log "创建lv_apps失败"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps; then
                        log "格式化lv_apps失败"
                        continue
                    fi
                    
                    # 创建日志逻辑卷
                    if ! lvcreate -L 1T -n lv_apps_logs "$VG_NAME"; then
                        log "创建lv_apps_logs失败"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps_logs; then
                        log "格式化lv_apps_logs失败"
                        continue
                    fi
                    
                    # 创建cinder逻辑卷
                    if ! lvcreate -l 100%FREE -n lv_cinder "$VG_NAME"; then
                        log "创建lv_cinder失败"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_cinder; then
                        log "格式化lv_cinder失败"
                        continue
                    fi
                    
                    # 添加挂载点到fstab
                    echo "/dev/mapper/${VG_NAME}-lv_apps /apps xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps
                    
                    # 先挂载应用目录
                    if ! mount -a; then
                        log "挂载/apps失败"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_apps_logs /apps/logs xfs defaults 0 0" >> /etc/fstab
                    echo "/dev/mapper/${VG_NAME}-lv_cinder /apps/lib xfs defaults 0 0" >> /etc/fstab
                    
                    mkdir -p /apps/logs
                    mkdir -p /apps/lib
                    
                    # 重载系统服务和挂载
                    systemctl daemon-reload
                    if ! mount -a; then
                        log "挂载其他目录失败"
                        continue
                    fi
                    
                    log "EC 虚拟机挂载完成"
                    ;;
                    
                BCDW)
                    log "BCDW 虚拟机开始挂载"
                    
                    # 创建应用逻辑卷
                    if ! lvcreate -L 1T -n lv_apps "$VG_NAME"; then
                        log "创建lv_apps失败"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps; then
                        log "格式化lv_apps失败"
                        continue
                    fi
                    
                    # 创建clickhouse逻辑卷
                    if ! lvcreate -l 100%FREE -n lv_clickhouse "$VG_NAME"; then
                        log "创建lv_clickhouse失败"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_clickhouse; then
                        log "格式化lv_clickhouse失败"
                        continue
                    fi
                    
                    # 添加挂载点到fstab
                    echo "/dev/mapper/${VG_NAME}-lv_apps /apps xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps
                    
                    # 先挂载应用目录
                    if ! mount -a; then
                        log "挂载/apps失败"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_clickhouse /apps/data/clickhouse xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps/data/clickhouse
                    
                    # 重载系统服务和挂载
                    systemctl daemon-reload
                    if ! mount -a; then
                        log "挂载/apps/data/clickhouse失败"
                        continue
                    fi
                    
                    log "BCDW 虚拟机挂载完成"
                    ;;
                    
                default)
                    log "普通虚拟机开始挂载"
                    
                    # 创建应用逻辑卷
                    if ! lvcreate -l 100%FREE -n lv_apps "$VG_NAME"; then
                        log "创建lv_apps失败"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps; then
                        log "格式化lv_apps失败"
                        continue
                    fi
                    
                    # 添加挂载点到fstab
                    echo "/dev/mapper/${VG_NAME}-lv_apps /apps xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps
                    
                    # 重载系统服务和挂载
                    systemctl daemon-reload
                    if ! mount -a; then
                        log "挂载/apps失败"
                        continue
                    fi
                    
                    log "普通虚拟机挂载完成"
                    ;;
            esac
            
            # 已找到并处理了设备，跳出循环
            break
        fi
    done
    
    if ! $device_found; then
        log "未找到数据盘设备，跳过挂载"
    fi
    
    return 0
}

# 设置控制台
set_console_ttyS0() {
    log "启用串行控制台ttyS0"
    if ! systemctl enable serial-getty@ttyS0.service; then
        log "启用串行控制台失败"
        return 1
    fi
    
    log "串行控制台设置成功，准备重启"
    return 0
}

# 主程序
main() {
    # 检查脚本是否已运行过
    if /bin/hostname | grep -wi 'Hostname'; then
        log "主机名已设置，无需运行init.sh"
        exit 0
    fi
    
    # 检查配置文件
    if [[ ! -f "$CONTEXT_FILE" ]]; then
        log "错误: 配置文件 $CONTEXT_FILE 不存在"
        exit 1
    fi
    
    log "开始运行初始化脚本"
    
    # 设置主机名
    log "设置主机名..."
    set_hostname
    
    # 设置密码
    log "设置密码..."
    set_password
    
    # 设置网络
    log "配置网络..."
    set_network
    
    log "配置dns地址..."
    set_dns
    # 配置自定义路由（注释掉，按需启用）
    # log "配置路由..."
    # route_add
    
    # 挂载数据盘（注释掉，按需启用）
    # log "挂载数据盘..."
    # init_mount
    
    # 设置控制台并重启
    log "设置控制台并重启..."
    set_console_ttyS0
    
    log "初始化完成，系统将重启"
    reboot
}

# 执行主程序
main

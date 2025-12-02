#!/bin/bash

LOG_FILE="/var/log/init.log"
CONTEXT_FILE="/misc/cd/context.txt"
NETWORK_PATH="/etc/sysconfig/network-scripts"
MAX_NETWORK_INTERFACES=3

log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') $1" >> "$LOG_FILE"
}

get_value() {
    if [[ -z "$1" ]]; then
        log "Error: get_value function missing parameter"
        return 1
    fi
    grep -w "$1" "$CONTEXT_FILE" | awk -F"=" '{print $2}'
}

set_password() {
    log "Setting root password"
    if ! echo root:'GcmTy2o2+vHaWzn1h1E=' | chpasswd; then
        log "Password setup failed"
        return 1
    fi
    
    log "Password setup successful"
    return 0
}

set_hostname() {
    local var_hostname
    var_hostname=$(get_value HOSTNAME)
    
    if [[ -z "$var_hostname" ]]; then
        log "Warning: hostname not set, using default hostname"
        return 0
    fi
    
    log "Setting hostname=$var_hostname"
    
    if ! echo "$var_hostname" > /etc/hostname; then
        log "Failed to write /etc/hostname"
        return 1
    fi
    
    if ! /bin/hostname "$var_hostname"; then
        log "Failed to set current hostname"
        return 1
    fi
     
    log "Hostname setup successful"
    return 0
}

set_dns() {
    echo nameserver 8.8.8.8 > /etc/resolv.conf
     
    log "DNS setup successful"
    return 0
}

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
    
    cat > "$ifcfg_file" << EOF
DEVICE=$device_name
BOOTPROTO=static
ONBOOT=yes
EOF
    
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
    
    log "Network config file $ifcfg_file created successfully"
    return 0
}

set_network() {
    local udev_rules="/etc/udev/rules.d/70-persistent-ipoib.rules"
    local ifcfg_path="$NETWORK_PATH/ifcfg-eth"
    local default_gw
    
    [[ -f "$udev_rules" ]] && rm -f "$udev_rules"
    rm -f "${ifcfg_path}"*
    
    log "Starting network interface configuration"
    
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
        
        if [[ $i -eq 0 ]]; then
            default_gw="$var_eth_gateway"
        else
            default_gw="nogw"
        fi
        
        if [[ -z "$var_eth_netmask" ]]; then
            break
        fi
        
        log "Configuring network interface eth$i"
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
    
    log "Network configuration completed"
    return 0
}

route_add() {
    log "Adding custom routes"
    return 0
}

init_mount() {
    log "Starting data disk mounting"
    
    local host
    host=$(/bin/hostname)
    
    local vm_type="default"
    
    local disk_size
    disk_size=$(/usr/bin/lsblk | grep -E "vdb|sdb" | awk '{print $4}')
    
    if [[ -z "$disk_size" ]]; then
        log "No data disk detected, skipping mount"
        return 0
    fi
    
    local MYSQL_SIZE="3T"
    local BCEC_SIZE="3T"
    local BCDW_SIZE="5T"
    
    for keyword in "MYSQL" "BCEC" "BCDW"; do
        local size_var="${keyword}_SIZE"
        if echo "$host" | grep -q "$keyword" && [[ "$disk_size" == "${!size_var}" ]]; then
            vm_type="$keyword"
            break
        fi
    done
    
    log "VM type: $vm_type, data disk size: $disk_size"
    
    local DEVICES=("sdb" "vdb")
    local VG_NAME="vg1"
    local device_found=false
    
    for DEVICE in "${DEVICES[@]}"; do
        if [[ -e "/dev/$DEVICE" ]]; then
            device_found=true
            log "$DEVICE device found, starting initialization"
            
            log "Creating GPT partition table and partition"
            if ! yes | /usr/sbin/parted /dev/"$DEVICE" mklabel gpt; then
                log "Failed to create GPT partition table"
                continue
            fi
            
            if ! echo Ignore | /usr/sbin/parted /dev/"$DEVICE" mkpart primary 2048s 100%; then
                log "Failed to create partition"
                continue
            fi
            
            /usr/sbin/parted /dev/"$DEVICE" p
            
            log "Waiting for partition table update"
            if ! partprobe "/dev/$DEVICE"; then
                log "Failed to update partition table"
                continue
            fi
            
            local PARTITION="${DEVICE}1"
            
            log "Creating physical volume /dev/$PARTITION"
            if ! pvcreate "/dev/$PARTITION"; then
                log "Failed to create physical volume"
                continue
            fi
            
            if vgdisplay "$VG_NAME" &>/dev/null; then
                log "Volume group $VG_NAME already exists, adding physical volume"
                vgextend "$VG_NAME" "/dev/$PARTITION"
            else
                log "Creating volume group $VG_NAME"
                if ! vgcreate "$VG_NAME" "/dev/$PARTITION"; then
                    log "Failed to create volume group"
                    continue
                fi
            fi
            
            log "Creating logical volumes based on VM type ($vm_type)"
            case $vm_type in
                MYSQL)
                    log "MySQL VM starting mount"
                    
                    if ! lvcreate -L 1T -n lv_apps "$VG_NAME"; then
                        log "Failed to create lv_apps"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps; then
                        log "Failed to format lv_apps"
                        continue
                    fi
                    
                    if ! lvcreate -l 100%FREE -n lv_sharedstorage "$VG_NAME"; then
                        log "Failed to create lv_sharedstorage"
                        continue
                    fi
                    
                    if ! mkfs.ext4 /dev/"$VG_NAME"/lv_sharedstorage; then
                        log "Failed to format lv_sharedstorage"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_apps /apps xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps
                    
                    if ! mount -a; then
                        log "Failed to mount /apps"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_sharedstorage /apps/sharedstorage ext4 defaults 0 0" >> /etc/fstab
                    mkdir -p /apps/sharedstorage
                    
                    systemctl daemon-reload
                    if ! mount -a; then
                        log "Failed to mount /apps/sharedstorage"
                        continue
                    fi
                    
                    log "MySQL VM mount completed"
                    ;;
                    
                BCEC)
                    log "EC VM starting mount"
                    
                    if ! lvcreate -L 1T -n lv_apps "$VG_NAME"; then
                        log "Failed to create lv_apps"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps; then
                        log "Failed to format lv_apps"
                        continue
                    fi
                    
                    if ! lvcreate -L 1T -n lv_apps_logs "$VG_NAME"; then
                        log "Failed to create lv_apps_logs"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps_logs; then
                        log "Failed to format lv_apps_logs"
                        continue
                    fi
                    
                    if ! lvcreate -l 100%FREE -n lv_cinder "$VG_NAME"; then
                        log "Failed to create lv_cinder"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_cinder; then
                        log "Failed to format lv_cinder"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_apps /apps xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps
                    
                    if ! mount -a; then
                        log "Failed to mount /apps"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_apps_logs /apps/logs xfs defaults 0 0" >> /etc/fstab
                    echo "/dev/mapper/${VG_NAME}-lv_cinder /apps/lib xfs defaults 0 0" >> /etc/fstab
                    
                    mkdir -p /apps/logs
                    mkdir -p /apps/lib
                    
                    systemctl daemon-reload
                    if ! mount -a; then
                        log "Failed to mount other directories"
                        continue
                    fi
                    
                    log "EC VM mount completed"
                    ;;
                BCDW)
                    log "BCDW VM starting mount"
                    
                    if ! lvcreate -L 1T -n lv_apps "$VG_NAME"; then
                        log "Failed to create lv_apps"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps; then
                        log "Failed to format lv_apps"
                        continue
                    fi
                    
                    if ! lvcreate -l 100%FREE -n lv_clickhouse "$VG_NAME"; then
                        log "Failed to create lv_clickhouse"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_clickhouse; then
                        log "Failed to format lv_clickhouse"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_apps /apps xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps
                    
                    if ! mount -a; then
                        log "Failed to mount /apps"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_clickhouse /apps/data/clickhouse xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps/data/clickhouse
                    
                    systemctl daemon-reload
                    if ! mount -a; then
                        log "Failed to mount /apps/data/clickhouse"
                        continue
                    fi
                    
                    log "BCDW VM mount completed"
                    ;;
                    
                default)
                    log "Normal VM starting mount"
                    
                    if ! lvcreate -l 100%FREE -n lv_apps "$VG_NAME"; then
                        log "Failed to create lv_apps"
                        continue
                    fi
                    
                    if ! mkfs.xfs /dev/"$VG_NAME"/lv_apps; then
                        log "Failed to format lv_apps"
                        continue
                    fi
                    
                    echo "/dev/mapper/${VG_NAME}-lv_apps /apps xfs defaults 0 0" >> /etc/fstab
                    mkdir -p /apps
                    
                    systemctl daemon-reload
                    if ! mount -a; then
                        log "Failed to mount /apps"
                        continue
                    fi
                    
                    log "Normal VM mount completed"
                    ;;
            esac
            
            break
        fi
    done

if ! $device_found; then
    log "No data disk device found, skipping mount"
fi

return 0
}

set_console_ttyS0() {
    log "Enabling serial console ttyS0"
    if ! systemctl enable serial-getty@ttyS0.service; then
        log "Failed to enable serial console"
        return 1
    fi
    
    log "Serial console setup successful, preparing to reboot"
    return 0
}

main() {
    if /bin/hostname | grep -wi 'Hostname'; then
        log "Hostname already set, no need to run init.sh"
        exit 0
    fi
    
    if [[ ! -f "$CONTEXT_FILE" ]]; then
        log "Error: config file $CONTEXT_FILE does not exist"
        exit 1
    fi
    
    log "Starting initialization script"
    
    log "Setting hostname..."
    set_hostname
    
    log "Setting password..."
    set_password
    
    log "Configuring network..."
    set_network
    
    log "Configuring DNS..."
    set_dns
    
    log "Setting console and rebooting..."
    set_console_ttyS0
    
    log "Initialization completed, system will reboot"
    reboot
}

main


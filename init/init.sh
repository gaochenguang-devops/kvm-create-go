#!/bin/bash

LOG_FILE="/var/log/init.log"
CONTEXT_FILE="/misc/cd/context.txt"

log(){
    echo "`date` $1" >> $LOG_FILE
}
#设置密码，可以自行定义
set_password(){
    echo root:'GcmTy2o2+vHaWzn1h1E=' | chpasswd

}

get_value(){
    grep -w $1 $CONTEXT_FILE | awk -F"=" '{print $2}'
}

set_hostname(){
    var_hostname=`get_value HOSTNAME`
    if [ ! -z "$var_hostname" ]; then
        log "hostname="$var_hostname
        echo $var_hostname > /etc/hostname
        /bin/hostname $var_hostname
    fi
}


write_ifcfg(){
    ifcfg_file=$1
    device_name=$2
    ip=$3
    netmask=$4
    def_gateway=$5
    gateway=$6
    ipv6=$7
    ipv6netmask=$8
    ipv6gateway=$9
    if [ ! -z "${ip}"  ];then
        echo "DEVICE="$device_name > $ifcfg_file
        echo "BOOTPROTO=static" >> $ifcfg_file
        echo "IPADDR="$ip >> $ifcfg_file
        echo "NETMASK="$netmask >> $ifcfg_file
        if [ ${def_gateway} != "nogw" ]; then
            echo "GATEWAY="$gateway >> $ifcfg_file
        else
            echo "#GATEWAY="$gateway >> $ifcfg_file
        fi
    fi
    if [ ! -z "$ipv6"  ];then
        echo IPV6INIT=yes  >> $ifcfg_file
        echo IPV6_AUTOCONF=no  >> $ifcfg_file
        echo IPV6_DEFROUTE=yes  >> $ifcfg_file
        echo IPV6_FAILURE_FATAL=no  >> $ifcfg_file
        echo "IPV6ADDR="${ipv6}/${ipv6netmask} >> $ifcfg_file
        if [ ${def_gateway} != "nogw"  ];then
            echo "IPV6_DEFAULTGW="${ipv6gateway} >> $ifcfg_file
        else
            echo "#IPV6_DEFAULTGW="${ipv6gateway} >> $ifcfg_file
        fi
    fi

    echo "ONBOOT=yes" >> $ifcfg_file
}

set_network(){
    udev_rules="/etc/udev/rules.d/70-persistent-ipoib.rules"
    if [ -f $udev_rules ];then
        rm -f $udev_rules
    fi
    ifcfg_path="/etc/sysconfig/network-scripts/ifcfg-eth"
    rm -f $ifcfg_path*

    for((i=0;i<=2;i++));
    do
        var_eth_ip=`get_value ETH${i}_IP`
        var_eth_netmask=`get_value ETH${i}_NETMASK`
        var_eth_gateway=`get_value ETH${i}_GATEWAY`
        var_eth_ipv6=`get_value ETH${i}_IPV6`
        var_eth_ipv6netmask=`get_value ETH${i}_IPV6NETMASK`
        var_eth_ipv6gateway=`get_value ETH${i}_IPV6GATEWAY`

        if [ $i = 0 ]; then
          default_gw=$var_eth_gateway
        else
          default_gw="nogw"
        fi

        if [ ! -z "$var_eth_netmask" ]; then
            log "eth"$i"_ip="$var_eth_ip
            log "eth"$i"_netmask="$var_eth_netmask
            log "eth"$i"_gateway="$var_eth_gateway
            log "eth"$i"_ipv6="$var_eth_ipv6
            log "eth"$i"_ipv6netmask="$var_eth_ipv6netmask
            log "eth"$i"_ipv6gateway="$var_eth_ipv6gateway

            write_ifcfg  $ifcfg_path$i "eth"$i $var_eth_ip $var_eth_netmask $default_gw $var_eth_gateway $var_eth_ipv6 $var_eth_ipv6netmask $var_eth_ipv6gateway
        else
            break;
        fi
    done

}


#路由添加可以自行定义，不做固定
#route_add(){
#
#
#}

init_mount(){
host="Hostname"
# 初始化my为空
my="default"
disk_size=`/usr/bin/lsblk|egrep  "vdb|sdb"|awk '{print $4}'`
MYSQL_SIZE="3T"
BCEC_SIZE="3T"
BCDW_SIZE="5T"
# 使用循环检查每个关键字
for keyword in "MYSQL" "BCEC" "BCDW"; do
    size_var="${keyword}_SIZE"
    if echo "$host" | grep -q "$keyword" && [ $disk_size == "${!size_var}" ]; then
        my="$keyword"
        break
    fi
done

# 输出结果
echo "本机为: $my"

# 定义设备
DEVICES=("sdb" "vdb")
VG_NAME="vg1"

# 检查每个设备
for DEVICE in "${DEVICES[@]}"; do
    if [ -e "/dev/$DEVICE" ]; then
        echo "$DEVICE 设备存在."

        #创建分区
        yes |/usr/sbin/parted /dev/$DEVICE mklabel gpt
        echo Ignore|/usr/sbin/parted /dev/$DEVICE mkpart primary 2048s 100%
        /usr/sbin/parted /dev/$DEVICE p

        # 等待分区表更新
        partprobe "/dev/$DEVICE"

        # 获取新分区名
        PARTITION="${DEVICE}1"

        # 创建物理卷
        pvcreate "/dev/$PARTITION"

        # 创建卷组
        vgcreate "$VG_NAME" "/dev/$PARTITION"
        
        #创建lv
        case $my in
            MYSQL)
                echo "mysql 虚机开始挂载"
                lvcreate -L 1T -n lv_apps vg1
                mkfs.xfs /dev/vg1/lv_apps
                lvcreate -l 100%FREE -n lv_sharedstorage vg1
                mkfs.ext4 /dev/vg1/lv_sharedstorage
                echo '/dev/mapper/vg1-lv_apps /apps xfs defaults 0 0' >> /etc/fstab
                mkdir -p /apps
                mount -a
                echo '/dev/mapper/vg1-lv_sharedstorage /apps/sharedstorage ext4 defaults 0 0' >> /etc/fstab
                mkdir -p /apps/sharedstorage
                systemctl daemon-reload
                mount -a
                echo "mysql 虚机挂载完成"
                ;;
            BCEC)
                echo "ec 虚机开始挂载"
                lvcreate -L 1T -n lv_apps vg1
                mkfs.xfs /dev/vg1/lv_apps
                lvcreate -L 1T -n lv_apps_logs vg1
                mkfs.xfs /dev/vg1/lv_apps_logs
                lvcreate -l 100%FREE -n lv_cinder vg1
                mkfs.xfs /dev/vg1/lv_cinder
                echo '/dev/mapper/vg1-lv_apps /apps xfs defaults 0 0' >> /etc/fstab
                mkdir -p /apps
                mount -a
                echo '/dev/mapper/vg1-lv_apps_logs /apps/logs xfs defaults 0 0' >> /etc/fstab
                echo '/dev/mapper/vg1-lv_cinder /apps/lib xfs defaults 0 0' >> /etc/fstab
                mkdir -p /apps/logs
                mkdir -p /apps/lib
                systemctl daemon-reload
                mount -a
                echo "ec 虚机挂载完成"
                ;;
            BCDW)
                echo "BCDW 虚机开始挂载"
                lvcreate -L 1T -n lv_apps vg1
                mkfs.xfs /dev/vg1/lv_apps
                lvcreate -l 100%FREE -n lv_clickhouse vg1
                mkfs.xfs /dev/vg1/lv_clickhouse
                echo '/dev/mapper/vg1-lv_apps /apps xfs defaults 0 0' >> /etc/fstab
                mkdir -p /apps
                mount -a
                echo '/dev/mapper/vg1-lv_clickhouse /apps/data/clickhouse xfs defaults 0 0' >> /etc/fstab
                mkdir -p /apps/data/clickhouse
                systemctl daemon-reload
                mount -a
                echo "BCDW 虚机挂载完成"
                ;;
            default)
                echo "普通 虚机开始挂载"
                lvcreate -l 100%FREE -n lv_apps vg1
                mkfs.xfs /dev/vg1/lv_apps
                echo '/dev/mapper/vg1-lv_apps /apps xfs defaults 0 0' >> /etc/fstab
                mkdir -p /apps
                systemctl daemon-reload
                mount -a
                echo "普通 虚机挂载完成"
                ;;
        esac
    else
        echo "$DEVICE 设备不存在."
    fi
done

}

set_console_ttyS0(){
    systemctl enable serial-getty@ttyS0.service
    reboot
}

/bin/hostname | grep -wi 'Hostname'
if [ $? = "0" ];then
    log "don't need to run init.sh..."
    exit 1
else
    if [ ! -f $CONTEXT_FILE ]; then
        log "NO "$CONTEXT_FILE
        exit 1
    else
        log "run init.sh..."
        log "set hostname..."
        set_hostname
        log "set password.."
        set_password
        log "set network..."
        set_network
        #log "set route"
        #route_add
        #log "start mount"
        #init_mount
        log "set console ttyS0..."
        set_console_ttyS0
    fi

fi

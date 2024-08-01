#!/bin/bash

LOG_FILE="/var/log/init.log"
CONTEXT_FILE="/misc/cd/context.txt"

log(){
    echo "`date` $1" >> $LOG_FILE
}

set_password(){
    echo root:'GcmTy2o2+vHaWzn1h1E=' | chpasswd

}

get_value(){
    grep $1 $CONTEXT_FILE | awk -F"=" '{print $2}'
}

set_rhel_hostname(){
    var_hostname=`get_value HOSTNAME`
    if [ ! -z "$var_hostname" ]; then
        log "hostname="$var_hostname
        echo $var_hostname > /etc/hostname
        /bin/hostname $var_hostname
    fi
}


rhel_write_ifcfg(){
    ifcfg_file=$1
    device_name=$2
    ip=$3
    netmask=$4
    gateway=$5
    echo "DEVICE="$device_name > $ifcfg_file
    echo "BOOTPROTO=static" >> $ifcfg_file
    echo "IPADDR="$ip >> $ifcfg_file
    echo "NETMASK="$netmask >> $ifcfg_file

    if [ ! -z "$gateway" ]; then
        echo "GATEWAY="$gateway >> $ifcfg_file
    fi

    echo "ONBOOT=yes" >> $ifcfg_file
}

rhel_set_network(){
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

        if [ $i = 0 ]; then
          default_gw=$var_eth_gateway
        else
          default_gw=""
        fi

        if [ ! -z "$var_eth_netmask" ]; then
            log "eth"$i"_ip="$var_eth_ip
            log "eth"$i"_netmask="$var_eth_netmask
            log "eth"$i"_gateway="$var_eth_gateway

            rhel_write_ifcfg  $ifcfg_path$i "eth"$i $var_eth_ip $var_eth_netmask $default_gw
        else
            break;
        fi
    done

}


rhel_set_console_ttyS0(){
    systemctl enable serial-getty@ttyS0.service
    reboot
}

/bin/hostname | grep -i 'Hostname*'
if [ $? = "0" ];then
    log "don't need to run init.sh..."
    exit 1
else
    if [ ! -f $CONTEXT_FILE ]; then
        log "NO "$CONTEXT_FILE
        exit 1
    else
        log "run init.sh..."
        log "RHEL set hostname..."
        set_rhel_hostname
        log "RHEL set password.."
        set_password
        log "RHEL set network..."
        rhel_set_network
        log "RHEL set console ttyS0..."
        rhel_set_console_ttyS0
    fi

fi
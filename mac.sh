#!/bin/bash

generate_mac() {
    local octet1=$((RANDOM % 256))
    local octet2=$((RANDOM % 256))
    local octet3=$((RANDOM % 256))
    local octet4=$((RANDOM % 256))
    local octet5=$((RANDOM % 256))
    local octet6=$((RANDOM % 256))

    # 确保生成的 MAC 地址是单播地址（第一个字节的最低位为 0）
    if ((octet1 & 1)); then
        octet1=$((octet1 & ~1))
    fi

    printf "%02x:%02x:%02x:%02x:%02x:%02x\n" $octet1 $octet2 $octet3 $octet4 $octet5 $octet6
}

num_macs=$1
if [ -z "$num_macs" ]; then
    echo "Usage: $0 <number_of_macs>"
    exit 1
fi

for ((i = 0; i < num_macs; i++)); do
    generate_mac
done
package utils

import (
	"strconv"
	"vm/logger"
	"vm/variable"

	"github.com/360EntSecGroup-Skylar/excelize"
)

// 通过excel获取pm以及vm信息
func ObtainVmFromExcel(excel string) (map[string][]variable.Vm, error) {
	xlsx, err := excelize.OpenFile(excel)
	if err != nil {
		logger.Log.Fatal(err)
		myMap := make(map[string][]variable.Vm)
		return myMap, err
	}

	rows := xlsx.GetRows("Sheet1")
	pms := make(map[string][]variable.Vm)
	for i, row := range rows {
		// 跳过前两行
		if i >= 2 {
			var pm variable.Pm
			var vm variable.Vm
			pm.Pm_manage_ip = CleanField(row[0])
			vm.Hostname = CleanField(row[1])
			vm.Os = CleanField(row[2])
			//cpu 内存 系统盘 数据盘
			for i := 3; i <= 6; i++ { // 假设这一行只处理列3到列6的数据，根据实际需求调整范围
				// if row[i] != ""
				intValue, err := strconv.Atoi(CleanField(row[i]))
				if err == nil { // 检查转换是否成功
					switch i { // 根据列的位置设置vm的不同字段
					case 3: // CPU 值的位置
						vm.Cpu = int(intValue)
					case 4: // 内存值的位置
						vm.Mem = int(intValue) * 1048576
					case 5: // 操作系统磁盘值的位置
						vm.Os_disk = int(intValue)
					case 6: // 数据磁盘值的位置
						vm.Data_disk = int(intValue)
					}
				} else { // 如果出现错误则记录错误或跳过处理（根据实际需求处理错误）
					// 记录错误或跳过该行处理（可选）
					logger.Log.Fatal(err)
				}
			}
			vmIp := make([]variable.Ip, 3)
			vmIpIndex := 0
			//获取网络信息，ip、vlan、网关、mac、网卡、掩码
			for i := 7; i <= 24; i += 9 { // 步长为6，因为每个Ip结构体有六个字段数据，假设连续存储在一个数组或者类似结构中
				vmIp[vmIpIndex].Mip = CleanField(row[i])         // 使用循环变量i来获取每个Ip所需的数据字段值赋值给对应的Ip结构体实例
				vmIp[vmIpIndex].Vlan = CleanField(row[i+1])      // 从下一个索引开始获取第二个字段的值等...以此类推
				vmIp[vmIpIndex].Gateway = CleanField(row[i+2])   // 可以考虑加入一些错误检查机制来确保数据的完整性或正确性（可选）
				vmIp[vmIpIndex].Netmask = CleanField(row[i+3])   // 根据你的数据结构进行调整循环变量和索引的计算方式
				vmIp[vmIpIndex].V6 = CleanField(row[i+4])        // 从下一个索引开始获取第二个字段的值等...以此类推
				vmIp[vmIpIndex].V6Netmask = CleanField(row[i+5]) // 可以考虑加入一些错误检查机制来确保数据的完整性或正确性（可选）
				vmIp[vmIpIndex].V6Gateway = CleanField(row[i+6]) // 根据你的数据结构进行调整循环变量和索引的计算方式
				vmIp[vmIpIndex].Mac = CleanField(row[i+7])
				vmIp[vmIpIndex].Net = CleanField(row[i+8])
				if isValidIP(vmIp[vmIpIndex].Mip) {
					vm.Ip = append(vm.Ip, vmIp[vmIpIndex])
					vmIpIndex += 1
				} else {
					break
				}

			}

			pm.Vm = append(pm.Vm, vm)
			pms[pm.Pm_manage_ip] = append(pms[pm.Pm_manage_ip], vm)
		}

	}
	return pms, nil
}

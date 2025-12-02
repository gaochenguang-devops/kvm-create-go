/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"vm/logger"

	"github.com/spf13/cobra"
)

// StatsCmd 代表stats命令
func StatsCmd() *cobra.Command {
	var statsDir string
	var listOnly bool
	var date string
	var debug bool

	var statsCmd = &cobra.Command{
		Use:   "stats",
		Short: "查看虚拟机操作的统计信息",
		Long: `查看过去执行的虚拟机创建和删除操作的统计信息。
包括成功/失败数量、资源使用情况等。

示例:
  # 查看今天的统计信息
  kvm-create-go stats

  # 查看指定日期的统计信息
  kvm-create-go stats -t 2025-12-02

  # 列出所有可用的统计文件
  kvm-create-go stats -l

  # 指定统计文件所在目录
  kvm-create-go stats -r /var/log/kvm-stats`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if listOnly {
				return listStatsFiles(statsDir)
			}
			if debug {
				return displayCSVDebug(date, statsDir)
			}
			return displayDailyStats(date, statsDir)
		},
	}

	statsCmd.Flags().StringVarP(&statsDir, "dir", "r", "log", "统计文件所在目录")
	statsCmd.Flags().BoolVarP(&listOnly, "list", "l", false, "仅列出可用的统计文件")
	statsCmd.Flags().StringVarP(&date, "date", "t", "", "指定日期(格式:YYYY-MM-DD)，默认为今天")
	statsCmd.Flags().BoolVarP(&debug, "debug", "d", false, "显示CSV文件的原始内容，用于调试")

	return statsCmd
}

// 列出所有可用的统计文件
func listStatsFiles(statsDir string) error {
	// 查找每日统计文件
	pattern := filepath.Join(statsDir, "VMStats-*.csv")
	files, err := filepath.Glob(pattern)
	if err != nil {
		logger.WithError(err).Error("查找统计文件失败")
		return err
	}

	if len(files) == 0 {
		fmt.Println("未找到任何统计文件")
		return nil
	}

	fmt.Printf("找到 %d 个统计文件:\n", len(files))

	// 显示每日统计文件
	for i, file := range files {
		// 获取文件信息
		fileInfo, err := os.Stat(file)
		if err != nil {
			continue
		}

		baseFile := filepath.Base(file)
		// 从文件名中提取日期
		datePart := strings.TrimPrefix(baseFile, "VMStats-")
		datePart = strings.TrimSuffix(datePart, ".csv")

		// 获取文件中的记录数
		recordCount := getCSVRecordCount(file)

		// 显示文件名、日期、记录数和修改时间
		fmt.Printf("%d. %s (日期: %s, 操作记录: %d, 修改时间: %s)\n",
			i+1, baseFile, datePart, recordCount, fileInfo.ModTime().Format("2006-01-02 15:04:05"))
	}

	return nil
}

// 获取CSV文件中的记录数（不包括标题行）
func getCSVRecordCount(filePath string) int {
	file, err := os.Open(filePath)
	if err != nil {
		return 0
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return 0
	}

	// 减去标题行
	if len(records) > 0 {
		return len(records) - 1
	}
	return 0
}

// 显示每日统计数据
func displayDailyStats(date string, statsDir string) error {
	// 如果未指定日期，使用今天
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	// 构建文件路径
	filePath := filepath.Join(statsDir, fmt.Sprintf("VMStats-%s.csv", date))

	// 检查文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		fmt.Printf("未找到日期 %s 的统计数据\n", date)
		return nil
	}

	// 打开CSV文件
	file, err := os.Open(filePath)
	if err != nil {
		logger.WithError(err).Error("打开统计文件失败")
		return err
	}
	defer file.Close()

	// 创建CSV读取器
	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		logger.WithError(err).Error("读取CSV数据失败")
		return err
	}

	if len(records) <= 1 {
		fmt.Printf("日期 %s 的统计数据为空\n", date)
		return nil
	}

	// 显示标题
	fmt.Printf("=== %s 虚拟机操作统计 ===\n\n", date)

	// 统计数据
	var createCount, deleteCount, successCount, failedCount, skippedCount int
	var totalDuration float64

	// 显示记录
	fmt.Println("操作详情:")
	fmt.Println("-------------------------------------------------------------------------------------------------------------------------")
	fmt.Printf("%-6s %-19s %-15s %-15s %-6s %-10s %-8s %-8s\n",
		"操作", "时间", "主机IP", "虚拟机名", "状态", "耗时(秒)", "CPU", "内存(MB)")
	fmt.Println("-------------------------------------------------------------------------------------------------------------------------")

	// 跳过标题行
	for i := 1; i < len(records); i++ {
		record := records[i]

		// 确保记录包含足够的字段
		if len(record) < 18 {
			logger.WithField("record", record).Warn("CSV记录格式不正确，跳过")
			continue
		}

		operation := record[0] // 操作类型
		timestamp := record[1] // 执行时间
		hostIP := record[2]    // 主机IP
		vmName := record[8]    // 虚拟机名称（第9个字段）
		status := record[14]   // 状态（第15个字段）
		duration := record[17] // 耗时（第18个字段）

		// 处理CPU和内存信息
		cpu := ""
		memory := ""
		if operation == "创建" && len(record) > 10 {
			cpu = record[10]    // CPU核心（第11个字段）
			memory = record[11] // 内存MB（第12个字段）
		}

		// 显示记录
		fmt.Printf("%-6s %-19s %-15s %-15s %-6s %-10s %-8s %-8s\n",
			operation, timestamp, hostIP, vmName, status, duration, cpu, memory)

		// 统计
		durationFloat, _ := strconv.ParseFloat(duration, 64)
		totalDuration += durationFloat

		if operation == "创建" {
			createCount++
		} else if operation == "删除" {
			deleteCount++
		}

		if status == "成功" {
			successCount++
		} else if status == "失败" {
			failedCount++
		} else if status == "跳过" {
			skippedCount++
		}
	}

	// 显示统计信息
	fmt.Println("-------------------------------------------------------------------------------------------------------------------------")
	fmt.Printf("\n统计信息:\n")
	fmt.Printf("总操作数: %d (创建: %d, 删除: %d)\n", len(records)-1, createCount, deleteCount)
	fmt.Printf("成功: %d (%.2f%%)\n", successCount, float64(successCount)/float64(len(records)-1)*100)
	fmt.Printf("失败: %d (%.2f%%)\n", failedCount, float64(failedCount)/float64(len(records)-1)*100)
	fmt.Printf("跳过: %d (%.2f%%)\n", skippedCount, float64(skippedCount)/float64(len(records)-1)*100)
	fmt.Printf("平均耗时: %.2f 秒\n", totalDuration/float64(len(records)-1))

	return nil
}

// 显示CSV文件的原始内容（用于调试）
func displayCSVDebug(date string, statsDir string) error {
	// 如果未指定日期，使用今天
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	// 构建文件路径
	filePath := filepath.Join(statsDir, fmt.Sprintf("VMStats-%s.csv", date))

	// 检查文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		fmt.Printf("未找到日期 %s 的统计数据\n", date)
		return nil
	}

	// 打开CSV文件
	file, err := os.Open(filePath)
	if err != nil {
		logger.WithError(err).Error("打开统计文件失败")
		return err
	}
	defer file.Close()

	// 创建CSV读取器
	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		logger.WithError(err).Error("读取CSV数据失败")
		return err
	}

	if len(records) <= 1 {
		fmt.Printf("日期 %s 的统计数据为空\n", date)
		return nil
	}

	// 显示标题
	fmt.Printf("=== %s CSV原始内容（调试模式）===\n\n", date)

	// 显示标题行
	fmt.Println("标题行:")
	for i, field := range records[0] {
		fmt.Printf("  %d: %s\n", i, field)
	}
	fmt.Println()

	// 显示数据行
	fmt.Println("数据行:")
	for i := 1; i < len(records); i++ {
		fmt.Printf("行 %d:\n", i)
		record := records[i]
		for j, field := range record {
			if j < len(records[0]) {
				fmt.Printf("  %d (%s): %s\n", j, records[0][j], field)
			} else {
				fmt.Printf("  %d: %s\n", j, field)
			}
		}
		fmt.Println()
	}

	return nil
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"strings"

	"gmcs/internal/config"
)

// 内存模式常量：低内存兼容模式维持 <500 MiB 堆上限；高性能模式在
// 空闲内存充足时把 Go 软上限提高到 3.5 GiB，给区块生成/缓存留出空间。
const (
	memoryModeAuto = "auto"
	memoryModeLow  = "low"
	memoryModeHigh = "high"

	memoryAutoThreshold = uint64(2) << 30 // 2 GiB 空闲内存
	memoryLowLimitMiB   = 400             // < 500 MB
	memoryHighLimitMiB  = 3584            // < 4 GiB
	// auto 模式下显式上限低于该值时视为紧凑内存配置，不放大生成并发。
	memoryAutoSmallLimitMiB = 1024
)

// chooseMemoryMode 根据启动时的系统空闲内存选择模式和默认堆上限。
// 检测失败时保守地选择低内存模式，避免在未知环境里按高性能模式吃满内存。
func chooseMemoryMode(freeBytes uint64, detected bool) (mode string, limitMiB int) {
	if !detected || freeBytes < memoryAutoThreshold {
		return memoryModeLow, memoryLowLimitMiB
	}
	return memoryModeHigh, memoryHighLimitMiB
}

// resolveMemoryMode 合并配置与自动检测结果：
//   - auto：按空闲内存选择；显式 memory_limit_mib>0 时覆盖模式默认值；
//   - low/high：强制模式，显式 memory_limit_mib>0 时同样覆盖默认值。
//
// 返回值 limitMiB=0 表示用户显式关闭上限（当前配置校验不允许负数）。
func resolveMemoryMode(cfg config.Config, freeBytes uint64, detected bool) (mode string, limitMiB int) {
	mode = strings.ToLower(strings.TrimSpace(cfg.MemoryMode))
	if mode == "" || mode == memoryModeAuto {
		// 显式的小堆上限意味着用户主动选择紧凑内存策略；即使机器空闲很
		// 多，也不应自动启用 high 的额外生成并发，避免在 400 MiB 级上限
		// 下同时放大 worker 和缓存。
		if cfg.MemoryLimitMiB > 0 && cfg.MemoryLimitMiB < memoryAutoSmallLimitMiB {
			mode, limitMiB = memoryModeLow, cfg.MemoryLimitMiB
		} else {
			mode, limitMiB = chooseMemoryMode(freeBytes, detected)
		}
	} else if mode == memoryModeHigh {
		limitMiB = memoryHighLimitMiB
	} else {
		mode = memoryModeLow
		limitMiB = memoryLowLimitMiB
	}
	if cfg.MemoryLimitMiB > 0 {
		limitMiB = cfg.MemoryLimitMiB
	}
	return mode, limitMiB
}

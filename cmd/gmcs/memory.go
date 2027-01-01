//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"strings"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 内存/性能档位常量。三档分别面向 <2 GiB、2–8 GiB 与 >8 GiB 可用内存：
//
//	low  紧凑内存（目标 < 500 MiB 堆）：小缓存、1 个预生成 worker
//	mid  常规（1–3.5 GiB 软上限）：中等缓存与并发
//	high 高性能（4–6 GiB 软上限）：大缓存与更高并发
//
// 档位只影响 worker/缓存/队列与 Go 软内存上限，不改变任何游戏行为。
const (
	memoryModeAuto = "auto"
	memoryModeLow  = "low"
	memoryModeMid  = "mid"
	memoryModeHigh = "high"

	// memoryLowThreshold 以下选择 low 档。
	memoryLowThreshold = uint64(2) << 30 // 2 GiB
	// memoryHighThreshold 以上选择 high 档。
	memoryHighThreshold = uint64(8) << 30 // 8 GiB

	memoryLowLimitMiB  = 400  // 低档软上限天花板（< 500 MiB）
	memoryLowFloorMiB  = 192  // 低档软上限下限（约 1 核 0.5 GiB 容器）
	memoryMidLimitMiB  = 1536 // 2 GiB 档位的默认软上限
	memoryHighLimitMiB = 4096 // 8 GiB 档位的最小软上限
	memoryHighMaxMiB   = 6144 // high 档软上限天花板
	memoryMidMaxMiB    = 3584 // mid 档软上限天花板
	// auto 模式下显式上限低于该值时视为紧凑内存配置，不放大生成并发。
	memoryAutoSmallLimitMiB = 1024
)

// chooseMemoryMode 根据启动时的系统空闲内存选择档位和默认堆上限。
//
// 检测失败时保守地选择低内存档，避免在未知环境里按高性能档吃满内存。
// 上限取可用内存的一半左右：Go 的软上限只是 GC 目标，超过物理内存会
// 触发 swap/抖动，因此不把上限设成“全部可用内存”。
func chooseMemoryMode(freeBytes uint64, detected bool) (mode string, limitMiB int) {
	halfMiB := (freeBytes >> 20) / 2
	if !detected || freeBytes < memoryLowThreshold {
		// 低档按可用内存的一半自适应（192–400 MiB）：0.5 GiB 容器上把软上限
		// 压到约 200 MiB，留出运行时/OS 余量；1–2 GiB 机器封顶 400 MiB。
		if detected {
			if halfMiB < uint64(memoryLowFloorMiB) {
				return memoryModeLow, memoryLowFloorMiB
			}
			if halfMiB > uint64(memoryLowLimitMiB) {
				return memoryModeLow, memoryLowLimitMiB
			}
			return memoryModeLow, int(halfMiB)
		}
		return memoryModeLow, memoryLowLimitMiB
	}
	if freeBytes < memoryHighThreshold {
		if halfMiB < uint64(memoryMidLimitMiB) {
			return memoryModeMid, memoryMidLimitMiB
		}
		if halfMiB > uint64(memoryMidMaxMiB) {
			return memoryModeMid, memoryMidMaxMiB
		}
		return memoryModeMid, int(halfMiB)
	}
	if halfMiB < uint64(memoryHighLimitMiB) {
		return memoryModeHigh, memoryHighLimitMiB
	}
	if halfMiB > uint64(memoryHighMaxMiB) {
		return memoryModeHigh, memoryHighMaxMiB
	}
	return memoryModeHigh, int(halfMiB)
}

// resolveMemoryMode 合并配置与自动检测结果：
//   - auto：按空闲内存选择；显式 memory_limit_mib>0 时覆盖模式默认值；
//   - low/mid/high：强制模式，显式 memory_limit_mib>0 时同样覆盖默认值。
//
// 返回值 limitMiB=0 表示用户显式关闭上限（当前配置校验不允许负数）。
func resolveMemoryMode(cfg config.Config, freeBytes uint64, detected bool) (mode string, limitMiB int) {
	switch cfg.MemoryMode {
	case "", memoryModeAuto, memoryModeLow, memoryModeMid, memoryModeHigh:
		mode = cfg.MemoryMode
	default:
		trimmed := strings.TrimSpace(cfg.MemoryMode)
		switch {
		case trimmed == "" || strings.EqualFold(trimmed, memoryModeAuto):
			mode = memoryModeAuto
		case strings.EqualFold(trimmed, memoryModeLow):
			mode = memoryModeLow
		case strings.EqualFold(trimmed, memoryModeMid):
			mode = memoryModeMid
		case strings.EqualFold(trimmed, memoryModeHigh):
			mode = memoryModeHigh
		default:
			mode = strings.ToLower(trimmed)
		}
	}
	if mode == "" || mode == memoryModeAuto {
		// 显式的小堆上限意味着用户主动选择紧凑内存策略；即使机器空闲很
		// 多，也不应自动启用高并发生成，避免在 400 MiB 级上限下同时放大
		// worker 和缓存。
		if cfg.MemoryLimitMiB > 0 && cfg.MemoryLimitMiB < memoryAutoSmallLimitMiB {
			mode, limitMiB = memoryModeLow, cfg.MemoryLimitMiB
		} else {
			mode, limitMiB = chooseMemoryMode(freeBytes, detected)
		}
	} else if mode == memoryModeHigh {
		limitMiB = memoryHighLimitMiB
	} else if mode == memoryModeMid {
		limitMiB = memoryMidLimitMiB
	} else {
		mode = memoryModeLow
		limitMiB = memoryLowLimitMiB
	}
	if cfg.MemoryLimitMiB > 0 {
		limitMiB = cfg.MemoryLimitMiB
	}
	if limitMiB < 0 {
		limitMiB = 0
	}
	return mode, limitMiB
}

// performanceLevelForMode 把内存档位映射为世界生成性能档位。
func performanceLevelForMode(mode string) world.PerformanceLevel {
	switch mode {
	case memoryModeHigh:
		return world.PerformanceHigh
	case memoryModeMid:
		return world.PerformanceMid
	default:
		return world.PerformanceLow
	}
}

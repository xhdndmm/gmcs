//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"runtime"
	"sync/atomic"
)

// PerformanceLevel 是运行时性能档位，由启动器在打开世界前根据可用内存选择：
//
//	PerformanceLow  目标 < 2 GiB 内存（低配/容器/单核）
//	PerformanceMid  目标 2–8 GiB 内存
//	PerformanceHigh 目标 > 8 GiB 内存
//
// 档位只调整 worker 数量、缓存容量与队列长度，不改变任何方块、协议或
// 游戏规则；三种档位生成的世界必须逐方块一致。
type PerformanceLevel int32

const (
	PerformanceLow PerformanceLevel = iota
	PerformanceMid
	PerformanceHigh
)

// performanceLevel 是当前档位。启动器在创建世界前设置；使用原子变量避免
// 测试与运行期读写竞态。已创建的世界保持自己的 worker/队列配置。
var performanceLevel atomic.Int32

// SetPerformanceLevel 设置生成并发档位。应在打开世界之前调用。
func SetPerformanceLevel(level PerformanceLevel) {
	performanceLevel.Store(int32(level))
}

// CurrentPerformanceLevel 返回当前性能档位。
func CurrentPerformanceLevel() PerformanceLevel {
	level := PerformanceLevel(performanceLevel.Load())
	if level < PerformanceLow || level > PerformanceHigh {
		return PerformanceMid
	}
	return level
}

// SetHighPerformanceMode 兼容旧接口：true 等价高性能档，false 等价低内存档。
func SetHighPerformanceMode(enabled bool) {
	if enabled {
		SetPerformanceLevel(PerformanceHigh)
		return
	}
	SetPerformanceLevel(PerformanceLow)
}

// HighPerformanceMode 报告当前是否为高性能档。
func HighPerformanceMode() bool {
	return CurrentPerformanceLevel() == PerformanceHigh
}

// generationTuning 是档位 + 逻辑 CPU 数推导出的生成并发参数。
type generationTuning struct {
	// PrefetchWorkers 是世界级异步预生成 worker 数。
	PrefetchWorkers int
	// PrefetchQueue 是预生成队列容量。
	PrefetchQueue int
	// GenerationConcurrency 是同时进行的完整区块生成数上限
	// （VanillaGenerator.genSem），通常与 PrefetchWorkers 相同。
	GenerationConcurrency int
}

// tuningForLevel 返回给定档位与逻辑 CPU 数的生成并发参数。
//
// 设计约束：
//   - 生成是 CPU 密集型任务，worker 数不能超过 CPU 数，否则与 Tick/GC 抢核；
//   - 2 核及以下（含 1c 极端环境）只保留 1 个 worker：可玩性优先于吞吐；
//   - 档位越高并发越高，但每个区块内部还有 3×3/5×5 并行，
//     因此 worker 上限按 CPU/2 控制，避免超订阅。
func tuningForLevel(level PerformanceLevel, procs int) generationTuning {
	if procs < 1 {
		procs = 1
	}
	tuning := generationTuning{PrefetchQueue: prefetchQueueLimit}
	switch level {
	case PerformanceHigh:
		tuning.PrefetchQueue = prefetchQueueLimit * 2
		tuning.PrefetchWorkers = min(procs/2, 8)
	case PerformanceMid:
		tuning.PrefetchQueue = prefetchQueueLimit
		tuning.PrefetchWorkers = min(procs/2, 4)
	default:
		tuning.PrefetchQueue = prefetchQueueLimit / 2
		tuning.PrefetchWorkers = min(procs/2, AsyncPrefetchWorkers)
	}
	if tuning.PrefetchQueue < 1 {
		tuning.PrefetchQueue = 1
	}
	if tuning.PrefetchWorkers < 1 {
		tuning.PrefetchWorkers = 1
	}
	if procs <= 2 {
		// 低核数：多个生成 worker 会与 Tick/GC 抢核，表现为周期性 tick 超时。
		tuning.PrefetchWorkers = 1
	}
	tuning.GenerationConcurrency = tuning.PrefetchWorkers
	return tuning
}

// prefetchWorkerCount 是兼容旧测试/调用方的纯函数包装。
func prefetchWorkerCount(highPerformance bool, procs int) int {
	if highPerformance {
		return tuningForLevel(PerformanceHigh, procs).PrefetchWorkers
	}
	return tuningForLevel(PerformanceLow, procs).PrefetchWorkers
}

// prefetchQueueCapacity 是兼容旧测试/调用方的纯函数包装。
func prefetchQueueCapacity(highPerformance bool) int {
	if highPerformance {
		return tuningForLevel(PerformanceHigh, runtime.GOMAXPROCS(0)).PrefetchQueue
	}
	return tuningForLevel(PerformanceLow, runtime.GOMAXPROCS(0)).PrefetchQueue
}

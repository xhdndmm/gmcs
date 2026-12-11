//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// PerformanceProfile 控制生成过程中的缓存容量与内部并行度。它不改变
// 密度、雕刻器、地物或结构算法，因此不同 profile 的方块结果必须一致；
// 只影响冷区块生成的吞吐与内存占用。
type PerformanceProfile struct {
	// BaseChunkCacheLimit 是 5×5 邻域基础地形紧凑快照的 LRU 上限。
	BaseChunkCacheLimit int
	// FeatureResultCacheLimit 是 3×3 地物写入结果缓存上限。
	FeatureResultCacheLimit int
	// PreparedChunkCacheLimit 是已完成中心地物、可直接复用的区块上限。
	PreparedChunkCacheLimit int
	// FeatureRegionWorkers 是单个区块执行 8 个邻域地物时的并行会话数。
	FeatureRegionWorkers int
	// BasePrefetchWorkers 是 5×5 基础地形预取的并行会话数。
	BasePrefetchWorkers int
}

// DefaultPerformanceProfile 返回低内存/常规模式的缓存与并行设置。
// 这些数值是既有生产路径的默认值，修改前必须重新跑冷区块基准。
func DefaultPerformanceProfile() PerformanceProfile {
	return PerformanceProfile{
		BaseChunkCacheLimit:     baseChunkCacheLimit,
		FeatureResultCacheLimit: 32,
		PreparedChunkCacheLimit: preparedCacheLimit,
		FeatureRegionWorkers:    3,
		BasePrefetchWorkers:     4,
	}
}

// HighPerformancePerformanceProfile 返回高性能内存模式使用的生成 profile。
// 更大的基础地形/地物缓存减少 3×3/5×5 邻域的重复计算，内部并行度提高
// 冷启动吞吐；仍复用同一套原版算法，输出必须与默认 profile 完全一致。
func HighPerformancePerformanceProfile() PerformanceProfile {
	return PerformanceProfile{
		BaseChunkCacheLimit:     512,
		FeatureResultCacheLimit: 96,
		PreparedChunkCacheLimit: 32,
		FeatureRegionWorkers:    3,
		BasePrefetchWorkers:     4,
	}
}

// ScaleForCPU 根据可用逻辑 CPU 缩放区块生成内部并行度。低核数机器上
// 3×3 邻域/5×5 预取继续使用多 worker 会与 Tick、GC 争抢 CPU，表现为
// 10 人 2 核场景的 tick 延迟升高；输出不依赖 worker 数，缩放不改变方块结果。
func (p PerformanceProfile) ScaleForCPU(procs int) PerformanceProfile {
	if procs <= 2 {
		p.FeatureRegionWorkers = 1
		p.BasePrefetchWorkers = 1
	} else if procs <= 4 {
		p.FeatureRegionWorkers = 2
		p.BasePrefetchWorkers = 2
	}
	return p
}

// normalize 把缺省或非法的 profile 字段补回默认值，避免外部调用方传入
// 零值时关闭缓存/并行。
func (p PerformanceProfile) normalize() PerformanceProfile {
	defaults := DefaultPerformanceProfile()
	if p.BaseChunkCacheLimit <= 0 {
		p.BaseChunkCacheLimit = defaults.BaseChunkCacheLimit
	}
	if p.FeatureResultCacheLimit <= 0 {
		p.FeatureResultCacheLimit = defaults.FeatureResultCacheLimit
	}
	if p.PreparedChunkCacheLimit <= 0 {
		p.PreparedChunkCacheLimit = defaults.PreparedChunkCacheLimit
	}
	if p.FeatureRegionWorkers <= 0 {
		p.FeatureRegionWorkers = defaults.FeatureRegionWorkers
	}
	if p.BasePrefetchWorkers <= 0 {
		p.BasePrefetchWorkers = defaults.BasePrefetchWorkers
	}
	return p
}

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
	// BiomeCacheLimit 是单个会话群系采样缓存的条目上限。群系结果跨区块
	// 可复用（只取决于 quart 坐标与种子），档位越高保留越多，减少 3×3
	// 邻域重复查询。
	BiomeCacheLimit int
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
		BiomeCacheLimit:         200000,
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
		BiomeCacheLimit:         200000,
	}
}

// PerformanceProfileForLevel 按运行时性能档位与逻辑 CPU 数返回生成 profile：
//
//	0 = 低内存（< 2 GiB）：小缓存，低并行
//	1 = 中档（2–8 GiB）：中等缓存
//	2 = 高性能（> 8 GiB）：大缓存 + 更高并行
//
// 档位只改变缓存容量与并行度，方块输出必须逐位一致。
func PerformanceProfileForLevel(level int, procs int) PerformanceProfile {
	var profile PerformanceProfile
	switch level {
	case 2:
		// 高性能档的外层 PrefetchWorkers 已高达 min(procs/2, 8)，
		// 内层并行度保持 2 避免 8×4=32 协程超订阅抢占主 Tick、GC 与登录网络协程；
		// 跨区块并行比单区块内扇出具有更好的局部性与更低同步开销。
		profile = PerformanceProfile{
			BaseChunkCacheLimit:     640,
			FeatureResultCacheLimit: 96,
			PreparedChunkCacheLimit: 40,
			FeatureRegionWorkers:    2,
			BasePrefetchWorkers:     2,
			BiomeCacheLimit:         400000,
		}
	case 1:
		profile = PerformanceProfile{
			BaseChunkCacheLimit:     320,
			FeatureResultCacheLimit: 48,
			PreparedChunkCacheLimit: 24,
			FeatureRegionWorkers:    2,
			BasePrefetchWorkers:     2,
			BiomeCacheLimit:         200000,
		}
	default:
		// 低内存档（含 1c/0.5 GiB 极端环境）：FeatureResultCacheLimit 至少需容纳
		// 单区块 R0->R1->R2 的 5×5=25 邻域，设为 32 避免每块抖动重算（额外内存 <4 MiB）。
		profile = PerformanceProfile{
			BaseChunkCacheLimit:     128,
			FeatureResultCacheLimit: 32,
			PreparedChunkCacheLimit: 8,
			FeatureRegionWorkers:    2,
			BasePrefetchWorkers:     2,
			BiomeCacheLimit:         32768,
		}
	}
	// 低核数（4 核及以下）时外层已有 1-2 个预生成 worker，内层降为 1 留出核心给 Tick/GC/网络。
	if procs <= 4 && level >= 1 {
		profile.FeatureRegionWorkers = 1
		profile.BasePrefetchWorkers = 1
	}
	return profile.ScaleForCPU(procs)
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
const (
	maxBaseChunkCacheLimit     = 4096
	maxFeatureResultCacheLimit = 1024
	maxPreparedChunkCacheLimit = 1024
	maxBiomeCacheLimit         = 2_000_000
)

func (p PerformanceProfile) normalize() PerformanceProfile {
	defaults := DefaultPerformanceProfile()
	if p.BaseChunkCacheLimit <= 0 {
		p.BaseChunkCacheLimit = defaults.BaseChunkCacheLimit
	} else if p.BaseChunkCacheLimit > maxBaseChunkCacheLimit {
		p.BaseChunkCacheLimit = maxBaseChunkCacheLimit
	}
	if p.FeatureResultCacheLimit <= 0 {
		p.FeatureResultCacheLimit = defaults.FeatureResultCacheLimit
	} else if p.FeatureResultCacheLimit > maxFeatureResultCacheLimit {
		p.FeatureResultCacheLimit = maxFeatureResultCacheLimit
	}
	if p.PreparedChunkCacheLimit <= 0 {
		p.PreparedChunkCacheLimit = defaults.PreparedChunkCacheLimit
	} else if p.PreparedChunkCacheLimit > maxPreparedChunkCacheLimit {
		p.PreparedChunkCacheLimit = maxPreparedChunkCacheLimit
	}
	if p.FeatureRegionWorkers <= 0 {
		p.FeatureRegionWorkers = defaults.FeatureRegionWorkers
	} else if p.FeatureRegionWorkers > maxRegionWorkers {
		p.FeatureRegionWorkers = maxRegionWorkers
	}
	if p.BasePrefetchWorkers <= 0 {
		p.BasePrefetchWorkers = defaults.BasePrefetchWorkers
	} else if p.BasePrefetchWorkers > maxRegionWorkers {
		p.BasePrefetchWorkers = maxRegionWorkers
	}
	if p.BiomeCacheLimit <= 0 {
		p.BiomeCacheLimit = defaults.BiomeCacheLimit
	} else if p.BiomeCacheLimit > maxBiomeCacheLimit {
		p.BiomeCacheLimit = maxBiomeCacheLimit
	}
	return p
}

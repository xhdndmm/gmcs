//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"sort"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

const headlessFXSeedMix uint64 = 0x517CC1B727220A95

// NewHeadless 创建一个面向离线仿真与强化学习环境的无头服务器实例：
// 禁用 50ms 实时墙钟 Tick 循环，并固定世界种子与确定性 RNG 状态。
// 调用方通过 Step(n) / StepUntil(...) 以无阻塞全速方式推进世界模拟。
func NewHeadless(cfg config.Config, seed uint64) (*Server, error) {
	if cfg.WorldSeed == 0 {
		cfg.WorldSeed = int64(seed)
	}
	cfg.AutosaveSeconds = 0
	srv, err := New(cfg)
	if err != nil {
		return nil, err
	}
	srv.tickInterval = 0
	srv.deterministicOrder = true
	srv.SetDeterministicSeed(seed)
	return srv, nil
}

// SetDeterministicSeed 重置服务器主玩法随机流（randState）与音效/天气随机流（fxRand），
// 使相同初始状态与操作序列下的模拟结果完全可复现。
func (s *Server) SetDeterministicSeed(seed uint64) {
	s.randState.Store(seed)
	s.fxRand.Store(seed ^ headlessFXSeedMix)
}

// Step 脱离 50ms 墙钟限制，同步、无阻塞地连续推进 n 个完整游戏刻，返回实际推进的刻数。
func (s *Server) Step(n int) int {
	if n <= 0 {
		return 0
	}
	for i := 0; i < n; i++ {
		s.tick()
	}
	return n
}

// StepUntil 最多推进 maxTicks 个游戏刻，每次推进后检查 stop 回调，返回 true 时提前停止。
// 返回实际推进的游戏刻数。
func (s *Server) StepUntil(maxTicks int, stop func() bool) int {
	if maxTicks <= 0 {
		return 0
	}
	for i := 0; i < maxTicks; i++ {
		s.tick()
		if stop != nil && stop() {
			return i + 1
		}
	}
	return maxTicks
}

// GameTick 返回当前已推进的累计游戏刻数。
func (s *Server) GameTick() int64 {
	return s.gameTicks.Load()
}

// WorldAge 返回当前世界年龄（tick）。
func (s *Server) WorldAge() int64 {
	return s.worldAge.Load()
}

const (
	r2003FNVOffset64 uint64 = 14695981039346656037
	r2003FNVPrime64  uint64 = 1099511628211
)

func r2003FNVWriteU64(h uint64, v uint64) uint64 {
	h ^= v & 0xff
	h *= r2003FNVPrime64
	h ^= (v >> 8) & 0xff
	h *= r2003FNVPrime64
	h ^= (v >> 16) & 0xff
	h *= r2003FNVPrime64
	h ^= (v >> 24) & 0xff
	h *= r2003FNVPrime64
	h ^= (v >> 32) & 0xff
	h *= r2003FNVPrime64
	h ^= (v >> 40) & 0xff
	h *= r2003FNVPrime64
	h ^= (v >> 48) & 0xff
	h *= r2003FNVPrime64
	h ^= (v >> 56) & 0xff
	h *= r2003FNVPrime64
	return h
}

// DeterministicStateHash 计算当前核心仿真状态的确定性 FNV-1a 64 位摘要
// （包含游戏刻、世界年龄、随机流状态与全部生物的位置/血量），用于验证多实例可复现性。
func (s *Server) DeterministicStateHash() uint64 {
	h := r2003FNVOffset64
	h = r2003FNVWriteU64(h, uint64(s.gameTicks.Load()))
	h = r2003FNVWriteU64(h, uint64(s.worldAge.Load()))
	h = r2003FNVWriteU64(h, s.randState.Load())
	h = r2003FNVWriteU64(h, s.fxRand.Load())

	s.entityMu.Lock()
	var ids []int32
	if len(s.mobs) > 0 {
		ids = make([]int32, 0, len(s.mobs))
		for id := range s.mobs {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	h = r2003FNVWriteU64(h, uint64(len(ids)))
	for _, id := range ids {
		m := s.mobs[id]
		h = r2003FNVWriteU64(h, uint64(id))
		h = r2003FNVWriteU64(h, math.Float64bits(m.X))
		h = r2003FNVWriteU64(h, math.Float64bits(m.Y))
		h = r2003FNVWriteU64(h, math.Float64bits(m.Z))
		h = r2003FNVWriteU64(h, uint64(math.Float32bits(m.Health)))
	}
	h = r2003FNVWriteU64(h, uint64(len(s.items)))
	s.entityMu.Unlock()

	return h
}

// MemorySnapshot 保存服务器某一时刻的完整内存级仿真状态（零磁盘 I/O），
// 用于 RL Episode 结束后的毫秒级确定性回滚。
type MemorySnapshot struct {
	GameTicks            int64
	WorldAge             int64
	RandState            uint64
	FXRand               uint64
	EntityIDs            int32
	Weather              weatherState
	MobSpawnTicks        [mobCategoryCount]int
	MobVanillaSpawnTicks [vanillaMobCategoryTotal]int
	WanderingTrader      wanderingTraderSpawner
	Worlds               map[world.Dimension]*world.WorldMemorySnapshot
	Mobs                 map[int32]mob
	Items                map[int32]itemEntity
	Crops                map[containerKey]struct{}
	Farmlands            map[containerKey]struct{}
	CopperBlocks         map[containerKey]struct{}
	GrassSections        map[farmSection]struct{}
	RandomTickSections   map[farmSection]*world.Chunk
}

func cloneContainerKeySet(src map[containerKey]struct{}) map[containerKey]struct{} {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[containerKey]struct{}, len(src))
	for k := range src {
		dst[k] = struct{}{}
	}
	return dst
}

func restoreMap[K comparable, V any](dst, src map[K]V) map[K]V {
	if len(src) == 0 {
		if len(dst) > 0 {
			clear(dst)
		}
		return dst
	}
	if dst == nil {
		dst = make(map[K]V, len(src))
	} else if len(dst) > 0 {
		clear(dst)
	}
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// SaveSnapshot 捕获当前服务器所有维度已加载区块、实体、天气、随机流与刻计数的内存快照。
func (s *Server) SaveSnapshot() *MemorySnapshot {
	snap := &MemorySnapshot{
		GameTicks:       s.gameTicks.Load(),
		WorldAge:        s.worldAge.Load(),
		RandState:       s.randState.Load(),
		FXRand:          s.fxRand.Load(),
		EntityIDs:       s.entityIDs.Load(),
		WanderingTrader: s.wanderingTrader,
	}

	s.weatherMu.Lock()
	snap.Weather = s.weather
	s.weatherMu.Unlock()

	s.worldMu.RLock()
	snap.Worlds = make(map[world.Dimension]*world.WorldMemorySnapshot, len(s.worlds))
	for dim, w := range s.worlds {
		if w != nil {
			snap.Worlds[dim] = w.CaptureMemorySnapshot()
		}
	}
	s.worldMu.RUnlock()

	s.entityMu.Lock()
	snap.MobSpawnTicks = s.mobSpawnTicks
	snap.MobVanillaSpawnTicks = s.mobVanillaSpawnTicks
	if len(s.mobs) > 0 {
		snap.Mobs = make(map[int32]mob, len(s.mobs))
		for id, m := range s.mobs {
			if m != nil {
				snap.Mobs[id] = *m
			}
		}
	}
	if len(s.items) > 0 {
		snap.Items = make(map[int32]itemEntity, len(s.items))
		for id, it := range s.items {
			if it != nil {
				snap.Items[id] = *it
			}
		}
	}
	s.entityMu.Unlock()

	s.farmMu.RLock()
	snap.Crops = cloneContainerKeySet(s.crops)
	snap.Farmlands = cloneContainerKeySet(s.farmlands)
	snap.CopperBlocks = cloneContainerKeySet(s.copperBlocks)
	if len(s.grassSections) > 0 {
		snap.GrassSections = make(map[farmSection]struct{}, len(s.grassSections))
		for k := range s.grassSections {
			snap.GrassSections[k] = struct{}{}
		}
	}
	if len(s.randomTickSections) > 0 {
		snap.RandomTickSections = make(map[farmSection]*world.Chunk, len(s.randomTickSections))
		for k, c := range s.randomTickSections {
			snap.RandomTickSections[k] = c
		}
	}
	s.farmMu.RUnlock()

	return snap
}

// RestoreSnapshot 将服务器内存状态毫秒级回滚至指定 MemorySnapshot（无磁盘 I/O）。
// 返回被恢复的已改动区块总数。
func (s *Server) RestoreSnapshot(snap *MemorySnapshot) (int, error) {
	if snap == nil {
		return 0, fmt.Errorf("内存快照不能为空")
	}

	totalRestored := 0
	s.worldMu.RLock()
	for dim, wSnap := range snap.Worlds {
		if w := s.worlds[dim]; w != nil {
			n, err := w.RestoreMemorySnapshot(wSnap)
			if err != nil {
				s.worldMu.RUnlock()
				return totalRestored, err
			}
			totalRestored += n
		}
	}
	s.worldMu.RUnlock()

	s.weatherMu.Lock()
	s.weather = snap.Weather
	s.weatherMu.Unlock()

	s.entityMu.Lock()
	s.mobSpawnTicks = snap.MobSpawnTicks
	s.mobVanillaSpawnTicks = snap.MobVanillaSpawnTicks
	if len(s.mobs) > 0 {
		clear(s.mobs)
	}
	for id, m := range snap.Mobs {
		mc := m
		s.mobs[id] = &mc
	}
	if len(s.items) > 0 {
		clear(s.items)
	}
	for id, it := range snap.Items {
		ic := it
		s.items[id] = &ic
	}
	s.entityMu.Unlock()

	s.farmMu.Lock()
	s.crops = restoreMap(s.crops, snap.Crops)
	s.farmlands = restoreMap(s.farmlands, snap.Farmlands)
	s.copperBlocks = restoreMap(s.copperBlocks, snap.CopperBlocks)
	s.grassSections = restoreMap(s.grassSections, snap.GrassSections)
	s.randomTickSections = restoreMap(s.randomTickSections, snap.RandomTickSections)
	s.farmMu.Unlock()

	s.wanderingTrader = snap.WanderingTrader
	s.gameTicks.Store(snap.GameTicks)
	s.worldAge.Store(snap.WorldAge)
	s.randState.Store(snap.RandState)
	s.fxRand.Store(snap.FXRand)
	s.entityIDs.Store(snap.EntityIDs)

	return totalRestored, nil
}

// WorldByDimension 返回指定维度的世界句柄（供 pkg/gmcs SDK 使用）。
func (s *Server) WorldByDimension(dim world.Dimension) *world.World {
	return s.worldFor(dim)
}

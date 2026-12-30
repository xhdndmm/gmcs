//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"hash/fnv"
	"math"
	"sort"

	"gmcs/internal/config"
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

// DeterministicStateHash 计算当前核心仿真状态的确定性 FNV-1a 64 位摘要
// （包含游戏刻、世界年龄、随机流状态与全部生物的位置/血量），用于验证多实例可复现性。
func (s *Server) DeterministicStateHash() uint64 {
	h := fnv.New64a()
	var buf [8]byte
	writeU64 := func(v uint64) {
		buf[0] = byte(v)
		buf[1] = byte(v >> 8)
		buf[2] = byte(v >> 16)
		buf[3] = byte(v >> 24)
		buf[4] = byte(v >> 32)
		buf[5] = byte(v >> 40)
		buf[6] = byte(v >> 48)
		buf[7] = byte(v >> 56)
		_, _ = h.Write(buf[:])
	}

	writeU64(uint64(s.gameTicks.Load()))
	writeU64(uint64(s.worldAge.Load()))
	writeU64(s.randState.Load())
	writeU64(s.fxRand.Load())

	s.entityMu.Lock()
	ids := make([]int32, 0, len(s.mobs))
	for id := range s.mobs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	writeU64(uint64(len(ids)))
	for _, id := range ids {
		m := s.mobs[id]
		writeU64(uint64(id))
		writeU64(math.Float64bits(m.X))
		writeU64(math.Float64bits(m.Y))
		writeU64(math.Float64bits(m.Z))
		writeU64(uint64(math.Float32bits(m.Health)))
	}
	writeU64(uint64(len(s.items)))
	s.entityMu.Unlock()

	return h.Sum64()
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// r1006DifficultyPackets 预编码原版全部 8 种 Change Difficulty 包（4 难度 × 2 锁定状态）。
var r1006DifficultyPackets [4][2][]byte

func init() {
	for d := uint8(0); d < 4; d++ {
		r1006DifficultyPackets[d][0] = protocol.EncodeChangeDifficulty(d, false)
		r1006DifficultyPackets[d][1] = protocol.EncodeChangeDifficulty(d, true)
	}
}

func r1006DifficultyPacket(difficulty uint8, locked bool) []byte {
	if difficulty < 4 {
		if locked {
			return r1006DifficultyPackets[difficulty][1]
		}
		return r1006DifficultyPackets[difficulty][0]
	}
	return protocol.EncodeChangeDifficulty(difficulty, locked)
}

// difficultyID 返回当前世界难度（原版 Difficulty 序号：0–3）。
func (s *Server) difficultyID() uint8 {
	if s == nil {
		return 0
	}
	d := uint8(s.difficulty.Load())
	if d > uint8(config.DifficultyHard) {
		return 0
	}
	return d
}

// difficultyLocked 返回客户端是否不能修改难度。
func (s *Server) difficultyLocked() bool {
	if s == nil {
		return false
	}
	return s.difficultyLockFlag.Load()
}

// difficultyPacket 构造 Change Difficulty 包。
func (s *Server) difficultyPacket() []byte {
	if s == nil {
		return nil
	}
	return r1006DifficultyPacket(s.difficultyID(), s.difficultyLocked())
}

// setDifficulty 同时更新服务器难度与锁定标志并返回 Change Difficulty 包。
// 测试等需要一次写入两项状态的调用方使用该入口；Play 阶段的两个 serverbound
// 包分别使用 trySetWorldDifficulty / setDifficultyLockFlag，避免改动另一项状态。
func (s *Server) setDifficulty(difficulty config.Difficulty, locked bool) []byte {
	if s == nil || uint8(difficulty) > uint8(config.DifficultyHard) {
		return nil
	}
	s.difficultyMu.Lock()
	s.difficulty.Store(uint32(difficulty))
	s.difficultyLockFlag.Store(locked)
	pkt := r1006DifficultyPacket(uint8(difficulty), locked)
	s.difficultyMu.Unlock()
	return pkt
}

// trySetWorldDifficulty 在难度未锁定时更新世界难度并返回 Change Difficulty
// 包，锁定标志保持不变（原版 MinecraftServer.setDifficulty(difficulty,
// false) 的锁定判断）。锁定检查与写入在同一临界区完成，避免同一 tick 内
// 其他玩家的 Lock Difficulty 被本次写入覆盖。
func (s *Server) trySetWorldDifficulty(difficulty config.Difficulty) ([]byte, bool) {
	if s == nil || uint8(difficulty) > uint8(config.DifficultyHard) {
		return nil, false
	}
	s.difficultyMu.Lock()
	if s.difficultyLockFlag.Load() {
		s.difficultyMu.Unlock()
		return nil, false
	}
	s.difficulty.Store(uint32(difficulty))
	pkt := r1006DifficultyPacket(uint8(difficulty), false)
	s.difficultyMu.Unlock()
	return pkt, true
}

// setDifficultyLockFlag 只更新难度锁定标志并返回 Change Difficulty 包
// （原版 MinecraftServer.setDifficultyLocked）。
func (s *Server) setDifficultyLockFlag(locked bool) []byte {
	if s == nil {
		return nil
	}
	s.difficultyMu.Lock()
	s.difficultyLockFlag.Store(locked)
	difficulty := uint8(s.difficulty.Load())
	pkt := r1006DifficultyPacket(difficulty, locked)
	s.difficultyMu.Unlock()
	return pkt
}

// peaceful 报告当前是否为和平难度。
func (s *Server) peaceful() bool {
	return s != nil && s.difficultyID() == uint8(config.DifficultyPeaceful)
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// difficultyID 返回当前世界难度（原版 Difficulty 序号：0–3）。
func (s *Server) difficultyID() uint8 {
	return uint8(s.difficulty.Load())
}

// difficultyLocked 返回客户端是否不能修改难度。
func (s *Server) difficultyLocked() bool {
	return s.difficultyLockFlag.Load()
}

// difficultyPacket 构造 Change Difficulty 包。
func (s *Server) difficultyPacket() []byte {
	return protocol.EncodeChangeDifficulty(s.difficultyID(), s.difficultyLocked())
}

// setDifficulty 同时更新服务器难度与锁定标志并返回 Change Difficulty 包。
// 测试等需要一次写入两项状态的调用方使用该入口；Play 阶段的两个 serverbound
// 包分别使用 trySetWorldDifficulty / setDifficultyLockFlag，避免改动另一项状态。
func (s *Server) setDifficulty(difficulty config.Difficulty, locked bool) []byte {
	s.difficultyMu.Lock()
	defer s.difficultyMu.Unlock()
	s.difficulty.Store(uint32(difficulty))
	s.difficultyLockFlag.Store(locked)
	return s.difficultyPacket()
}

// trySetWorldDifficulty 在难度未锁定时更新世界难度并返回 Change Difficulty
// 包，锁定标志保持不变（原版 MinecraftServer.setDifficulty(difficulty,
// false) 的锁定判断）。锁定检查与写入在同一临界区完成，避免同一 tick 内
// 其他玩家的 Lock Difficulty 被本次写入覆盖。
func (s *Server) trySetWorldDifficulty(difficulty config.Difficulty) ([]byte, bool) {
	s.difficultyMu.Lock()
	defer s.difficultyMu.Unlock()
	if s.difficultyLockFlag.Load() {
		return nil, false
	}
	s.difficulty.Store(uint32(difficulty))
	return s.difficultyPacket(), true
}

// setDifficultyLockFlag 只更新难度锁定标志并返回 Change Difficulty 包
// （原版 MinecraftServer.setDifficultyLocked）。
func (s *Server) setDifficultyLockFlag(locked bool) []byte {
	s.difficultyMu.Lock()
	defer s.difficultyMu.Unlock()
	s.difficultyLockFlag.Store(locked)
	return s.difficultyPacket()
}

// peaceful 报告当前是否为和平难度。
func (s *Server) peaceful() bool {
	return s.difficultyID() == uint8(config.DifficultyPeaceful)
}

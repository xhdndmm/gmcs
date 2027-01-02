//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// handleDifficultyCommand 实现 /difficulty [peaceful|easy|normal|hard]。
// 难度是服务器运行时状态，切换后广播 Change Difficulty，并写入 level.json。
func (s *Server) handleDifficultyCommand(player *session, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [2]string
	fields := r2007FieldsASCII(argument, fieldBuf[:])
	if len(fields) > 1 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/difficulty [peaceful|easy|normal|hard]"))
		return
	}
	if len(fields) == 0 {
		current, ok := config.DifficultyName(config.Difficulty(s.difficultyID()))
		if !ok {
			current = "easy"
		}
		player.tryWrite(protocol.EncodeSystemChat("当前难度：" + current))
		return
	}
	if len(fields[0]) > 32 || hasControlChar(fields[0]) {
		player.tryWrite(protocol.EncodeSystemChat("未知难度"))
		return
	}
	name := r2007LowerASCII(fields[0])
	difficulty, ok := config.DifficultyID(name)
	if !ok || difficulty < config.DifficultyPeaceful || difficulty > config.DifficultyHard {
		player.tryWrite(protocol.EncodeSystemChat("未知难度：" + fields[0]))
		return
	}
	if config.Difficulty(s.difficultyID()) == difficulty {
		player.tryWrite(protocol.EncodeSystemChat("难度已经是 " + name))
		return
	}
	s.difficulty.Store(uint32(difficulty))
	packet := s.difficultyPacket()
	for _, target := range s.playerSnapshot() {
		if target != nil && target.isJoined() {
			target.tryWrite(packet)
		}
	}
	if err := s.saveLevelState(); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("难度已切换，但保存失败：" + err.Error()))
		return
	}
	player.tryWrite(protocol.EncodeSystemChat("难度已设置为 " + name))
}

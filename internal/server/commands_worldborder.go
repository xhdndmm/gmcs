//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// handleWorldBorderCommand 实现 /worldborder get|set|add|center。
// 边界立即切换，广播 Initialize World Border 并写入 level.json。
func (s *Server) handleWorldBorderCommand(player *session, argument string) {
	fields := strings.Fields(strings.ToLower(argument))
	centerX, centerZ, half := s.worldBorderSnapshot()
	if len(fields) == 0 || fields[0] == "get" {
		if half <= 0 {
			player.tryWrite(protocol.EncodeSystemChat("世界边界未启用"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"世界边界：中心 (%.2f, %.2f)，尺寸 %.2f", centerX, centerZ, half*2)))
		return
	}
	switch fields[0] {
	case "set", "add":
		if len(fields) < 2 || len(fields) > 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder set|add <尺寸> [秒]"))
			return
		}
		value, err := strconv.ParseFloat(fields[1], 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			player.tryWrite(protocol.EncodeSystemChat("尺寸无效。"))
			return
		}
		size := value
		if fields[0] == "add" {
			size = half*2 + value
		}
		if size < 1 {
			size = 1
		}
		if size > 6.0e7 {
			size = 6.0e7
		}
		ticks := 0
		if len(fields) == 3 {
			seconds, err := strconv.ParseFloat(fields[2], 64)
			if err != nil || seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
				player.tryWrite(protocol.EncodeSystemChat("时间无效。"))
				return
			}
			ticks = int(math.Ceil(seconds * 20))
		}
		packet := s.setWorldBorderTimed(centerX, centerZ, size, ticks)
		s.broadcastWorldBorderPacket(player, packet)
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("世界边界尺寸已设置为 %.2f", size)))
	case "damage":
		if len(fields) != 3 || (fields[1] != "amount" && fields[1] != "buffer") {
			player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder damage amount|buffer <值>"))
			return
		}
		value, err := strconv.ParseFloat(fields[2], 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			player.tryWrite(protocol.EncodeSystemChat("数值无效。"))
			return
		}
		amount, buffer := s.worldBorderDamageConfig()
		if fields[1] == "amount" {
			amount = value
		} else {
			buffer = value
		}
		s.borderMu.Lock()
		warnBlocks, warnTime := s.borderWarningBlocks, s.borderWarningTime
		s.borderMu.Unlock()
		s.setWorldBorderSettings(amount, buffer, warnBlocks, warnTime)
		s.broadcastWorldBorder(player, centerX, centerZ, half*2)
		player.tryWrite(protocol.EncodeSystemChat("世界边界伤害参数已更新"))
	case "warning":
		if len(fields) != 3 || (fields[1] != "distance" && fields[1] != "time") {
			player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder warning distance|time <值>"))
			return
		}
		value, err := strconv.ParseInt(fields[2], 10, 32)
		if err != nil || value < 0 {
			player.tryWrite(protocol.EncodeSystemChat("数值无效。"))
			return
		}
		amount, buffer := s.worldBorderDamageConfig()
		s.borderMu.Lock()
		warnBlocks, warnTime := s.borderWarningBlocks, s.borderWarningTime
		if fields[1] == "distance" {
			warnBlocks = int32(value)
		} else {
			warnTime = int32(value)
		}
		s.borderMu.Unlock()
		s.setWorldBorderSettings(amount, buffer, warnBlocks, warnTime)
		s.broadcastWorldBorder(player, centerX, centerZ, half*2)
		player.tryWrite(protocol.EncodeSystemChat("世界边界警告参数已更新"))
	case "center":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder center <x> <z>"))
			return
		}
		x, errX := strconv.ParseFloat(fields[1], 64)
		z, errZ := strconv.ParseFloat(fields[2], 64)
		if errX != nil || errZ != nil || !finitePose(x, 0, z, 0, 0) {
			player.tryWrite(protocol.EncodeSystemChat("中心坐标无效。"))
			return
		}
		s.broadcastWorldBorder(player, x, z, half*2)
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("世界边界中心已设置为 (%.2f, %.2f)", x, z)))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder get|set|add|center|damage|warning"))
	}
}

// broadcastWorldBorder 立即更新边界状态、广播客户端包并持久化。
func (s *Server) broadcastWorldBorder(player *session, centerX, centerZ, size float64) {
	s.broadcastWorldBorderPacket(player, s.setWorldBorder(centerX, centerZ, size))
}

// broadcastWorldBorderPacket 广播已构造的边界包并持久化当前状态。
func (s *Server) broadcastWorldBorderPacket(player *session, packet []byte) {
	for _, target := range s.playerSnapshot() {
		if target != nil && target.isJoined() {
			target.tryWrite(packet)
		}
	}
	if err := s.saveLevelState(); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("边界已切换，但保存失败：" + err.Error()))
	}
}

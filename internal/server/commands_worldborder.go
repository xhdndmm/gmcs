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

// handleWorldBorderCommand 实现 /worldborder get|set|add|center|damage|warning。
// 尺寸变化广播 Initialize World Border 并写入 level.json；只修改中心或伤害/
// 警告参数时保留正在进行的收缩/扩展动画。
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
			if err != nil || seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
				player.tryWrite(protocol.EncodeSystemChat("时间无效。"))
				return
			}
			// 0 秒与原版一致表示立即切换；超大时长夹到协议上限，避免
			// float64→int 溢出成负数而误触发立即切换。
			if ticksFloat := math.Ceil(seconds * 20); ticksFloat > float64(math.MaxInt32) {
				ticks = math.MaxInt32
			} else {
				ticks = int(ticksFloat)
			}
		}
		packet := s.setWorldBorderTimedLerp(centerX, centerZ, size, ticks)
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
		warnBlocks, warnTime := s.worldBorderWarningConfig()
		s.setWorldBorderSettings(amount, buffer, warnBlocks, warnTime)
		s.broadcastWorldBorderState(player)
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
		warnBlocks, warnTime := s.worldBorderWarningConfig()
		if fields[1] == "distance" {
			warnBlocks = int32(value)
		} else {
			warnTime = int32(value)
		}
		s.setWorldBorderSettings(amount, buffer, warnBlocks, warnTime)
		var packet []byte
		if fields[1] == "distance" {
			packet = s.worldBorderWarningDistancePacket()
		} else {
			packet = s.worldBorderWarningDelayPacket()
		}
		s.broadcastWorldBorderPacket(player, packet)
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
		packet := s.setWorldBorderCenter(x, z)
		s.broadcastWorldBorderPacket(player, packet)
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("世界边界中心已设置为 (%.2f, %.2f)", x, z)))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder get|set|add|center|damage|warning"))
	}
}

// broadcastWorldBorderState 用当前权威状态广播边界包并持久化。
// 正在进行的收缩/扩展由 worldBorderStatePacket 保留剩余动画时长。
func (s *Server) broadcastWorldBorderState(player *session) {
	s.broadcastWorldBorderPacket(player, s.worldBorderStatePacket())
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

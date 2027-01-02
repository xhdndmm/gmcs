//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"

	"gmcs/internal/protocol"
)

const (
	maxWorldBorderCenterCoord = 29999984.0
	maxWorldBorderDamageAmt   = 1e6
	maxWorldBorderBuffer      = 1e7
)

// handleWorldBorderCommand 实现 /worldborder get|set|add|center|damage|warning。
// 尺寸变化广播 Initialize World Border 并写入 level.json；只修改中心或伤害/
// 警告参数时保留正在进行的收缩/扩展动画。
func (s *Server) handleWorldBorderCommand(player *session, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [6]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
	centerX, centerZ, half := s.worldBorderSnapshot()
	if len(fields) == 0 {
		if half <= 0 {
			player.tryWrite(protocol.EncodeSystemChat("世界边界未启用"))
			return
		}
		var buf [128]byte
		b := append(buf[:0], "世界边界：中心 ("...)
		b = strconv.AppendFloat(b, centerX, 'f', 2, 64)
		b = append(b, ", "...)
		b = strconv.AppendFloat(b, centerZ, 'f', 2, 64)
		b = append(b, ")，尺寸 "...)
		b = strconv.AppendFloat(b, half*2, 'f', 2, 64)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	action := r1810ToLowerASCII(fields[0])
	if action == "get" {
		if half <= 0 {
			player.tryWrite(protocol.EncodeSystemChat("世界边界未启用"))
			return
		}
		var buf [128]byte
		b := append(buf[:0], "世界边界：中心 ("...)
		b = strconv.AppendFloat(b, centerX, 'f', 2, 64)
		b = append(b, ", "...)
		b = strconv.AppendFloat(b, centerZ, 'f', 2, 64)
		b = append(b, ")，尺寸 "...)
		b = strconv.AppendFloat(b, half*2, 'f', 2, 64)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	switch action {
	case "set", "add":
		if len(fields) < 2 || len(fields) > 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder set|add <尺寸> [时间]"))
			return
		}
		value, err := strconv.ParseFloat(fields[1], 64)
		if err != nil || !isFiniteFloat64(value) {
			player.tryWrite(protocol.EncodeSystemChat("尺寸无效。"))
			return
		}
		size := value
		if action == "add" {
			size = half*2 + value
		}
		if !isFiniteFloat64(size) {
			player.tryWrite(protocol.EncodeSystemChat("尺寸无效。"))
			return
		}
		if size < 1 {
			size = 1
		}
		if size > 6.0e7 {
			size = 6.0e7
		}
		ticks := 0
		if len(fields) == 3 {
			parsedTicks, ok := parseWorldBorderTimeTicks(fields[2])
			if !ok {
				player.tryWrite(protocol.EncodeSystemChat("时间无效。"))
				return
			}
			ticks = parsedTicks
		}
		packet := s.setWorldBorderTimedLerp(centerX, centerZ, size, ticks)
		s.broadcastWorldBorderPacket(player, packet)
		var buf [96]byte
		b := append(buf[:0], "世界边界尺寸已设置为 "...)
		b = strconv.AppendFloat(b, size, 'f', 2, 64)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	case "damage":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder damage amount|buffer <值>"))
			return
		}
		sub := r1810ToLowerASCII(fields[1])
		if sub != "amount" && sub != "buffer" {
			player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder damage amount|buffer <值>"))
			return
		}
		value, err := strconv.ParseFloat(fields[2], 64)
		if err != nil || value < 0 || !isFiniteFloat64(value) {
			player.tryWrite(protocol.EncodeSystemChat("数值无效。"))
			return
		}
		amount, buffer := s.worldBorderDamageConfig()
		if sub == "amount" {
			if value > maxWorldBorderDamageAmt {
				player.tryWrite(protocol.EncodeSystemChat("数值超出上限。"))
				return
			}
			amount = value
		} else {
			if value > maxWorldBorderBuffer {
				player.tryWrite(protocol.EncodeSystemChat("数值超出上限。"))
				return
			}
			buffer = value
		}
		warnBlocks, warnTime := s.worldBorderWarningConfig()
		s.setWorldBorderSettings(amount, buffer, warnBlocks, warnTime)
		s.broadcastWorldBorderState(player)
		player.tryWrite(protocol.EncodeSystemChat("世界边界伤害参数已更新"))
	case "warning":
		if len(fields) != 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder warning distance|time <值>"))
			return
		}
		sub := r1810ToLowerASCII(fields[1])
		if sub != "distance" && sub != "time" {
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
		if sub == "distance" {
			warnBlocks = int32(value)
		} else {
			warnTime = int32(value)
		}
		s.setWorldBorderSettings(amount, buffer, warnBlocks, warnTime)
		var packet []byte
		if sub == "distance" {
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
		if errX != nil || errZ != nil || !finitePose(x, 0, z, 0, 0) ||
			math.Abs(x) > maxWorldBorderCenterCoord || math.Abs(z) > maxWorldBorderCenterCoord {
			player.tryWrite(protocol.EncodeSystemChat("中心坐标无效。"))
			return
		}
		packet := s.setWorldBorderCenter(x, z)
		s.broadcastWorldBorderPacket(player, packet)
		var buf [128]byte
		b := append(buf[:0], "世界边界中心已设置为 ("...)
		b = strconv.AppendFloat(b, x, 'f', 2, 64)
		b = append(b, ", "...)
		b = strconv.AppendFloat(b, z, 'f', 2, 64)
		b = append(b, ')')
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/worldborder get|set|add|center|damage|warning"))
	}
}

// broadcastWorldBorderState 用当前权威状态广播边界包并持久化。
// 正在进行的收缩/扩展由 worldBorderStatePacket 保留剩余动画时长。
func (s *Server) broadcastWorldBorderState(player *session) {
	if s == nil {
		return
	}
	s.broadcastWorldBorderPacket(player, s.worldBorderStatePacket())
}

// broadcastWorldBorderPacket 广播已构造的边界包并持久化当前状态。
func (s *Server) broadcastWorldBorderPacket(player *session, packet []byte) {
	if s == nil {
		return
	}
	for _, target := range s.playerSnapshot() {
		if target != nil && target.isJoined() {
			target.tryWrite(packet)
		}
	}
	if err := s.saveLevelState(); err != nil && player != nil {
		player.tryWrite(protocol.EncodeSystemChat("边界已切换，但保存失败：" + err.Error()))
	}
}

// parseWorldBorderTimeTicks 按 1.21.11 原版 TimeArgument 语义解析 /worldborder
// set|add 的时长参数：默认单位为 tick（可带 t 后缀），支持 s（20 tick）与
// d（24000 tick）后缀。0 表示立即切换；负数/NaN/Inf/未知后缀拒绝；超大时长
// 夹取到 math.MaxInt32。
func parseWorldBorderTimeTicks(raw string) (int, bool) {
	if raw == "" {
		return 0, false
	}
	multiplier := 1.0
	numStr := raw
	switch raw[len(raw)-1] {
	case 't', 'T':
		multiplier = 1.0
		numStr = raw[:len(raw)-1]
	case 's', 'S':
		multiplier = 20.0
		numStr = raw[:len(raw)-1]
	case 'd', 'D':
		multiplier = 24000.0
		numStr = raw[:len(raw)-1]
	}
	if numStr == "" {
		return 0, false
	}
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil || val < 0 || !isFiniteFloat64(val) {
		return 0, false
	}
	ticksFloat := math.Round(val * multiplier)
	if math.IsNaN(ticksFloat) || ticksFloat < 0 {
		return 0, false
	}
	if math.IsInf(ticksFloat, 1) || ticksFloat >= float64(math.MaxInt32) {
		return math.MaxInt32, true
	}
	return int(ticksFloat), true
}

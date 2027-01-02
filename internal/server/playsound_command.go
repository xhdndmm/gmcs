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
	"gmcs/internal/registry"
)

// handlePlaySoundCommand 实现原版 1.21.11 /playsound 参数顺序：
//
//	/playsound <sound> [<source>] <targets> [<x> <y> <z>] [<volume>] [<pitch>] [<min_volume>]
//
// 兼容旧版 gmcs 的 /playsound <sound> [targets] [volume] [pitch]：省略
// targets 时以执行者为目标。source 使用 SoundSource 名称（master/music/...），
// 坐标支持 ~/^。1.21.11 的 Sound Effect 协议包本身不含 min_volume 字段，
// 原版 PlaySoundCommand 在服务端按听觉半径 max(1, volume)*16 判定：
// 超出半径且 min_volume <= 0 时跳过；min_volume > 0 时在玩家朝向声源 2 格处
// 以 min_volume 音量播放。
const (
	maxSoundIdentifierLen = 128
	maxPlaySoundVolume    = 1000.0
	maxPlaySoundPitch     = 2.0
)

func (s *Server) handlePlaySoundCommand(executor *session, source commandSource, argument string) {
	if s == nil || executor == nil {
		return
	}
	var fieldBuf [10]string
	fields := r1910Fields(argument, fieldBuf[:])
	if len(fields) == 0 {
		executor.tryWrite(protocol.EncodeSystemChat("用法：/playsound <声音> [source] [目标] [x y z] [音量] [音高] [最小音量]"))
		return
	}
	soundName := r1910TrimSpace(fields[0])
	if strings.IndexByte(soundName, ':') < 0 {
		soundName = "minecraft:" + soundName
	}
	if len(soundName) > maxSoundIdentifierLen || !protocol.ValidIdentifier(soundName) {
		executor.tryWrite(protocol.EncodeSystemChat("无效声音标识"))
		return
	}
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", soundName)
	if !ok {
		executor.tryWrite(protocol.EncodeSystemChat("未知声音：" + soundName))
		return
	}

	index := 1
	category := int32(protocol.SoundCategoryMaster)
	if index < len(fields) {
		if value, ok := soundSourceByName[r1910LowerASCII(fields[index])]; ok {
			category = value
			index++
		}
	}

	var singleTarget [1]*session
	var targets []*session
	if index < len(fields) && !isNumericArgument(fields[index]) && !isCoordinateArgument(fields[index]) {
		resolved, err := s.resolveCommandTargetsFrom(executor, source, fields[index])
		if err != nil {
			executor.tryWrite(protocol.EncodeSystemChat("目标无效：" + err.Error()))
			return
		}
		if len(resolved) == 0 {
			executor.tryWrite(protocol.EncodeSystemChat("没有匹配的玩家"))
			return
		}
		targets = resolved
		index++
	} else {
		singleTarget[0] = executor
		targets = singleTarget[:]
	}

	var posBuf [3]float64
	hasPos := false
	if len(fields)-index >= 3 {
		x, y, z, err := parseCommandPositionFrom(source, fields[index], fields[index+1], fields[index+2])
		if err != nil {
			executor.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		posBuf = [3]float64{x, y, z}
		hasPos = true
		index += 3
	}

	volume, pitch, minVolume, err := parsePlaySoundLevels(fields[index:])
	if err != nil {
		executor.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	packets := 0
	for _, target := range targets {
		if target == nil || !target.isJoined() {
			continue
		}
		px, py, pz, _, _ := target.playerPosition()
		sx, sy, sz := px, py, pz
		if hasPos {
			sx, sy, sz = posBuf[0], posBuf[1], posBuf[2]
		}
		playX, playY, playZ, playVolume, ok := resolvePlaySoundForTarget(px, py, pz, sx, sy, sz, volume, minVolume)
		if !ok {
			continue
		}
		seed := int64(s.nextRandom())
		target.tryWrite(protocol.EncodeSoundEffect(soundID, category, playX, playY, playZ, playVolume, pitch, seed))
		packets++
	}
	if packets == 0 {
		executor.tryWrite(protocol.EncodeSystemChat("没有可播放声音的玩家"))
		return
	}
	var buf [192]byte
	b := append(buf[:0], "已向 "...)
	b = strconv.AppendInt(b, int64(packets), 10)
	b = append(b, " 名玩家播放声音 "...)
	b = append(b, soundName...)
	b = append(b, "。"...)
	executor.tryWrite(protocol.EncodeSystemChat(string(b)))
}

func isNumericArgument(text string) bool {
	text = r1910TrimSpace(text)
	if len(text) == 0 {
		return false
	}
	c := text[0]
	if !((c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.') {
		return false
	}
	v, err := strconv.ParseFloat(text, 64)
	return err == nil && isFiniteFloat64(v)
}

func isCoordinateArgument(text string) bool {
	return len(text) > 0 && (text[0] == '~' || text[0] == '^')
}

// parsePlaySoundLevels 解析 [volume] [pitch] [min_volume]，缺省 1/1/0。
func parsePlaySoundLevels(fields []string) (float32, float32, float32, error) {
	if len(fields) > 3 {
		return 0, 0, 0, fmt.Errorf("用法：/playsound <声音> [source] [目标] [x y z] [音量] [音高] [最小音量]")
	}
	values := [3]float32{1, 1, 0}
	for i, text := range fields {
		value, err := strconv.ParseFloat(text, 32)
		if err != nil || !isFiniteFloat64(value) || value < 0 {
			return 0, 0, 0, fmt.Errorf("音量/音高/最小音量必须是有限非负数")
		}
		if (i == 0 || i == 2) && value > maxPlaySoundVolume {
			return 0, 0, 0, fmt.Errorf("音量/最小音量不能超过 %.0f", maxPlaySoundVolume)
		}
		if i == 1 && value > maxPlaySoundPitch {
			return 0, 0, 0, fmt.Errorf("音高不能超过 %.1f", maxPlaySoundPitch)
		}
		values[i] = float32(value)
	}
	if values[1] <= 0 {
		return 0, 0, 0, fmt.Errorf("音高必须大于 0")
	}
	return values[0], values[1], values[2], nil
}

// resolvePlaySoundForTarget 对照原版 1.21.11 PlaySoundCommand.playSound：
// 听觉半径为 max(1, volume) * 16。目标在听觉半径内时以原始坐标和 volume 播放；
// 超出听觉半径且 minVolume <= 0 时不播放；minVolume > 0 时将声源重定位至玩家朝向
// 原声源方向 2 格处，并以 minVolume 播放。
func resolvePlaySoundForTarget(px, py, pz, sx, sy, sz float64, volume, minVolume float32) (x, y, z float64, outVolume float32, ok bool) {
	if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) ||
		!isFiniteFloat64(sx) || !isFiniteFloat64(sy) || !isFiniteFloat64(sz) ||
		!isFiniteFloat32(volume) || !isFiniteFloat32(minVolume) || volume < 0 || minVolume < 0 {
		return 0, 0, 0, 0, false
	}
	if volume > maxPlaySoundVolume {
		volume = maxPlaySoundVolume
	}
	if minVolume > maxPlaySoundVolume {
		minVolume = maxPlaySoundVolume
	}
	maxRange := 16.0
	if volume > 1 {
		maxRange = 16.0 * float64(volume)
	}
	dx, dy, dz := sx-px, sy-py, sz-pz
	distSq := dx*dx + dy*dy + dz*dz
	if !isFiniteFloat64(distSq) {
		return 0, 0, 0, 0, false
	}
	if distSq > maxRange*maxRange {
		if minVolume <= 0 {
			return 0, 0, 0, 0, false
		}
		dist := math.Sqrt(distSq)
		if dist == 0 || !isFiniteFloat64(dist) {
			return 0, 0, 0, 0, false
		}
		return px + (dx/dist)*2, py + (dy/dist)*2, pz + (dz/dist)*2, minVolume, true
	}
	return sx, sy, sz, volume, true
}

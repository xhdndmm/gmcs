//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/protocol"
)

// soundSourceByName 把 /stopsound 的 source 名映射到协议 SoundSource 序号。
var soundSourceByName = map[string]int32{
	"master":  protocol.SoundCategoryMaster,
	"music":   protocol.SoundCategoryMusic,
	"record":  protocol.SoundCategoryRecord,
	"weather": protocol.SoundCategoryWeather,
	"block":   protocol.SoundCategoryBlock,
	"hostile": protocol.SoundCategoryHostile,
	"neutral": protocol.SoundCategoryNeutral,
	"player":  protocol.SoundCategoryPlayer,
	"ambient": protocol.SoundCategoryAmbient,
	"voice":   protocol.SoundCategoryVoice,
	"ui":      protocol.SoundCategoryUI,
}

// handleStopSoundCommand 实现 /stopsound <targets> [source] [sound]。
func (s *Server) handleStopSoundCommand(player *session, source commandSource, argument string) {
	if s == nil || player == nil {
		return
	}
	fields := strings.Fields(argument)
	if len(fields) < 1 || len(fields) > 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/stopsound <目标> [source] [sound]"))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[0])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("目标无效：" + err.Error()))
		return
	}
	var sourceID *int32
	var sound string
	if len(fields) >= 2 {
		value, ok := soundSourceByName[strings.ToLower(fields[1])]
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知声音类别：" + fields[1]))
			return
		}
		sourceID = &value
	}
	if len(fields) == 3 {
		sound = strings.ToLower(strings.TrimSpace(fields[2]))
		if sound == "" {
			player.tryWrite(protocol.EncodeSystemChat("声音名不能为空"))
			return
		}
		if !strings.Contains(sound, ":") {
			sound = "minecraft:" + sound
		}
		if !protocol.ValidIdentifier(sound) {
			player.tryWrite(protocol.EncodeSystemChat("声音名无效"))
			return
		}
	}
	packet := protocol.EncodeStopSound(sourceID, sound)
	for _, target := range targets {
		if target == nil || (target != player && !target.isJoined()) {
			continue
		}
		target.tryWrite(packet)
	}
}

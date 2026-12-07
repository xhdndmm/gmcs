//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// executePlaySoundCommand 处理简化版 /playsound：
//
//	/playsound <sound> [targets] [volume] [pitch]
//
// 声音在接收者位置播放（master 分类）。原版的 source、坐标、minVolume
// 暂未实现，见 docs/TODO.md。
func (s *Server) executePlaySoundCommand(executor *session, args []string) {
	if len(args) == 0 {
		executor.tryWrite(protocol.EncodeSystemChat("用法：/playsound <声音> [目标] [音量] [音高]"))
		return
	}
	soundName := strings.TrimSpace(args[0])
	if !strings.Contains(soundName, ":") {
		soundName = "minecraft:" + soundName
	}
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", soundName)
	if !ok {
		executor.tryWrite(protocol.EncodeSystemChat("未知声音：" + args[0]))
		return
	}
	targets := []*session{executor}
	volume := float32(1)
	pitch := float32(1)
	rest := args[1:]
	if len(rest) > 0 {
		if _, err := strconv.ParseFloat(rest[0], 32); err != nil || s.findJoinedPlayer(rest[0]) != nil || strings.HasPrefix(rest[0], "@") {
			resolved, err := s.resolveCommandTargets(executor, rest[0])
			if err != nil || len(resolved) == 0 {
				executor.tryWrite(protocol.EncodeSystemChat("目标无效：" + rest[0]))
				return
			}
			targets = resolved
			rest = rest[1:]
		}
	}
	if len(rest) > 0 {
		value, err := strconv.ParseFloat(rest[0], 32)
		if err != nil || value < 0 {
			executor.tryWrite(protocol.EncodeSystemChat("音量无效。"))
			return
		}
		volume = float32(value)
		rest = rest[1:]
	}
	if len(rest) > 0 {
		value, err := strconv.ParseFloat(rest[0], 32)
		if err != nil || value <= 0 {
			executor.tryWrite(protocol.EncodeSystemChat("音高无效。"))
			return
		}
		pitch = float32(value)
		rest = rest[1:]
	}
	if len(rest) > 0 {
		executor.tryWrite(protocol.EncodeSystemChat("用法：/playsound <声音> [目标] [音量] [音高]"))
		return
	}
	for _, target := range targets {
		if target == nil || !target.isJoined() {
			continue
		}
		x, y, z, _, _ := target.playerPosition()
		target.tryWrite(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryMaster, x, y, z, volume, pitch, 0))
	}
	executor.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已播放声音 %s。", soundName)))
}

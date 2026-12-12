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

// handleEffectCommand 实现 /effect give|clear，target 支持玩家名与
// @p/@a/@r/@s 目标选择器（多个目标会逐个应用）。
func (s *Server) handleEffectCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(strings.ToLower(argument))
	if len(fields) < 2 || len(fields) > 6 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/effect give <玩家> <效果> [秒] [等级] [隐藏粒子] | /effect clear <玩家> [效果]"))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[1])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if fields[0] == "clear" && len(fields) == 2 {
		for _, target := range targets {
			for _, packet := range target.clearEffects() {
				target.tryWrite(packet)
			}
			health, food, saturation := target.healthStatus()
			target.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
			player.tryWrite(protocol.EncodeSystemChat("已清除 " + target.name + " 的全部效果"))
		}
		return
	}
	if len(fields) < 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/effect give <玩家> <效果> [秒] [等级] | /effect clear <玩家> [效果]"))
		return
	}
	effectName := qualifyEntityName(fields[2])
	effectID, ok := registry.MobEffectIDs[effectName]
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知效果：" + fields[2]))
		return
	}
	switch fields[0] {
	case "give":
		seconds := int64(30)
		infinite := false
		if len(fields) >= 4 {
			if strings.EqualFold(fields[3], "infinite") {
				infinite = true
				seconds = -1
			} else {
				parsed, parseErr := strconv.ParseInt(fields[3], 10, 32)
				if parseErr != nil || parsed <= 0 || parsed > 1000000 {
					player.tryWrite(protocol.EncodeSystemChat("时长无效（1–1000000 秒或 infinite）。"))
					return
				}
				seconds = parsed
			}
		}
		amplifier := int32(0)
		if len(fields) >= 5 {
			parsed, parseErr := strconv.ParseInt(fields[4], 10, 32)
			if parseErr != nil || parsed < 0 || parsed > 255 {
				player.tryWrite(protocol.EncodeSystemChat("等级无效（0–255）。"))
				return
			}
			amplifier = int32(parsed)
		}
		hideParticles := false
		if len(fields) == 6 {
			parsed, parseErr := strconv.ParseBool(fields[5])
			if parseErr != nil {
				player.tryWrite(protocol.EncodeSystemChat("隐藏粒子必须是 true/false。"))
				return
			}
			hideParticles = parsed
		}
		for _, target := range targets {
			duration := int32(seconds * 20)
			if infinite {
				duration = -1
			}
			// 瞬时效果（瞬间治疗/瞬间伤害/饱和）在施加时立即结算，不写入
			// 持续效果列表（原版 LivingEntity.addEffect 的 isInstantenous
			// 分支）；数值与药水路径 applyPotionEffects 保持一致。
			switch effectID {
			case registry.MobEffectInstantHealth:
				target.healImmediate(float32(int32(4) << uint(max(amplifier, 0))))
			case registry.MobEffectInstantDamage:
				s.damagePlayer(target, float32(int32(6)<<uint(max(amplifier, 0))), "magic", 0, s.magicDamageTypeID, nil)
			case registry.MobEffectSaturation:
				target.addSaturation(float32(amplifier + 1))
			default:
				if packet := target.applyEffectWithVisibility(effectID, duration, amplifier, false, !hideParticles); packet != nil {
					target.tryWrite(packet)
				}
			}
			health, food, saturation := target.healthStatus()
			target.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
			durationText := fmt.Sprintf("%d 秒", seconds)
			if infinite {
				durationText = "无限时长"
			}
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已给予 %s 效果 %s（%s，等级 %d，隐藏粒子=%t）", target.name, effectName, durationText, amplifier, hideParticles)))
		}
	case "clear":
		for _, target := range targets {
			if len(fields) >= 3 {
				// clear <目标> <效果>：只移除一个效果。
				if packet := target.removeEffect(effectID); packet != nil {
					target.tryWrite(packet)
				}
				player.tryWrite(protocol.EncodeSystemChat("已移除 " + target.name + " 的效果 " + effectName))
				continue
			}
			for _, packet := range target.clearEffects() {
				target.tryWrite(packet)
			}
			player.tryWrite(protocol.EncodeSystemChat("已清除 " + target.name + " 的全部效果"))
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/effect give|clear ..."))
	}
}

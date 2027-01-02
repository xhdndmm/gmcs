//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// handleEffectCommand 实现 /effect give|clear，target 支持玩家/实体名与
// @a/@p/@r/@s/@e 目标选择器；玩家与生物目标均可施加/清除状态效果。
func (s *Server) handleEffectCommand(player *session, source commandSource, argument string) {
	var fieldBuf [8]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
	if len(fields) < 2 || len(fields) > 6 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/effect give <目标> <效果> [秒] [等级] [隐藏粒子] | /effect clear <目标> [效果]"))
		return
	}
	action := fields[0]
	isClear := r1810EqualFoldASCII(action, "clear")
	isGive := !isClear && r1810EqualFoldASCII(action, "give")
	targets, err := s.resolveCommandEntitiesFrom(player, source, r1810ToLowerASCII(fields[1]))
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if isClear && len(fields) == 2 {
		for _, target := range targets {
			if !s.clearCommandEntityEffects(player, target, 0, false) {
				continue
			}
			player.tryWrite(protocol.EncodeSystemChat("已清除 " + commandEntityEffectName(target) + " 的全部效果"))
		}
		return
	}
	if len(fields) < 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/effect give <目标> <效果> [秒] [等级] | /effect clear <目标> [效果]"))
		return
	}
	effectArg := r1810ToLowerASCII(fields[2])
	effectName := qualifyEntityName(effectArg)
	effectID, ok := registry.MobEffectIDs[effectName]
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知效果：" + effectArg))
		return
	}
	switch {
	case isGive:
		seconds := int64(30)
		infinite := false
		if len(fields) >= 4 {
			if r1810EqualFoldASCII(fields[3], "infinite") {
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
		duration := int32(seconds * 20)
		if infinite {
			duration = -1
		}
		var buf [192]byte
		for _, target := range targets {
			if !s.giveCommandEntityEffect(player, target, effectID, duration, amplifier, hideParticles) {
				continue
			}
			b := append(buf[:0], "已给予 "...)
			b = append(b, commandEntityEffectName(target)...)
			b = append(b, " 效果 "...)
			b = append(b, effectName...)
			b = append(b, "（"...)
			if infinite {
				b = append(b, "无限时长"...)
			} else {
				b = strconv.AppendInt(b, seconds, 10)
				b = append(b, " 秒"...)
			}
			b = append(b, "，等级 "...)
			b = strconv.AppendInt(b, int64(amplifier), 10)
			b = append(b, "，隐藏粒子="...)
			b = strconv.AppendBool(b, hideParticles)
			b = append(b, "）"...)
			player.tryWrite(protocol.EncodeSystemChat(string(b)))
		}
	case isClear:
		for _, target := range targets {
			if len(fields) >= 3 {
				if !s.clearCommandEntityEffects(player, target, effectID, true) {
					continue
				}
				player.tryWrite(protocol.EncodeSystemChat("已移除 " + commandEntityEffectName(target) + " 的效果 " + effectName))
				continue
			}
			if s.clearCommandEntityEffects(player, target, 0, false) {
				player.tryWrite(protocol.EncodeSystemChat("已清除 " + commandEntityEffectName(target) + " 的全部效果"))
			}
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/effect give|clear ..."))
	}
}

func commandEntityEffectName(entity commandEntity) string {
	if entity.kind == commandEntityPlayer && entity.player != nil {
		return entity.player.name
	}
	if entity.customName != "" {
		return entity.customName
	}
	if entity.name != "" {
		return entity.name
	}
	return entity.typeName
}

// giveCommandEntityEffect 对单个命令目标施加效果；返回是否处理成功。
func (s *Server) giveCommandEntityEffect(requester *session, target commandEntity,
	effectID, duration, amplifier int32, hideParticles bool) bool {
	switch target.kind {
	case commandEntityPlayer:
		p := target.player
		if p == nil || p.isDead() {
			requester.tryWrite(protocol.EncodeSystemChat("目标玩家已死亡或不存在。"))
			return false
		}
		switch effectID {
		case registry.MobEffectInstantHealth:
			amp := uint(min(max(amplifier, 0), 28))
			p.healImmediate(float32(int64(4) << amp))
		case registry.MobEffectInstantDamage:
			amp := uint(min(max(amplifier, 0), 28))
			s.damagePlayer(p, float32(int64(6)<<amp), "magic", 0, s.magicDamageTypeID, nil)
		case registry.MobEffectSaturation:
			p.addSaturation(float32(int64(max(amplifier, 0)) + 1))
		default:
			if packet := p.applyEffectWithVisibility(effectID, duration, amplifier, false, !hideParticles); packet != nil {
				p.tryWrite(packet)
			}
		}
		health, food, saturation := p.healthStatus()
		p.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
		return true
	case commandEntityMob:
		var env mobEnvironment
		var pktBuf [4][]byte
		packets := pktBuf[:0]
		s.entityMu.Lock()
		m := s.mobs[target.id]
		if m == nil || m != target.mob || m.Dead {
			s.entityMu.Unlock()
			requester.tryWrite(protocol.EncodeSystemChat("目标生物已不存在。"))
			return false
		}
		env = mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		switch effectID {
		case registry.MobEffectInstantHealth, registry.MobEffectInstantDamage:
			s.applyPotionEffectsToMobLocked(m, []registry.PotionEffect{{
				ID: effectID, Duration: duration, Amplifier: amplifier,
			}}, &env)
		case registry.MobEffectSaturation:
			// 生物没有饥饿值。
		default:
			if effectID < 0 || effectID >= mobEffectCount {
				s.entityMu.Unlock()
				requester.tryWrite(protocol.EncodeSystemChat("未知效果 ID。"))
				return false
			}
			applyMobEffectInstance(&m.Effects, effectID, duration, amplifier)
			if effectID == registry.MobEffectGlowing {
				m.Glowing = true
			}
			instance := m.Effects[effectID]
			instance.visible = !hideParticles
			m.Effects[effectID] = instance
			packets = append(packets, mobEffectPacket(m.ID, effectID, instance))
			if effectID == registry.MobEffectGlowing || effectID == registry.MobEffectInvisibility {
				packets = append(packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)))
			}
		}
		packets = append(packets, env.packets...)
		drop := env.drop
		kind := env.kind
		lootX, lootY, lootZ := env.lootX, env.lootY, env.lootZ
		baby := env.baby
		dim := m.Dim
		s.entityMu.Unlock()
		if len(packets) > 0 {
			players := s.playerSnapshot()
			for _, packet := range packets {
				s.broadcastToNearby(dim, packet, target.x, target.z, players)
			}
		}
		if drop {
			s.dropMobLoot(kind, dim, lootX, lootY, lootZ, 0, baby, false)
		}
		return true
	default:
		requester.tryWrite(protocol.EncodeSystemChat("目标不是可施加效果的活体实体。"))
		return false
	}
}

// clearCommandEntityEffects 清除目标全部效果或指定单个效果。
func (s *Server) clearCommandEntityEffects(requester *session, target commandEntity, onlyID int32, specific bool) bool {
	switch target.kind {
	case commandEntityPlayer:
		p := target.player
		if p == nil || p.isDead() {
			requester.tryWrite(protocol.EncodeSystemChat("目标玩家已死亡或不存在。"))
			return false
		}
		if specific {
			if packet := p.removeEffect(onlyID); packet != nil {
				p.tryWrite(packet)
			}
		} else {
			for _, packet := range p.clearEffects() {
				p.tryWrite(packet)
			}
			health, food, saturation := p.healthStatus()
			p.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
		}
		return true
	case commandEntityMob:
		var pktBuf [4][]byte
		packets := pktBuf[:0]
		s.entityMu.Lock()
		m := s.mobs[target.id]
		if m == nil || m != target.mob || m.Dead {
			s.entityMu.Unlock()
			requester.tryWrite(protocol.EncodeSystemChat("目标生物已不存在。"))
			return false
		}
		changedShared := false
		if specific {
			if onlyID >= 0 && onlyID < mobEffectCount && m.Effects[onlyID].active {
				m.Effects[onlyID].active = false
				packets = append(packets, protocol.EncodeRemoveMobEffect(m.ID, onlyID))
				if onlyID == registry.MobEffectGlowing {
					m.Glowing = false
					changedShared = true
				}
				if onlyID == registry.MobEffectInvisibility {
					changedShared = true
				}
			}
		} else {
			for id := range m.Effects {
				if !m.Effects[id].active {
					continue
				}
				m.Effects[id].active = false
				packets = append(packets, protocol.EncodeRemoveMobEffect(m.ID, int32(id)))
				if id == registry.MobEffectGlowing {
					m.Glowing = false
					changedShared = true
				}
				if id == registry.MobEffectInvisibility {
					changedShared = true
				}
			}
		}
		if changedShared {
			packets = append(packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)))
		}
		dimID := m.Dim
		s.entityMu.Unlock()
		if len(packets) > 0 {
			players := s.playerSnapshot()
			for _, packet := range packets {
				s.broadcastToNearby(dimID, packet, target.x, target.z, players)
			}
		}
		return true
	default:
		requester.tryWrite(protocol.EncodeSystemChat("目标不是可施加效果的活体实体。"))
		return false
	}
}

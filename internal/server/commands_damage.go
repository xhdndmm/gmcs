//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// handleDamageCommand 实现原版 /damage 的常用形式：
//
//	/damage <target> <amount> [<damageType>] [at <x> <y> <z> | by <entity> [from <cause>]]
//
// 目标支持玩家名与 @e 选择器；amount 使用 float。默认伤害类型为
// minecraft:generic。by 实体只负责来源/仇恨/击杀归属；不额外绕过目标的
// 无敌帧（与原版 hurt 流程保持一致的保守实现）。
const maxCommandDamage = 1e6

func r1910FormatDamageApplied(damage float32, targetName string) string {
	var buf [128]byte
	b := append(buf[:0], "Applied "...)
	if isFiniteFloat32(damage) {
		b = strconv.AppendFloat(b, float64(damage), 'f', 1, 32)
	} else {
		b = append(b, "0.0"...)
	}
	b = append(b, " damage to "...)
	b = append(b, targetName...)
	return string(b)
}

func (s *Server) handleDamageCommand(player *session, source commandSource, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [12]string
	fields := r1910Fields(argument, fieldBuf[:])
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/damage <目标> <伤害> [伤害类型] [at <x y z>|by <实体> [from <原因>]]"))
		return
	}
	targetText, amountText := fields[0], fields[1]
	amount, err := strconv.ParseFloat(amountText, 32)
	if err != nil || !isFiniteFloat64(amount) || amount < 0 || amount > maxCommandDamage {
		player.tryWrite(protocol.EncodeSystemChat("伤害必须是有限的非负数（上限 1000000）"))
		return
	}
	damage := float32(amount)
	index := 2
	damageTypeID := s.mobAttackDamageTypeID
	damageTypeName := "minecraft:generic"
	if index < len(fields) && !isDamageClause(fields[index]) {
		damageTypeName = qualifyEntityName(fields[index])
		id, ok := registry.SyncEntryID("minecraft:damage_type", damageTypeName)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知伤害类型：" + damageTypeName))
			return
		}
		damageTypeID = id
		index++
	} else if id, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:generic"); ok {
		damageTypeID = id
	}

	var srcPosBuf [3]float64
	var sourcePosition *[3]float64
	var attacker *commandEntity
	cause := ""
	for index < len(fields) {
		clause := fields[index]
		switch {
		case r1910EqualFoldASCII(clause, "at"):
			if index+3 >= len(fields) {
				player.tryWrite(protocol.EncodeSystemChat("at 需要三个坐标"))
				return
			}
			x, y, z, parseErr := parseCommandPositionFrom(source, fields[index+1], fields[index+2], fields[index+3])
			if parseErr != nil || !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
				player.tryWrite(protocol.EncodeSystemChat("坐标无效"))
				return
			}
			srcPosBuf = [3]float64{x, y, z}
			sourcePosition = &srcPosBuf
			index += 4
		case r1910EqualFoldASCII(clause, "by"):
			if index+1 >= len(fields) {
				player.tryWrite(protocol.EncodeSystemChat("by 缺少实体"))
				return
			}
			entities, resolveErr := s.resolveCommandEntitiesFrom(player, source, fields[index+1])
			if resolveErr != nil || len(entities) != 1 {
				player.tryWrite(protocol.EncodeSystemChat("by 实体无效"))
				return
			}
			attacker = &entities[0]
			index += 2
		case r1910EqualFoldASCII(clause, "from"):
			if index+1 >= len(fields) {
				player.tryWrite(protocol.EncodeSystemChat("from 缺少来源"))
				return
			}
			cause = fields[index+1]
			index += 2
		default:
			player.tryWrite(protocol.EncodeSystemChat("未知参数：" + clause))
			return
		}
	}

	targets, err := s.resolveCommandEntitiesFrom(player, source, targetText)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("目标无效：" + err.Error()))
		return
	}
	if len(targets) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("没有匹配的目标"))
		return
	}
	applied := 0
	var attackerPosBuf [3]float64
	for _, target := range targets {
		if target.kind != commandEntityPlayer && target.kind != commandEntityMob {
			player.tryWrite(protocol.EncodeSystemChat(target.name + " 不是可伤害实体"))
			continue
		}
		position := sourcePosition
		sourceName := cause
		sourceMobID := int32(0)
		if attacker != nil {
			ax, ay, az, _, _ := attacker.position()
			if position == nil && isFiniteFloat64(ax) && isFiniteFloat64(ay) && isFiniteFloat64(az) {
				attackerPosBuf = [3]float64{ax, ay, az}
				position = &attackerPosBuf
			}
			sourceMobID = attacker.id
			if sourceName == "" {
				sourceName = attacker.name
			}
		}
		if sourceName == "" {
			sourceName = "an operator"
		}
		if target.kind == commandEntityPlayer {
			if target.player == nil || target.player.isDead() {
				player.tryWrite(protocol.EncodeSystemChat(target.name + " 已经死亡。"))
				continue
			}
			if s.damagePlayer(target.player, damage, sourceName, sourceMobID, damageTypeID, position) {
				applied++
				// 原版 commands.damage.success = "Applied %s damage to %s"。
				player.tryWrite(protocol.EncodeSystemChat(r1910FormatDamageApplied(damage, target.name)))
			} else {
				player.tryWrite(protocol.EncodeSystemChat(target.name + " 未受到伤害"))
			}
			continue
		}
		s.entityMu.Lock()
		m := s.mobs[target.id]
		if m == nil || m != target.mob || m.Dead {
			s.entityMu.Unlock()
			continue
		}
		var attackerMob *mob
		if attacker != nil && attacker.kind == commandEntityMob && attacker.mob != nil {
			attackerMob = attacker.mob
		}
		env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		ok := s.damageMobFrom(attackerMob, m, damage, damageTypeID, &env)
		s.entityMu.Unlock()
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat(target.name + " 未受到伤害"))
			continue
		}
		applied++
		player.tryWrite(protocol.EncodeSystemChat(r1910FormatDamageApplied(damage, target.name)))
		for _, packet := range env.packets {
			s.broadcastToNearby(env.dim, packet, env.x, env.z, s.playerSnapshot())
		}
		if env.drop {
			s.dropMobLoot(env.kind, env.dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, false)
		}
	}
	if len(targets) > 1 && applied > 0 {
		var buf [64]byte
		b := append(buf[:0], "已对 "...)
		b = strconv.AppendInt(b, int64(applied), 10)
		b = append(b, " 个目标造成伤害。"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	}
}

// formatDamageAmount 按原版 /damage 反馈的浮点写法格式化伤害值
// （4 → "4.0"，2.5 → "2.5"）。
func formatDamageAmount(amount float32) string {
	if !isFiniteFloat32(amount) {
		return "0.0"
	}
	return strconv.FormatFloat(float64(amount), 'f', 1, 32)
}

func isDamageClause(value string) bool {
	return r1910EqualFoldASCII(value, "at") || r1910EqualFoldASCII(value, "by") || r1910EqualFoldASCII(value, "from")
}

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

// simpleParticleIDs 是无额外参数的 1.21.11 粒子注册表 ID（来自官方
// reports/registries.json 的 minecraft:particle_type protocol_id）。
// block/dust/item 等需要 ParticleOptions 尾部数据的类型不在此表中，命令会
// 明确拒绝，避免发送不完整的粒子包。
var simpleParticleIDs = map[string]int32{
	"minecraft:angry_villager":        0,
	"minecraft:ash":                   82,
	"minecraft:bubble":                3,
	"minecraft:bubble_pop":            70,
	"minecraft:cloud":                 4,
	"minecraft:crit":                  6,
	"minecraft:current_down":          71,
	"minecraft:damage_indicator":      7,
	"minecraft:dolphin":               74,
	"minecraft:dragon_breath":         8,
	"minecraft:dripping_lava":         9,
	"minecraft:dripping_water":        12,
	"minecraft:dust_plume":            105,
	"minecraft:effect":                16,
	"minecraft:enchant":               19,
	"minecraft:enchanted_hit":         18,
	"minecraft:end_rod":               20,
	"minecraft:explosion":             23,
	"minecraft:explosion_emitter":     22,
	"minecraft:falling_honey":         78,
	"minecraft:falling_nectar":        80,
	"minecraft:falling_spore_blossom": 81,
	"minecraft:firework":              30,
	"minecraft:fishing":               31,
	"minecraft:flame":                 32,
	"minecraft:glow":                  98,
	"minecraft:glow_squid_ink":        97,
	"minecraft:happy_villager":        43,
	"minecraft:heart":                 45,
	"minecraft:instant_effect":        46,
	"minecraft:item_slime":            50,
	"minecraft:item_snowball":         52,
	"minecraft:landing_honey":         79,
	"minecraft:landing_lava":          11,
	"minecraft:lava":                  54,
	"minecraft:mycelium":              55,
	"minecraft:nautilus":              73,
	"minecraft:note":                  56,
	"minecraft:poof":                  57,
	"minecraft:portal":                58,
	"minecraft:rain":                  59,
	"minecraft:sculk_charge_pop":      39,
	"minecraft:sculk_soul":            37,
	"minecraft:small_flame":           91,
	"minecraft:smoke":                 60,
	"minecraft:sneeze":                62,
	"minecraft:snowflake":             92,
	"minecraft:sonic_boom":            28,
	"minecraft:soul":                  41,
	"minecraft:soul_fire_flame":       40,
	"minecraft:spit":                  63,
	"minecraft:splash":                68,
	"minecraft:spore_blossom_air":     85,
	"minecraft:squid_ink":             64,
	"minecraft:sweep_attack":          65,
	"minecraft:tinted_leaves":         36,
	"minecraft:totem_of_undying":      66,
	"minecraft:underwater":            67,
	"minecraft:wax_off":               100,
	"minecraft:wax_on":                99,
	"minecraft:white_ash":             90,
	"minecraft:witch":                 69,
}

// handleParticleCommand 实现 /particle 的常用无参数粒子形式：
//
//	/particle <name> <speed> <count> [force|normal] [viewers]
//	/particle <name> <x> <y> <z> <speed> <count> [force|normal] [viewers]
//	/particle <name> <x> <y> <z> <dx> <dy> <dz> <speed> <count> [force|normal] [viewers]
//
// 坐标支持 ~/^；delta 支持 ~ 作为相对零点。省略 viewers 时发送给来源维度
// 的全部已加入玩家。
func (s *Server) handleParticleCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) < 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/particle <粒子> [x y z [dx dy dz]] <speed> <count> [force|normal] [viewers]"))
		return
	}
	name := strings.ToLower(strings.TrimSpace(fields[0]))
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	particleID, ok := simpleParticleIDs[name]
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("不支持的粒子（仅支持无参数粒子）：" + name))
		return
	}

	var posText, deltaText [3]string
	var speedText, countText string
	var modeIndex, viewerIndex int
	switch {
	case len(fields) >= 9 && len(fields) <= 11:
		copy(posText[:], fields[1:4])
		copy(deltaText[:], fields[4:7])
		speedText, countText = fields[7], fields[8]
		modeIndex, viewerIndex = 9, 10
	case len(fields) >= 6 && len(fields) <= 8:
		copy(posText[:], fields[1:4])
		speedText, countText = fields[4], fields[5]
		modeIndex, viewerIndex = 6, 7
	default:
		speedText, countText = fields[1], fields[2]
		modeIndex, viewerIndex = 3, 4
	}

	x, y, z := source.x, source.y, source.z
	var err error
	if posText[0] != "" {
		x, y, z, err = parseCommandPositionFrom(source, posText[0], posText[1], posText[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
	}
	var dx, dy, dz float32
	if deltaText[0] != "" {
		if dx, err = parseParticleOffset(deltaText[0]); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("delta x 无效：" + err.Error()))
			return
		}
		if dy, err = parseParticleOffset(deltaText[1]); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("delta y 无效：" + err.Error()))
			return
		}
		if dz, err = parseParticleOffset(deltaText[2]); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("delta z 无效：" + err.Error()))
			return
		}
	}
	speed, err := parseParticleFloat(speedText)
	if err != nil || math.IsNaN(float64(speed)) || math.IsInf(float64(speed), 0) || speed < 0 {
		player.tryWrite(protocol.EncodeSystemChat("speed 必须是有限的非负数"))
		return
	}
	count64, err := strconv.ParseInt(countText, 10, 32)
	if err != nil || count64 < 0 || count64 > 1_000_000 {
		player.tryWrite(protocol.EncodeSystemChat("count 必须是 0..1000000 的整数"))
		return
	}

	force := false
	if modeIndex < len(fields) {
		switch strings.ToLower(fields[modeIndex]) {
		case "force":
			force = true
		case "normal":
		default:
			player.tryWrite(protocol.EncodeSystemChat("模式必须是 force 或 normal"))
			return
		}
	}
	var targets []*session
	if viewerIndex < len(fields) {
		targets, err = s.resolveCommandTargetsFrom(player, source, fields[viewerIndex])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("viewers 无效：" + err.Error()))
			return
		}
	} else {
		for _, candidate := range s.playerSnapshot() {
			if candidate.isJoined() && candidate.dimensionID() == source.dim {
				targets = append(targets, candidate)
			}
		}
	}
	if len(targets) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("没有匹配的玩家"))
		return
	}
	packet := protocol.EncodeLevelParticles(x, y, z, dx, dy, dz, speed, int32(count64), particleID, force)
	for _, target := range targets {
		target.tryWrite(packet)
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已发送 %d 个 %s 粒子给 %d 名玩家", count64, name, len(targets))))
}

func parseParticleFloat(text string) (float32, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("无效数值 %q", text)
	}
	return float32(value), nil
}

func parseParticleOffset(text string) (float32, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "~") {
		text = strings.TrimPrefix(text, "~")
		if text == "" {
			return 0, nil
		}
	}
	return parseParticleFloat(text)
}

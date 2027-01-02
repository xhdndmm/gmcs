//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// simpleParticleNames 是当前命令支持的无额外参数粒子名（1.21.11）。
// 注册表 ID 由 tools/genregistries 生成的 minecraft:particle_type 静态表提供，
// 不再在命令层手写数字。block/dust/item 等需要 ParticleOptions 尾部数据的
// 类型不在集合内，命令会明确拒绝。
var simpleParticleNames = map[string]struct{}{
	"minecraft:angry_villager":        {},
	"minecraft:ash":                   {},
	"minecraft:bubble":                {},
	"minecraft:bubble_pop":            {},
	"minecraft:cloud":                 {},
	"minecraft:crit":                  {},
	"minecraft:current_down":          {},
	"minecraft:damage_indicator":      {},
	"minecraft:dolphin":               {},
	"minecraft:dripping_lava":         {},
	"minecraft:dripping_water":        {},
	"minecraft:dust_plume":            {},
	"minecraft:enchant":               {},
	"minecraft:enchanted_hit":         {},
	"minecraft:end_rod":               {},
	"minecraft:explosion":             {},
	"minecraft:explosion_emitter":     {},
	"minecraft:falling_honey":         {},
	"minecraft:falling_nectar":        {},
	"minecraft:falling_spore_blossom": {},
	"minecraft:firework":              {},
	"minecraft:fishing":               {},
	"minecraft:flame":                 {},
	"minecraft:glow":                  {},
	"minecraft:glow_squid_ink":        {},
	"minecraft:happy_villager":        {},
	"minecraft:heart":                 {},
	"minecraft:item_slime":            {},
	"minecraft:item_snowball":         {},
	"minecraft:landing_honey":         {},
	"minecraft:landing_lava":          {},
	"minecraft:lava":                  {},
	"minecraft:mycelium":              {},
	"minecraft:nautilus":              {},
	"minecraft:note":                  {},
	"minecraft:poof":                  {},
	"minecraft:portal":                {},
	"minecraft:rain":                  {},
	"minecraft:sculk_charge_pop":      {},
	"minecraft:sculk_soul":            {},
	"minecraft:small_flame":           {},
	"minecraft:smoke":                 {},
	"minecraft:sneeze":                {},
	"minecraft:snowflake":             {},
	"minecraft:sonic_boom":            {},
	"minecraft:soul":                  {},
	"minecraft:soul_fire_flame":       {},
	"minecraft:spit":                  {},
	"minecraft:splash":                {},
	"minecraft:spore_blossom_air":     {},
	"minecraft:squid_ink":             {},
	"minecraft:sweep_attack":          {},
	"minecraft:totem_of_undying":      {},
	"minecraft:underwater":            {},
	"minecraft:wax_off":               {},
	"minecraft:wax_on":                {},
	"minecraft:white_ash":             {},
	"minecraft:witch":                 {},
}

var (
	simpleParticleIDsOnce sync.Once
	simpleParticleIDs     map[string]int32
)

func simpleParticleRegistryID(name string) (int32, bool) {
	simpleParticleIDsOnce.Do(func() {
		ids := make(map[string]int32, len(simpleParticleNames))
		for n := range simpleParticleNames {
			if id, ok := registry.StaticEntryID("minecraft:particle_type", n); ok {
				ids[n] = id
			}
		}
		simpleParticleIDs = ids
	})
	id, ok := simpleParticleIDs[name]
	return id, ok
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
	var fieldBuf [12]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
	if len(fields) < 3 || len(fields) > 11 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/particle <粒子> [x y z [dx dy dz]] <speed> <count> [force|normal] [viewers]"))
		return
	}
	name := r1810ToLowerASCII(r1810TrimSpaceASCII(fields[0]))
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	if _, ok := simpleParticleNames[name]; !ok {
		player.tryWrite(protocol.EncodeSystemChat("不支持的粒子（仅支持无参数粒子）：" + name))
		return
	}
	particleID, ok := simpleParticleRegistryID(name)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知粒子注册表项：" + name))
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
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		player.tryWrite(protocol.EncodeSystemChat("坐标必须是有限数"))
		return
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
	if err != nil || !isFiniteFloat32(speed) || speed < 0 {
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
		switch r1810ToLowerASCII(fields[modeIndex]) {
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
		snapshot := s.playerSnapshot()
		targets = make([]*session, 0, len(snapshot))
		for _, candidate := range snapshot {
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
	var buf [160]byte
	b := append(buf[:0], "已发送 "...)
	b = strconv.AppendInt(b, count64, 10)
	b = append(b, " 个 "...)
	b = append(b, name...)
	b = append(b, " 粒子给 "...)
	b = strconv.AppendInt(b, int64(len(targets)), 10)
	b = append(b, " 名玩家"...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

func parseParticleFloat(text string) (float32, error) {
	value, err := strconv.ParseFloat(r1810TrimSpaceASCII(text), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("无效数值 %q", text)
	}
	f := float32(value)
	if !isFiniteFloat32(f) {
		return 0, fmt.Errorf("数值溢出 float32：%q", text)
	}
	return f, nil
}

func parseParticleOffset(text string) (float32, error) {
	text = r1810TrimSpaceASCII(text)
	if len(text) > 0 && text[0] == '~' {
		text = text[1:]
		if text == "" {
			return 0, nil
		}
	}
	return parseParticleFloat(text)
}

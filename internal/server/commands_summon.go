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

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var (
	r1510MobKindOnce sync.Once
	r1510MobKindMap  map[string]mobKind
)

func r1510LookupMobKind(name string) (mobKind, bool) {
	r1510MobKindOnce.Do(func() {
		m := make(map[string]mobKind, mobKindCount)
		for i := mobKind(0); i < mobKindCount; i++ {
			m[mobKinds[i].name] = i
		}
		r1510MobKindMap = m
	})
	kind, ok := r1510MobKindMap[name]
	return kind, ok
}

// handleSummonCommand 实现 /summon <entity> [x y z] [NBT]。
func (s *Server) handleSummonCommand(player *session, source commandSource, argument string) (out commandResult) {
	fields, err := splitSummonFields(argument)
	if err != nil || len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/summon <实体> [x y z] [NBT]"))
		return commandFailure()
	}
	wanted := qualifyEntityName(fields[0])
	x, y, z := source.x, source.y, source.z
	nbt := ""
	if len(fields) >= 4 {
		if bx, by, bz, positionErr := commandBlockPositionFrom(source, fields[1], fields[2], fields[3]); positionErr == nil {
			x, y, z = float64(bx)+0.5, float64(by), float64(bz)+0.5
			if len(fields) > 4 {
				nbt = strings.Join(fields[4:], " ")
			}
		} else if len(fields) > 1 && strings.HasPrefix(strings.TrimSpace(fields[1]), "{") {
			nbt = strings.Join(fields[1:], " ")
		} else {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + positionErr.Error()))
			return
		}
	} else if len(fields) > 1 {
		if !strings.HasPrefix(strings.TrimSpace(fields[1]), "{") {
			player.tryWrite(protocol.EncodeSystemChat("用法：/summon <实体> [x y z] [NBT]"))
			return
		}
		nbt = strings.Join(fields[1:], " ")
	}
	if !isFiniteSummonCoord(x, y, z) || math.Abs(x) > maxSummonCoord || math.Abs(z) > maxSummonCoord {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效或超出世界边界。"))
		return commandFailure()
	}
	if handled, ok := s.summonSimpleEntity(player, source.dim, wanted, x, y, z, nbt); ok {
		if !handled {
			return commandFailure()
		}
		return commandSuccess(1)
	}
	if display, ok := displayKindFromName(wanted); ok {
		if _, ok := world.SectionIndex(int(math.Floor(y))); !ok {
			player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
			return
		}
		spawned := s.spawnDisplay(source.dim, display, x, y, z)
		if spawned == nil {
			player.tryWrite(protocol.EncodeSystemChat("显示实体类型不可用。"))
			return
		}
		if nbt != "" {
			if err := s.applySummonNBT(commandEntity{
				kind: commandEntityDisplay, id: spawned.ID, uuid: spawned.UUID,
				name: displayTypeName(display), typeName: displayTypeName(display),
				dim: spawned.Dim, x: spawned.X, y: spawned.Y, z: spawned.Z,
				display: spawned,
			}, nbt); err != nil {
				s.removeSummonedDisplay(spawned)
				player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
				return
			}
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + displayTypeName(display)))
		return commandSuccess(1)
	}
	kind, found := r1510LookupMobKind(wanted)
	if !found {
		player.tryWrite(protocol.EncodeSystemChat("不支持的实体：" + fields[0]))
		return
	}
	if _, ok := world.SectionIndex(int(math.Floor(y))); !ok {
		player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
		return
	}
	m := s.addMob(source.dim, kind, x, y, z)
	if m == nil {
		player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
		return
	}
	if nbt != "" {
		if err := s.applySummonNBT(commandEntity{
			kind: commandEntityMob, id: m.ID, uuid: m.UUID,
			name: mobKinds[kind].name, typeName: mobKinds[kind].name,
			dim: m.Dim, x: m.X, y: m.Y, z: m.Z, mob: m,
		}, nbt); err != nil {
			s.removeSummonedMob(m)
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return
		}
	}
	player.tryWrite(protocol.EncodeSystemChat("已生成 " + mobKinds[kind].name))
	return commandSuccess(1)
}

// summonProjectileType 返回 /summon 投射物使用的实体类型名（空串表示不是
// 投射物）；所有类型须已在客户端实体类型注册表存在。
func summonProjectileType(wanted string) (string, bool) {
	switch wanted {
	case "minecraft:arrow", "minecraft:spectral_arrow", "minecraft:trident",
		"minecraft:snowball", "minecraft:egg", "minecraft:ender_pearl",
		"minecraft:splash_potion", "minecraft:lingering_potion",
		"minecraft:experience_bottle", "minecraft:eye_of_ender",
		"minecraft:fireball", "minecraft:dragon_fireball", "minecraft:wither_skull",
		"minecraft:wind_charge", "minecraft:breeze_wind_charge",
		"minecraft:fishing_bobber":
		return wanted, true
	default:
		return "", false
	}
}

func summonProjectileItem(wanted string) string {
	switch wanted {
	case "minecraft:spectral_arrow":
		return "minecraft:spectral_arrow"
	case "minecraft:arrow":
		return "minecraft:arrow"
	case "minecraft:trident":
		return "minecraft:trident"
	case "minecraft:snowball":
		return "minecraft:snowball"
	case "minecraft:egg":
		return "minecraft:egg"
	case "minecraft:ender_pearl":
		return "minecraft:ender_pearl"
	case "minecraft:splash_potion":
		return "minecraft:splash_potion"
	case "minecraft:lingering_potion":
		return "minecraft:lingering_potion"
	case "minecraft:experience_bottle":
		return "minecraft:experience_bottle"
	case "minecraft:eye_of_ender":
		return "minecraft:ender_eye"
	case "minecraft:wind_charge", "minecraft:breeze_wind_charge":
		return "minecraft:wind_charge"
	case "minecraft:fireball":
		return "minecraft:fire_charge"
	default:
		return ""
	}
}

const (
	maxSummonAreaEffectClouds     = 256
	maxSummonDragonCrystals       = 256
	maxSummonFrames               = 1024
	maxSummonFallingBlocks        = 1024
	maxSummonAreaEffectRadius     = 32.0
	maxSummonAreaEffectRadiusTick = 1.0
	maxSummonParticleMagnitude    = 64.0
	maxSummonFireworkLife         = 1200
	maxSummonTNTFuse              = 1200
	maxSummonCoord                = 30000000.0
	maxSummonXPOrbValue           = 32767
	maxSummonNBTNestingDepth      = 32
)

func isFiniteSummonCoord(x, y, z float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0) &&
		!math.IsNaN(y) && !math.IsInf(y, 0) &&
		!math.IsNaN(z) && !math.IsInf(z, 0)
}

// summonAreaEffectCloud 处理 /summon minecraft:area_effect_cloud：解析
// Radius/Duration/WaitTime/ReapplicationDelay/RadiusPerTick 并创建无药水
// 效果的通用区域云（harmless=true，只推进寿命/半径与客户端跟踪）。
func (s *Server) summonAreaEffectCloud(player *session, dim world.Dimension,
	x, y, z float64, values map[string]string) (bool, bool) {
	if _, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:area_effect_cloud"); !ok {
		player.tryWrite(protocol.EncodeSystemChat("实体类型不可用：minecraft:area_effect_cloud"))
		return false, true
	}
	parseFloat := func(key string, fallback float64) (float64, bool) {
		raw, exists := snbtField(values, key)
		if !exists {
			return fallback, true
		}
		parsed, err := strconv.ParseFloat(strings.TrimRight(strings.TrimSpace(raw), "fFdD"), 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return 0, false
		}
		return parsed, true
	}
	parseInt := func(key string, fallback int, minValue, maxValue int) (int, bool) {
		raw, exists := snbtField(values, key)
		if !exists {
			return fallback, true
		}
		parsed, err := parseCommandInt32(raw)
		if err != nil || int(parsed) < minValue || int(parsed) > maxValue {
			return 0, false
		}
		return int(parsed), true
	}
	radius, ok := parseFloat("Radius", 3.0)
	if !ok || radius < 0 || radius > maxSummonAreaEffectRadius {
		player.tryWrite(protocol.EncodeSystemChat("Radius 无效。"))
		return false, true
	}
	duration, ok := parseInt("Duration", 600, 0, 1200000)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("Duration 无效。"))
		return false, true
	}
	waitTicks, ok := parseInt("WaitTime", 20, 0, 1200000)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("WaitTime 无效。"))
		return false, true
	}
	reapply, ok := parseInt("ReapplicationDelay", 20, 1, 1200000)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("ReapplicationDelay 无效。"))
		return false, true
	}
	radiusPerTick, ok := parseFloat("RadiusPerTick", -0.005)
	if !ok || radiusPerTick < -maxSummonAreaEffectRadiusTick || radiusPerTick > maxSummonAreaEffectRadiusTick {
		player.tryWrite(protocol.EncodeSystemChat("RadiusPerTick 无效。"))
		return false, true
	}
	effects, err := parseSummonAreaEffectCloudEffects(values, duration)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return false, true
	}
	particleName, particleColor, particlePower, particleScale, err := parseSummonAreaEffectCloudParticle(values)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return false, true
	}
	cloud := &dragonBreathCloud{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), dim: dim, x: x, y: y, z: z,
		radius: radius, remaining: duration + waitTicks, configured: true,
		maxRadius: 0, radiusPerTick: radiusPerTick, waitTicks: waitTicks,
		reapplyTicks: reapply, spawnParticle: particleName,
		particleColor: particleColor, particlePower: particlePower, particleScale: particleScale,
		harmless: true, effects: effects,
	}
	packets := dragonBreathCloudAddPackets(cloud)
	if len(packets) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("区域云实体类型不可用。"))
		return false, true
	}
	s.entityMu.Lock()
	if len(s.areaEffectClouds) >= maxSummonAreaEffectClouds {
		s.entityMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("区域云数量已达上限。"))
		return false, true
	}
	s.areaEffectClouds = append(s.areaEffectClouds, cloud)
	targets := s.markTrackedNearbyLocked(dim, x, z, nil, cloud.ID)
	s.entityMu.Unlock()
	for _, packet := range packets {
		for _, target := range targets {
			target.tryWrite(packet)
		}
	}
	player.tryWrite(protocol.EncodeSystemChat("已生成 minecraft:area_effect_cloud"))
	return true, true
}

// parseSummonAreaEffectCloudParticle 解析区域云的 custom_particle / Particle 选项。
// 支持纯粒子名（如 "minecraft:flame"）以及复合参数（如 {type:"minecraft:dust",color:16711680,scale:1.5}）。
func parseSummonAreaEffectCloudParticle(values map[string]string) (string, int32, float32, float32, error) {
	raw, ok := snbtField(values, "custom_particle")
	if !ok {
		raw, ok = snbtField(values, "Particle")
	}
	if !ok || strings.TrimSpace(raw) == "" {
		return "minecraft:dragon_breath", 0, 1.0, 1.0, nil
	}
	trimmed := strings.TrimSpace(raw)
	var name string
	var color int32
	power := float32(1.0)
	scale := float32(1.0)
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		sub, err := parseSimpleSNBT(trimmed)
		if err != nil {
			return "", 0, 0, 0, fmt.Errorf("custom_particle SNBT 无效。")
		}
		typeRaw, exists := snbtField(sub, "type")
		if !exists {
			return "", 0, 0, 0, fmt.Errorf("custom_particle 缺少 type 字段。")
		}
		name = qualifyEntityName(strings.Trim(strings.TrimSpace(typeRaw), `"'`))
		if cRaw, has := snbtField(sub, "color"); has {
			if cVal, cErr := parseCommandInt32(cRaw); cErr == nil {
				color = cVal
			}
		}
		if pRaw, has := snbtField(sub, "power"); has {
			if pVal, pErr := strconv.ParseFloat(strings.TrimRight(strings.TrimSpace(pRaw), "fFdD"), 32); pErr == nil && !math.IsNaN(pVal) && !math.IsInf(pVal, 0) && pVal > 0 && pVal <= maxSummonParticleMagnitude {
				power = float32(pVal)
			}
		}
		if sRaw, has := snbtField(sub, "scale"); has {
			if sVal, sErr := strconv.ParseFloat(strings.TrimRight(strings.TrimSpace(sRaw), "fFdD"), 32); sErr == nil && !math.IsNaN(sVal) && !math.IsInf(sVal, 0) && sVal > 0 && sVal <= maxSummonParticleMagnitude {
				scale = float32(sVal)
			}
		}
	} else {
		name = qualifyEntityName(strings.Trim(trimmed, `"'`))
	}
	if _, exists := registry.StaticEntryID("minecraft:particle_type", name); !exists {
		return "", 0, 0, 0, fmt.Errorf("未知粒子类型：%s", name)
	}
	return name, color, power, scale, nil
}

// parseSummonAreaEffectCloudEffects 解析区域云的 Potion 与 effects 列表。
// effects 每项为 {id:"minecraft:speed",amplifier:0,duration:600}；缺省 duration 使用云
// Duration，amplifier 缺省 0；未知 ID 或越界值返回明确错误。
func parseSummonAreaEffectCloudEffects(values map[string]string, defaultDuration int) ([]registry.PotionEffect, error) {
	var effects []registry.PotionEffect
	if raw, ok := snbtField(values, "Potion"); ok {
		name := strings.Trim(strings.TrimSpace(raw), `"'`)
		if name != "" {
			potionID, ok := registry.PotionIDByName(name)
			if !ok {
				return nil, fmt.Errorf("Potion 无效：%s", name)
			}
			effects = append(effects, registry.PotionEffectList(potionID)...)
		}
	}
	rawEffects, ok := snbtField(values, "effects")
	if !ok {
		rawEffects, ok = snbtField(values, "Effects")
	}
	if !ok {
		return effects, nil
	}
	rawEffects = strings.TrimSpace(rawEffects)
	if len(rawEffects) < 2 || rawEffects[0] != '[' || rawEffects[len(rawEffects)-1] != ']' {
		return nil, fmt.Errorf("effects 必须是列表")
	}
	body := strings.TrimSpace(rawEffects[1 : len(rawEffects)-1])
	if body == "" {
		return effects, nil
	}
	parts := splitTopLevel(body, ',')
	if len(parts) > 64 {
		return nil, fmt.Errorf("effects 最多 64 项")
	}
	if effects == nil {
		effects = make([]registry.PotionEffect, 0, len(parts))
	}
	for _, part := range parts {
		fields, err := parseSimpleSNBT(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("effects 条目无效：%w", err)
		}
		idRaw := strings.Trim(strings.TrimSpace(snbtFieldValue(fields, "id")), `"'`)
		if idRaw == "" {
			return nil, fmt.Errorf("effects 条目缺少 id")
		}
		idName := qualifyEntityName(idRaw)
		id, ok := registry.StaticEntryID("minecraft:mob_effect", idName)
		if !ok {
			return nil, fmt.Errorf("effects 未知效果：%s", idRaw)
		}
		duration := defaultDuration
		if raw, ok := snbtField(fields, "duration"); ok {
			parsed, err := parseCommandInt32(raw)
			if err != nil || parsed <= 0 || parsed > 1200000 {
				return nil, fmt.Errorf("effects duration 无效：%s", raw)
			}
			duration = int(parsed)
		}
		amplifier := int32(0)
		if raw, ok := snbtField(fields, "amplifier"); ok {
			parsed, err := parseCommandInt32(raw)
			if err != nil || parsed < 0 || parsed > 255 {
				return nil, fmt.Errorf("effects amplifier 无效：%s", raw)
			}
			amplifier = parsed
		}
		effects = append(effects, registry.PotionEffect{ID: id, Duration: int32(duration), Amplifier: amplifier})
	}
	return effects, nil
}

// snbtFieldExists 按大小写不敏感判断 NBT 复合值中是否存在字段（不关心值）。
func snbtFieldExists(fields map[string]string, key string) bool {
	_, ok := snbtField(fields, key)
	return ok
}

func parseSummonVector3(raw string) ([3]float64, error) {
	values, err := parseCommandFloatList(raw, 3)
	if err != nil {
		return [3]float64{}, err
	}
	return [3]float64{values[0], values[1], values[2]}, nil
}

// summonSimpleEntity 处理 /summon 的常见非生物实体：tnt、item、
// experience_orb 与 falling_block。返回 (handled, ok)：ok=false 表示不是这些
// 类型，继续走生物/显示实体分支；handled=false 表示已报错，命令结束。
func (s *Server) summonSimpleEntity(player *session, dim world.Dimension, wanted string,
	x, y, z float64, nbt string) (handled, ok bool) {
	vehicleKind, isVehicle := vehicleSpec(wanted)
	projectileType, isProjectile := summonProjectileType(wanted)
	if wanted != "minecraft:tnt" && wanted != "minecraft:item" &&
		wanted != "minecraft:experience_orb" && wanted != "minecraft:falling_block" &&
		wanted != "minecraft:lightning_bolt" && wanted != "minecraft:item_frame" &&
		wanted != "minecraft:glow_item_frame" && wanted != "minecraft:end_crystal" &&
		wanted != "minecraft:painting" && wanted != "minecraft:firework_rocket" &&
		wanted != "minecraft:fishing_bobber" && wanted != "minecraft:area_effect_cloud" &&
		!isVehicle && !isProjectile {
		return false, false
	}
	if !isFiniteSummonCoord(x, y, z) || math.Abs(x) > maxSummonCoord || math.Abs(z) > maxSummonCoord {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效或超出世界边界。"))
		return false, true
	}
	if _, inRange := world.SectionIndex(int(math.Floor(y))); !inRange {
		player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出世界范围。"))
		return false, true
	}
	var values map[string]string
	if strings.TrimSpace(nbt) != "" {
		parsed, err := parseSimpleSNBT(nbt)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 解析失败：" + err.Error()))
			return false, true
		}
		values = parsed
	}
	switch wanted {
	case "minecraft:item_frame", "minecraft:glow_item_frame":
		rotation := 0
		if raw, exists := snbtField(values, "Rotation"); exists {
			parsed, err := strconv.Atoi(strings.TrimRight(strings.TrimSpace(raw), "bBsSlL"))
			if err != nil || parsed < 0 || parsed > 7 {
				player.tryWrite(protocol.EncodeSystemChat("Rotation 无效（有效范围 0–7）。"))
				return false, true
			}
			rotation = parsed
		}
		facing := "south"
		if raw, exists := snbtField(values, "Facing"); exists {
			trimmed := strings.Trim(strings.TrimSpace(raw), "\"'")
			if parsed, err := strconv.Atoi(strings.TrimRight(trimmed, "bBsSlL")); err == nil {
				switch parsed {
				case 0:
					facing = "down"
				case 1:
					facing = "up"
				case 2:
					facing = "north"
				case 3:
					facing = "south"
				case 4:
					facing = "west"
				case 5:
					facing = "east"
				default:
					player.tryWrite(protocol.EncodeSystemChat("Facing 无效（有效范围 0–5）。"))
					return false, true
				}
			} else {
				lowered := toLowerIfNeeded(trimmed)
				switch lowered {
				case "down", "up", "north", "south", "west", "east":
					facing = lowered
				default:
					player.tryWrite(protocol.EncodeSystemChat("Facing 无效：" + trimmed))
					return false, true
				}
			}
		}
		var content item.Stack
		if raw, exists := snbtField(values, "Item"); exists {
			stack, err := parseMobEquipmentStack(raw)
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("Item NBT 解析失败：" + err.Error()))
				return false, true
			}
			content = stack
		}
		frame := &frameEntity{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
			X: x, Y: y, Z: z, Facing: facing,
			Direction: frameDirectionByte(facing), Rotation: rotation,
			Glow: wanted == "minecraft:glow_item_frame",
		}
		setFrameItem(frame, content)
		packets := s.framePackets(frame)
		if len(packets) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("物品展示框实体类型不可用。"))
			return false, true
		}
		s.entityMu.Lock()
		if len(s.frames) >= maxSummonFrames {
			s.entityMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("物品展示框数量已达上限。"))
			return false, true
		}
		if s.frames == nil {
			s.frames = make(map[int32]*frameEntity)
		}
		s.frames[frame.ID] = frame
		targets := s.markTrackedNearbyLocked(dim, frame.X, frame.Z, nil, frame.ID)
		s.entityMu.Unlock()
		for _, packet := range packets {
			for _, target := range targets {
				target.tryWrite(packet)
			}
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + wanted))
		return true, true
	case "minecraft:end_crystal":
		if s.endCrystalTypeID == 0 {
			player.tryWrite(protocol.EncodeSystemChat("实体类型不可用：minecraft:end_crystal"))
			return false, true
		}
		crystal := &endCrystal{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim, X: x, Y: y, Z: z,
		}
		packet := protocol.EncodeAddEntity(crystal.ID, crystal.UUID, s.endCrystalTypeID, x, y, z, 0, 0, 0, 0, 0)
		s.entityMu.Lock()
		if len(s.dragonCrystals) >= maxSummonDragonCrystals {
			s.entityMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("末地水晶数量已达上限。"))
			return false, true
		}
		s.dragonCrystals = append(s.dragonCrystals, crystal)
		resetDragon := dim == world.DimensionEnd && s.shouldRespawnDragonFightLocked()
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		if resetDragon {
			s.resetDragonFight()
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 minecraft:end_crystal"))
		return true, true
	case "minecraft:painting":
		if s.paintingTypeID == 0 {
			player.tryWrite(protocol.EncodeSystemChat("实体类型不可用：minecraft:painting"))
			return false, true
		}
		w := s.worldFor(dim)
		if w == nil {
			player.tryWrite(protocol.EncodeSystemChat("世界不可用：" + wanted))
			return false, true
		}
		variantRaw, exists := snbtField(values, "Variant")
		variantRaw = strings.Trim(strings.TrimSpace(variantRaw), "\"'")
		if !exists || variantRaw == "" {
			player.tryWrite(protocol.EncodeSystemChat("painting 需要 Variant 字段。"))
			return false, true
		}
		variantName := qualifyEntityName(variantRaw)
		variant, ok := registry.SyncEntryID("minecraft:painting_variant", variantName)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("Variant 无效：" + variantName))
			return false, true
		}
		if _, _, ok := paintingVariantDimensions(variant); !ok {
			player.tryWrite(protocol.EncodeSystemChat("Variant 尺寸不可用：" + variantName))
			return false, true
		}
		facing := "south"
		if raw, exists := snbtField(values, "Facing"); exists {
			trimmed := strings.Trim(strings.TrimSpace(raw), "\"'")
			if parsed, err := strconv.Atoi(strings.TrimRight(trimmed, "bBsSlL")); err == nil {
				switch parsed {
				case 2:
					facing = "north"
				case 3:
					facing = "south"
				case 4:
					facing = "west"
				case 5:
					facing = "east"
				default:
					player.tryWrite(protocol.EncodeSystemChat("Facing 无效（painting 仅支持 2–5 或 north/south/west/east）。"))
					return false, true
				}
			} else {
				switch strings.ToLower(trimmed) {
				case "north", "south", "west", "east":
					facing = strings.ToLower(trimmed)
				default:
					player.tryWrite(protocol.EncodeSystemChat("Facing 无效：" + trimmed))
					return false, true
				}
			}
		}
		direction := frameDirectionByte(facing)
		p := &paintingEntity{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
			X:         float64(int(math.Floor(x))) + 0.5,
			Y:         float64(int(math.Floor(y))) + 0.5,
			Z:         float64(int(math.Floor(z))) + 0.5,
			Direction: direction, Variant: variant,
		}
		if !paintingSpaceValid(w, p, true) {
			player.tryWrite(protocol.EncodeSystemChat("该位置没有足够空间或墙面支撑。"))
			return false, true
		}
		packets := s.paintingPackets(p)
		s.entityMu.Lock()
		if !s.paintingCanInsertLocked(p) {
			s.entityMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("该位置无法生成更多画或与已有画重叠。"))
			return false, true
		}
		if s.paintings == nil {
			s.paintings = make(map[int32]*paintingEntity)
		}
		s.paintings[p.ID] = p
		s.addPaintingChunkIndexLocked(p)
		cx, _, cz := paintingCenter(p)
		targets := s.markTrackedNearbyLocked(dim, cx, cz, nil, p.ID)
		s.entityMu.Unlock()
		for _, packet := range packets {
			for _, target := range targets {
				target.tryWrite(packet)
			}
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + wanted))
		return true, true
	case "minecraft:firework_rocket":
		life := 20
		if raw, exists := snbtField(values, "LifeTime"); exists {
			parsed, err := parseCommandInt32(raw)
			if err != nil || parsed <= 0 || parsed > maxSummonFireworkLife {
				player.tryWrite(protocol.EncodeSystemChat("LifeTime 无效。"))
				return false, true
			}
			life = int(parsed)
		} else if raw, exists := snbtField(values, "Life"); exists {
			parsed, err := parseCommandInt32(raw)
			if err != nil || parsed <= 0 || parsed > maxSummonFireworkLife {
				player.tryWrite(protocol.EncodeSystemChat("Life 无效。"))
				return false, true
			}
			life = int(parsed)
		}
		stack, err := item.FromName("minecraft:firework_rocket", 1)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("烟花火箭物品不可用。"))
			return false, true
		}
		if raw, exists := snbtField(values, "Item"); exists {
			parsed, parseErr := parseMobEquipmentStack(raw)
			if parseErr != nil {
				player.tryWrite(protocol.EncodeSystemChat("Item NBT 解析失败：" + parseErr.Error()))
				return false, true
			}
			if parsed.IsEmpty() || parsed.ItemID != stack.ItemID {
				player.tryWrite(protocol.EncodeSystemChat("Item 必须是 minecraft:firework_rocket。"))
				return false, true
			}
			stack = parsed
		}
		if raw, exists := snbtField(values, "Fireworks"); exists {
			applySNBTItemComponents(&stack, `{"minecraft:fireworks":`+raw+"}")
		}
		rocket, hasFireworks := stack.Fireworks()
		if !hasFireworks && !snbtFieldExists(values, "LifeTime") && !snbtFieldExists(values, "Life") {
			life = 20
		} else if hasFireworks && !snbtFieldExists(values, "LifeTime") && !snbtFieldExists(values, "Life") {
			life = 10 * (int(rocket.Flight) + 1)
		}
		vx, vy, vz := 0.0, 0.0, 0.0
		if raw, exists := snbtField(values, "Motion"); exists {
			parsed, parseErr := parseSummonVector3(raw)
			if parseErr != nil {
				player.tryWrite(protocol.EncodeSystemChat("Motion 无效：" + parseErr.Error()))
				return false, true
			}
			vx, vy, vz = parsed[0], parsed[1], parsed[2]
		}
		projectile := s.spawnFireworkProjectile(dim, x, y, z, vx, vy, vz, 0, stack, life, rocket.Explosions)
		if projectile == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成烟花火箭失败。"))
			return false, true
		}
		if err := s.applySummonSimpleFields(commandEntity{
			kind: commandEntityArrow, id: projectile.ID, uuid: projectile.UUID, dim: projectile.Dim,
			x: projectile.X, y: projectile.Y, z: projectile.Z, arrow: projectile,
			name: wanted, typeName: wanted,
		}, values, "Pos", "Rotation", "Age"); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return false, true
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + wanted))
		return true, true
	case "minecraft:fishing_bobber":
		typeID, okType := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
		if !okType {
			player.tryWrite(protocol.EncodeSystemChat("实体类型不可用：minecraft:fishing_bobber"))
			return false, true
		}
		vx, vy, vz := 0.0, 0.0, 0.0
		if raw, exists := snbtField(values, "Motion"); exists {
			parsed, parseErr := parseSummonVector3(raw)
			if parseErr != nil {
				player.tryWrite(protocol.EncodeSystemChat("Motion 无效：" + parseErr.Error()))
				return false, true
			}
			vx, vy, vz = parsed[0], parsed[1], parsed[2]
		}
		ownerID := int32(0)
		if player != nil {
			ownerID = player.entityID
		}
		bobber := s.spawnProjectile(dim, x, y, z, vx, vy, vz, 0, 0, 0, false, 0, typeID, 0, "")
		if bobber == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成钓鱼浮标失败。"))
			return false, true
		}
		s.entityMu.Lock()
		bobber.Fishing = true
		bobber.NoDrop = true
		bobber.OwnerID = ownerID
		s.entityMu.Unlock()
		if err := s.applySummonSimpleFields(commandEntity{
			kind: commandEntityArrow, id: bobber.ID, uuid: bobber.UUID, dim: bobber.Dim,
			x: bobber.X, y: bobber.Y, z: bobber.Z, arrow: bobber,
			name: wanted, typeName: wanted,
		}, values, "Pos", "Rotation", "Age"); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return false, true
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + wanted))
		return true, true
	case "minecraft:area_effect_cloud":
		return s.summonAreaEffectCloud(player, dim, x, y, z, values)
	case "minecraft:tnt":
		fuse := tntFuseTicks
		if raw, exists := values["Fuse"]; exists {
			parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
			if err != nil || parsed < 0 || parsed > maxSummonTNTFuse {
				player.tryWrite(protocol.EncodeSystemChat("Fuse 无效。"))
				return false, true
			}
			fuse = int(parsed)
		}
		if fuse <= 0 {
			fuse = tntFuseTicks
		}
		tnt := s.spawnPrimedTntWithFuse(dim, x, y, z, false, fuse)
		if tnt == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
			return false, true
		}
		if err := s.applySummonSimpleFields(commandEntity{
			kind: commandEntityTNT, id: tnt.ID, uuid: tnt.UUID, dim: tnt.Dim,
			x: tnt.X, y: tnt.Y, z: tnt.Z, tnt: tnt, name: wanted, typeName: wanted,
		}, values, "Pos", "Rotation", "Motion"); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return false, true
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 minecraft:tnt"))
		return true, true
	case "minecraft:item":
		itemRaw := strings.TrimSpace(values["Item"])
		if itemRaw == "" {
			player.tryWrite(protocol.EncodeSystemChat("minecraft:item 需要 Item:{id:...,count:...} NBT。"))
			return false, true
		}
		stack, err := parseMobEquipmentStack(itemRaw)
		if err != nil || stack.IsEmpty() {
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("Item NBT 解析失败：" + err.Error()))
			} else {
				player.tryWrite(protocol.EncodeSystemChat("Item 不能为空。"))
			}
			return false, true
		}
		e := s.spawnItem(dim, stack, x, y, z, 0, 0, 0, 0)
		if e == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
			return false, true
		}
		if err := s.applySummonSimpleFields(commandEntity{
			kind: commandEntityItem, id: e.ID, uuid: e.UUID, dim: e.Dim,
			x: e.X, y: e.Y, z: e.Z, item: e, name: wanted, typeName: wanted,
		}, values, "Pos", "Rotation", "Motion", "Age", "PickupDelay"); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return false, true
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 minecraft:item"))
		return true, true
	case "minecraft:experience_orb":
		value := int32(1)
		if raw, exists := values["Value"]; exists {
			parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
			if err != nil || parsed <= 0 || parsed > maxSummonXPOrbValue {
				player.tryWrite(protocol.EncodeSystemChat("Value 无效。"))
				return false, true
			}
			value = int32(parsed)
		}
		orb := s.spawnXPOrb(dim, x, y, z, value)
		if orb == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
			return false, true
		}
		if err := s.applySummonSimpleFields(commandEntity{
			kind: commandEntityXPOrb, id: orb.ID, uuid: orb.UUID, dim: orb.Dim,
			x: orb.X, y: orb.Y, z: orb.Z, xpOrb: orb, name: wanted, typeName: wanted,
		}, values, "Pos", "Rotation", "Motion", "Age"); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return false, true
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 minecraft:experience_orb"))
		return true, true
	case "minecraft:lightning_bolt":
		s.strikeLightningAtPointForced(dim, x, y, z)
		player.tryWrite(protocol.EncodeSystemChat("已生成 minecraft:lightning_bolt"))
		return true, true
	case "minecraft:falling_block":
		blockName := ""
		if raw, exists := values["BlockState"]; exists {
			raw = strings.TrimSpace(raw)
			if strings.HasPrefix(raw, "{") {
				fields, err := parseSimpleSNBT(raw)
				if err != nil {
					player.tryWrite(protocol.EncodeSystemChat("BlockState NBT 解析失败：" + err.Error()))
					return false, true
				}
				blockName = strings.Trim(fields["Name"], `"'`)
			} else {
				blockName = strings.Trim(raw, `"'`)
			}
		}
		blockName = qualifyEntityName(blockName)
		state, okState := registry.BlockStateIDs[blockName]
		if !okState || !fallingBlockNames[blockName] {
			player.tryWrite(protocol.EncodeSystemChat("BlockState 不是可下落的方块：" + blockName))
			return false, true
		}
		if s.fallingTypeID == 0 {
			player.tryWrite(protocol.EncodeSystemChat("下落实体类型不可用。"))
			return false, true
		}
		f := &fallingBlock{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
			X: x, Y: y, Z: z, State: state,
		}
		snapshot := *f
		s.entityMu.Lock()
		if len(s.fallingBlocks) >= maxSummonFallingBlocks {
			s.entityMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("下落实体数量已达上限。"))
			return false, true
		}
		if s.fallingBlocks == nil {
			s.fallingBlocks = make(map[int32]*fallingBlock)
		}
		s.fallingBlocks[f.ID] = f
		s.entityMu.Unlock()
		s.broadcastFallingAdd(snapshot)
		player.tryWrite(protocol.EncodeSystemChat("已生成 minecraft:falling_block"))
		return true, true
	}
	if isProjectile {
		entityTypeID, okType := registry.StaticEntryID("minecraft:entity_type", projectileType)
		if !okType {
			player.tryWrite(protocol.EncodeSystemChat("实体类型不可用：" + projectileType))
			return false, true
		}
		var itemID int32
		if itemName := summonProjectileItem(wanted); itemName != "" {
			if id, err := registry.ItemID(itemName); err == nil {
				itemID = id
			}
		}
		vx, vy, vz := 0.0, 0.0, 0.0
		if raw, exists := values["Motion"]; exists {
			parsed, parseErr := parseSummonVector3(raw)
			if parseErr != nil {
				player.tryWrite(protocol.EncodeSystemChat("Motion 无效：" + parseErr.Error()))
				return false, true
			}
			vx, vy, vz = parsed[0], parsed[1], parsed[2]
		}
		proj := s.spawnProjectile(dim, x, y, z, vx, vy, vz, 0, 0, 0, false, 0, entityTypeID, itemID, "")
		if proj == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成投射物失败。"))
			return false, true
		}
		if err := s.applySummonSimpleFields(commandEntity{
			kind: commandEntityArrow, id: proj.ID, uuid: proj.UUID, dim: proj.Dim,
			x: proj.X, y: proj.Y, z: proj.Z, arrow: proj, name: wanted, typeName: wanted,
		}, values, "Pos", "Rotation", "Age"); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return false, true
		}
		s.entityMu.Lock()
		switch wanted {
		case "minecraft:spectral_arrow":
			proj.Spectral = true
		case "minecraft:snowball":
			proj.Snowball = true
		case "minecraft:egg":
			proj.Egg = true
		case "minecraft:ender_pearl":
			proj.EnderPearl = true
		case "minecraft:splash_potion":
			proj.Splash = true
		case "minecraft:lingering_potion":
			proj.Lingering = true
		case "minecraft:experience_bottle":
			proj.ExperienceBottle = true
		case "minecraft:fireball":
			proj.Explode = true
		case "minecraft:dragon_fireball":
			proj.DragonFireball = true
			proj.Flame = true
		case "minecraft:wither_skull":
			proj.WitherSkull = true
		case "minecraft:wind_charge", "minecraft:breeze_wind_charge":
			proj.WindCharge = true
		}
		s.entityMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + wanted))
		return true, true
	}
	if isVehicle {
		v := s.spawnVehicleEntity(dim, wanted, vehicleKind, x, y, z, 0, nil)
		if v == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成载具失败（实体类型不可用或该位置已有载具）。"))
			return false, true
		}
		if err := s.applySummonSimpleFields(commandEntity{
			kind: commandEntityVehicle, id: v.ID, uuid: v.UUID, dim: v.Dim,
			x: v.X, y: v.Y, z: v.Z, vehicle: v, name: wanted, typeName: wanted,
		}, values, "Pos", "Rotation", "Motion"); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 应用失败：" + err.Error()))
			return false, true
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + wanted))
		return true, true
	}
	player.tryWrite(protocol.EncodeSystemChat("不支持的实体：" + wanted))
	return false, true
}

// applySummonSimpleFields 按大小写不敏感顺序应用简单实体支持的 NBT 字段。
func (s *Server) applySummonSimpleFields(entity commandEntity, values map[string]string, keys ...string) error {
	for _, key := range keys {
		raw, ok := snbtField(values, key)
		if !ok {
			continue
		}
		if err := s.setCommandEntityField(entity, key, raw, "set"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) applySummonNBT(entity commandEntity, raw string) error {
	return s.applySummonNBTDepth(entity, raw, 0)
}

func (s *Server) applySummonNBTDepth(entity commandEntity, raw string, depth int) error {
	if depth > 8 {
		return fmt.Errorf("Passengers 嵌套过深")
	}
	values, err := parseSimpleSNBT(raw)
	if err != nil {
		return err
	}
	entity.nbtDepth = depth
	for _, key := range orderedCommandEntityFields(values) {
		// 实体 id 由 /summon 参数决定；Passengers 递归时子实体 compound 也带
		// id，跳过而不是当作可写字段报错。
		if strings.EqualFold(key, "id") {
			continue
		}
		if err := s.setCommandEntityField(entity, key, values[key], "set"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) removeSummonedDisplay(display *displayEntity) {
	if display == nil {
		return
	}
	s.entityMu.Lock()
	if current := s.displays[display.ID]; current == display {
		delete(s.displays, display.ID)
	}
	s.entityMu.Unlock()
	s.broadcastToNearby(display.Dim, protocol.EncodeRemoveEntities([]int32{display.ID}),
		display.X, display.Z, s.playerSnapshot())
}

func (s *Server) removeSummonedMob(m *mob) {
	if m == nil {
		return
	}
	s.entityMu.Lock()
	if current := s.mobs[m.ID]; current == m {
		delete(s.mobs, m.ID)
	}
	s.entityMu.Unlock()
	s.broadcastToNearby(m.Dim, protocol.EncodeRemoveEntities([]int32{m.ID}),
		m.X, m.Z, s.playerSnapshot())
}

// splitSummonFields 与普通命令词法不同：它保留 NBT 复合值中的引号，并只在
// 顶层空白处切分，允许 /summon <实体> {CustomName:"a b"} 这种写法。
func splitSummonFields(line string) ([]string, error) {
	line = r1510TrimSpace(line)
	if line == "" {
		return nil, nil
	}
	fields := make([]string, 0, 5)
	start := -1
	var quote byte
	depth := 0
	escaped := false
	flush := func(end int) {
		if start >= 0 {
			fields = append(fields, line[start:end])
			start = -1
		}
	}
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			if start < 0 {
				start = i
			}
			continue
		}
		if quote != 0 {
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			quote = ch
			if start < 0 {
				start = i
			}
		case '{', '[':
			depth++
			if depth > maxSummonNBTNestingDepth {
				return nil, errTooDeepSummonNBT
			}
			if start < 0 {
				start = i
			}
		case '}', ']':
			if depth > 0 {
				depth--
			}
			if start < 0 {
				start = i
			}
		case ' ', '\t', '\r', '\n':
			if depth == 0 {
				flush(i)
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if quote != 0 {
		return nil, errUnclosedSummonQuote
	}
	if depth != 0 {
		return nil, errUnbalancedSummonNBT
	}
	flush(len(line))
	return fields, nil
}

var (
	errUnclosedSummonQuote = &summonParseError{"未闭合的引号"}
	errTooDeepSummonNBT    = &summonParseError{"NBT 嵌套深度超过上限"}
	errUnbalancedSummonNBT = &summonParseError{"NBT 括号不平衡"}
)

type summonParseError struct{ message string }

func (e *summonParseError) Error() string { return e.message }

// qualifyEntityName 补全默认命名空间并转小写。
func qualifyEntityName(name string) string {
	name = toLowerIfNeeded(r1510TrimSpace(name))
	if name == "" {
		return ""
	}
	if strings.IndexByte(name, ':') < 0 {
		return "minecraft:" + name
	}
	return name
}

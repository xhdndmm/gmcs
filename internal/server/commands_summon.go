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
	"gmcs/internal/world"
)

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
	if handled, ok := s.summonSimpleEntity(player, source.dim, wanted, x, y, z, nbt); ok {
		if !handled {
			return commandFailure()
		}
		return commandSuccess(1)
	}
	if display, ok := displayKindFromName(wanted); ok {
		if _, ok := world.SectionIndex(int(y)); !ok {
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
	var kind mobKind
	found := false
	for i := mobKind(0); i < mobKindCount; i++ {
		if mobKinds[i].name == wanted {
			kind = i
			found = true
			break
		}
	}
	if !found {
		player.tryWrite(protocol.EncodeSystemChat("不支持的实体：" + fields[0]))
		return
	}
	if _, ok := world.SectionIndex(int(y)); !ok {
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
		"minecraft:wind_charge", "minecraft:breeze_wind_charge":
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
		!isVehicle && !isProjectile {
		return false, false
	}
	if _, inRange := world.SectionIndex(int(y)); !inRange {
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
				switch strings.ToLower(trimmed) {
				case "down", "up", "north", "south", "west", "east":
					facing = strings.ToLower(trimmed)
				default:
					player.tryWrite(protocol.EncodeSystemChat("Facing 无效：" + trimmed))
					return false, true
				}
			}
		}
		var itemID int32
		if raw, exists := snbtField(values, "Item"); exists {
			stack, err := parseMobEquipmentStack(raw)
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("Item NBT 解析失败：" + err.Error()))
				return false, true
			}
			if !stack.IsEmpty() {
				itemID = stack.ItemID
			}
		}
		frame := &frameEntity{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
			X: x, Y: y, Z: z, ItemID: itemID, Facing: facing,
			Direction: frameDirectionByte(facing), Rotation: rotation,
			Glow: wanted == "minecraft:glow_item_frame",
		}
		packets := s.framePackets(frame)
		if len(packets) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("物品展示框实体类型不可用。"))
			return false, true
		}
		s.entityMu.Lock()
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
		s.dragonCrystals = append(s.dragonCrystals, crystal)
		resetDragon := dim == world.DimensionEnd && s.shouldRespawnDragonFightLocked()
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		if resetDragon {
			s.resetDragonFight()
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 minecraft:end_crystal"))
		return true, true
	case "minecraft:tnt":
		fuse := tntFuseTicks
		if raw, exists := values["Fuse"]; exists {
			parsed, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil || parsed < 0 {
				player.tryWrite(protocol.EncodeSystemChat("Fuse 无效。"))
				return false, true
			}
			fuse = parsed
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
			if err != nil || parsed <= 0 {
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
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("不支持的实体：%s", wanted)))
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
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, nil
	}
	var fields []string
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
	errUnbalancedSummonNBT = &summonParseError{"NBT 括号不平衡"}
)

type summonParseError struct{ message string }

func (e *summonParseError) Error() string { return e.message }

// qualifyEntityName 补全默认命名空间并转小写。
func qualifyEntityName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return ""
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	return name
}

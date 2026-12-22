//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// handleSummonCommand 实现 /summon <entity> [x y z] [NBT]。
func (s *Server) handleSummonCommand(player *session, source commandSource, argument string) {
	fields, err := splitSummonFields(argument)
	if err != nil || len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/summon <实体> [x y z] [NBT]"))
		return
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
			return
		}
		return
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
		return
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
}

// summonSimpleEntity 处理 /summon 的常见非生物实体：tnt、item、
// experience_orb 与 falling_block。返回 (handled, ok)：ok=false 表示不是这些
// 类型，继续走生物/显示实体分支；handled=false 表示已报错，命令结束。
func (s *Server) summonSimpleEntity(player *session, dim world.Dimension, wanted string,
	x, y, z float64, nbt string) (handled, ok bool) {
	vehicleKind, isVehicle := vehicleSpec(wanted)
	if wanted != "minecraft:tnt" && wanted != "minecraft:item" &&
		wanted != "minecraft:experience_orb" && wanted != "minecraft:falling_block" &&
		wanted != "minecraft:lightning_bolt" && !isVehicle {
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
		if s.spawnPrimedTntWithFuse(dim, x, y, z, false, fuse) == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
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
		itemFields, err := parseSimpleSNBT(itemRaw)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("Item NBT 解析失败：" + err.Error()))
			return false, true
		}
		id := strings.Trim(itemFields["id"], `"'`)
		if id == "" {
			player.tryWrite(protocol.EncodeSystemChat("Item.id 缺失。"))
			return false, true
		}
		count := int32(1)
		if raw, exists := itemFields["count"]; exists {
			parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
			if err != nil || parsed <= 0 {
				player.tryWrite(protocol.EncodeSystemChat("Item.count 无效。"))
				return false, true
			}
			count = int32(parsed)
		}
		stack, err := item.FromName(id, count)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("未知物品：" + id))
			return false, true
		}
		pickupDelay := 0
		if raw, exists := values["PickupDelay"]; exists {
			parsed, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil || parsed < 0 {
				player.tryWrite(protocol.EncodeSystemChat("PickupDelay 无效。"))
				return false, true
			}
			pickupDelay = parsed
		}
		if s.spawnItem(dim, stack, x, y, z, 0, 0, 0, pickupDelay) == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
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
		if s.spawnXPOrb(dim, x, y, z, value) == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成实体失败。"))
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
	if isVehicle {
		if s.spawnVehicleEntity(dim, wanted, vehicleKind, x, y, z, 0, nil) == nil {
			player.tryWrite(protocol.EncodeSystemChat("生成载具失败（实体类型不可用或该位置已有载具）。"))
			return false, true
		}
		player.tryWrite(protocol.EncodeSystemChat("已生成 " + wanted))
		return true, true
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("不支持的实体：%s", wanted)))
	return false, true
}

func (s *Server) applySummonNBT(entity commandEntity, raw string) error {
	values, err := parseSimpleSNBT(raw)
	if err != nil {
		return err
	}
	for _, key := range orderedCommandEntityFields(values) {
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

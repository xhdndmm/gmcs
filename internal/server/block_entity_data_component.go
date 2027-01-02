//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var operatorBlockEntityTypeIDs = sync.OnceValue(func() []int32 {
	names := [...]string{
		"minecraft:command_block",
		"minecraft:structure_block",
		"minecraft:jigsaw",
		"minecraft:mob_spawner",
		"minecraft:trial_spawner",
	}
	ids := make([]int32, 0, len(names))
	for _, name := range names {
		if id, ok := registry.StaticEntryID("minecraft:block_entity_type", name); ok {
			ids = append(ids, id)
		}
	}
	return ids
})

// applyPlacedBlockEntityData 在方块放置后合并物品的 minecraft:block_entity_data
// 组件（原版 BlockItem.updateBlockEntityTag）：仅当组件类型与放置出的方块实体
// 类型一致（或该方块尚未建立方块实体记录）时应用，字段按 NBT 原样覆盖已有值。
func isOperatorBlockEntityType(typeID int32) bool {
	for _, id := range operatorBlockEntityTypeIDs() {
		if id == typeID {
			return true
		}
	}
	return false
}

func (s *Server) applyPlacedBlockEntityData(player *session, w *world.World, dim world.Dimension, pos [3]int, stack item.Stack) {
	if s == nil || w == nil {
		return
	}
	typeID, nbtPayload, present, ok := stack.BlockEntityData()
	if !present || !ok || len(nbtPayload) == 0 {
		return
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		entity = world.BlockEntity{}
	}
	if entity.TypeID != 0 && entity.TypeID != typeID {
		return
	}
	isOpCreative := player != nil && (player.system || (s.opLevel(player.name) >= 2 && player.gameModeID() == uint8(config.GameModeCreative)))
	if isCommandBlockState(w.BlockAt(pos[0], pos[1], pos[2])) || isOperatorBlockEntityType(typeID) {
		if !isOpCreative {
			return
		}
	}
	// 网络 NBT 根是匿名 TAG_Compound；mcnbt.Decode 需要带空名的标准根。
	if nbtPayload[0] != mcnbt.TagCompound {
		return
	}
	var stackBuf [256]byte
	var named []byte
	if need := len(nbtPayload) + 2; need <= len(stackBuf) {
		named = stackBuf[:need]
	} else {
		named = make([]byte, need)
	}
	named[0] = nbtPayload[0]
	named[1] = 0
	named[2] = 0
	copy(named[3:], nbtPayload[1:])
	root, err := mcnbt.DecodeLimited(named, 64*1024, 4096)
	if err != nil {
		return
	}
	entity.TypeID = typeID
	applyBlockEntityNBTFieldsWithPrivilege(&entity, root, isOpCreative)
	if !entity.Empty() {
		_ = w.SetBlockEntity(pos[0], pos[1], pos[2], entity)
	}
	// 营火/熔炉/漏斗/酿造台等运行时缓存需要从新的方块实体重新载入。
	s.invalidateBlockEntityRuntime(dim, pos, mustBlockNameAt(w, pos))
}

func mustBlockNameAt(w *world.World, pos [3]int) string {
	if w == nil {
		return ""
	}
	name, _ := registry.BlockNameByState(w.BlockAtNoLoad(pos[0], pos[1], pos[2]))
	return name
}

func (s *Server) invalidateBlockEntityRuntime(dim world.Dimension, pos [3]int, blockName string) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	if isCampfireBlockName(blockName) {
		s.invalidateCampfireRuntime(dim, pos)
	}
	s.furnaceMu.Lock()
	delete(s.furnaces, key)
	s.furnaceMu.Unlock()
	s.hopperMu.Lock()
	delete(s.hoppers, key)
	s.hopperMu.Unlock()
	s.brewingMu.Lock()
	delete(s.brewings, key)
	s.brewingMu.Unlock()
}

func (s *Server) invalidateCampfireRuntime(dim world.Dimension, pos [3]int) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.campfireMu.Lock()
	delete(s.campfires, key)
	s.campfireMu.Unlock()
}

func nbtIntValue(value any) (int32, bool) {
	switch v := value.(type) {
	case int8:
		return int32(v), true
	case int16:
		return int32(v), true
	case int32:
		return v, true
	case int64:
		if v < math.MinInt32 || v > math.MaxInt32 {
			return 0, false
		}
		return int32(v), true
	case byte:
		return int32(v), true
	default:
		return 0, false
	}
}

func nbtBoolValue(value any) (bool, bool) {
	switch v := value.(type) {
	case int8:
		return v != 0, true
	case byte:
		return v != 0, true
	default:
		parsed, ok := nbtIntValue(value)
		return parsed != 0, ok
	}
}

func nbtStringValue(value any) (string, bool) {
	v, ok := value.(string)
	return v, ok
}

func nbtListValue(value any) ([]any, bool) {
	v, ok := value.([]any)
	return v, ok
}

func nbtIntListValue(value any) ([]int32, bool) {
	if values, ok := value.([]int32); ok {
		return values, true
	}
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]int32, 0, len(list))
	for _, element := range list {
		parsed, ok := nbtIntValue(element)
		if !ok {
			return nil, false
		}
		out = append(out, parsed)
	}
	return out, true
}

func nbtCompoundValue(value any) (mcnbt.Compound, bool) {
	v, ok := value.(mcnbt.Compound)
	return v, ok
}

func nbtContainerItem(value any) (world.ContainerItem, int, bool) {
	compound, ok := nbtCompoundValue(value)
	if !ok {
		return world.ContainerItem{}, -1, false
	}
	slot := -1
	if raw, ok := compound["Slot"]; ok {
		if parsed, ok := nbtIntValue(raw); ok {
			slot = int(parsed)
		}
	}
	id, _ := nbtStringValue(compound["id"])
	if id == "" {
		return world.ContainerItem{}, slot, false
	}
	count := int32(1)
	if raw, ok := compound["count"]; ok {
		if parsed, ok := nbtIntValue(raw); ok {
			count = parsed
		}
	}
	if count <= 0 {
		return world.ContainerItem{}, slot, false
	}
	stack, err := item.FromName(id, count)
	if err != nil {
		return world.ContainerItem{}, slot, false
	}
	if maxStack := stack.MaxStack(); maxStack > 0 && stack.Count > maxStack {
		stack.Count = maxStack
	}
	return containerItemFromStack(stack), slot, true
}

const (
	maxBlockEntityStoredNameLen    = 0xFFFF
	maxBlockEntityStoredCommandLen = 32767
)

func applyBlockEntityNBTFields(entity *world.BlockEntity, root mcnbt.Compound) {
	applyBlockEntityNBTFieldsWithPrivilege(entity, root, true)
}

func applyBlockEntityNBTFieldsWithPrivilege(entity *world.BlockEntity, root mcnbt.Compound, allowPrivileged bool) {
	if entity == nil || root == nil {
		return
	}
	if raw, ok := root["Items"]; ok {
		if list, ok := nbtListValue(raw); ok {
			items := make([]world.ContainerItem, 0, min(len(list), 256))
			for i, element := range list {
				slotItem, slot, ok := nbtContainerItem(element)
				if !ok {
					continue
				}
				if slot < 0 {
					slot = i
				}
				if slot < 0 || slot > 255 {
					continue
				}
				for len(items) <= slot {
					items = append(items, world.ContainerItem{})
				}
				items[slot] = slotItem
			}
			entity.Items = items
		}
	}
	if raw, ok := root["Book"]; ok {
		if stack, _, ok := nbtContainerItem(raw); ok {
			if len(entity.Items) == 0 {
				entity.Items = make([]world.ContainerItem, 1)
			}
			entity.Items[0] = stack
		}
	}
	if raw, ok := root["RecordItem"]; ok {
		if stack, _, ok := nbtContainerItem(raw); ok {
			if len(entity.Items) == 0 {
				entity.Items = make([]world.ContainerItem, 1)
			}
			entity.Items[0] = stack
		}
	}
	if allowPrivileged {
		if raw, ok := root["LootTable"]; ok {
			if value, ok := nbtStringValue(raw); ok && len(value) <= maxBlockEntityStoredNameLen {
				entity.LootTable = value
			}
		}
		if raw, ok := root["Command"]; ok {
			if value, ok := nbtStringValue(raw); ok && len(value) <= maxBlockEntityStoredCommandLen {
				entity.Command = value
			}
		}
		if raw, ok := root["SuccessCount"]; ok {
			if value, ok := nbtIntValue(raw); ok {
				entity.SuccessCount = value
			}
		}
		if raw, ok := root["TrackOutput"]; ok {
			if value, ok := nbtBoolValue(raw); ok {
				entity.TrackOutput = value
			}
		}
		if raw, ok := root["powered"]; ok {
			if value, ok := nbtBoolValue(raw); ok {
				entity.CommandBlockPowered = value
			}
		}
		if raw, ok := root["auto"]; ok {
			if value, ok := nbtBoolValue(raw); ok {
				entity.CommandBlockAuto = value
			}
		}
	}
	if raw, ok := root["Page"]; ok {
		if value, ok := nbtIntValue(raw); ok && value >= 0 {
			entity.LecternPage = value
		}
	}
	if raw, ok := root["BurnTime"]; ok {
		if value, ok := nbtIntValue(raw); ok && value >= 0 {
			entity.BurnRemaining = value
		}
	}
	if raw, ok := root["CookTime"]; ok {
		if value, ok := nbtIntValue(raw); ok && value >= 0 {
			entity.CookProgress = value
		}
	}
	if raw, ok := root["CookTimeTotal"]; ok {
		if value, ok := nbtIntValue(raw); ok && value >= 0 {
			entity.CookTotal = value
		}
	}
	if raw, ok := root["BrewTime"]; ok {
		if value, ok := nbtIntValue(raw); ok && value >= 0 {
			entity.BrewTime = value
		}
	}
	if raw, ok := root["Fuel"]; ok {
		if value, ok := nbtIntValue(raw); ok && value >= 0 {
			entity.BrewFuel = value
		}
	}
	if raw, ok := root["TransferCooldown"]; ok {
		if value, ok := nbtIntValue(raw); ok && value >= 0 {
			entity.TransferCooldown = value
		}
	}
	if raw, ok := root["CookingTimes"]; ok {
		if values, ok := nbtIntListValue(raw); ok {
			var target [4]int32
			for i := 0; i < len(values) && i < len(target); i++ {
				if values[i] >= 0 {
					target[i] = values[i]
				}
			}
			entity.CampfireCookProgress = target
		}
	}
	if raw, ok := root["CookingTotalTimes"]; ok {
		if values, ok := nbtIntListValue(raw); ok {
			var target [4]int32
			for i := 0; i < len(values) && i < len(target); i++ {
				if values[i] >= 0 {
					target[i] = values[i]
				}
			}
			entity.CampfireCookTotal = target
		}
	}
	if raw, ok := root["last_interacted_slot"]; ok {
		if value, ok := nbtIntValue(raw); ok && value >= 0 && value <= 6 {
			entity.ChiseledBookshelfLastSlot = value
		}
	}
	if raw, ok := root["profile"]; ok {
		if compound, ok := nbtCompoundValue(raw); ok {
			entity.ProfileName = ""
			entity.ProfileUUID = [16]byte{}
			entity.ProfileProperties = nil
			if name, ok := nbtStringValue(compound["name"]); ok && len(name) <= maxBlockEntityStoredNameLen {
				entity.ProfileName = name
			}
			if uuidArray, ok := compound["id"].([]int32); ok && len(uuidArray) == 4 {
				for i := 0; i < 4; i++ {
					value := uint32(uuidArray[i])
					entity.ProfileUUID[i*4] = byte(value >> 24)
					entity.ProfileUUID[i*4+1] = byte(value >> 16)
					entity.ProfileUUID[i*4+2] = byte(value >> 8)
					entity.ProfileUUID[i*4+3] = byte(value)
				}
			}
			if properties, ok := nbtListValue(compound["properties"]); ok {
				for _, rawProperty := range properties {
					if len(entity.ProfileProperties) >= 16 {
						break
					}
					propCompound, ok := nbtCompoundValue(rawProperty)
					if !ok {
						continue
					}
					prop := world.BlockEntityProfileProperty{}
					if value, ok := nbtStringValue(propCompound["name"]); ok && len(value) <= maxBlockEntityStoredNameLen {
						prop.Name = value
					}
					if value, ok := nbtStringValue(propCompound["value"]); ok && len(value) <= maxBlockEntityStoredNameLen {
						prop.Value = value
					}
					if value, ok := nbtStringValue(propCompound["signature"]); ok && len(value) <= maxBlockEntityStoredNameLen {
						prop.Signature = value
					}
					if prop.Name != "" && prop.Value != "" {
						entity.ProfileProperties = append(entity.ProfileProperties, prop)
					}
				}
			}
		}
	}
	if raw, ok := root["bees"]; ok {
		if list, ok := nbtListValue(raw); ok {
			bees := make([]world.BeeEntry, 0, min(len(list), 64))
			for _, element := range list {
				if len(bees) >= 64 {
					break
				}
				compound, ok := nbtCompoundValue(element)
				if !ok {
					continue
				}
				var entry world.BeeEntry
				if value, ok := nbtIntValue(compound["ticks_in_hive"]); ok && value >= 0 {
					entry.TicksInHive = value
				}
				if value, ok := nbtIntValue(compound["min_ticks_in_hive"]); ok && value >= 0 {
					entry.MinTicksInHive = value
				}
				if entityData, ok := nbtCompoundValue(compound["entity_data"]); ok {
					if id, ok := nbtStringValue(entityData["id"]); ok && id != "" && id != "minecraft:bee" {
						continue
					}
				}
				bees = append(bees, entry)
			}
			entity.Bees = bees
		}
	}
	if raw, ok := root["pot_decorations"]; ok {
		if list, ok := nbtListValue(raw); ok {
			var target [4]int32
			for i := 0; i < len(list) && i < len(target); i++ {
				name, ok := nbtStringValue(list[i])
				if !ok {
					continue
				}
				if name == "" || name == "minecraft:air" {
					continue
				}
				if id, err := registry.ItemID(name); err == nil {
					target[i] = id
				}
			}
			entity.PotDecorations = target
		}
	}
	applySignText := func(key string, target *[4]string) {
		raw, ok := root[key]
		if !ok {
			return
		}
		compound, ok := nbtCompoundValue(raw)
		if !ok {
			return
		}
		messages, ok := nbtListValue(compound["messages"])
		if !ok {
			return
		}
		var lines [4]string
		for i := 0; i < len(messages) && i < len(lines); i++ {
			if line, ok := nbtStringValue(messages[i]); ok {
				parsed := parseSNBTItemText(line)
				if len(parsed) <= maxBlockEntityStoredNameLen {
					lines[i] = parsed
				}
			}
		}
		*target = lines
	}
	applySignText("front_text", &entity.FrontText)
	applySignText("back_text", &entity.BackText)
}

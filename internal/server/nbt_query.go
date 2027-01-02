//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"slices"

	"gmcs/internal/mcnbt"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// blockEntityToNBT 把已加载区块中的方块实体序列化为网络 NBT 复合标签，供
// Query Block NBT（0x01）回应 Tag Query Response（clientbound 0x79）。
// 方块实体为空时返回 nil（编码为单个 TAG_End 0x00，与原版一致）。
func blockEntityToNBT(x, y, z int, entity world.BlockEntity) mcnbt.Compound {
	if entity.Empty() {
		return nil
	}
	typeName := "minecraft:block_entity"
	if name, ok := registry.StaticEntryName("minecraft:block_entity_type", entity.TypeID); ok {
		typeName = name
	}
	root := make(mcnbt.Compound, 10)
	root["id"] = typeName
	root["x"] = int32(x)
	root["y"] = int32(y)
	root["z"] = int32(z)
	if entity.LootTable != "" {
		root["LootTable"] = entity.LootTable
	}
	if entity.BurnRemaining != 0 || entity.BurnTotal != 0 || entity.CookProgress != 0 || entity.CookTotal != 0 {
		root["BurnTime"] = int16(entity.BurnRemaining)
		root["CookTime"] = int16(entity.CookProgress)
		root["CookTimeTotal"] = int16(entity.CookTotal)
	}
	if entity.BrewTime != 0 || entity.BrewFuel != 0 {
		root["BrewTime"] = int16(entity.BrewTime)
		root["Fuel"] = int8(entity.BrewFuel)
	}
	if entity.TransferCooldown != 0 {
		root["TransferCooldown"] = entity.TransferCooldown
	}
	if entity.LecternPage != 0 || typeName == "minecraft:lectern" {
		root["Page"] = entity.LecternPage
	}
	if entity.CampfireCookProgress != [4]int32{} || entity.CampfireCookTotal != [4]int32{} ||
		typeName == "minecraft:campfire" || typeName == "minecraft:soul_campfire" {
		cookProgress := make([]int32, 4)
		copy(cookProgress, entity.CampfireCookProgress[:])
		cookTotal := make([]int32, 4)
		copy(cookTotal, entity.CampfireCookTotal[:])
		root["CookingTimes"] = cookProgress
		root["CookingTotalTimes"] = cookTotal
	}
	if entity.ChiseledBookshelfLastSlot != 0 || typeName == "minecraft:chiseled_bookshelf" {
		root["last_interacted_slot"] = entity.ChiseledBookshelfLastSlot
	}
	if len(entity.Bees) > 0 {
		bees := make([]any, len(entity.Bees))
		for i, bee := range entity.Bees {
			bees[i] = mcnbt.Compound{
				"entity_data":       mcnbt.Compound{"id": "minecraft:bee"},
				"ticks_in_hive":     bee.TicksInHive,
				"min_ticks_in_hive": bee.MinTicksInHive,
			}
		}
		root["bees"] = bees
	}
	if entity.PotDecorations != [4]int32{} {
		decos := make([]any, 4)
		for i, id := range entity.PotDecorations {
			name, _ := registry.ItemName(id)
			decos[i] = name
		}
		root["pot_decorations"] = decos
	}
	if entity.FrontText != [4]string{} || entity.HasSignStyle {
		msgs := make([]any, 4)
		for i, line := range entity.FrontText {
			msgs[i] = line
		}
		root["front_text"] = mcnbt.Compound{
			"messages":         msgs,
			"has_glowing_text": boolToNBTByte(entity.SignFrontGlowing),
		}
	}
	if entity.BackText != [4]string{} || entity.HasSignStyle {
		msgs := make([]any, 4)
		for i, line := range entity.BackText {
			msgs[i] = line
		}
		root["back_text"] = mcnbt.Compound{
			"messages":         msgs,
			"has_glowing_text": boolToNBTByte(entity.SignBackGlowing),
		}
	}
	if entity.SignWaxed {
		root["is_waxed"] = int8(1)
	}
	if entity.Command != "" || entity.SuccessCount != 0 || entity.TrackOutput ||
		entity.CommandBlockPowered || entity.CommandBlockAuto || typeName == "minecraft:command_block" {
		root["Command"] = entity.Command
		root["SuccessCount"] = entity.SuccessCount
		root["TrackOutput"] = boolToNBTByte(entity.TrackOutput)
		root["powered"] = boolToNBTByte(entity.CommandBlockPowered)
		root["auto"] = boolToNBTByte(entity.CommandBlockAuto)
	}
	if entity.SpawnerEntity != "" {
		root["SpawnData"] = mcnbt.Compound{
			"entity": mcnbt.Compound{"id": entity.SpawnerEntity},
		}
		root["Delay"] = int16(entity.SpawnerDelay)
		if entity.SpawnerMinDelay > 0 {
			root["MinSpawnDelay"] = int16(entity.SpawnerMinDelay)
		}
		if entity.SpawnerMaxDelay > 0 {
			root["MaxSpawnDelay"] = int16(entity.SpawnerMaxDelay)
		}
	}
	if entity.GatewayExit != [3]int{} || entity.GatewayExact {
		root["ExitPortal"] = []int32{int32(entity.GatewayExit[0]), int32(entity.GatewayExit[1]), int32(entity.GatewayExit[2])}
		root["ExactTeleport"] = boolToNBTByte(entity.GatewayExact)
	}
	if entity.ProfileName != "" || entity.ProfileUUID != [16]byte{} {
		profile := mcnbt.Compound{}
		if entity.ProfileName != "" {
			profile["name"] = entity.ProfileName
		}
		if entity.ProfileUUID != [16]byte{} {
			profile["id"] = uuidToInt32Array(entity.ProfileUUID)
		}
		root["profile"] = profile
	}
	if len(entity.Items) > 0 {
		items := make([]any, 0, len(entity.Items))
		for slot, stack := range entity.Items {
			if slot < 0 || slot > 127 || stack.IsEmpty() {
				continue
			}
			itemName, ok := registry.ItemName(stack.ItemID)
			if !ok {
				continue
			}
			items = append(items, mcnbt.Compound{
				"Slot":  int8(slot),
				"id":    itemName,
				"count": stack.Count,
			})
		}
		if len(items) > 0 {
			root["Items"] = items
		}
	}
	return root
}

// queryBlockNBTAt 在已加载区块中查询方块实体 NBT；区块未加载或无方块实体
// 时返回 nil（不触发磁盘加载或区块生成）。
func (s *Server) queryBlockNBTAt(dim world.Dimension, x, y, z int) mcnbt.Compound {
	if s == nil {
		return nil
	}
	if _, ok := world.SectionIndex(y); !ok {
		return nil
	}
	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	chunk := w.LoadedChunk(x>>4, z>>4)
	if chunk == nil {
		return nil
	}
	entity, ok := chunk.BlockEntityAt(x&15, y, z&15)
	if !ok || entity.Empty() {
		return nil
	}
	return blockEntityToNBT(x, y, z, entity)
}

// queryEntityNBTByID 在指定维度按实体 ID 查询网络 NBT 复合标签；未找到时
// 返回 nil。为保持锁序安全，不在持有 entityMu 时读取记分板/标签锁。
func (s *Server) queryEntityNBTByID(dim world.Dimension, entityID int32) mcnbt.Compound {
	if s == nil {
		return nil
	}
	var root mcnbt.Compound
	var entityUUID [16]byte

	// 1. 在线玩家
	if snap := s.playersSnap.Load(); snap != nil {
		for _, p := range *snap {
			if p == nil || !p.isJoined() || p.entityID != entityID || p.dimensionID() != dim {
				continue
			}
			x, y, z, yaw, pitch := p.playerPosition()
			health, food, saturation := p.healthStatus()
			_, _, xpTotal := p.experienceStatus()
			entityUUID = p.uuid
			root = mcnbt.Compound{
				"id":                  "minecraft:player",
				"UUID":                uuidToInt32Array(p.uuid),
				"Pos":                 []any{x, y, z},
				"Rotation":            []any{yaw, pitch},
				"Dimension":           dimensionName(dim),
				"Health":              health,
				"FoodLevel":           int32(food),
				"FoodSaturationLevel": saturation,
				"Air":                 int16(p.air.Load()),
				"Fire":                int16(p.fireTicks.Load()),
				"TicksFrozen":         p.ticksFrozen.Load(),
				"XpTotal":             xpTotal,
			}
			break
		}
	}

	// 2. 世界非玩家实体（受 entityMu 保护）
	if root == nil {
		s.entityMu.Lock()
		if m, ok := s.mobs[entityID]; ok && m != nil && m.Dim == dim && !m.Dead {
			entityUUID = m.UUID
			mobName := "minecraft:mob"
			if int(m.Kind) >= 0 && int(m.Kind) < len(mobKinds) && mobKinds[m.Kind].name != "" {
				mobName = mobKinds[m.Kind].name
			}
			root = mcnbt.Compound{
				"id":                  mobName,
				"UUID":                uuidToInt32Array(m.UUID),
				"Pos":                 []any{m.X, m.Y, m.Z},
				"Motion":              []any{m.MotionX, m.MotionY, m.MotionZ},
				"Rotation":            []any{m.Yaw, m.Pitch},
				"Dimension":           dimensionName(dim),
				"Health":              m.Health,
				"PersistenceRequired": boolToNBTByte(m.PersistenceRequired),
				"NoAI":                boolToNBTByte(m.NoAI),
				"Invulnerable":        boolToNBTByte(m.Invulnerable),
				"Glowing":             boolToNBTByte(m.Glowing),
				"CustomNameVisible":   boolToNBTByte(m.CustomNameVisible),
				"Fire":                int16(m.FireTicks),
				"Air":                 int16(m.AirTicks),
				"PortalCooldown":      int32(m.PortalCooldown),
				"TicksFrozen":         int32(m.TicksFrozen),
			}
			if m.CustomName != "" {
				root["CustomName"] = m.CustomName
			}
		} else if it, ok := s.items[entityID]; ok && it != nil && it.Dim == dim {
			entityUUID = it.UUID
			itemName, _ := registry.ItemName(it.Stack.ItemID)
			root = mcnbt.Compound{
				"id":        "minecraft:item",
				"UUID":      uuidToInt32Array(it.UUID),
				"Pos":       []any{it.X, it.Y, it.Z},
				"Motion":    []any{it.VelX, it.VelY, it.VelZ},
				"Dimension": dimensionName(dim),
				"Age":       int16(it.AgeTicks),
				"Item": mcnbt.Compound{
					"id":    itemName,
					"count": it.Stack.Count,
				},
			}
		} else if d, ok := s.displays[entityID]; ok && d != nil && d.Dim == dim {
			entityUUID = d.UUID
			root = mcnbt.Compound{
				"id":        displayKindTypeName(d.Kind),
				"UUID":      uuidToInt32Array(d.UUID),
				"Pos":       []any{d.X, d.Y, d.Z},
				"Dimension": dimensionName(dim),
			}
			if d.Kind == displayInteraction {
				root["width"] = d.Width
				root["height"] = d.Height
			}
		} else if s.dragon != nil && s.dragon.ID == entityID && s.dragon.Dim == dim && !s.dragon.Dead {
			entityUUID = s.dragon.UUID
			root = mcnbt.Compound{
				"id":        "minecraft:ender_dragon",
				"UUID":      uuidToInt32Array(s.dragon.UUID),
				"Pos":       []any{s.dragon.X, s.dragon.Y, s.dragon.Z},
				"Dimension": dimensionName(dim),
				"Health":    s.dragon.Health,
			}
		}
		s.entityMu.Unlock()
	}

	if root == nil {
		return nil
	}
	if tags := s.entityTagsOf(entityUUID); len(tags) > 0 {
		tagList := make([]any, len(tags))
		switch len(tags) {
		case 1:
			tagList[0] = tags[0]
		case 2:
			if tags[0] <= tags[1] {
				tagList[0], tagList[1] = tags[0], tags[1]
			} else {
				tagList[0], tagList[1] = tags[1], tags[0]
			}
		default:
			sorted := make([]string, len(tags))
			copy(sorted, tags)
			slices.Sort(sorted)
			for i, tag := range sorted {
				tagList[i] = tag
			}
		}
		root["Tags"] = tagList
	}
	return root
}

func displayKindTypeName(kind displayKind) string {
	switch kind {
	case displayText:
		return "minecraft:text_display"
	case displayItem:
		return "minecraft:item_display"
	case displayBlock:
		return "minecraft:block_display"
	case displayMarker:
		return "minecraft:marker"
	case displayInteraction:
		return "minecraft:interaction"
	default:
		return "minecraft:display"
	}
}

func uuidToInt32Array(u [16]byte) []int32 {
	return []int32{
		int32(binary.BigEndian.Uint32(u[0:4])),
		int32(binary.BigEndian.Uint32(u[4:8])),
		int32(binary.BigEndian.Uint32(u[8:12])),
		int32(binary.BigEndian.Uint32(u[12:16])),
	}
}

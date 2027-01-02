//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"math"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world/vanilla"
)

type cachedBlockEntityIDs struct {
	hangingSign int32
	sign        int32
	mobSpawner  int32
	beehive     int32
	hasHanging  bool
	hasSign     bool
	hasSpawner  bool
	hasBeehive  bool
}

var blockEntityTypeIDs = sync.OnceValue(func() cachedBlockEntityIDs {
	var ids cachedBlockEntityIDs
	ids.hangingSign, ids.hasHanging = registry.StaticEntryID("minecraft:block_entity_type", "minecraft:hanging_sign")
	ids.sign, ids.hasSign = registry.StaticEntryID("minecraft:block_entity_type", "minecraft:sign")
	ids.mobSpawner, ids.hasSpawner = registry.StaticEntryID("minecraft:block_entity_type", "minecraft:mob_spawner")
	ids.beehive, ids.hasBeehive = registry.StaticEntryID("minecraft:block_entity_type", "minecraft:beehive")
	return ids
})

func r1902HasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func lookupBlockEntityTypeID(name string) (int32, bool) {
	if name == "minecraft:hanging_sign" || r1902HasSuffix(name, "_hanging_sign") {
		ids := blockEntityTypeIDs()
		return ids.hangingSign, ids.hasHanging
	}
	if name == "minecraft:sign" || r1902HasSuffix(name, "_sign") {
		ids := blockEntityTypeIDs()
		return ids.sign, ids.hasSign
	}
	switch name {
	case "minecraft:spawner":
		ids := blockEntityTypeIDs()
		return ids.mobSpawner, ids.hasSpawner
	case "minecraft:bee_nest":
		ids := blockEntityTypeIDs()
		return ids.beehive, ids.hasBeehive
	default:
		return registry.StaticEntryID("minecraft:block_entity_type", name)
	}
}

func clampGeneratedInt32(v int) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	if v < math.MinInt32 {
		return math.MinInt32
	}
	return int32(v)
}

// BlockEntityFromVanilla 把原版生成/模板结果中的方块实体转换为服务器
// 世界存储格式。未知方块实体类型返回 false，由调用方决定忽略还是报错。
func BlockEntityFromVanilla(entity vanilla.GeneratedBlockEntity) (BlockEntity, bool) {
	typeID, ok := lookupBlockEntityTypeID(entity.Type)
	if !ok {
		return BlockEntity{}, false
	}
	blockEntity := BlockEntity{
		TypeID:            typeID,
		LootTable:         entity.LootTable,
		SpawnerEntity:     entity.SpawnerEntity,
		SpawnerDelay:      clampGeneratedInt32(entity.SpawnerDelay),
		SpawnerMinDelay:   clampGeneratedInt32(entity.SpawnerMinDelay),
		SpawnerMaxDelay:   clampGeneratedInt32(entity.SpawnerMaxDelay),
		FrontText:         entity.FrontText,
		BackText:          entity.BackText,
		SignFrontFiltered: entity.SignFrontFiltered,
		SignBackFiltered:  entity.SignBackFiltered,
		HasSignStyle:      entity.HasSignStyle,
		SignFrontColor:    entity.SignFrontColor,
		SignFrontGlowing:  entity.SignFrontGlowing,
		SignBackColor:     entity.SignBackColor,
		SignBackGlowing:   entity.SignBackGlowing,
		SignWaxed:         entity.SignWaxed,
		Command:           entity.Command,
	}
	if entity.Type == "minecraft:end_gateway" {
		if exact, ok := entity.Data["ExactTeleport"].(bool); ok {
			blockEntity.GatewayExact = exact
		} else if exact, ok := entity.Data["exact"].(bool); ok {
			blockEntity.GatewayExact = exact
		}
		if exit, ok := generatedInts(entity.Data["exit_portal"]); ok && len(exit) == 3 {
			if _, valid := SectionIndex(exit[1]); valid {
				blockEntity.GatewayExit = [3]int{exit[0], exit[1], exit[2]}
			}
		} else if exit, ok := generatedInts(entity.Data["exit"]); ok && len(exit) == 3 {
			if _, valid := SectionIndex(exit[1]); valid {
				blockEntity.GatewayExit = [3]int{exit[0], exit[1], exit[2]}
			}
		}
	}
	if len(entity.Bees) > 0 {
		n := min(len(entity.Bees), maxBlockEntityBees)
		blockEntity.Bees = make([]BeeEntry, n)
		for i := 0; i < n; i++ {
			bee := entity.Bees[i]
			blockEntity.Bees[i] = BeeEntry{
				TicksInHive:    clampGeneratedInt32(bee.TicksInHive),
				MinTicksInHive: clampGeneratedInt32(bee.MinTicksInHive),
			}
		}
	}
	if len(entity.Items) > 0 {
		capHint := min(len(entity.Items), maxBlockEntityItems)
		blockEntity.Items = make([]ContainerItem, 0, capHint)
		for _, generatedItem := range entity.Items {
			if len(blockEntity.Items) >= maxBlockEntityItems {
				break
			}
			if generatedItem.Count <= 0 {
				continue
			}
			itemID, err := registry.ItemID(generatedItem.Name)
			if err != nil {
				continue
			}
			blockEntity.Items = append(blockEntity.Items, ContainerItem{ItemID: itemID, Count: clampGeneratedInt32(generatedItem.Count)})
		}
	}
	return blockEntity, true
}

// canonicalBlockEntityType 把模板里的具体方块名（如 oak_sign、spruce_wall_sign、
// oak_wall_hanging_sign）归一化为注册的方块实体类型 ID。
func canonicalBlockEntityType(name string) string {
	if name == "minecraft:hanging_sign" || r1902HasSuffix(name, "_hanging_sign") {
		return "minecraft:hanging_sign"
	}
	if name == "minecraft:sign" || r1902HasSuffix(name, "_sign") {
		return "minecraft:sign"
	}
	switch name {
	case "minecraft:spawner":
		return "minecraft:mob_spawner"
	case "minecraft:bee_nest":
		return "minecraft:beehive"
	default:
		return name
	}
}

// MergePlacedBlockEntity 把模板放置得到的方块实体合并到世界已有方块实体：
// 同类型实体保留已有槽位/运行状态，仅用非零的新字段覆盖；模板显式提供
// 物品槽位时替换槽位。不同类型实体整体替换。
func MergePlacedBlockEntity(existing, incoming BlockEntity) BlockEntity {
	if existing.TypeID == 0 || existing.TypeID != incoming.TypeID {
		return incoming
	}
	merged := existing
	if len(incoming.Items) > 0 {
		n := min(len(incoming.Items), maxBlockEntityItems)
		items := make([]ContainerItem, n)
		copy(items, incoming.Items[:n])
		merged.Items = items
	}
	if incoming.LootTable != "" {
		merged.LootTable = incoming.LootTable
	}
	if incoming.SpawnerEntity != "" {
		merged.SpawnerEntity = incoming.SpawnerEntity
		merged.SpawnerDelay = incoming.SpawnerDelay
		merged.SpawnerMinDelay = incoming.SpawnerMinDelay
		merged.SpawnerMaxDelay = incoming.SpawnerMaxDelay
	}
	if incoming.FrontText != ([4]string{}) {
		merged.FrontText = incoming.FrontText
	}
	if incoming.BackText != ([4]string{}) {
		merged.BackText = incoming.BackText
	}
	if incoming.SignFrontFiltered != ([4]string{}) {
		merged.SignFrontFiltered = incoming.SignFrontFiltered
	}
	if incoming.SignBackFiltered != ([4]string{}) {
		merged.SignBackFiltered = incoming.SignBackFiltered
	}
	if incoming.HasSignStyle {
		merged.HasSignStyle = true
		merged.SignFrontColor = incoming.SignFrontColor
		merged.SignFrontGlowing = incoming.SignFrontGlowing
		merged.SignBackColor = incoming.SignBackColor
		merged.SignBackGlowing = incoming.SignBackGlowing
		merged.SignWaxed = incoming.SignWaxed
	}
	if len(incoming.Bees) > 0 {
		n := min(len(incoming.Bees), maxBlockEntityBees)
		bees := make([]BeeEntry, n)
		copy(bees, incoming.Bees[:n])
		merged.Bees = bees
	}
	if incoming.GatewayExit != ([3]int{}) || incoming.GatewayExact {
		merged.GatewayExit = incoming.GatewayExit
		merged.GatewayExact = incoming.GatewayExact
	}
	return merged
}

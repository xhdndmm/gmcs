//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"
)

// f29WorldMonsterRoomChunk 构造 MonsterRoomFeature 可接受的石室：地板
// y=63、天花板 y=68，中央 3×3 挖空到 y=64..67，并在左侧留一条 2 格高的
// 入口。该形状与 TestFeatureFamilyGolden 的 monster_room 固定地形一致。
func f29WorldMonsterRoomChunk(router *Router) *GeneratedChunk {
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	air := SurfaceBlock{Name: "minecraft:air"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 60; y <= 68; y++ {
				chunk.SetBlock(x, y, z, stone)
			}
		}
	}
	for y := 64; y <= 67; y++ {
		for x := 7; x <= 9; x++ {
			for z := 7; z <= 9; z++ {
				chunk.SetBlock(x, y, z, air)
			}
		}
	}
	for y := 64; y <= 65; y++ {
		chunk.SetBlock(4, y, 8, air)
		chunk.SetBlock(5, y, 8, air)
	}
	return chunk
}

// f29WorldSculkCaveChunk 构造深板岩地板 + 空气洞穴：扩散只替换深板岩，
// y=41 的空气不会被 sculk 占据，因此 extra_rare_growths 的每个鸣骇者
// 尝试都能落在空气 + 实心地面位置上。
func f29WorldSculkCaveChunk(router *Router) *GeneratedChunk {
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	deepslate := SurfaceBlock{Name: "minecraft:deepslate"}
	air := SurfaceBlock{Name: "minecraft:air"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 20; y <= 40; y++ {
				chunk.SetBlock(x, y, z, deepslate)
			}
			for y := 41; y <= 80; y++ {
				chunk.SetBlock(x, y, z, air)
			}
		}
	}
	return chunk
}

// TestF29WorldMonsterRoomBlockEntities 校验 MonsterRoomFeature 放置的箱子
// 带 simple_dungeon 战利品表，刷怪笼带原版 SpawnData 与生成延迟。原版依据：
// MonsterRoomFeature 对箱子调用 ChestBlockEntity.setLootTable(SIMPLE_DUNGEON)、
// 对刷怪笼调用 MobSpawnerBlockEntity.setEntityId(randomEntityType)
// （skeleton/zombie/spider，初始 Delay=20、Min/MaxSpawnDelay=200/800）。
func TestF29WorldMonsterRoomBlockEntities(t *testing.T) {
	router := mustRouter(t, 4321)
	allowed := map[string]bool{
		"minecraft:skeleton": true,
		"minecraft:zombie":   true,
		"minecraft:spider":   true,
	}
	var spawner GeneratedBlockEntity
	chestFound := false
	var chest GeneratedBlockEntity
	// 箱子位置和房间宽度由随机数决定；固定种子范围保证存在至少一次
	// “恰好 1 个实心水平邻居”的箱位，避免单个种子没有箱子导致漏测。
	for seed := int64(0); seed < 64 && !chestFound; seed++ {
		chunk := f29WorldMonsterRoomChunk(router)
		router.placeMonsterRoom(chunk, newLegacyRandom(seed), 8, 64, 8)
		spawner, _ = chunk.BlockEntityAt(8, 64, 8)
		chunk.ForEachBlockEntity(func(x, y, z int, entity GeneratedBlockEntity) {
			if entity.Type != "minecraft:chest" || chunk.BlockAt(x, y, z).Name != "minecraft:chest" {
				return
			}
			chestFound = true
			chest = entity
		})
	}
	if spawner.Type != "minecraft:spawner" {
		t.Fatalf("monster_room 原点没有刷怪笼方块实体：%+v", spawner)
	}
	if !allowed[spawner.SpawnerEntity] {
		t.Fatalf("刷怪笼实体 = %q，不是原版 skeleton/zombie/spider 之一", spawner.SpawnerEntity)
	}
	if spawner.SpawnerDelay != 20 || spawner.SpawnerMinDelay != 200 || spawner.SpawnerMaxDelay != 800 {
		t.Fatalf("刷怪笼延迟 = %d/%d/%d，期望 20/200/800",
			spawner.SpawnerDelay, spawner.SpawnerMinDelay, spawner.SpawnerMaxDelay)
	}
	if !chestFound {
		t.Fatal("64 个固定种子内没有生成 monster_room 箱子，无法校验战利品表")
	}
	if chest.LootTable != "minecraft:chests/simple_dungeon" {
		t.Fatalf("monster_room 箱子战利品表 = %q，期望 minecraft:chests/simple_dungeon", chest.LootTable)
	}
}

// TestF29WorldMonsterRoomLootSeedConsumesRandom 是箱子 LootTableSeed 随机流
// 消耗的回归测试：原版 MonsterRoomFeature 放置箱子后会调用
// RandomizableContainer.setBlockEntityLootTable(..., random.nextLong())；
// 旧实现省略这个 nextLong，导致同一 feature 的后续箱子/placement 尝试
// 随机流错位（8×8 参考中表现为箱子位置与后续房间方块差异）。
// 固定种子 0 的合成房间应生成位于 (7,64,5) 的箱子。
func TestF29WorldMonsterRoomLootSeedConsumesRandom(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := f29WorldMonsterRoomChunk(router)
	random := newLegacyRandom(0)
	router.placeMonsterRoom(chunk, random, 8, 64, 8)
	var chests [][3]int
	chunk.ForEachBlockEntity(func(x, y, z int, entity GeneratedBlockEntity) {
		if entity.Type == "minecraft:chest" && chunk.BlockAt(x, y, z).Name == "minecraft:chest" {
			chests = append(chests, [3]int{x, y, z})
		}
	})
	if len(chests) != 1 || chests[0] != [3]int{7, 64, 5} {
		t.Fatalf("monster_room 箱子位置 = %v，期望 [[7 64 5]]（检查 LootTableSeed nextLong 消耗）", chests)
	}
}

// TestF29WorldSculkExtraRareGrowthsProvider 校验 sculk_patch 的
// extra_rare_growths 在解析后仍是 int provider，而不是像旧实现那样在
// 解析阶段用 newLegacyRandom(0) 固定采样一次。原版 SculkPatchFeature 在
// 放置时用 context.random() 对 extra_rare_growths 采样。
func TestF29WorldSculkExtraRareGrowthsProvider(t *testing.T) {
	raw := json.RawMessage(`{"charge_count":10,"amount_per_charge":32,"spread_attempts":64,` +
		`"spread_rounds":1,"growth_rounds":0,"catalyst_chance":0,` +
		`"extra_rare_growths":{"type":"minecraft:uniform","min_inclusive":1,"max_inclusive":8}}`)
	config, err := parseSculkPatchConfiguration(raw)
	if err != nil {
		t.Fatalf("解析 sculk_patch 配置失败：%v", err)
	}
	if config.extraRareGrowths.kind != "minecraft:uniform" {
		t.Fatalf("extra_rare_growths 被折叠为 %q，放置时需要保留 provider", config.extraRareGrowths.kind)
	}
	// 端到端确认放置路径按 provider 产生 1..8 个鸣骇者，而不是在解析阶段
	// 固定成某个常量。
	router := mustRouter(t, 4321)
	for seed := int64(1); seed <= 4; seed++ {
		chunk := f29WorldSculkCaveChunk(router)
		router.placeSculkPatch(chunk, newLegacyRandom(seed), raw, 8, 41, 8)
		shriekers := 0
		chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
			if block.Name == "minecraft:sculk_shrieker" {
				shriekers++
			}
		})
		if shriekers == 0 || shriekers > 8 {
			t.Fatalf("seed=%d 时 extra_rare_growths(1..8) 生成 %d 个鸣骇者", seed, shriekers)
		}
	}
}

// f29WorldDripstoneShaftChunk 构造竖井：地板 y=35、空气 y=36..79、
// 天花板 y=80。原版 Column.scan 的循环是 1..range-1（最多移动 range-1
// 格），所以 origin y=64 到地板 y=35 距离 29、到天花板 y=80 距离 16：
// range=30 能找到两侧形成 Range，回退值 18 只能找到天花板、不是 Range。
func f29WorldDripstoneShaftChunk(router *Router) *GeneratedChunk {
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	air := SurfaceBlock{Name: "minecraft:air"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := chunk.MinY; y <= 35; y++ {
				chunk.SetBlock(x, y, z, stone)
			}
			for y := 36; y <= 79; y++ {
				chunk.SetBlock(x, y, z, air)
			}
			chunk.SetBlock(x, 80, z, stone)
		}
	}
	return chunk
}

// f29WorldDripstoneBlockCount 统计大滴水石柱写入的 dripstone_block。
func f29WorldDripstoneBlockCount(chunk *GeneratedChunk) int {
	count := 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:dripstone_block" {
			count++
		}
	})
	return count
}

// TestF29WorldLargeDripstoneUsesConfiguredSearchRange 校验 large_dripstone
// 使用配置里的 floor_to_ceiling_search_range，而不是写死的 18。原版依据：
// LargeDripstoneFeature 从 origin 向上下搜索支撑面，步数上限取该配置
// （数据中为 30）。
func TestF29WorldLargeDripstoneUsesConfiguredSearchRange(t *testing.T) {
	router := mustRouter(t, 4321)
	configured := f29WorldDripstoneShaftChunk(router)
	raw := json.RawMessage(`{"floor_to_ceiling_search_range":30}`)
	router.placeLargeDripstone(configured, newLegacyRandom(11), raw, 8, 64, 8)
	if count := f29WorldDripstoneBlockCount(configured); count == 0 {
		t.Fatal("search_range=30 时没有找到地板/天花板组成的大滴水石柱")
	}
	short := f29WorldDripstoneShaftChunk(router)
	router.placeLargeDripstone(short, newLegacyRandom(11), json.RawMessage(`{"floor_to_ceiling_search_range":18}`), 8, 64, 8)
	if count := f29WorldDripstoneBlockCount(short); count != 0 {
		t.Fatalf("search_range=18 时仍写入 %d 个 dripstone_block，期望 0", count)
	}
}

// f29WorldRootCaveChunk 构造石质地板 y=60..69、空气 y=70..ceilingY-1、
// ceilingY 处石质天花板的凹室，用于校验 required_vertical_space_for_tree。
func f29WorldRootCaveChunk(router *Router, ceilingY int) *GeneratedChunk {
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	air := SurfaceBlock{Name: "minecraft:air"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 60; y <= 69; y++ {
				chunk.SetBlock(x, y, z, stone)
			}
			for y := 70; y < ceilingY; y++ {
				chunk.SetBlock(x, y, z, air)
			}
			chunk.SetBlock(x, ceilingY, z, stone)
		}
	}
	return chunk
}

// f29WorldCountRootBlocks 统计 root_system 写入的缠根泥土与悬挂根数量。
func f29WorldCountRootBlocks(chunk *GeneratedChunk) int {
	count := 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name == "minecraft:rooted_dirt" || block.Name == "minecraft:hanging_roots" {
			count++
		}
	})
	return count
}

// TestF29WorldRootRequiredVerticalSpace 校验 root_system 使用
// required_vertical_space_for_tree：origin 上方空气不足时整株不放置。
// 原版依据：RootSystemFeature 先用该配置检查树木垂直空间，再放置根系；
// 此前 gmcs 解析了字段却完全未使用。
func TestF29WorldRootRequiredVerticalSpace(t *testing.T) {
	router := mustRouter(t, 4321)
	placed := router.features.placed["minecraft:rooted_azalea_tree"]
	if placed.extra == nil {
		t.Fatal("rooted_azalea_tree 没有解析为 root_system")
	}
	low := f29WorldRootCaveChunk(router, 71)
	router.placeRootSystem(low, newLegacyRandom(2024), placed.extra.config, 8, 70, 8)
	if count := f29WorldCountRootBlocks(low); count != 0 {
		t.Fatalf("origin 上方只有 1 格空气时 root_system 仍写入 %d 个方块，期望 0", count)
	}
	high := f29WorldRootCaveChunk(router, 75)
	router.placeRootSystem(high, newLegacyRandom(2024), placed.extra.config, 8, 70, 8)
	if count := f29WorldCountRootBlocks(high); count == 0 {
		t.Fatal("origin 上方有 5 格空气时 root_system 没有写入任何方块")
	}
}

// f29WorldPointedDripstoneCave 构造 y=80 石质洞顶、y=75..79 水、
// y=70..74 空气的含水洞穴，供滴水石从洞顶向下生长。
func f29WorldPointedDripstoneCave(router *Router) *GeneratedChunk {
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	air := SurfaceBlock{Name: "minecraft:air"}
	water := SurfaceBlock{Name: "minecraft:water"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 80, z, stone)
			for y := 75; y <= 79; y++ {
				chunk.SetBlock(x, y, z, water)
			}
			for y := 70; y <= 74; y++ {
				chunk.SetBlock(x, y, z, air)
			}
		}
	}
	return chunk
}

// TestF29WorldPointedDripstoneWaterlogged 校验 pointed_dripstone 可以从
// 水源格起向下生长，并把水中的每一节写成 waterlogged=true。原版依据：
// pointed_dripstone 的 placed_feature 用 environment_scan 允许空气/水作为
// 起点，PointedDripstoneBlock 有 waterlogged 属性；此前实现要求起点空气，
// 含水洞穴整段丢弃。
func TestF29WorldPointedDripstoneWaterlogged(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := f29WorldPointedDripstoneCave(router)
	router.placePointedDripstone(chunk, newLegacyRandom(7), nil, 8, 79, 8)
	dripstone := 0
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		if block.Name != "minecraft:pointed_dripstone" {
			return
		}
		dripstone++
		if block.Properties["vertical_direction"] != "down" {
			t.Fatalf("滴水石方向 = %q，期望 down", block.Properties["vertical_direction"])
		}
		if block.Properties["waterlogged"] != "true" {
			t.Fatalf("水中滴水石 waterlogged = %q，期望 true", block.Properties["waterlogged"])
		}
	})
	if dripstone == 0 {
		t.Fatal("水中 pointed_dripstone 没有生成任何方块")
	}
	if got := chunk.BlockAt(8, 79, 8); got.Name != "minecraft:pointed_dripstone" {
		t.Fatalf("洞顶下第一格 = %s，期望 pointed_dripstone", got.Name)
	}
}

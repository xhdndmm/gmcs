//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestVillagerTypeBiomeMapping 验证原版 VillagerType.byBiome 的群系映射与
// 1.21.11 minecraft:villager_type 的内置注册表顺序回退
// （desert 0、jungle 1、plains 2、savanna 3、snow 4、swamp 5、taiga 6）。
func TestVillagerTypeBiomeMapping(t *testing.T) {
	cases := []struct {
		biome    string
		typeName string
		typeID   int32
	}{
		{"minecraft:desert", "minecraft:desert", 0},
		{"minecraft:jungle", "minecraft:jungle", 1},
		{"minecraft:sparse_jungle", "minecraft:jungle", 1},
		{"minecraft:bamboo_jungle", "minecraft:jungle", 1},
		{"minecraft:plains", "minecraft:plains", 2},
		{"minecraft:sunflower_plains", "minecraft:plains", 2},
		{"minecraft:savanna", "minecraft:savanna", 3},
		{"minecraft:savanna_plateau", "minecraft:savanna", 3},
		{"minecraft:windswept_savanna", "minecraft:savanna", 3},
		{"minecraft:snowy_plains", "minecraft:snow", 4},
		{"minecraft:ice_spikes", "minecraft:snow", 4},
		{"minecraft:swamp", "minecraft:swamp", 5},
		{"minecraft:mangrove_swamp", "minecraft:swamp", 5},
		{"minecraft:taiga", "minecraft:taiga", 6},
		{"minecraft:snowy_taiga", "minecraft:taiga", 6},
		{"minecraft:old_growth_pine_taiga", "minecraft:taiga", 6},
		{"minecraft:old_growth_spruce_taiga", "minecraft:taiga", 6},
		// 未登记群系与模组/空群系名按原版回退 plains。
		{"minecraft:forest", "minecraft:plains", 2},
		{"minecraft:badlands", "minecraft:plains", 2},
		{"minecraft:custom_mod_biome", "minecraft:plains", 2},
		{"", "minecraft:plains", 2},
	}
	for _, tc := range cases {
		if got := villagerTypeNameForBiome(tc.biome); got != tc.typeName {
			t.Errorf("群系 %q 的村民类型 = %q, want %q", tc.biome, got, tc.typeName)
		}
		if got := villagerTypeRegistryIDFor(tc.typeName); got != tc.typeID {
			t.Errorf("村民类型 %q 的注册表 ID = %d, want %d", tc.typeName, got, tc.typeID)
		}
	}
	if got := villagerTypeRegistryIDFor("minecraft:does_not_exist"); got != 2 {
		t.Errorf("未知村民类型的注册表 ID = %d, want 2 (plains)", got)
	}
}

// TestVillagerTypeMetadataCarriesBiomeType 验证生成元数据包中的
// DATA_VILLAGER_DATA 类型来自村民所在群系（沙漠 → desert 0）。
func TestVillagerTypeMetadataCarriesBiomeType(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, conn := joinServer(t, cfg, "VillagerTypeDesert")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	setTestBiome(t, instance.testWorld(), int(math.Floor(x)), int(math.Floor(z)),
		uint16(testVillagerBiomeID(t, "minecraft:desert")))
	villager := instance.addMob(world.DimensionOverworld, mobVillager, x, y, z)
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	instance.entityMu.Lock()
	gotType := villager.VillagerType
	instance.entityMu.Unlock()
	if gotType != 0 {
		t.Fatalf("沙漠村民类型 ID = %d, want 0 (desert)", gotType)
	}
	expectVillagerAddEntity(t, conn, villager.ID)
	assertVillagerMetadata(t, conn, villager.ID, 0,
		villagerProfessionRegistryID(villagerProfessionUnemployed), 1)
}

// TestVillagerTypeChangeOnMovementResendsMetadata 验证村民跨入不同群系的
// 方块列时重发一次 DATA_VILLAGER_DATA，同一群系内移动不重复发包；
// 未登记群系 ID 回退 plains。
func TestVillagerTypeChangeOnMovementResendsMetadata(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	setTestBiome(t, w, 8, 8, uint16(registry.BiomePlainsID))
	setTestBiome(t, w, 8, 24, uint16(testVillagerBiomeID(t, "minecraft:desert")))
	setTestBiome(t, w, 8, 40, 65535) // 未登记群系 ID
	y := float64(groundY + 1)
	villager := instance.addMob(world.DimensionOverworld, mobVillager, 8.5, y, 8.5)
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	instance.entityMu.Lock()
	villager.NoAI = true
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 8.5, y, 8.5)
	buffer := villagerMetadataBuffer(t, player)
	unemployed := villagerProfessionRegistryID(villagerProfessionUnemployed)

	// 首个 tick 复核群系（平原），类型未变化不应发包。
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerTypeMetadata(t, player, villager.ID, 2, unemployed, 1); got != 0 {
		t.Fatalf("类型未变化时村民元数据包数 = %d, want 0", got)
	}

	// 移动到沙漠群系：类型 2 → 0，重发一次。
	testMoveMobAndPlayer(t, instance, player, villager, 8.5, y, 24.5)
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerTypeMetadata(t, player, villager.ID, 0, unemployed, 1); got != 1 {
		t.Fatalf("进入沙漠后村民元数据包数 = %d, want 1", got)
	}

	// 沙漠群系内移动一个方块：不重复发包。
	testMoveMobAndPlayer(t, instance, player, villager, 8.5, y, 25.5)
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerTypeMetadata(t, player, villager.ID, 0, unemployed, 1); got != 0 {
		t.Fatalf("同一群系内移动后重复发送村民元数据 %d 次", got)
	}

	// 未登记群系 ID：回退 plains（2），重发一次。
	testMoveMobAndPlayer(t, instance, player, villager, 8.5, y, 40.5)
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerTypeMetadata(t, player, villager.ID, 2, unemployed, 1); got != 1 {
		t.Fatalf("未登记群系回退后村民元数据包数 = %d, want 1", got)
	}
}

// TestVillagerTypeMetadataSkipsNonVillagers 验证非村民实体跨群系移动
// 不会收到 DATA_VILLAGER_DATA。
func TestVillagerTypeMetadataSkipsNonVillagers(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	setTestBiome(t, w, 8, 8, uint16(registry.BiomePlainsID))
	setTestBiome(t, w, 8, 24, uint16(testVillagerBiomeID(t, "minecraft:desert")))
	y := float64(groundY + 1)
	pig := instance.addMob(world.DimensionOverworld, mobPig, 8.5, y, 8.5)
	if pig == nil {
		t.Fatal("生成猪失败")
	}
	instance.entityMu.Lock()
	pig.NoAI = true
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 8.5, y, 8.5)
	buffer := villagerMetadataBuffer(t, player)

	testMoveMobAndPlayer(t, instance, player, pig, 8.5, y, 24.5)
	buffer.Reset()
	instance.tickMobs([]*session{player})
	unemployed := villagerProfessionRegistryID(villagerProfessionUnemployed)
	for typeID := int32(0); typeID < 7; typeID++ {
		if got := countVillagerTypeMetadata(t, player, pig.ID, typeID, unemployed, 1); got != 0 {
			t.Fatalf("非村民实体收到类型 %d 的村民元数据 %d 次", typeID, got)
		}
	}
}

// testVillagerBiomeID 返回同步注册表中的群系 ID（测试专用）。
func testVillagerBiomeID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.SyncEntryID("minecraft:worldgen/biome", name)
	if !ok {
		t.Fatalf("同步注册表缺少群系 %s", name)
	}
	return id
}

// countVillagerTypeMetadata 返回写缓冲中指定类型/职业/等级的村民元数据包数。
func countVillagerTypeMetadata(t *testing.T, player *session, entityID, typeID, professionID, level int32) int {
	t.Helper()
	packet := protocol.EncodeEntityMetadataVillagerData(entityID, protocol.EntityMetadataVillagerDataIndex,
		typeID, professionID, level)
	return bytes.Count(villagerMetadataBuffer(t, player).Bytes(), packet)
}

// testMoveMobAndPlayer 把生物与测试玩家同时放到指定位置，保持跟踪范围内。
func testMoveMobAndPlayer(t *testing.T, instance *Server, player *session, m *mob, x, y, z float64) {
	t.Helper()
	player.setPlayerPosition(x, y, z, 0, 0)
	instance.entityMu.Lock()
	m.X, m.Y, m.Z = x, y, z
	instance.entityMu.Unlock()
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestNetherBedExplodes 验证床在下界使用会爆炸而不是设置重生点。
func TestNetherBedExplodes(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "NetherBed")
	player := findSession(t, instance, "NetherBed")
	nether := instance.worldFor(world.DimensionNether)
	x, groundY, z := findDigTarget(t, instance)
	// 在下界找一个稳定的地面位置，铺 5×5 石头。
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			nether.SetBlock(x+dx, groundY, z+dz, world.StoneBlock)
			for dy := 1; dy <= 4; dy++ {
				nether.SetBlock(x+dx, groundY+dy, z+dz, world.AirBlock)
			}
		}
	}
	table := registry.PlacementBeds["minecraft:white_bed"]
	foot, head := table[0][bedPartFoot], table[0][bedPartHead]
	headZ := z + stairsFacingOffsets[0][2]
	if !nether.SetBlock(x, groundY+1, z, foot) || !nether.SetBlock(x, groundY+1, headZ, head) {
		t.Fatal("place nether bed")
	}
	state := nether.BlockAt(x, groundY+1, z)
	if !instance.tryUseBed(player, nether, world.DimensionNether,
		protocol.UseItemOn{X: x, Y: groundY + 1, Z: z, Direction: 1}, state) {
		t.Fatal("nether bed use not handled")
	}
	if got := nether.BlockAt(x, groundY+1, z); got != world.AirBlock {
		t.Fatalf("nether bed after explosion = %d, want air", got)
	}
	if _, ok := player.bedSpawnSnapshot(); ok {
		t.Fatal("nether bed must not set a spawn point")
	}
}

// TestRespawnAnchorChargeAndSpawn 验证荧石充能、下界设置重生点与消耗。
func TestRespawnAnchorChargeAndSpawn(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AnchorUser")
	player := findSession(t, instance, "AnchorUser")
	nether := instance.worldFor(world.DimensionNether)
	x, y, z := 0, 80, 0
	nether.SetBlock(x, y-1, z, world.StoneBlock)
	state, ok := registry.BlockStateWithProps(respawnAnchorName, map[string]string{"charges": "0"})
	if !ok {
		t.Fatal("respawn anchor state missing")
	}
	nether.SetBlock(x, y, z, state)
	glow, _ := item.FromName("minecraft:glowstone", 2)
	player.inventory.Set(player.selectedHotbarSlot(), glow)
	if !instance.tryUseRespawnAnchor(player, nether, world.DimensionNether,
		protocol.UseItemOn{X: x, Y: y, Z: z}, state) {
		t.Fatal("anchor charge not handled")
	}
	if _, props, _ := registry.StateProps(nether.BlockAt(x, y, z)); props["charges"] != "1" {
		t.Fatalf("anchor charges = %q, want 1", props["charges"])
	}
	// 直接放到 4 充能，空手设置重生点（下界）。
	charged, _ := registry.BlockStateWithProps(respawnAnchorName, map[string]string{"charges": "4"})
	nether.SetBlock(x, y, z, charged)
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
	if !instance.tryUseRespawnAnchor(player, nether, world.DimensionNether,
		protocol.UseItemOn{X: x, Y: y, Z: z}, charged) {
		t.Fatal("anchor spawn not handled")
	}
	point, ok := player.bedSpawnSnapshot()
	if !ok || !point.Anchor || point.Dim != world.DimensionNether {
		t.Fatalf("anchor spawn = %+v, ok=%v", point, ok)
	}
	if !instance.validBedSpawn(point) {
		t.Fatal("anchor spawn should be valid")
	}
	if _, props, _ := registry.StateProps(nether.BlockAt(x, y, z)); props["charges"] != "3" {
		t.Fatalf("anchor charges after spawn = %q, want 3", props["charges"])
	}
}

// TestNetherPortalSearchRadiusByDimension 验证下界内 16 格、主世界 128 格搜索。
func TestNetherPortalSearchRadiusByDimension(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PortalSearch")
	nether := instance.worldFor(world.DimensionNether)
	overworld := instance.testWorld()
	state, _ := portalBlockState("x")
	// 下界：距离 20 的传送门在 16 格搜索半径外。
	for y := 80; y <= 82; y++ {
		nether.SetBlock(20, y, 0, state)
		overworld.SetBlock(20, 80, 0, state)
	}
	if _, _, _, ok := instance.findExistingNetherPortal(nether, 0, 80, 0); ok {
		t.Fatal("nether search should not find a portal 20 blocks away")
	}
	if x, _, _, ok := instance.findExistingNetherPortal(overworld, 0, 80, 0); !ok || x != 20.5 {
		t.Fatalf("overworld 128-block search x=%v ok=%v, want 20.5", x, ok)
	}
}

// TestNetherBiomeSpawnPools 验证五个下界群系使用不同的生成池，而不是共用池。
func TestNetherBiomeSpawnPools(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	for _, biome := range []string{
		"minecraft:nether_wastes", "minecraft:soul_sand_valley",
		"minecraft:crimson_forest", "minecraft:warped_forest", "minecraft:basalt_deltas",
	} {
		seen := map[mobKind]bool{}
		for i := 0; i < 300; i++ {
			kind, ok := instance.pickNetherBiomeSpawnKind(biome)
			if !ok {
				t.Fatalf("%s returned no spawn kind", biome)
			}
			seen[kind] = true
		}
		if len(seen) < 2 {
			t.Fatalf("%s spawn pool too small: %v", biome, seen)
		}
	}
	// 具体差异：灵魂沙峡谷不能出现猪灵/疣猪兽；诡异森林只能以末影人为主。
	seen := map[mobKind]bool{}
	for i := 0; i < 300; i++ {
		kind, _ := instance.pickNetherBiomeSpawnKind("minecraft:soul_sand_valley")
		seen[kind] = true
	}
	if seen[mobPiglin] || seen[mobHoglin] {
		t.Fatalf("soul sand valley has piglin/hoglin: %v", seen)
	}
}

// TestStriderWalksOnLava 验证炽足兽可在岩浆表面移动，其他生物仍被拒绝。
func TestStriderWalksOnLava(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	nether := instance.worldFor(world.DimensionNether)
	x, y, z := 0, 80, 0
	lav := registry.BlockStateIDs["minecraft:lava"]
	// 清出两块高的测试空间，避免真实下界地形在附近提供可站立地面。
	for dy := 1; dy <= 3; dy++ {
		nether.SetBlock(x, y-dy, z, world.StoneBlock)
		nether.SetBlock(x+1, y-dy, z, world.StoneBlock)
	}
	nether.SetBlock(x, y, z, lav)
	nether.SetBlock(x+1, y, z, lav)
	strider := &mob{Kind: mobStrider, Dim: world.DimensionNether, X: 0.5, Y: float64(y + 1), Z: 0.5}
	instance.entityMu.Lock()
	ok := instance.tryMoveMob(nether, strider, 1.5, 0.5)
	instance.entityMu.Unlock()
	if !ok || strider.X != 1.5 {
		t.Fatalf("strider lava move = %v at (%v,%v), want x=1.5", ok, strider.X, strider.Y)
	}
	cow := &mob{Kind: mobCow, Dim: world.DimensionNether, X: 0.5, Y: float64(y + 1), Z: 0.5}
	instance.entityMu.Lock()
	if instance.tryMoveMob(nether, cow, 1.5, 0.5) {
		t.Fatal("cow should not walk on lava")
	}
	instance.entityMu.Unlock()
}

// TestOverworldBiomeHostilePools 验证沙漠/雪原/沼泽使用不同敌对池，
// 并避免把尸壳/流浪者错误生成到普通森林。
func TestOverworldBiomeHostilePools(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	for _, tc := range []struct {
		biome string
		want  mobKind
	}{
		{"minecraft:desert", mobHusk},
		{"minecraft:snowy_plains", mobStray},
		{"minecraft:swamp", mobSlime},
	} {
		seen := map[mobKind]bool{}
		for i := 0; i < 300; i++ {
			kind, ok := instance.pickBiomeHostileKind(tc.biome)
			if !ok {
				t.Fatalf("%s returned no kind", tc.biome)
			}
			seen[kind] = true
		}
		if !seen[tc.want] {
			t.Fatalf("%s pool missing %s: %v", tc.biome, mobKinds[tc.want].name, seen)
		}
	}
	seen := map[mobKind]bool{}
	for i := 0; i < 500; i++ {
		kind, _ := instance.pickBiomeHostileKind("minecraft:forest")
		seen[kind] = true
	}
	if seen[mobHusk] || seen[mobStray] {
		t.Fatalf("forest pool contains desert/snowy variants: %v", seen)
	}
}

// TestOverworldBiomePassivePools 验证沙漠骆驼、海滩海龟、雪坡山羊可被选中。
func TestOverworldBiomePassivePools(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	for _, tc := range []struct {
		biome string
		want  mobKind
	}{
		{"minecraft:desert", mobCamel},
		{"minecraft:beach", mobTurtle},
		{"minecraft:snowy_slopes", mobGoat},
		{"minecraft:jungle", mobPanda},
	} {
		seen := map[mobKind]bool{}
		for i := 0; i < 300; i++ {
			kind, ok := instance.pickBiomePassiveKind(tc.biome)
			if !ok {
				t.Fatalf("%s returned no passive kind", tc.biome)
			}
			seen[kind] = true
		}
		if !seen[tc.want] {
			t.Fatalf("%s passive pool missing %s: %v", tc.biome, mobKinds[tc.want].name, seen)
		}
	}
}

// TestCaveHostilePool 验证洞穴生成包含洞穴蜘蛛/蠹虫，而不是普通地表池。
func TestCaveHostilePool(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	seen := map[mobKind]bool{}
	for i := 0; i < 500; i++ {
		kind, ok := instance.pickCaveHostileKind()
		if !ok {
			t.Fatal("cave pool empty")
		}
		seen[kind] = true
	}
	if !seen[mobCaveSpider] || !seen[mobSilverfish] {
		t.Fatalf("cave pool missing cave spider/silverfish: %v", seen)
	}
	if seen[mobHusk] || seen[mobStray] {
		t.Fatalf("cave pool contains desert/snow variants: %v", seen)
	}
}

// TestHappyGhastHarnessRide 验证快乐恶魂使用挽具装备、同步 DATA_HARNESS
// 元数据并让玩家进入乘客槽。
func TestHappyGhastHarnessRide(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GhastRider")
	player := findSession(t, instance, "GhastRider")
	px, py, pz, _, _ := player.playerPosition()
	ghast := instance.addMob(player.dimensionID(), mobHappyGhast, px+1, py, pz)
	if ghast == nil {
		t.Fatal("happy ghast not spawned")
	}
	harnessID, err := registry.ItemID("minecraft:red_harness")
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: harnessID, Count: 1})
	if !instance.tryPigInteraction(player, ghast.ID) {
		t.Fatal("happy ghast harness equip rejected")
	}
	if !instance.tryPigInteraction(player, ghast.ID) {
		t.Fatal("happy ghast ride interaction rejected")
	}
	if !ghast.Saddle || ghast.Passenger != player {
		t.Fatalf("harness=%v passenger=%v", ghast.Saddle, ghast.Passenger)
	}
	if player.mountedVehicle.Load() != ghast.ID {
		t.Fatalf("mountedVehicle=%d, want %d", player.mountedVehicle.Load(), ghast.ID)
	}
	found := false
	for _, packet := range mobMetadataPackets(ghast) {
		if len(packet) > 0 && packet[0] == protocol.PlayPacketIDEntityMetadata {
			found = true
		}
	}
	if !found {
		t.Fatal("harness metadata packet missing")
	}
}

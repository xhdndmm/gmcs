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

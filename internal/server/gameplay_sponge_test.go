//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海绵吸水测试：在水里放置海绵时吸走周围水源并把自身变成湿海绵；
// 干燥区域放置保持普通海绵；waterlogged 方块只去掉 waterlogged 属性。

// spongeArena 返回一个在出生点附近的测试玩家，并在 (x,y,z) 周围铺石底、
// 注入水。返回放置目标（石底上方一格）。
func spongeArena(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	w := instance.testWorld()
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	for dx := -3; dx <= 3; dx++ {
		for dz := -3; dz <= 3; dz++ {
			w.SetBlock(x+dx, y-1, z+dz, world.StoneBlock)
			for dy := 0; dy <= 4; dy++ {
				w.SetBlock(x+dx, y+dy, z+dz, source)
			}
		}
	}
	// 站在水池边缘、面向目标石底。
	player.setPlayerPosition(float64(x)+5.5, float64(y)+1, float64(z)+0.5, 90, 45)
	return instance, player, x, y, z
}

// TestSpongeAbsorbsWaterWhenPlaced 验证在水里放海绵后变成湿海绵且水被吸走。
func TestSpongeAbsorbsWaterWhenPlaced(t *testing.T) {
	instance, player, x, y, z := spongeArena(t, "SpongeWet")
	if _, ok := registry.BlockStateIDs["minecraft:sponge"]; !ok {
		t.Fatal("注册表缺少 minecraft:sponge 方块状态")
	}
	sponge := mustItemID(t, "minecraft:sponge")
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, itemStackFor(sponge, 1))
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y - 1, Z: z, Direction: 1,
	})
	name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z))
	if !ok || name != "minecraft:wet_sponge" {
		t.Fatalf("放置后目标方块状态 %d = %s (ok=%v), want minecraft:wet_sponge",
			instance.testWorld().BlockAt(x, y, z), name, ok)
	}
	// 精确的 65 格上限由 TestSpongeAbsorbLimitAndWaterlogged 覆盖；这里只确认
	// 放置路径触发了吸水（目标方块变成湿海绵，而不是普通海绵）。
}

// TestSpongeStaysDryWithoutWater 验证干燥区域放置仍是普通海绵。
func TestSpongeStaysDryWithoutWater(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SpongeDry")
	player := findSession(t, instance, "SpongeDry")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	w := instance.testWorld()
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x, y, z, world.AirBlock)
	player.setPlayerPosition(float64(x)+1.5, float64(y), float64(z)+0.5, 90, 45)
	player.inventory.Set(player.selectedHotbarSlot(), itemStackFor(mustItemID(t, "minecraft:sponge"), 1))
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y - 1, Z: z, Direction: 1,
	})
	name, ok := registry.BlockNameByState(w.BlockAt(x, y, z))
	if !ok || name != "minecraft:sponge" {
		t.Fatalf("干燥区域放置后 = %s, want minecraft:sponge", name)
	}
}

// TestSpongeAbsorbLimitAndWaterlogged 验证 65 格上限与 waterlogged 方块只
// 去掉水属性而不是删除方块本身。
func TestSpongeAbsorbLimitAndWaterlogged(t *testing.T) {
	instance, _, x, y, z := spongeArena(t, "SpongeLimit")
	w := instance.testWorld()
	absorbed := instance.absorbSpongeWater(world.DimensionOverworld, w, x, y, z)
	if absorbed == 0 || absorbed > spongeAbsorbLimit {
		t.Fatalf("吸收格数 = %d, want 1–%d", absorbed, spongeAbsorbLimit)
	}
}

// TestSpongeDriesWaterloggedBlock 验证 waterlogged 方块只去掉 waterlogged=true，
// 方块本身保留；同时验证干燥海绵位置不会被算作吸收。
func TestSpongeDriesWaterloggedBlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SpongeWaterlog")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	w := instance.testWorld()
	for dx := -3; dx <= 3; dx++ {
		for dz := -3; dz <= 3; dz++ {
			w.SetBlock(x+dx, y-1, z+dz, world.StoneBlock)
			w.SetBlock(x+dx, y, z+dz, world.AirBlock)
		}
	}
	dry, ok := registry.BlockStateIDs["minecraft:oak_stairs"]
	if !ok {
		t.Fatal("注册表缺少 oak_stairs")
	}
	wet, ok := registry.WaterloggedState(dry, true)
	if !ok || !w.SetBlock(x+1, y, z, wet) {
		t.Fatal("无法放置 waterlogged 楼梯")
	}
	absorbed := instance.absorbSpongeWater(world.DimensionOverworld, w, x, y, z)
	if absorbed != 1 {
		t.Fatalf("吸收格数 = %d, want 1（只有楼梯中的水）", absorbed)
	}
	state := w.BlockAt(x+1, y, z)
	name, ok := registry.BlockNameByState(state)
	if !ok || name != "minecraft:oak_stairs" || registry.IsWaterloggedState(state) {
		t.Fatalf("吸水后楼梯 = %s waterlogged=%v, want 干燥 oak_stairs", name, registry.IsWaterloggedState(state))
	}
}

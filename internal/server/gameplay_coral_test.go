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

// 珊瑚脱水测试：无水的活珊瑚在计划刻后变成 dead_ 珊瑚；有相邻水时保持。

// coralArena 返回石底、空中的放置目标和玩家。
func coralArena(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	w := instance.testWorld()
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x, y, z, world.AirBlock)
	player.setPlayerPosition(float64(x)+1.5, float64(y), float64(z)+0.5, 90, 45)
	return instance, player, x, y, z
}

// TestCoralDiesWithoutWater 验证活珊瑚在无水计划刻后变成 dead_ 珊瑚。
func TestCoralDiesWithoutWater(t *testing.T) {
	instance, player, x, y, z := coralArena(t, "CoralDry")
	itemID := mustItemID(t, "minecraft:tube_coral_block")
	player.inventory.Set(player.selectedHotbarSlot(), itemStackFor(itemID, 1))
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y - 1, Z: z, Direction: 1,
	})
	for i := 0; i < 150; i++ {
		instance.tickRedstone()
	}
	name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z))
	if !ok || name != "minecraft:dead_tube_coral_block" {
		t.Fatalf("无水珊瑚 = %s (ok=%v), want dead_tube_coral_block", name, ok)
	}
}

// TestCoralStaysAliveWithWater 验证相邻水使珊瑚保持存活。
func TestCoralStaysAliveWithWater(t *testing.T) {
	instance, player, x, y, z := coralArena(t, "CoralWet")
	itemID := mustItemID(t, "minecraft:tube_coral_block")
	player.inventory.Set(player.selectedHotbarSlot(), itemStackFor(itemID, 1))
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y - 1, Z: z, Direction: 1,
	})
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	instance.testWorld().SetBlock(x+1, y, z, water)
	for i := 0; i < 150; i++ {
		instance.tickRedstone()
	}
	name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z))
	if name != "minecraft:tube_coral_block" {
		t.Fatalf("有水珊瑚 = %s, want tube_coral_block", name)
	}
}

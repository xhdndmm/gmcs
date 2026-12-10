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

// 湿海绵在下界放置即变干（原版 WetSpongeBlock.onPlace）；主世界保持湿海绵。

// wetSpongePlacement 在指定维度放置湿海绵并返回目标方块状态。
func wetSpongePlacement(t *testing.T, dim world.Dimension) uint16 {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WetSponge")
	player := findSession(t, instance, "WetSponge")
	w := instance.worldFor(dim)
	x, y, z := 0, 66, 0
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x, y, z, world.AirBlock)
	item := itemStackFor(mustItemID(t, "minecraft:wet_sponge"), 1)
	player.inventory.Set(player.selectedHotbarSlot(), item)
	player.setDimension(dim)
	player.setPlayerPosition(float64(x)+1.5, float64(y), float64(z)+0.5, 90, 45)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y - 1, Z: z, Direction: 1,
	})
	return w.BlockAt(x, y, z)
}

// TestWetSpongeDriesInNether 验证下界放置湿海绵后变成普通海绵。
func TestWetSpongeDriesInNether(t *testing.T) {
	state := wetSpongePlacement(t, world.DimensionNether)
	name, ok := registry.BlockNameByState(state)
	if !ok || name != "minecraft:sponge" {
		t.Fatalf("下界放置湿海绵后 = %s (ok=%v), want minecraft:sponge", name, ok)
	}
}

// TestWetSpongeStaysWetInOverworld 验证主世界放置湿海绵仍是湿海绵。
func TestWetSpongeStaysWetInOverworld(t *testing.T) {
	state := wetSpongePlacement(t, world.DimensionOverworld)
	name, ok := registry.BlockNameByState(state)
	if !ok || name != "minecraft:wet_sponge" {
		t.Fatalf("主世界放置湿海绵后 = %s (ok=%v), want minecraft:wet_sponge", name, ok)
	}
}

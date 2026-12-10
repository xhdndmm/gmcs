//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 火焰箭点燃 TNT 测试：Flame 箭命中 TNT 方块时移除方块并生成点燃的 TNT
// 实体；普通箭命中不点燃、保留 TNT 方块。

// tntArrowArena 清出一块平地并在 (x+3, y, z) 放 TNT，返回坐标与玩家。
func tntArrowArena(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	w := instance.testWorld()
	for dx := -1; dx <= 5; dx++ {
		for dz := -1; dz <= 1; dz++ {
			w.SetBlock(x+dx, y-1, z+dz, world.StoneBlock)
			for dy := 0; dy <= 3; dy++ {
				w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock)
			}
		}
	}
	state, ok := registry.BlockStateIDs["minecraft:tnt"]
	if !ok || !w.SetBlock(x+3, y, z, state) {
		t.Fatal("无法放置 TNT")
	}
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	return instance, player, x + 3, y, z
}

// fireTestArrowAt 在 TNT 正上方生成一支水平飞行箭。
func fireTestArrowAt(instance *Server, x, y, z int, flame bool) *arrowEntity {
	return instance.spawnArrow(world.DimensionOverworld,
		float64(x)+1.5, float64(y)+0.5, float64(z)+0.5,
		-0.6, 0, 0, 0, 0, 0, flame, 0)
}

// TestFlameArrowIgnitesTNT 验证火焰箭命中 TNT 后生成点燃实体。
func TestFlameArrowIgnitesTNT(t *testing.T) {
	instance, _, x, y, z := tntArrowArena(t, "FlameTNT")
	if !instance.tntsEnabled || !instance.arrowsEnabled {
		t.Skip("TNT or arrow system disabled")
	}
	if fireTestArrowAt(instance, x, y, z, true) == nil {
		t.Fatal("火焰箭没有生成")
	}
	for tick := 0; tick < 40; tick++ {
		instance.tick()
		if instance.testWorld().BlockAt(x, y, z) == world.AirBlock {
			break
		}
	}
	if got := instance.testWorld().BlockAt(x, y, z); got != world.AirBlock {
		t.Fatal("火焰箭没有移除 TNT 方块")
	}
	instance.entityMu.Lock()
	count := len(instance.tnts)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("点燃的 TNT 数量 = %d, want 1", count)
	}
}

// TestPlainArrowDoesNotIgniteTNT 验证普通箭命中后 TNT 方块保持不变。
func TestPlainArrowDoesNotIgniteTNT(t *testing.T) {
	instance, _, x, y, z := tntArrowArena(t, "PlainTNT")
	if !instance.tntsEnabled || !instance.arrowsEnabled {
		t.Skip("TNT or arrow system disabled")
	}
	state := instance.testWorld().BlockAt(x, y, z)
	if fireTestArrowAt(instance, x, y, z, false) == nil {
		t.Fatal("普通箭没有生成")
	}
	for tick := 0; tick < 40; tick++ {
		instance.tick()
	}
	if got := instance.testWorld().BlockAt(x, y, z); got != state {
		t.Fatal("普通箭不应点燃/移除 TNT")
	}
	instance.entityMu.Lock()
	count := len(instance.tnts)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("普通箭生成了 %d 个点燃 TNT", count)
	}
}

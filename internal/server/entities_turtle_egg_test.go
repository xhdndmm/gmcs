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

// 海龟蛋孵化测试：随机刻推进 hatch 0→2，孵化幼年海龟；多枚蛋孵化后
// eggs 减 1，最后一枚孵化移除方块。

// TestTurtleEggHatchesBabyTurtle 验证单枚蛋经过 3 次随机刻后孵化并移除。
func TestTurtleEggHatchesBabyTurtle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TurtleEgg")
	player := findSession(t, instance, "TurtleEgg")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	w := instance.testWorld()
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x, y, z, world.AirBlock)
	player.setPlayerPosition(float64(x)+1.5, float64(y), float64(z)+0.5, 90, 45)
	eggItem := mustItemID(t, "minecraft:turtle_egg")
	player.inventory.Set(player.selectedHotbarSlot(), itemStackFor(eggItem, 1))
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y - 1, Z: z, Direction: 1,
	})
	state := w.BlockAt(x, y, z)
	if name, _ := registry.BlockNameByState(state); name != turtleEggBlockName {
		t.Fatalf("放置后 = %s, want turtle_egg", name)
	}
	if _, _, ok := turtleEggStateInfo(state); !ok {
		t.Fatal("海龟蛋状态无法解析")
	}
	instance.farmMu.Lock()
	_, registered := instance.crops[containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}]
	instance.farmMu.Unlock()
	if !registered {
		t.Fatal("海龟蛋放置后没有登记随机刻")
	}

	for i := 0; i < 3; i++ {
		if !instance.turtleEggRandomTick(w, world.DimensionOverworld, x, y, z, w.BlockAt(x, y, z)) {
			t.Fatalf("第 %d 次随机刻没有推进", i)
		}
	}
	if got := w.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("孵化后方块 = %d, want 空气", got)
	}
	if count := countMobsOfKind(instance, mobTurtle); count != 1 {
		t.Fatalf("幼年海龟数量 = %d, want 1", count)
	}
}

// TestTurtleEggDecrementsMultipleEggs 验证 4 枚蛋首次孵化后剩 3 枚、hatch=0。
func TestTurtleEggDecrementsMultipleEggs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TurtleEggMulti")
	x, y, z := spawnAreaBlock(t, instance, 4, 0)
	w := instance.testWorld()
	eggs, ok := turtleEggState(4, 0)
	if !ok || !w.SetBlock(x, y, z, eggs) {
		t.Fatal("无法放置 4 枚海龟蛋")
	}
	for i := 0; i < 3; i++ {
		instance.turtleEggRandomTick(w, world.DimensionOverworld, x, y, z, w.BlockAt(x, y, z))
	}
	remaining, hatch, ok := turtleEggStateInfo(w.BlockAt(x, y, z))
	if !ok || remaining != 3 || hatch != 0 {
		t.Fatalf("首次孵化后 eggs=%d hatch=%d ok=%v, want 3/0", remaining, hatch, ok)
	}
	if count := countMobsOfKind(instance, mobTurtle); count != 1 {
		t.Fatalf("幼年海龟数量 = %d, want 1", count)
	}
}

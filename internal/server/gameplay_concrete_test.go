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

// 混凝土粉末遇水测试：直接放入水中、或下落接触水时凝固为对应混凝土方块。

// concreteArena 在出生点旁准备石底和水面，返回水面坐标与玩家。
func concreteArena(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	w := instance.testWorld()
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	w.SetBlock(x, y-1, z, world.StoneBlock)
	w.SetBlock(x, y, z, water)
	player.setPlayerPosition(float64(x)+1.5, float64(y), float64(z)+0.5, 90, 45)
	return instance, player, x, y, z
}

// TestConcretePowderHardensWhenPlacedInWater 验证水中的混凝土粉末直接凝固。
func TestConcretePowderHardensWhenPlacedInWater(t *testing.T) {
	instance, player, x, y, z := concreteArena(t, "ConcretePlace")
	powder := mustItemID(t, "minecraft:white_concrete_powder")
	player.inventory.Set(player.selectedHotbarSlot(), itemStackFor(powder, 1))
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y - 1, Z: z, Direction: 1,
	})
	name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z))
	if !ok || name != "minecraft:white_concrete" {
		t.Fatalf("水中放置粉末后 = %s (ok=%v), want white_concrete", name, ok)
	}
}

// TestFallingConcretePowderHardensOnWater 验证下落的粉末在水面凝固成方块，
// 不留下物品掉落。
func TestFallingConcretePowderHardensOnWater(t *testing.T) {
	instance, _, x, y, z := concreteArena(t, "ConcreteFall")
	w := instance.testWorld()
	powder, ok := registry.BlockStateIDs["minecraft:orange_concrete_powder"]
	if !ok {
		t.Skip("缺少 orange_concrete_powder 状态")
	}
	w.SetBlock(x, y+1, z, world.AirBlock)
	w.SetBlock(x, y+2, z, world.AirBlock)
	w.SetBlock(x, y+3, z, powder)
	if !instance.tryStartFallingAt(w, world.DimensionOverworld, x, y+3, z) {
		t.Fatal("粉末没有转为下落方块")
	}
	for tick := 0; tick < 80; tick++ {
		instance.tickFallingBlocks()
		if name, _ := registry.BlockNameByState(w.BlockAt(x, y+1, z)); name == "minecraft:orange_concrete" {
			break
		}
	}
	name, ok := registry.BlockNameByState(w.BlockAt(x, y+1, z))
	if !ok || name != "minecraft:orange_concrete" {
		t.Fatalf("下落粉末落点 = %s (ok=%v), want orange_concrete", name, ok)
	}
	instance.entityMu.Lock()
	dropped := 0
	for _, entity := range instance.items {
		if entity.Stack.ItemID == mustItemID(t, "minecraft:orange_concrete_powder") {
			dropped++
		}
	}
	instance.entityMu.Unlock()
	if dropped != 0 {
		t.Fatalf("凝固后仍掉落 %d 个粉末物品", dropped)
	}
}

// TestConcretePowderHardensNextToWater 验证放在水旁也会凝固。
func TestConcretePowderHardensNextToWater(t *testing.T) {
	instance, player, x, y, z := concreteArena(t, "ConcreteNext")
	w := instance.testWorld()
	w.SetBlock(x, y, z, world.AirBlock)
	water, _ := fluidSourceState(waterBlockName)
	w.SetBlock(x+1, y, z, water)
	powder := mustItemID(t, "minecraft:lime_concrete_powder")
	player.inventory.Set(player.selectedHotbarSlot(), itemStackFor(powder, 1))
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y - 1, Z: z, Direction: 1,
	})
	name, ok := registry.BlockNameByState(w.BlockAt(x, y, z))
	if !ok || name != "minecraft:lime_concrete" {
		t.Fatalf("水旁粉末 = %s (ok=%v), want lime_concrete", name, ok)
	}
}

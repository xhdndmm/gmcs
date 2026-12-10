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

// 蜡烛蛋糕测试：完整蛋糕放蜡烛生成未点燃的 candle_cake、打火石点燃、
// 空手吃一片时蜡烛掉落并变回 bites=1 的蛋糕、破坏只掉蜡烛。

// candleCakeArena 在出生点旁放一个完整蛋糕并把玩家放到交互距离。
func candleCakeArena(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	x, y, z := spawnAreaBlock(t, instance, 2, 0)
	cake, ok := registry.BlockStateIDs["minecraft:cake"]
	if !ok || !instance.testWorld().SetBlock(x, y, z, cake) {
		t.Fatal("无法放置蛋糕")
	}
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	return instance, player, x, y, z
}

// countItemDrops 汇总世界中指定物品的掉落数量。
func countItemDrops(instance *Server, name string) int32 {
	id, err := registry.ItemID(name)
	if err != nil {
		return 0
	}
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	total := int32(0)
	for _, dropped := range instance.items {
		if dropped.Stack.ItemID == id {
			total += dropped.Stack.Count
		}
	}
	return total
}

// TestPlaceCandleOnCake 验证放蜡烛后生成未点燃的 candle_cake 并消耗蜡烛。
func TestPlaceCandleOnCake(t *testing.T) {
	instance, player, x, y, z := candleCakeArena(t, "CandlePlace")
	candle, err := item.FromName("minecraft:candle", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, candle)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z))
	lit, litOK := candleCakeLitOf(instance.testWorld().BlockAt(x, y, z))
	if !ok || name != "minecraft:candle_cake" || !litOK || lit {
		t.Fatalf("放置蜡烛后 = %s lit=%v ok=%v, want candle_cake lit=false", name, lit, litOK)
	}
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("蜡烛未被消耗：%+v", got)
	}
}

// TestLightCandleCake 验证打火石点燃蜡烛蛋糕。
func TestLightCandleCake(t *testing.T) {
	instance, player, x, y, z := candleCakeArena(t, "CandleLight")
	unlit, ok := candleCakeStateWithLit("minecraft:candle_cake", false)
	if !ok || !instance.testWorld().SetBlock(x, y, z, unlit) {
		t.Fatal("无法设置未点燃蜡烛蛋糕")
	}
	flint, err := item.FromName("minecraft:flint_and_steel", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), flint)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z))
	lit, litOK := candleCakeLitOf(instance.testWorld().BlockAt(x, y, z))
	if !ok || name != "minecraft:candle_cake" || !litOK || !lit {
		t.Fatalf("点燃后 = %s lit=%v ok=%v, want candle_cake lit=true", name, lit, litOK)
	}
}

// TestEatCandleCakeDropsCandle 验证吃一片后蛋糕变 bites=1，蜡烛掉落一次。
func TestEatCandleCakeDropsCandle(t *testing.T) {
	instance, player, x, y, z := candleCakeArena(t, "CandleEat")
	cakeState, ok := candleCakeStateWithLit("minecraft:candle_cake", false)
	if !ok || !instance.testWorld().SetBlock(x, y, z, cakeState) {
		t.Fatal("无法设置蜡烛蛋糕")
	}
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
	player.food = 10
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z))
	bites, bitesOK := cakeBitesOf(instance.testWorld().BlockAt(x, y, z))
	if !ok || name != "minecraft:cake" || !bitesOK || bites != 1 {
		t.Fatalf("吃一片后 = %s bites=%v ok=%v, want cake bites=1", name, bites, bitesOK)
	}
	if dropped := countItemDrops(instance, "minecraft:candle"); dropped != 1 {
		t.Fatalf("蜡烛掉落 = %d, want 1", dropped)
	}
	if player.food != 12 {
		t.Fatalf("吃一片后 food = %d, want 12", player.food)
	}
}

// TestBreakCandleCakeDropsOnlyCandle 验证破坏蜡烛蛋糕只掉蜡烛，不掉蛋糕。
func TestBreakCandleCakeDropsOnlyCandle(t *testing.T) {
	instance, player, x, y, z := candleCakeArena(t, "CandleBreak")
	cakeState, ok := candleCakeStateWithLit("minecraft:white_candle_cake", false)
	if !ok || !instance.testWorld().SetBlock(x, y, z, cakeState) {
		t.Fatal("无法设置白色蜡烛蛋糕")
	}
	w := instance.testWorld()
	if instance.playerBreakHooks(player, world.DimensionOverworld, w, x, y, z, cakeState) {
		t.Fatal("蜡烛蛋糕破坏不应由活塞钩子处理")
	}
	if dropped := countItemDrops(instance, "minecraft:white_candle"); dropped != 1 {
		t.Fatalf("白色蜡烛掉落 = %d, want 1", dropped)
	}
	if dropped := countItemDrops(instance, "minecraft:cake"); dropped != 0 {
		t.Fatalf("蜡烛蛋糕破坏了 %d 个蛋糕，want 0", dropped)
	}
	// 位置和玩家站位仅用于避免编译器/测试辅助误用。
}

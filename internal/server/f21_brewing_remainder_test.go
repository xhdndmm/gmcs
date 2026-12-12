//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// f21BrewDroppedCount 统计世界中指定物品的掉落数量。
func f21BrewDroppedCount(instance *Server, itemID int32) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var count int32
	for _, entity := range instance.items {
		if entity.Stack.ItemID == itemID {
			count += entity.Stack.Count
		}
	}
	return count
}

// f21BrewRunDragonBreath 放置酿造台，放入喷溅药水与 count 个龙息，并推进
// 到一轮酿造完成。
func f21BrewRunDragonBreath(t *testing.T, name string, count int32) (*Server, *brewingState, int32, int32) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	splash := mustItemID(t, "minecraft:splash_potion")
	breath := mustItemID(t, "minecraft:dragon_breath")
	blaze := mustItemID(t, "minecraft:blaze_powder")
	_, _, _, state := placeBrewingStand(t, instance)
	state.mu.Lock()
	state.slots[0] = item.Stack{ItemID: splash, Count: 1, PotionID: registry.PotionSwiftness + 1}
	state.slots[3] = item.Stack{ItemID: breath, Count: count}
	state.slots[4] = item.Stack{ItemID: blaze, Count: 1}
	state.mu.Unlock()
	for i := 0; i < brewingTimeTicks+1; i++ {
		instance.tickBrewingStands()
	}
	return instance, state, breath, mustItemID(t, "minecraft:lingering_potion")
}

// TestF21BrewingDragonBreathRemainderInSlot 验证最后一瓶龙息酿造完成后，
// 材料槽变为玻璃瓶，产物为滞留药水。依据 1.21.11
// BrewingStandBlockEntity.doBrew：shrink(1) 后 getCraftingRemainder()，材料
// 槽空时剩余物留在槽内；龙息注册 craftRemainder(GLASS_BOTTLE)。
func TestF21BrewingDragonBreathRemainderInSlot(t *testing.T) {
	instance, state, _, lingering := f21BrewRunDragonBreath(t, "F21BrewRemainderLast", 1)
	glass := mustItemID(t, "minecraft:glass_bottle")
	state.mu.Lock()
	ingredient := state.slots[3]
	bottle := state.slots[0]
	state.mu.Unlock()
	if ingredient.ItemID != glass || ingredient.Count != 1 {
		t.Fatalf("材料槽 = %+v, want 1 个玻璃瓶", ingredient)
	}
	if bottle.ItemID != lingering {
		t.Fatalf("产物 = %+v, want 滞留药水", bottle)
	}
	if got := f21BrewDroppedCount(instance, glass); got != 0 {
		t.Fatalf("最后一瓶龙息的玻璃瓶不应掉到世界，掉落数 = %d", got)
	}
}

// TestF21BrewingDragonBreathRemainderDrops 验证材料槽仍有多瓶龙息时，本轮
// 产生的玻璃瓶掉到世界，材料槽只减少 1 个（原版 doBrew 的
// Containers.dropItemStack 分支）。
func TestF21BrewingDragonBreathRemainderDrops(t *testing.T) {
	instance, state, breath, _ := f21BrewRunDragonBreath(t, "F21BrewRemainderDrop", 2)
	glass := mustItemID(t, "minecraft:glass_bottle")
	state.mu.Lock()
	ingredient := state.slots[3]
	state.mu.Unlock()
	if ingredient.ItemID != breath || ingredient.Count != 1 {
		t.Fatalf("材料槽 = %+v, want 剩余 1 个龙息", ingredient)
	}
	if got := f21BrewDroppedCount(instance, glass); got != 1 {
		t.Fatalf("世界中的玻璃瓶掉落数 = %d, want 1", got)
	}
}

// TestF21BrewingIngredientRemainderTable 验证当前酿造材料只给龙息配置了
// 剩余物；下界疣等普通材料仍直接消耗。
func TestF21BrewingIngredientRemainderTable(t *testing.T) {
	breath := mustItemID(t, "minecraft:dragon_breath")
	glass := mustItemID(t, "minecraft:glass_bottle")
	wart := mustItemID(t, "minecraft:nether_wart")
	if got, ok := brewingIngredientRemainder(breath); !ok || got != glass {
		t.Fatalf("龙息剩余物 = (%d, %v), want (%d, true)", got, ok, glass)
	}
	if _, ok := brewingIngredientRemainder(wart); ok {
		t.Fatal("下界疣不应有 crafting remainder")
	}
}

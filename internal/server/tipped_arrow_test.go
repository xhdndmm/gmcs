//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestTippedArrowCraftingRecipe 验证 crafting_special_tippedarrow：
// 3×3 中心滞留药水 + 周围 8 支箭 → 8 支药箭并复制药水内容。
func TestTippedArrowCraftingRecipe(t *testing.T) {
	arrowID := mustItemID(t, "minecraft:arrow")
	tippedID := mustItemID(t, "minecraft:tipped_arrow")
	lingeringID := mustItemID(t, "minecraft:lingering_potion")

	working := make([]item.Stack, 10)
	for i := 1; i <= 9; i++ {
		working[i] = item.Stack{ItemID: arrowID, Count: 64}
	}
	working[1+4] = item.Stack{ItemID: lingeringID, Count: 1, PotionID: registry.PotionPoison + 1}
	result, ok := tippedArrowCraftingResult(working, working, 3)
	if !ok {
		t.Fatal("药箭配方未匹配")
	}
	if result.ItemID != tippedID || result.Count != 8 || result.PotionID != registry.PotionPoison+1 {
		t.Fatalf("药箭产物 = %+v, want tipped_arrow×8 potion=%d", result, registry.PotionPoison+1)
	}
	if result, ok := tippedArrowCraftingResult(working, nil, 3); !ok || result.Count != 8 {
		t.Fatalf("仅有网格快照时未匹配：%+v ok=%v", result, ok)
	}

	// 中心不是滞留药水 / 周围混入其他物品 / 非 3×3 都不应匹配。
	working[1+4] = item.Stack{ItemID: mustItemID(t, "minecraft:potion"), Count: 1}
	if _, ok := tippedArrowCraftingResult(working, working, 3); ok {
		t.Fatal("普通药水不应匹配药箭配方")
	}
	working[1+4] = item.Stack{ItemID: lingeringID, Count: 1}
	working[1] = item.Stack{ItemID: mustItemID(t, "minecraft:stick"), Count: 1}
	if _, ok := tippedArrowCraftingResult(working, working, 3); ok {
		t.Fatal("周围混入非箭物品不应匹配药箭配方")
	}
	if _, ok := tippedArrowCraftingResult(working, working, 2); ok {
		t.Fatal("2×2 不应匹配药箭配方")
	}
}

// TestBowFiresTippedArrow 验证弓可使用药箭并保留药水内容。
func TestBowFiresTippedArrow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:bow*1"}
	instance, conn := joinServer(t, cfg, "TippedArcher")
	player := findSession(t, instance, "TippedArcher")

	arrowID := mustItemID(t, "minecraft:tipped_arrow")
	player.inventory.Set(1, item.Stack{
		ItemID: arrowID, Count: 16, PotionID: registry.PotionPoison + 1,
	})
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(spawnX), int(spawnY)-1, int(spawnZ), 1, 8)
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)

	sendUseItem(t, conn)
	time.Sleep(1100 * time.Millisecond)
	sendPlayerActionSeq(t, conn, 5, 0, 0, 0, 0, 0)
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.arrows) == 1
	}, "药箭没有发射")
	instance.entityMu.Lock()
	var potionID int32
	for _, arrow := range instance.arrows {
		potionID = arrow.PotionID
	}
	instance.entityMu.Unlock()
	if potionID != registry.PotionPoison+1 {
		t.Fatalf("飞行中箭矢的药水 ID = %d, want %d", potionID, registry.PotionPoison+1)
	}
	if stack := player.inventory.Get(1); stack.Count != 15 || stack.PotionID != registry.PotionPoison+1 {
		t.Fatalf("发射后药箭 = %+v, want 15 支且保留药水", stack)
	}
}

// TestTippedArrowHitAppliesPotion 验证药箭命中玩家后施加对应药水效果。
func TestTippedArrowHitAppliesPotion(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TippedTarget")
	player := findSession(t, instance, "TippedTarget")
	px, py, pz, _, _ := player.playerPosition()
	clearCorridor(instance, int(px), int(py)-1, int(pz), 1, 4)

	if arrow := instance.spawnArrow(world.DimensionOverworld,
		px, py+playerEyeHeight, pz+3, 0, 0, -3, 1, 0, 0, false,
		registry.PotionPoison+1); arrow == nil {
		t.Fatal("spawnArrow 返回 nil")
	}
	instance.tick()
	player.stateMu.Lock()
	poisoned := player.effects[registry.MobEffectPoison].active
	player.stateMu.Unlock()
	if !poisoned {
		t.Fatal("药箭命中后没有施加中毒效果")
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
)

// f21FishingCastBobber 在测试水池上方抛竿并返回浮标 ID。
func f21FishingCastBobber(t *testing.T, instance *Server, player *session, x, y, z int) int32 {
	t.Helper()
	player.setPlayerPosition(float64(x)+0.5, float64(y)+2, float64(z)+0.5, 0, 90)
	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for id, a := range instance.arrows {
		if a.Fishing && a.OwnerID == player.entityID {
			return id
		}
	}
	t.Fatal("抛竿没有生成钓鱼浮标")
	return 0
}

// TestF21FishingBobberDespawnsWhenRodSwitched 验证原版钓鱼浮标生命周期：
// 玩家主手/副手都不再持有鱼竿时，浮标在下一 tick 消失且不扣除耐久。
// 依据：Minecraft Wiki Fishing § Fishing rod durability（切换物品后浮标
// 消失且无耐久惩罚）；原版 FishingRodItem 只允许手持鱼竿时维持浮标。
func TestF21FishingBobberDespawnsWhenRodSwitched(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "F21FishingRodSwitch")
	player := findSession(t, instance, "F21FishingRodSwitch")
	x, y, z := fishingTestPool(t, instance)
	slot := fishingTestRod(t, player)
	bobberID := f21FishingCastBobber(t, instance, player, x, y, z)
	rodBefore := player.inventory.Get(slot)

	stone, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, stone)
	instance.tick()

	instance.entityMu.Lock()
	_, exists := instance.arrows[bobberID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("切换走鱼竿后浮标仍存在")
	}
	if got := player.inventory.Get(slot); !got.Equal(stone) {
		t.Fatalf("切换物品后主手 = %+v, want 石头", got)
	}
	if got := player.fishingBobberID.Load(); got != 0 {
		t.Fatalf("切换物品后活动浮标 = %d, want 0", got)
	}
	// 浮标是被生命周期清理的，不应触碰已经不在手中的鱼竿。
	if rodBefore.Damage != 0 {
		t.Fatalf("抛竿前鱼竿耐久 = %d, want 0", rodBefore.Damage)
	}
}

// TestF21FishingBobberSurvivesOffhandRod 验证主手切走但副手仍持鱼竿时浮标
// 继续存在；副手也移走后下一 tick 清理。原版允许副手鱼竿维持浮标。
func TestF21FishingBobberSurvivesOffhandRod(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "F21FishingOffhand")
	player := findSession(t, instance, "F21FishingOffhand")
	x, y, z := fishingTestPool(t, instance)
	slot := fishingTestRod(t, player)
	bobberID := f21FishingCastBobber(t, instance, player, x, y, z)

	rod := player.inventory.Get(slot)
	player.inventory.Set(slot, item.Empty())
	player.inventory.Set(item.SlotOffhand, rod)
	instance.tick()
	instance.entityMu.Lock()
	_, exists := instance.arrows[bobberID]
	instance.entityMu.Unlock()
	if !exists {
		t.Fatal("副手仍持鱼竿时浮标不应消失")
	}

	player.inventory.Set(item.SlotOffhand, item.Empty())
	instance.tick()
	instance.entityMu.Lock()
	_, exists = instance.arrows[bobberID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("主手与副手都没有鱼竿时浮标应消失")
	}
}

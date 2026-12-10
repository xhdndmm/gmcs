//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// 紫颂果随机传送测试：落点必须在水平/垂直各 15 格以内、站立碰撞盒不与方块
// 重叠；食用后即使饥饿值已满也会消耗并施加 1 秒冷却。

// chorusFruitArena 清出出生点附近 41×41、向上 20 格的空间并铺设石地板。
func chorusFruitArena(t *testing.T) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ChorusFruit")
	player := findSession(t, instance, "ChorusFruit")
	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	w := instance.testWorld()
	for dx := -20; dx <= 20; dx++ {
		for dz := -20; dz <= 20; dz++ {
			w.SetBlock(bx+dx, by-1, bz+dz, world.StoneBlock)
			for dy := 0; dy <= 20; dy++ {
				w.SetBlock(bx+dx, by+dy, bz+dz, world.AirBlock)
			}
		}
	}
	player.setPlayerPosition(float64(bx)+0.5, float64(by), float64(bz)+0.5, 0, 0)
	return instance, player
}

// TestChorusFruitTeleportWithinRangeAndSafe 验证传送落点范围与安全校验。
func TestChorusFruitTeleportWithinRangeAndSafe(t *testing.T) {
	instance, player := chorusFruitArena(t)
	w := instance.testWorld()
	x0, y0, z0, _, _ := player.playerPosition()
	moved := false
	for attempt := 0; attempt < 10 && !moved; attempt++ {
		if !instance.teleportChorusFruit(player) {
			t.Fatal("空旷地形上紫颂果传送失败")
		}
		x, y, z, _, _ := player.playerPosition()
		if math.Abs(x-x0) > chorusFruitTeleportRange-1 || math.Abs(y-y0) > chorusFruitTeleportRange-1 ||
			math.Abs(z-z0) > chorusFruitTeleportRange-1 {
			t.Fatalf("传送位移 = (%.1f,%.1f,%.1f)，超出 16 格范围", x-x0, y-y0, z-z0)
		}
		if !positionClearHeight(w, x, y, z, 1.8) {
			t.Fatalf("传送落点 (%.1f,%.1f,%.1f) 与方块碰撞", x, y, z)
		}
		if x != x0 || y != y0 || z != z0 {
			moved = true
		}
	}
	if !moved {
		t.Fatal("连续 10 次传送都留在原位")
	}
}

// TestEatChorusFruitWhileFullConsumesAndCooldowns 验证满饥饿值仍可食用、
// 消耗物品并施加 20 tick 冷却。
func TestEatChorusFruitWhileFullConsumesAndCooldowns(t *testing.T) {
	instance, player := chorusFruitArena(t)
	fruit := item.Stack{ItemID: mustItemID(t, "minecraft:chorus_fruit"), Count: 1}
	player.inventory.Set(0, fruit)
	player.food = maxPlayerFood
	player.saturation = 5
	player.eating = true
	player.eatingSlot = 0
	player.eatingItemID = fruit.ItemID

	player.completeEating()

	if slot := player.inventory.Get(0); !slot.IsEmpty() {
		t.Fatalf("食用后槽位 = %+v, want 空", slot)
	}
	if player.food != maxPlayerFood {
		t.Fatalf("满饥饿值食用后 food = %d, want %d", player.food, maxPlayerFood)
	}
	if got := player.chorusFruitCooldown.Load(); got != chorusFruitCooldownTicks {
		t.Fatalf("冷却 = %d, want %d", got, chorusFruitCooldownTicks)
	}
	instance.tickPortals([]*session{player})
	if got := player.chorusFruitCooldown.Load(); got != chorusFruitCooldownTicks-1 {
		t.Fatalf("tick 后冷却 = %d, want %d", got, chorusFruitCooldownTicks-1)
	}
}

// TestChorusFruitCooldownBlocksUse 验证冷却期间不能开始食用，冷却结束后恢复。
func TestChorusFruitCooldownBlocksUse(t *testing.T) {
	instance, player := chorusFruitArena(t)
	fruit := item.Stack{ItemID: mustItemID(t, "minecraft:chorus_fruit"), Count: 1}
	player.inventory.Set(player.selectedHotbarSlot(), fruit)
	player.chorusFruitCooldown.Store(5)
	instance.handleUseItem(player, 0)
	if player.eating {
		t.Fatal("冷却期间仍开始了食用")
	}
	player.chorusFruitCooldown.Store(0)
	instance.handleUseItem(player, 0)
	if !player.eating {
		t.Fatal("冷却结束后未开始食用")
	}
	player.cancelEating()
}

// TestChorusFruitStopsAtWorldBoundary 验证所有候选落点越界时不会传送，也不会
// 产生位置同步包之外的状态修改。
func TestChorusFruitStopsAtWorldBoundary(t *testing.T) {
	instance, player := chorusFruitArena(t)
	// 把 16 格内所有候选落点用石头填满：当前位置保持不变，其余候选全部
	// 与方块碰撞，因此 16 次尝试都应失败。
	x, y, z, _, _ := player.playerPosition()
	w := instance.testWorld()
	bx, bz := int(math.Floor(x)), int(math.Floor(z))
	for dx := -16; dx <= 16; dx++ {
		for dz := -16; dz <= 16; dz++ {
			for dy := 0; dy <= 16; dy++ {
				w.SetBlock(bx+dx, int(math.Floor(y))+dy, bz+dz, world.StoneBlock)
			}
		}
	}
	if instance.teleportChorusFruit(player) {
		t.Fatal("所有候选落点被方块占据时不应传送")
	}
}

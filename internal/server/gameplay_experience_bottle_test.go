//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
)

// 附魔之瓶（minecraft:experience_bottle）测试：右键投掷 experience_bottle
// 投射物，命中方块后碎裂并生成 3–11 点经验，生存模式消耗 1 个、创造模式不消耗，
// 不留下可拾取的瓶子掉落实体。

// experienceBottleArena 返回一名完成加入的玩家，并在脚下生成便于命中的平台。
func experienceBottleArena(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	x, y, z, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	flattenTestArea(instance, baseX, baseY, baseZ, 4)
	player.setPlayerPosition(float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5, 0, 90)
	return instance, player
}

// xpOrbTotal 汇总全部经验球的经验值（Value × Count）。
func xpOrbTotal(instance *Server) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	total := int32(0)
	for _, orb := range instance.xpOrbs {
		total += orb.Value * orb.Count
	}
	return total
}

// TestExperienceBottleBreaksIntoXP 验证垂直向下投掷命中后生成 3–11 点经验，
// 瓶子不落回物品，投射物消失。
func TestExperienceBottleBreaksIntoXP(t *testing.T) {
	instance, player := experienceBottleArena(t, "XPBottle")
	if instance.experienceBottleTypeID == 0 || !instance.arrowsEnabled {
		t.Skip("experience_bottle entity type missing")
	}
	bottle, err := item.FromName("minecraft:experience_bottle", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, bottle)
	instance.handleUseItem(player, 0)
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("生存模式投掷后槽位 = %+v, want 空", got)
	}

	var total int32
	for tick := 0; tick < 100; tick++ {
		instance.tick()
		player.stateMu.Lock()
		builtin := player.experience
		player.stateMu.Unlock()
		total = builtin + xpOrbTotal(instance)
		if total > 0 {
			break
		}
	}
	if total < 3 || total > 11 {
		t.Fatalf("附魔之瓶经验 = %d, want 3–11", total)
	}
	instance.entityMu.Lock()
	bottles := 0
	for _, drop := range instance.items {
		if drop.Stack.ItemID == bottle.ItemID {
			bottles++
		}
	}
	remaining := 0
	for _, arrow := range instance.arrows {
		if arrow.ExperienceBottle {
			remaining++
		}
	}
	instance.entityMu.Unlock()
	if bottles != 0 {
		t.Fatalf("附魔之瓶碎裂后掉落了 %d 个物品，want 0", bottles)
	}
	if remaining != 0 {
		t.Fatalf("碎裂后仍有 %d 个附魔之瓶投射物", remaining)
	}
}

// TestExperienceBottleCreativeKeepsItem 验证创造模式投掷不消耗物品。
func TestExperienceBottleCreativeKeepsItem(t *testing.T) {
	instance, player := experienceBottleArena(t, "XPBottleCreative")
	if instance.experienceBottleTypeID == 0 || !instance.arrowsEnabled {
		t.Skip("experience_bottle entity type missing")
	}
	player.setGameMode(uint8(config.GameModeCreative))
	bottle, err := item.FromName("minecraft:experience_bottle", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, bottle)
	instance.handleUseItem(player, 0)
	if got := player.inventory.Get(slot); got.Count != 1 {
		t.Fatalf("创造模式投掷后数量 = %d, want 1", got.Count)
	}
}

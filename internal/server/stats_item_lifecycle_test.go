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

// TestStatsItemLifecycleBrokenPickedUpDropped 验证物品生命周期统计：
// 工具损坏记 broken、掉落物拾取记 picked_up、玩家丢弃记 dropped，并同步
// 对应的记分板统计准则。
func TestStatsItemLifecycleBrokenPickedUpDropped(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "StatItems")
	defer conn.Close()
	player := findSession(t, instance, "StatItems")
	dim := player.dimensionID()
	x, y, z, _, _ := player.playerPosition()

	pickaxe, err := item.FromName("minecraft:diamond_pickaxe", 1)
	if err != nil {
		t.Fatal(err)
	}
	maxDamage, ok := registry.MaxDamage(pickaxe.ItemID)
	if !ok || maxDamage <= 1 {
		t.Fatalf("diamond_pickaxe max damage = %d ok=%v", maxDamage, ok)
	}
	brokenID := pickaxe.ItemID

	// /scoreboard criteria 使用 broken/picked_up/dropped 统计类别。
	for _, objective := range []string{"broken_stat", "pickup_stat", "drop_stat"} {
		instance.scoreboardMu.Lock()
		if instance.objectives == nil {
			instance.objectives = make(map[string]*scoreboardObjective)
		}
		criteria := map[string]string{
			"broken_stat": "minecraft:broken.minecraft:diamond_pickaxe",
			"pickup_stat": "minecraft:picked_up.minecraft:diamond_pickaxe",
			"drop_stat":   "minecraft:dropped.minecraft:diamond_pickaxe",
		}[objective]
		instance.objectives[objective] = &scoreboardObjective{name: objective, criteria: criteria, display: objective}
		instance.scoreboardMu.Unlock()
	}

	// 1) 损坏：把耐久打到只剩 1，再损伤 1 点。
	slot := player.selectedHotbarSlot()
	broken := pickaxe
	broken.Damage = maxDamage - 1
	player.inventory.Set(slot, broken)
	player.damageInventoryItem(slot, 1)
	if got := player.statValue(protocol.StatTypeBroken, brokenID); got != 1 {
		t.Fatalf("broken stat = %d, want 1", got)
	}

	// 2) 丢弃：Q 丢 1 个 + 从容器丢 2 个。
	player.inventory.Set(slot, pickaxe)
	instance.dropItemFromPlayer(player, false)
	if got := player.statValue(protocol.StatTypeDropped, pickaxe.ItemID); got != 1 {
		t.Fatalf("dropped stat after Q = %d, want 1", got)
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatDrop); got != 1 {
		t.Fatalf("custom drop stat after Q = %d, want 1", got)
	}
	two := pickaxe
	two.Count = 2
	instance.dropFromContainer(player, two)
	if got := player.statValue(protocol.StatTypeDropped, pickaxe.ItemID); got != 3 {
		t.Fatalf("dropped stat after container drop = %d, want 3", got)
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatDrop); got != 3 {
		t.Fatalf("custom drop stat after container drop = %d, want 3", got)
	}

	// 3) 拾取：在玩家位置生成掉落物并推进一帧 items tick。
	player.setPlayerPosition(x, y, z, 0, 0)
	pickupStack, err := item.FromName("minecraft:diamond_pickaxe", 1)
	if err != nil {
		t.Fatal(err)
	}
	entity := instance.spawnItem(dim, pickupStack, x, y, z, 0, 0, 0, 0)
	if entity == nil {
		t.Fatal("spawnItem 失败")
	}
	instance.tickItems([]*session{player})
	if got := player.statValue(protocol.StatTypePickedUp, pickaxe.ItemID); got != 1 {
		t.Fatalf("picked_up stat = %d, want 1", got)
	}

	// 每 tick 的 play_time 在会话存活期间累加。
	instance.tick()
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatPlayTime); got < 1 {
		t.Fatalf("custom play_time stat = %d, want >= 1", got)
	}

	// 统计准则记分项同步累加。
	instance.scoreboardMu.Lock()
	brokenScore := instance.scores["broken_stat"][player.name]
	pickupScore := instance.scores["pickup_stat"][player.name]
	dropScore := instance.scores["drop_stat"][player.name]
	instance.scoreboardMu.Unlock()
	if brokenScore != 1 || pickupScore != 1 || dropScore != 3 {
		t.Fatalf("scoreboard stats = broken %d pickup %d drop %d, want 1/1/3",
			brokenScore, pickupScore, dropScore)
	}
	_ = world.DimensionOverworld
}

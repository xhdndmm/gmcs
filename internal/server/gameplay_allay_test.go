//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// Allay 复制测试：跳舞（附近唱片机播放）时给紫水晶碎片复制一只 Allay，
// 消耗碎片并设置冷却。

// TestAllayDuplicatesWithAmethyst 验证复制成功与冷却。
func TestAllayDuplicatesWithAmethyst(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	w := instance.testWorld()
	jukebox, ok := jukeboxState(true)
	if !ok || !w.SetBlock(8, groundY+1, 8, jukebox) {
		t.Fatal("无法放置播放中的唱片机")
	}
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 9.0, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	player := trialChamberTestPlayer(t, instance, 9.0, float64(groundY+1), 9.5)
	shard, err := item.FromName("minecraft:amethyst_shard", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), shard)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: allay.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if count := countMobsOfKind(instance, mobAllay); count != 2 {
		t.Fatalf("复制后 Allay 数量 = %d, want 2", count)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("复制后紫水晶碎片未消耗：%+v", got)
	}
	instance.entityMu.Lock()
	cooldown := allay.DuplicationCooldown
	instance.entityMu.Unlock()
	if cooldown != allayDuplicationCooldownTicks {
		t.Fatalf("Allay 复制冷却 = %d, want %d", cooldown, allayDuplicationCooldownTicks)
	}
	// 唱片机方块确认仍在（避免辅助函数误用）。
	if name, _ := registry.BlockNameByState(w.BlockAt(8, groundY+1, 8)); name != "minecraft:jukebox" {
		t.Fatalf("唱片机 = %s, want jukebox", name)
	}
}

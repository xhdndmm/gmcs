//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 铁傀儡治疗（原版 IronGolem.mobInteract）：手持铁锭右键受伤的铁傀儡恢复
// 25 点生命（不超过最大生命），生存模式消耗 1 个铁锭，创造模式不消耗；生命
// 已满时不治疗也不消耗。

// golemRepairSetup 生成一名玩家与一只指定生命的铁傀儡，并让玩家手持
// count 个铁锭，返回会话、铁傀儡与其 ID、以及主手槽位。
func golemRepairSetup(t *testing.T, name string, health float32, count int32) (*Server, *session, *mob, int32, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	player := activeSession(t, instance, name)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	golem := instance.addMob(world.DimensionOverworld, mobIronGolem, x+2, y, z)
	if golem == nil {
		t.Fatal("生成铁傀儡失败")
	}
	instance.entityMu.Lock()
	golem.Health = health
	targetID := golem.ID
	instance.entityMu.Unlock()

	ingots, err := item.FromName(ironGolemRepairItem, count)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, ingots)
	return instance, player, golem, targetID, slot
}

// golemHealth 在实体锁下读取铁傀儡生命值。
func golemHealth(instance *Server, golem *mob) float32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return golem.Health
}

// TestIronGolemRepairByIronIngot 验证生存模式用铁锭治疗铁傀儡：恢复 25 点
// 生命并消耗 1 个铁锭。
func TestIronGolemRepairByIronIngot(t *testing.T) {
	instance, player, golem, targetID, slot := golemRepairSetup(t, "GolemRepair", 50, 2)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := golemHealth(instance, golem); got != 75 {
		t.Fatalf("治疗后铁傀儡生命 = %v, want 75", got)
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("治疗后铁锭数量 = %d, want 1", got)
	}
}

// TestIronGolemRepairCapsAtMaxHealth 验证治疗量不超过最大生命（90 + 25 只到
// 100），且生命已满时既不治疗也不消耗铁锭。
func TestIronGolemRepairCapsAtMaxHealth(t *testing.T) {
	instance, player, golem, targetID, slot := golemRepairSetup(t, "GolemRepairCap", 90, 2)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	maxHealth := mobKinds[mobIronGolem].health
	if got := golemHealth(instance, golem); got != maxHealth {
		t.Fatalf("治疗后铁傀儡生命 = %v, want %v（不超过最大生命）", got, maxHealth)
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("治疗后铁锭数量 = %d, want 1", got)
	}

	// 生命已满：原版 mobInteract 返回 PASS，不消耗物品。
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := golemHealth(instance, golem); got != maxHealth {
		t.Fatalf("满生命治疗后铁傀儡生命 = %v, want %v", got, maxHealth)
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("满生命时铁锭数量 = %d, want 1（不应消耗）", got)
	}
}

// TestIronGolemRepairCreativeKeepsIngot 验证创造模式治疗不消耗铁锭。
func TestIronGolemRepairCreativeKeepsIngot(t *testing.T) {
	instance, player, golem, targetID, slot := golemRepairSetup(t, "GolemCreative", 50, 1)
	player.setGameMode(uint8(config.GameModeCreative))
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := golemHealth(instance, golem); got != 75 {
		t.Fatalf("创造模式治疗后铁傀儡生命 = %v, want 75", got)
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("创造模式治疗后铁锭数量 = %d, want 1（不消耗）", got)
	}
}

// TestIronGolemRepairBroadcastsRepairSound 验证治疗时发出铁傀儡修复音效
// （原版 SoundEvents.IRON_GOLEM_REPAIR），且对满生命铁傀儡不产生音效包。
func TestIronGolemRepairBroadcastsRepairSound(t *testing.T) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", ironGolemRepairSound)
	if !ok {
		t.Skip("注册表缺少铁傀儡修复音效")
	}
	maxHealth := mobKinds[mobIronGolem].health
	golem := &mob{ID: 4242, Kind: mobIronGolem, Health: 50}
	packets, consumed := repairIronGolem(golem, maxHealth)
	if !consumed {
		t.Fatal("治疗铁傀儡未被标记为消耗铁锭")
	}
	if golem.Health != 75 {
		t.Fatalf("治疗后的生命 = %v, want 75", golem.Health)
	}
	want := protocol.EncodeEntitySoundEffect(soundID, protocol.SoundCategoryNeutral, golem.ID, 1, 1, 0)
	if len(packets) != 1 || !bytes.Equal(packets[0], want) {
		t.Fatalf("修复音效包 = %d 个（%x）, want 1 个 %x", len(packets), packets, want)
	}

	golem.Health = maxHealth
	packets, consumed = repairIronGolem(golem, maxHealth)
	if consumed || len(packets) != 0 {
		t.Fatalf("满生命铁傀儡返回 consumed=%v packets=%d, want false/0", consumed, len(packets))
	}
}

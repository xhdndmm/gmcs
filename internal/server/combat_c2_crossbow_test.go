//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// C2 弩细节：charged_projectiles 组件、两段式装填/发射、多重射击与音效。

func TestC2CrossbowChargedProjectilesComponentRoundTrip(t *testing.T) {
	crossbow := testStack(t, "minecraft:crossbow", 1)
	arrow := testStack(t, "minecraft:tipped_arrow", 1)
	arrow.PotionID = 3
	spectral := testStack(t, "minecraft:spectral_arrow", 1)
	loaded := crossbow.WithChargedProjectiles([]item.Stack{arrow, spectral})
	if _, present := loaded.Component(item.ComponentChargedProjectiles); !present {
		t.Fatal("装填后缺少 charged_projectiles 组件")
	}
	got, ok := loaded.ChargedProjectiles()
	if !ok || len(got) != 2 {
		t.Fatalf("ChargedProjectiles = %d ok=%v, want 2", len(got), ok)
	}
	if !got[0].Equal(arrow) || !got[1].Equal(spectral) {
		t.Fatalf("charged_projectiles 内容不匹配：%+v", got)
	}
	// 空列表移除组件。
	unloaded := loaded.WithChargedProjectiles(nil)
	if _, present := unloaded.Component(item.ComponentChargedProjectiles); present {
		t.Fatal("空装填列表应移除组件")
	}
	// 槽位网络编码可被协议层解析出组件负载。
	payload, _ := loaded.Component(item.ComponentChargedProjectiles)
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetCreativeSlot)
	packet = append(packet, 0, 36) // 槽位 int16 大端
	packet = protocol.AppendVarInt(packet, 1)
	packet = protocol.AppendVarInt(packet, loaded.ItemID)
	packet = protocol.AppendVarInt(packet, 1) // 一个组件
	packet = protocol.AppendVarInt(packet, 0) // 移除组件数
	packet = protocol.AppendVarInt(packet, item.ComponentChargedProjectiles)
	packet = append(packet, payload...)
	creativeSlot, err := protocol.ParseSetCreativeSlot(packet)
	if err != nil {
		t.Fatalf("协议层无法解析 charged_projectiles: %v", err)
	}
	if len(creativeSlot.Components) != 1 || creativeSlot.Components[0].ID != item.ComponentChargedProjectiles {
		t.Fatalf("协议解析组件 = %+v", creativeSlot.Components)
	}
	// 截断负载必须解析失败而不是当空列表。
	truncated := crossbow.WithComponent(item.ComponentChargedProjectiles, payload[:len(payload)-1])
	if _, ok := truncated.ChargedProjectiles(); ok {
		t.Fatal("截断的 charged_projectiles 负载应解析失败")
	}
}

func TestC2CrossbowLoadsOnReleaseAndFiresOnNextUse(t *testing.T) {
	instance := newHopperTestServer(t)
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, "C2CrossbowTwoPhase", 41, &buf)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	slot := player.selectedHotbarSlot()
	crossbow := testStack(t, "minecraft:crossbow", 1)
	player.inventory.Set(slot, crossbow)
	arrowSlot := item.SlotHotbarStart + 1
	player.inventory.Set(arrowSlot, testStack(t, "minecraft:arrow", 4))

	// 第一次使用：开始装填；释放后完成装填（消耗 1 支箭，不发射）。
	instance.handleUseItemRotation(player, 0, 0, 0)
	player.crossbowStart = time.Now().Add(-2 * time.Second)
	instance.releaseUseItem(player)
	loaded, ok := player.inventory.Get(slot).ChargedProjectiles()
	if !ok || len(loaded) != 1 {
		t.Fatalf("释放后 charged_projectiles = %d ok=%v, want 1", len(loaded), ok)
	}
	if got := player.inventory.Get(arrowSlot).Count; got != 3 {
		t.Fatalf("装填消耗后箭数量 = %d, want 3", got)
	}
	instance.entityMu.Lock()
	arrowsAfterLoad := len(instance.arrows)
	instance.entityMu.Unlock()
	if arrowsAfterLoad != 0 {
		t.Fatalf("装填阶段生成了 %d 个投射物", arrowsAfterLoad)
	}
	sounds := c2CollectSoundIDs(t, &buf)
	if !containsInt32(sounds, c2RequiredSoundID(t, "minecraft:item.crossbow.loading_end")) {
		t.Fatalf("装填完成缺少 loading_end 音效：%v", sounds)
	}

	// 第二次使用：直接发射已装填弹射物，不再消耗箭。
	buf.Reset()
	instance.handleUseItemRotation(player, 0, 0, 0)
	instance.entityMu.Lock()
	arrowsAfterFire := len(instance.arrows)
	instance.entityMu.Unlock()
	if arrowsAfterFire != 1 {
		t.Fatalf("发射后投射物数量 = %d, want 1", arrowsAfterFire)
	}
	if got := player.inventory.Get(arrowSlot).Count; got != 3 {
		t.Fatalf("发射不应再次消耗箭：count=%d, want 3", got)
	}
	if loaded, ok := player.inventory.Get(slot).ChargedProjectiles(); !ok || len(loaded) != 0 {
		t.Fatalf("发射后组件未清空：loaded=%d ok=%v", len(loaded), ok)
	}
}

func TestC2CrossbowMultishotConsumesOneOnLoad(t *testing.T) {
	instance := newHopperTestServer(t)
	player := newOfflineTestSession(t, instance, "C2CrossbowMultishot", 42, nil)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	slot := player.selectedHotbarSlot()
	crossbow := testStack(t, "minecraft:crossbow", 1).WithEnchantment(enchants().multishot, 1)
	player.inventory.Set(slot, crossbow)
	player.inventory.Set(item.SlotHotbarStart+1, testStack(t, "minecraft:arrow", 2))
	player.crossbowSlot = slot
	player.crossbowItemID = crossbow.ItemID
	player.crossbowStart = time.Now().Add(-2 * time.Second)
	instance.loadPlayerCrossbow(player)
	if got := player.inventory.Get(item.SlotHotbarStart + 1).Count; got != 1 {
		t.Fatalf("多重射击装填消耗箭数量 = %d, want 1", got)
	}
	instance.firePlayerCrossbow(player, slot)
	instance.entityMu.Lock()
	arrows := len(instance.arrows)
	instance.entityMu.Unlock()
	if arrows != 3 {
		t.Fatalf("多重射击发射数量 = %d, want 3", arrows)
	}
	if got := player.inventory.Get(item.SlotHotbarStart + 1).Count; got != 1 {
		t.Fatalf("发射阶段不应再消耗箭：count=%d, want 1", got)
	}
}

func TestC2CrossbowInsufficientChargeDoesNotLoad(t *testing.T) {
	instance := newHopperTestServer(t)
	player := newOfflineTestSession(t, instance, "C2CrossbowNoCharge", 43, nil)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	slot := player.selectedHotbarSlot()
	crossbow := testStack(t, "minecraft:crossbow", 1)
	player.inventory.Set(slot, crossbow)
	player.inventory.Set(item.SlotHotbarStart+1, testStack(t, "minecraft:arrow", 2))
	player.crossbowSlot = slot
	player.crossbowItemID = crossbow.ItemID
	player.crossbowStart = time.Now()
	instance.loadPlayerCrossbow(player)
	if loaded, ok := player.inventory.Get(slot).ChargedProjectiles(); !ok || len(loaded) != 0 {
		t.Fatalf("蓄力不足不应装填：loaded=%d ok=%v", len(loaded), ok)
	}
	if got := player.inventory.Get(item.SlotHotbarStart + 1).Count; got != 2 {
		t.Fatalf("蓄力不足不应消耗箭：count=%d, want 2", got)
	}
}

func TestC2CrossbowChargedComponentPersistsInPlayerRecord(t *testing.T) {
	crossbow := testStack(t, "minecraft:crossbow", 1).WithChargedProjectiles([]item.Stack{
		testStack(t, "minecraft:arrow", 1),
	})
	player := &session{name: "CrossbowPersist"}
	player.inventory.Set(0, crossbow)
	record := playerRecordFromSession(player)
	restored := &session{}
	restored.applyPlayerRecord(record)
	loaded, ok := restored.inventory.Get(0).ChargedProjectiles()
	if !ok || len(loaded) != 1 || !loaded[0].Equal(testStack(t, "minecraft:arrow", 1)) {
		t.Fatalf("玩家记录恢复 charged_projectiles = %+v ok=%v", loaded, ok)
	}
}

func c2RequiredSoundID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		t.Fatalf("缺少音效条目 %s", name)
	}
	return id
}

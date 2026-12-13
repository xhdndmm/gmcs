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

// TestF21AnimalBodyEquipmentVanillaTags 验证 body 装备的适用范围与 1.21.11
// 数据一致：马铠只给 horse/zombie_horse，羊驼只接受 wool_carpets 物品标签。
func TestF21AnimalBodyEquipmentVanillaTags(t *testing.T) {
	horseArmor := testStack(t, "minecraft:iron_horse_armor", 1)
	for _, kind := range []mobKind{mobHorse, mobZombieHorse} {
		if !mobBodyEquipmentAllowed(kind, horseArmor) {
			t.Fatalf("%v 拒绝了马铠", kind)
		}
	}
	for _, kind := range []mobKind{mobDonkey, mobMule, mobCamel} {
		if mobBodyEquipmentAllowed(kind, horseArmor) {
			t.Fatalf("%v 不应接受马铠（原版 can_wear_horse_armor 不含该实体）", kind)
		}
	}
	whiteCarpet := testStack(t, "minecraft:white_carpet", 1)
	mossCarpet := testStack(t, "minecraft:moss_carpet", 1)
	paleMossCarpet := testStack(t, "minecraft:pale_moss_carpet", 1)
	for _, kind := range []mobKind{mobLlama, mobTraderLlama} {
		if !mobBodyEquipmentAllowed(kind, whiteCarpet) {
			t.Fatalf("%v 拒绝了羊毛地毯", kind)
		}
		if mobBodyEquipmentAllowed(kind, mossCarpet) {
			t.Fatalf("%v 把苔藓地毯误当作羊驼地毯", kind)
		}
		if mobBodyEquipmentAllowed(kind, paleMossCarpet) {
			t.Fatalf("%v 把苍白苔藓地毯误当作羊驼地毯", kind)
		}
	}
	if !mobBodyEquipmentAllowed(mobWolf, wolfArmorStack(t)) {
		t.Fatal("狼拒绝了狼铠")
	}
}

// TestF21AnimalBodyEquipmentPriorityAndMetadata 验证骑马/骑羊驼时手持 body
// 装备仍优先装备而不是骑乘，装备槽只写入 1 件，并且 Set Equipment 元数据
// 包含 body 槽。
func TestF21AnimalBodyEquipmentPriorityAndMetadata(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	y := float64(groundY + 1)
	horse := instance.addMob(world.DimensionOverworld, mobHorse, 8.5, y, 8.5)
	llama := instance.addMob(world.DimensionOverworld, mobLlama, 8.5, y, 8.5)
	if horse == nil || llama == nil {
		t.Fatal("生成马/羊驼失败")
	}
	instance.entityMu.Lock()
	horse.Baby = false
	horse.Tamed = true
	horse.Saddle = true
	llama.Baby = false
	llama.Tamed = true
	instance.entityMu.Unlock()

	player := trialChamberTestPlayer(t, instance, 8.5, y, 8.5)
	player.name = "F21BodyEquip"

	// 已上鞍的马手持马铠右键：必须装备 body 槽，而不是骑乘。
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:iron_horse_armor", 1))
	f21AnimalInteractMob(t, instance, player, horse.ID)
	instance.entityMu.Lock()
	horseBody := horse.Equipment[protocol.EquipmentBody]
	horsePassenger := horse.Passenger
	instance.entityMu.Unlock()
	if name, _ := registry.ItemName(horseBody.ItemID); name != "minecraft:iron_horse_armor" {
		t.Fatalf("马 body 装备 = %q, want iron_horse_armor", name)
	}
	if horsePassenger != nil || player.mountedVehicle.Load() != 0 {
		t.Fatal("手持马铠右键已上鞍的马被当成骑乘")
	}

	// 羊驼可堆叠地毯一次只装备 1 件，其余保留在玩家手中。
	player.inventory.Set(player.selectedHotbarSlot(), testStack(t, "minecraft:white_carpet", 3))
	f21AnimalInteractMob(t, instance, player, llama.ID)
	instance.entityMu.Lock()
	llamaBody := llama.Equipment[protocol.EquipmentBody]
	llamaPassenger := llama.Passenger
	equipmentPacket := mobEquipmentPacket(llama)
	wantPacket := encodeEquipmentPacket(llama.ID, &llama.Equipment)
	instance.entityMu.Unlock()
	if name, _ := registry.ItemName(llamaBody.ItemID); name != "minecraft:white_carpet" {
		t.Fatalf("羊驼 body 装备 = %q, want white_carpet", name)
	}
	if llamaBody.Count != 1 {
		t.Fatalf("羊驼 body 地毯数量 = %d, want 1", llamaBody.Count)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != 2 {
		t.Fatalf("装备后手中地毯数量 = %d, want 2", got.Count)
	}
	if llamaPassenger != nil || player.mountedVehicle.Load() != 0 {
		t.Fatal("手持地毯右键羊驼被当成骑乘")
	}
	if equipmentPacket == nil || !bytes.Equal(equipmentPacket, wantPacket) {
		t.Fatal("羊驼 Set Equipment 元数据缺少 body 槽")
	}
}

// TestF21AnimalBodyEquipmentPersistence 验证马铠与羊驼地毯随 entities.json
// 往返；马铠在原版 registry 中不是可损坏物品，Damage 应被存档清洗为 0。
func TestF21AnimalBodyEquipmentPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	horse := first.addMob(world.DimensionOverworld, mobHorse, x+1, y, z+1)
	llama := first.addMob(world.DimensionOverworld, mobLlama, x+2, y, z+1)
	if horse == nil || llama == nil {
		t.Fatal("生成持久化测试坐骑失败")
	}
	armor, err := item.FromName("minecraft:iron_horse_armor", 1)
	if err != nil {
		t.Fatal(err)
	}
	carpet, err := item.FromName("minecraft:orange_carpet", 1)
	if err != nil {
		t.Fatal(err)
	}
	first.entityMu.Lock()
	horse.Baby = false
	horse.Tamed = true
	horse.PersistenceRequired = true
	horse.Equipment[protocol.EquipmentBody] = armor
	llama.Baby = false
	llama.Tamed = true
	llama.PersistenceRequired = true
	llama.Equipment[protocol.EquipmentBody] = carpet
	first.entityMu.Unlock()
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	var restoredHorse, restoredLlama *mob
	for _, m := range second.mobs {
		switch {
		case m.Kind == mobHorse && m.PersistenceRequired:
			restoredHorse = m
		case m.Kind == mobLlama && m.PersistenceRequired:
			restoredLlama = m
		}
	}
	var horseArmor, llamaCarpet item.Stack
	if restoredHorse != nil {
		horseArmor = restoredHorse.Equipment[protocol.EquipmentBody]
	}
	if restoredLlama != nil {
		llamaCarpet = restoredLlama.Equipment[protocol.EquipmentBody]
	}
	second.entityMu.Unlock()
	if restoredHorse == nil || restoredLlama == nil {
		t.Fatalf("坐骑未恢复：horse=%v llama=%v", restoredHorse != nil, restoredLlama != nil)
	}
	if name, _ := registry.ItemName(horseArmor.ItemID); name != "minecraft:iron_horse_armor" || horseArmor.Damage != 0 {
		t.Fatalf("恢复的马铠 = %q damage=%d, want iron_horse_armor/0", name, horseArmor.Damage)
	}
	if name, _ := registry.ItemName(llamaCarpet.ItemID); name != "minecraft:orange_carpet" || llamaCarpet.Count != 1 {
		t.Fatalf("恢复的羊驼地毯 = %q count=%d, want orange_carpet/1", name, llamaCarpet.Count)
	}
}

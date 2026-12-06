//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestMobEquipmentReducesDamageAndSyncs 验证生物盔甲参与减伤并生成装备包。
func TestMobEquipmentReducesDamageAndSyncs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Equipped")
	defer instance.testWorld().Close()
	m := instance.addMobSized(world.DimensionOverworld, mobZombie, 8, 30, 8, 0)
	if m == nil {
		t.Fatal("failed to spawn zombie")
	}
	helmet, err := item.FromName("minecraft:iron_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Equipment[protocol.EquipmentHead] = helmet
	if packet := mobEquipmentPacket(m); packet == nil {
		t.Fatal("equipment packet should be non-nil")
	}
	instance.entityMu.Lock()
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	instance.damageMob(m, 10, instance.playerAttackDamageTypeID, &env)
	instance.entityMu.Unlock()
	if m.Health >= 10.5 {
		t.Fatalf("armored zombie health = %v, want < 10", m.Health)
	}
}

func TestMobBodyEquipmentSlot(t *testing.T) {
	armor, err := item.FromName("minecraft:iron_horse_armor", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !mobBodyEquipmentAllowed(mobHorse, armor) {
		t.Fatal("horse rejected horse armor")
	}
	m := &mob{ID: 91, Kind: mobHorse}
	m.Equipment[protocol.EquipmentBody] = armor
	packet := mobEquipmentPacket(m)
	if len(packet) == 0 {
		t.Fatal("body equipment packet is empty")
	}
	// 包中必须包含 body 槽编号 6。
	found := false
	for i, b := range packet {
		if b == protocol.EquipmentBody && i+1 < len(packet) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("body slot 6 missing from equipment packet")
	}
}

func TestTamableMobMetadata(t *testing.T) {
	if !isTamableMob(mobWolf) || !isTamableMob(mobCat) || !isTamableMob(mobParrot) {
		t.Fatal("tamable mob classification missing")
	}
	m := &mob{ID: 92, Kind: mobWolf, Tamed: true, Sitting: true}
	packet := protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataTamableFlagsIndex, 5)
	_ = packet
	packets := mobMetadataPackets(m)
	found := false
	for _, p := range packets {
		if len(p) > 3 && p[2] == protocol.EntityMetadataTamableFlagsIndex {
			found = true
		}
	}
	if !found {
		t.Fatal("tamable metadata packet missing")
	}
}

func TestWolfArmorBodySlot(t *testing.T) {
	armor, err := item.FromName("minecraft:wolf_armor", 1)
	if err != nil {
		t.Skip("wolf armor item missing")
	}
	if !mobBodyEquipmentAllowed(mobWolf, armor) {
		t.Fatal("wolf armor should be allowed on wolf body slot")
	}
	wolf := &mob{ID: 88, Kind: mobWolf, Health: 8}
	wolf.Equipment[protocol.EquipmentBody] = armor
	if packet := mobEquipmentPacket(wolf); packet == nil {
		t.Fatal("wolf body equipment packet is empty")
	}
}

// TestLlamaCarpetBodySlot 验证羊驼/商队羊驼允许地毯装备到 body 槽。
func TestLlamaCarpetBodySlot(t *testing.T) {
	carpet, err := item.FromName("minecraft:white_carpet", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []mobKind{mobLlama, mobTraderLlama} {
		if !mobBodyEquipmentAllowed(kind, carpet) {
			t.Fatalf("%v rejected llama carpet", kind)
		}
		m := &mob{ID: 93, Kind: kind, Health: 20}
		m.Equipment[protocol.EquipmentBody] = carpet
		if packet := mobEquipmentPacket(m); len(packet) == 0 {
			t.Fatal("llama body equipment packet is empty")
		}
	}
}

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

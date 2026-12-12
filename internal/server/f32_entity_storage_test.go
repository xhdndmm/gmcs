//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// f32StorageReloadMob 保存一只测试生物到 entities.json，关闭世界后在同一
// 世界目录重新启动服务器，返回恢复后的同类型生物。用于验证实体存档字段
// 的往返；每个测试使用独立的临时世界目录，互不干扰。
func f32StorageReloadMob(t *testing.T, kind mobKind, configure func(*Server, *mob)) *mob {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	saved := first.addMob(world.DimensionOverworld, kind, x+1, y, z+1)
	if saved == nil {
		_ = first.testWorld().Close()
		t.Fatalf("无法生成测试生物 %s", mobKinds[kind].name)
	}
	if configure != nil {
		configure(first, saved)
	}
	if err := first.saveEntities(); err != nil {
		_ = first.testWorld().Close()
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.testWorld().Close() })
	second.entityMu.Lock()
	var restored *mob
	for _, candidate := range second.mobs {
		if candidate.Kind == kind {
			restored = candidate
			break
		}
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatalf("重启后未恢复 %s", mobKinds[kind].name)
	}
	return restored
}

// TestF32StorageMobEquipmentDetailsRoundTrip 验证生物装备槽除物品 ID 外的
// 持久化字段（原版 ItemStack 的药水、耐久、铁砧惩罚、自定义名称、附魔、
// 纹饰与其余数据组件）在读档后完整恢复。
func TestF32StorageMobEquipmentDetailsRoundTrip(t *testing.T) {
	stack, err := item.FromName("minecraft:diamond_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	stack.PotionID = 1
	stack.Damage = 3
	stack.RepairCost = 7
	stack.CustomName = `{"text":"f32 blade"}`
	stack.Enchantments = []item.EnchantmentEntry{{ID: 33, Level: 2}}
	stack.TrimPattern = "minecraft:bolt"
	stack.TrimMaterial = "minecraft:gold"
	stack.Components = []item.RawComponent{{ID: 70, Data: []byte{1, 2, 3}}}

	restored := f32StorageReloadMob(t, mobZombie, func(_ *Server, m *mob) {
		m.Equipment[protocol.EquipmentMainHand] = stack
	})
	got := restored.Equipment[protocol.EquipmentMainHand]
	if got.ItemID != stack.ItemID || got.PotionID != stack.PotionID ||
		got.Damage != stack.Damage || got.RepairCost != stack.RepairCost ||
		got.CustomName != stack.CustomName {
		t.Fatalf("装备基础字段未完整恢复：%+v", got)
	}
	if len(got.Enchantments) != 1 || got.Enchantments[0] != stack.Enchantments[0] {
		t.Fatalf("装备附魔未恢复：%+v", got.Enchantments)
	}
	if got.TrimPattern != stack.TrimPattern || got.TrimMaterial != stack.TrimMaterial {
		t.Fatalf("装备纹饰未恢复：(%q, %q)", got.TrimPattern, got.TrimMaterial)
	}
	if len(got.Components) != 1 || got.Components[0].ID != 70 ||
		string(got.Components[0].Data) != string(stack.Components[0].Data) {
		t.Fatalf("装备数据组件未恢复：%+v", got.Components)
	}
}

// TestF32StorageSlimeSizeRoundTrip 验证史莱姆体型随 entities.json 保存并恢复。
// 原版 Slime 的 Size 是实体 NBT 字段；gmcs 按 size²×4 近似最大生命。
func TestF32StorageSlimeSizeRoundTrip(t *testing.T) {
	restored := f32StorageReloadMob(t, mobSlime, func(_ *Server, m *mob) {
		m.Size = 1
		m.Health = 1
	})
	if restored.Size != 1 {
		t.Fatalf("恢复后的史莱姆体型 = %d, want 1", restored.Size)
	}
	if restored.Health != 1 {
		t.Fatalf("恢复后的史莱姆生命 = %v, want 1", restored.Health)
	}
}

// TestF32StorageMountSaddleTamedRoundTrip 验证可骑乘生物的鞍与驯服状态随
// entities.json 恢复。原版 AbstractHorse 用 SaddleItem 与 Tame 标记；
// gmcs 用 m.Saddle/m.Tamed 近似，读档丢失会让已上鞍的马重载后变为野生。
func TestF32StorageMountSaddleTamedRoundTrip(t *testing.T) {
	restored := f32StorageReloadMob(t, mobHorse, func(_ *Server, m *mob) {
		m.Saddle = true
		m.Tamed = true
	})
	if !restored.Saddle {
		t.Fatal("恢复后的马丢失鞍")
	}
	if !restored.Tamed {
		t.Fatal("恢复后的马丢失驯服状态")
	}
}

// TestF32StorageHorseJumpStrengthRoundTrip 验证马的 jump_strength 随
// entities.json 保存并恢复（原版 AbstractHorse 属性，horse 取值 0.4–1.0）。
func TestF32StorageHorseJumpStrengthRoundTrip(t *testing.T) {
	const want = 0.83
	restored := f32StorageReloadMob(t, mobHorse, func(_ *Server, m *mob) {
		m.HorseJumpStrength = want
	})
	if math.Abs(restored.HorseJumpStrength-want) > 1e-9 {
		t.Fatalf("恢复后的 jump_strength = %v, want %v", restored.HorseJumpStrength, want)
	}
	if got := horseJumpStrength(restored); math.Abs(got-want) > 1e-9 {
		t.Fatalf("恢复后的跳跃力度 = %v, want %v", got, want)
	}
}

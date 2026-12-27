//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// [#0000]
package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

func collectMobsByKind(instance *Server, kind mobKind) []*mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var out []*mob
	for _, m := range instance.mobs {
		if m.Kind == kind && !m.Dead {
			out = append(out, m)
		}
	}
	return out
}

func TestTemplateEntityComplexComponentsAndDeepPassengersRoundTrip(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.WorldSeed = 4321
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	player := &session{server: first, writer: &bytes.Buffer{}, name: "TemplateNBT"}
	source := commandSourceForSession(player)
	source.dim = world.DimensionOverworld
	nbt := `{UUID:[I;10,20,30,40],Motion:[0.5d,0d,0d],` +
		`equipment:{head:{id:"minecraft:diamond_helmet",count:1b,components:{` +
		`"minecraft:custom_name":"Crown","minecraft:damage":3,` +
		`"minecraft:enchantments":{levels:{"minecraft:protection":2}}}}},` +
		`Passengers:[{id:"minecraft:armor_stand",CustomName:"Child",NoAI:1b,` +
		`ArmorItems:[{id:"minecraft:iron_boots",count:1b,tag:{display:{Name:"Boots"},Damage:2}},{},{},{}],` +
		`Passengers:[{id:"minecraft:armor_stand",CustomName:"GrandChild",NoAI:1b}]}]}`
	spawned := first.spawnTemplateEntities(player, source, []vanilla.TemplateEntity{{
		Type: "minecraft:armor_stand", X: 4.5, Y: 100, Z: 4.5, NBT: nbt,
	}})
	if spawned != 1 {
		t.Fatalf("顶层模板实体生成数 = %d, want 1", spawned)
	}
	stands := collectMobsByKind(first, mobArmorStand)
	if len(stands) != 3 {
		t.Fatalf("初始深层 Passengers 实体数 = %d, want 3", len(stands))
	}
	var parent *mob
	for _, m := range stands {
		if m.CustomName == "" {
			parent = m
		}
	}
	if parent == nil {
		t.Fatal("未找到父实体")
	}
	helm := parent.Equipment[protocol.EquipmentHead]
	if helm.CustomName != "Crown" || helm.Damage != 3 {
		t.Fatalf("装备组件丢失: name=%q damage=%d", helm.CustomName, helm.Damage)
	}
	protID, _ := registry.EnchantmentID("minecraft:protection")
	if helm.EnchantmentLevel(protID) != 2 {
		t.Fatalf("装备附魔组件丢失: %+v", helm.Enchantments)
	}
	if len(parent.MobPassengers) != 1 || len(parent.MobPassengers[0].MobPassengers) != 1 {
		t.Fatal("深层 Passengers 链未建立")
	}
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
	t.Cleanup(func() { _ = second.testWorld().Close() })
	stands = collectMobsByKind(second, mobArmorStand)
	if len(stands) != 3 {
		t.Fatalf("重载后深层 Passengers 实体数 = %d, want 3", len(stands))
	}
	var restoredParent *mob
	for _, m := range stands {
		if m.MotionX == 0.5 {
			restoredParent = m
			break
		}
	}
	if restoredParent == nil {
		t.Fatal("重载后未找到带 Motion 的父实体")
	}
	if len(restoredParent.MobPassengers) != 1 || len(restoredParent.MobPassengers[0].MobPassengers) != 1 {
		t.Fatal("重载后深层 Passengers 链丢失")
	}
	if restoredParent.MobPassengers[0].CustomName != "Child" ||
		restoredParent.MobPassengers[0].MobPassengers[0].CustomName != "GrandChild" {
		t.Fatalf("重载后乘客名称 = %q / %q", restoredParent.MobPassengers[0].CustomName,
			restoredParent.MobPassengers[0].MobPassengers[0].CustomName)
	}
	boots := restoredParent.MobPassengers[0].Equipment[protocol.EquipmentFeet]
	bootsName, _ := registry.ItemName(boots.ItemID)
	if bootsName != "minecraft:iron_boots" || boots.CustomName != "Boots" || boots.Damage != 2 {
		t.Fatalf("重载后乘客装备组件丢失: %s name=%q damage=%d", bootsName, boots.CustomName, boots.Damage)
	}
	helm = restoredParent.Equipment[protocol.EquipmentHead]
	if helm.CustomName != "Crown" || helm.Damage != 3 || helm.EnchantmentLevel(protID) != 2 {
		t.Fatalf("重载后父装备组件丢失: %+v", helm)
	}
}

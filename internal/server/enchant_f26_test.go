//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f26EnchantNewServer 创建不启动网络循环的测试服务器（测试结束时关闭维度）。
func f26EnchantNewServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	return instance
}

// f26EnchantStack 返回带一个指定附魔的物品堆栈；enchantment 为空表示无附魔。
func f26EnchantStack(t *testing.T, itemName, enchantment string, level int32) item.Stack {
	t.Helper()
	stack := item.Stack{ItemID: mustItemID(t, itemName), Count: 1}
	if enchantment == "" {
		return stack
	}
	id, ok := registry.EnchantmentID(enchantment)
	if !ok {
		t.Fatalf("缺少附魔 %s", enchantment)
	}
	return stack.WithEnchantment(id, level)
}

// TestF26EnchantImpalingMeleeDamage 验证穿刺附魔在近战三叉戟上生效：
// sensitive_to_impaling（#aquatic）目标每级 +2.5，非水生目标不受影响。
func TestF26EnchantImpalingMeleeDamage(t *testing.T) {
	instance := f26EnchantNewServer(t)
	trident5 := f26EnchantStack(t, "minecraft:trident", "minecraft:impaling", 5)
	trident1 := f26EnchantStack(t, "minecraft:trident", "minecraft:impaling", 1)
	guardian := &mob{Kind: mobGuardian, TypeID: instance.mobTypeIDs[mobGuardian]}
	zombie := &mob{Kind: mobZombie, TypeID: instance.mobTypeIDs[mobZombie]}

	if got := instance.meleeEnchantDamage(trident5, guardian); math.Abs(float64(got-12.5)) > 1e-6 {
		t.Fatalf("穿刺 V 对守卫者近战加成 = %v, want 12.5", got)
	}
	if got := instance.meleeEnchantDamage(trident1, guardian); math.Abs(float64(got-2.5)) > 1e-6 {
		t.Fatalf("穿刺 I 对守卫者近战加成 = %v, want 2.5", got)
	}
	if got := instance.meleeEnchantDamage(trident5, zombie); got != 0 {
		t.Fatalf("穿刺 V 对僵尸近战加成 = %v, want 0（非 #aquatic）", got)
	}
}

// TestF26EnchantFrostWalkerDamageImmunity 验证冰霜行者的 damage_immunity：
// campfire / hot_floor（burn_from_stepping）伤害被完全免疫，且不进入受伤流程；
// 普通近战伤害与其他伤害类型仍然生效。
func TestF26EnchantFrostWalkerDamageImmunity(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "F26FrostWalker")
	player := findSession(t, instance, "F26FrostWalker")
	player.inventory.Set(item.SlotFeet,
		f26EnchantStack(t, "minecraft:diamond_boots", "minecraft:frost_walker", 1))

	before, _, _ := player.healthStatus()
	for _, tc := range []struct {
		name     string
		damageID int32
	}{
		{"campfire", instance.campfireDamageTypeID},
		{"hot_floor", instance.hotFloorDamageTypeID},
	} {
		if instance.damagePlayer(player, 4, tc.name, 0, tc.damageID, nil) {
			t.Fatalf("%s 伤害应被冰霜行者免疫", tc.name)
		}
		if after, _, _ := player.healthStatus(); after != before {
			t.Fatalf("%s 免疫后生命 = %v, want %v", tc.name, after, before)
		}
	}

	if player.frostWalkerDamageImmune(instance.mobAttackDamageTypeID) {
		t.Fatal("冰霜行者不应免疫普通近战伤害")
	}
	player.inventory.Set(item.SlotFeet, item.Empty())
	if !instance.damagePlayer(player, 4, "campfire", 0, instance.campfireDamageTypeID, nil) {
		t.Fatal("脱下冰霜行者靴子后营火伤害应生效")
	}
	if after, _, _ := player.healthStatus(); after >= before {
		t.Fatalf("营火伤害后生命 = %v, want < %v", after, before)
	}
}

// TestF26EnchantWindBurstKnockbackMultiplier 验证 Wind Burst 的击退倍率：
// I/II/III = 1.2/1.75/2.2，更高等级走 linear fallback 1.5+0.35×(L-1)。
func TestF26EnchantWindBurstKnockbackMultiplier(t *testing.T) {
	for _, tc := range []struct {
		level int32
		want  float64
	}{
		{0, 0},
		{-1, 0},
		{1, 1.2},
		{2, 1.75},
		{3, 2.2},
		{4, 2.55},
	} {
		if got := windBurstKnockbackMultiplier(tc.level); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("windBurstKnockbackMultiplier(%d) = %v, want %v", tc.level, got, tc.want)
		}
	}
	// 中心处 impact 等于击退倍率；距离达到 radius×2 时为 0。
	if got := windBurstImpact(0, 2.2, 0); math.Abs(got-2.2) > 1e-9 {
		t.Errorf("中心 impact = %v, want 2.2", got)
	}
	if got := windBurstImpact(windBurstRange, 2.2, 0); got != 0 {
		t.Errorf("边缘 impact = %v, want 0", got)
	}
	if got := windBurstImpact(0, 2.2, 0.6); math.Abs(got-0.88) > 1e-9 {
		t.Errorf("击退抗性 0.6 的 impact = %v, want 0.88", got)
	}
}

// TestF26EnchantWindBurstLaunchesAndKnocksBack 验证重锤下落攻击命中后：
// 攻击者获得竖直冲量，附近生物被水平推开；无 Wind Burst 附魔时不产生效果。
func TestF26EnchantWindBurstLaunchesAndKnocksBack(t *testing.T) {
	instance := f26EnchantNewServer(t)
	w := instance.testWorld()
	const x, groundY, z = 5, 99, 5
	for dx := 0; dx <= 4; dx++ {
		for dz := 0; dz <= 2; dz++ {
			if !w.SetBlock(x+dx, groundY, z+dz, world.StoneBlock) {
				t.Fatalf("放置地面失败 (%d,%d)", dx, dz)
			}
			for dy := 1; dy <= 4; dy++ {
				if !w.SetBlock(x+dx, groundY+dy, z+dz, world.AirBlock) {
					t.Fatalf("清理空间失败 (%d,%d,%d)", dx, dy, dz)
				}
			}
		}
	}

	var buf bytes.Buffer
	player := &session{server: instance, writer: &buf, entityID: 7001, name: "F26Wind"}
	player.setPlayerPosition(float64(x)+0.5, float64(groundY+1), float64(z)+0.5, 0, 0)
	player.inventory.Set(0, f26EnchantStack(t, "minecraft:mace", "minecraft:wind_burst", 1))
	player.fallStartY = float64(groundY+1) + 3

	zombie := instance.addMob(world.DimensionOverworld, mobZombie,
		float64(x+2)+0.5, float64(groundY+1), float64(z)+0.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	beforeX := zombie.X

	player.resetFallForSmash(float64(groundY + 1))

	wantVelocity := protocol.EncodeEntityVelocity(player.entityID, 0, 1.2, 0)
	if !bytes.Contains(buf.Bytes(), wantVelocity) {
		t.Fatalf("攻击者未收到竖直 Wind Burst 冲量；写缓冲 = %x", buf.Bytes())
	}
	instance.entityMu.Lock()
	moved := zombie.X - beforeX
	instance.entityMu.Unlock()
	if moved <= 0.1 {
		t.Fatalf("附近生物水平位移 = %v, want > 0.1", moved)
	}

	// 对照：同样构成下落攻击但没有 Wind Burst，不应生成冲量或击退。
	buf.Reset()
	player.inventory.Set(0, f26EnchantStack(t, "minecraft:mace", "", 0))
	zombie2 := instance.addMob(world.DimensionOverworld, mobZombie,
		float64(x+2)+0.5, float64(groundY+1), float64(z)+1.5)
	if zombie2 == nil {
		t.Fatal("生成对照僵尸失败")
	}
	beforeX = zombie2.X
	player.fallStartY = float64(groundY+1) + 3
	player.resetFallForSmash(float64(groundY + 1))
	if bytes.Contains(buf.Bytes(), wantVelocity) {
		t.Fatal("无 Wind Burst 附魔却生成了攻击者冲量")
	}
	instance.entityMu.Lock()
	moved = zombie2.X - beforeX
	instance.entityMu.Unlock()
	if math.Abs(moved) > 1e-6 {
		t.Fatalf("无 Wind Burst 附魔时生物水平位移 = %v, want 0", moved)
	}
}

// TestF26EnchantQuickChargeDuration 验证快速装填按 -0.25 秒/级缩短蓄力：
// I/II/III = 1000/750/500 ms（原版 20/15/10 tick），而不是按比例缩放。
func TestF26EnchantQuickChargeDuration(t *testing.T) {
	for _, tc := range []struct {
		level int32
		want  time.Duration
	}{
		{0, 1250 * time.Millisecond},
		{1, 1000 * time.Millisecond},
		{2, 750 * time.Millisecond},
		{3, 500 * time.Millisecond},
		{4, 250 * time.Millisecond},
		{5, 0},
	} {
		if got := crossbowChargeDuration(tc.level); got != tc.want {
			t.Errorf("crossbowChargeDuration(%d) = %v, want %v", tc.level, got, tc.want)
		}
	}
}

// TestF26EnchantThornsReflectDamageRange 验证荆棘反弹伤害是 [1,5) 的均匀
// 随机浮点数（1.21.11 thorns.json 的 min_damage/max_damage），与附魔等级无关。
func TestF26EnchantThornsReflectDamageRange(t *testing.T) {
	if got := thornsReflectDamage(-1, 0); got != 0 {
		t.Errorf("荆棘 -1 级反弹伤害 = %v, want 0", got)
	}
	if got := thornsReflectDamage(0, 1234); got != 0 {
		t.Errorf("荆棘 0 级反弹伤害 = %v, want 0", got)
	}
	for level := int32(1); level <= 3; level++ {
		if got := thornsReflectDamage(level, 0); got != 1 {
			t.Errorf("荆棘 %d 级 roll=0 反弹伤害 = %v, want 1", level, got)
		}
		if got := thornsReflectDamage(level, 5000); got != 3 {
			t.Errorf("荆棘 %d 级 roll=5000 反弹伤害 = %v, want 3", level, got)
		}
		got := thornsReflectDamage(level, 9999)
		if got < 4.999 || got >= 5 {
			t.Errorf("荆棘 %d 级 roll=9999 反弹伤害 = %v, want [4.999,5)", level, got)
		}
	}
}

// TestF26EnchantThornsDurabilityOnlyOnEnchantedArmor 验证荆棘触发时只有
// 对应护甲槽损耗 2 点耐久（原版 change_item_damage=2），其他槽位不变。
func TestF26EnchantThornsDurabilityOnlyOnEnchantedArmor(t *testing.T) {
	instance := f26EnchantNewServer(t)
	var buf bytes.Buffer
	player := &session{server: instance, writer: &buf}
	player.setPlayerPosition(0, 64, 0, 0, 0)
	head := f26EnchantStack(t, "minecraft:diamond_helmet", "minecraft:thorns", 2)
	chest := f26EnchantStack(t, "minecraft:diamond_chestplate", "minecraft:thorns", 3)
	player.inventory.Set(item.SlotHead, head)
	player.inventory.Set(item.SlotChest, chest)
	player.inventory.Set(item.SlotLegs,
		f26EnchantStack(t, "minecraft:diamond_leggings", "", 0))
	player.inventory.Set(item.SlotFeet,
		f26EnchantStack(t, "minecraft:diamond_boots", "", 0))

	for _, slot := range []int{item.SlotHead, item.SlotChest, item.SlotLegs, item.SlotFeet} {
		instance.damageThornsArmorSlot(player, slot, player.inventory.Get(slot))
	}

	for _, tc := range []struct {
		slot int
		want int32
	}{
		{item.SlotHead, 2},
		{item.SlotChest, 2},
		{item.SlotLegs, 0},
		{item.SlotFeet, 0},
	} {
		if got := player.inventory.Get(tc.slot).Damage; got != tc.want {
			t.Errorf("槽位 %d 耐久损耗 = %d, want %d", tc.slot, got, tc.want)
		}
	}
}

func TestMobThornsArmorDurabilityAndBreak(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()

	// 荆棘 7 级（15%*7 >= 100%）确保每次调用稳定触发，验证 2 点耐久消耗。
	chest := f26EnchantStack(t, "minecraft:iron_chestplate", "minecraft:thorns", 7)
	maxDmg, ok := registry.MaxDamage(chest.ItemID)
	if !ok || maxDmg < 10 {
		t.Fatalf("unexpected iron_chestplate max damage: %d ok=%v", maxDmg, ok)
	}
	m := &mob{ID: 77, Kind: mobZombie}
	m.Equipment[protocol.EquipmentChest] = chest

	reflect, pkts := instance.mobThornsReflectWithPackets(m)
	if reflect <= 0 {
		t.Fatal("expected thorns reflect > 0")
	}
	if m.Equipment[protocol.EquipmentChest].Damage != 2 {
		t.Fatalf("mob thorns chestplate damage = %d, want 2", m.Equipment[protocol.EquipmentChest].Damage)
	}
	if len(pkts) != 0 {
		t.Fatalf("non-breaking thorns damage should not emit break equipment packet, got %d", len(pkts))
	}

	// 耐久耗尽时护甲碎裂并生成 SetEquipment 广播包。
	nearBreak := chest
	nearBreak.Damage = maxDmg - 1
	m.Equipment[protocol.EquipmentChest] = nearBreak
	reflect, pkts = instance.mobThornsReflectWithPackets(m)
	if reflect <= 0 {
		t.Fatal("expected thorns reflect > 0 on breaking hit")
	}
	if !m.Equipment[protocol.EquipmentChest].IsEmpty() {
		t.Fatalf("expected chestplate to break, still have %+v", m.Equipment[protocol.EquipmentChest])
	}
	if len(pkts) != 1 {
		t.Fatalf("expected 1 SetEquipment packet on armor break, got %d", len(pkts))
	}
}

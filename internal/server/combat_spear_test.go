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
	"gmcs/internal/world"
)

func TestSpearLungeEnchantmentLevelsAndCosts(t *testing.T) {
	s := newHopperTestServer(t)
	floor := hopperTestPad(t, s, 0, 0, 12)
	top := float64(floor + 1)

	var captured bytes.Buffer
	player := newGlideTestSession(t, s, "LungeTester", 91, &captured)
	player.setPlayerPosition(0.5, top, 0.5, 0, 0) // yaw=0 -> +Z

	spearID := mustItemID(t, "minecraft:iron_spear")
	lungeID, ok := registry.SyncEntryID("minecraft:enchantment", "minecraft:lunge")
	if !ok {
		t.Fatal("minecraft:lunge enchantment not found in registry")
	}
	slot := player.selectedHotbarSlot()

	for level := int32(1); level <= 3; level++ {
		captured.Reset()
		spear := item.Stack{
			ItemID:       spearID,
			Count:        1,
			Enchantments: []item.EnchantmentEntry{{ID: lungeID, Level: level}},
		}
		player.inventory.Set(slot, spear)
		player.stateMu.Lock()
		player.food = 20
		player.stateMu.Unlock()

		if !s.applySpearLunge(player, slot, spear) {
			t.Fatalf("applySpearLunge level %d returned false", level)
		}

		// 验证水平推进速度包（SetEntityMotion）
		wantSpeed := spearLungeBaseSpeed * float64(level)
		wantVel := protocol.EncodeEntityVelocity(player.entityID, 0, 0, wantSpeed)
		if !bytes.Contains(captured.Bytes(), wantVel) {
			t.Fatalf("level %d: missing expected SetEntityMotion velocity packet", level)
		}

		// 验证饥饿消耗 = level
		_, gotFood, _ := player.healthStatus()
		if gotFood != 20-level {
			t.Fatalf("level %d: food = %d, want %d", level, gotFood, 20-level)
		}

		// 验证耐久损耗 = 1
		updated := player.inventory.Get(slot)
		if updated.Damage != 1 {
			t.Fatalf("level %d: durability damage = %d, want 1", level, updated.Damage)
		}
	}

	// 饥饿值不足 6 时不触发 Lunge。
	spear := item.Stack{ItemID: spearID, Count: 1, Enchantments: []item.EnchantmentEntry{{ID: lungeID, Level: 1}}}
	player.inventory.Set(slot, spear)
	player.stateMu.Lock()
	player.food = 5
	player.stateMu.Unlock()
	if s.applySpearLunge(player, slot, spear) {
		t.Fatal("applySpearLunge should fail when food < 6")
	}

	// 骑乘时禁止触发 Lunge。
	player.stateMu.Lock()
	player.food = 20
	player.stateMu.Unlock()
	player.mountedVehicle.Store(999)
	if s.applySpearLunge(player, slot, spear) {
		t.Fatal("applySpearLunge should fail while mounted")
	}
	player.mountedVehicle.Store(0)
}

func TestSpearJabMaterialCooldownAndMultiTarget(t *testing.T) {
	s := newHopperTestServer(t)
	floor := hopperTestPad(t, s, 0, 0, 12)
	top := float64(floor + 1)

	var captured bytes.Buffer
	player := newGlideTestSession(t, s, "JabTester", 92, &captured)
	player.setPlayerPosition(0.5, top, 0.5, 0, 0) // yaw=0 -> +Z

	// 核对不同材料长矛冷却分档递增（木 < 铁 < 下界合金）。
	woodCD := spearCooldownTicks(testStack(t, "minecraft:wooden_spear", 1))
	ironCD := spearCooldownTicks(testStack(t, "minecraft:iron_spear", 1))
	netheriteCD := spearCooldownTicks(testStack(t, "minecraft:netherite_spear", 1))
	if !(woodCD < ironCD && ironCD < netheriteCD) {
		t.Fatalf("expected wooden(%d) < iron(%d) < netherite(%d) jab cooldown", woodCD, ironCD, netheriteCD)
	}

	// 放置两只在前方 3 格和 4 格的僵尸（都在 2.0..4.625 刺击范围内）。
	z1 := s.addMob(world.DimensionOverworld, mobZombie, 0.5, top, 3.5)
	z2 := s.addMob(world.DimensionOverworld, mobZombie, 0.5, top, 4.3)
	if z1 == nil || z2 == nil {
		t.Fatal("failed to spawn zombies")
	}
	s.entityMu.Lock()
	z1HPBefore, z2HPBefore := z1.Health, z2.Health
	s.entityMu.Unlock()

	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:diamond_spear", 1))
	player.spearCooldownUntil = time.Time{}

	hits := s.performSpearJab(player)
	if hits != 2 {
		t.Fatalf("performSpearJab hits = %d, want 2 (multi-target)", hits)
	}
	s.entityMu.Lock()
	z1HPAfter, z2HPAfter := z1.Health, z2.Health
	s.entityMu.Unlock()
	if z1HPAfter >= z1HPBefore || z2HPAfter >= z2HPBefore {
		t.Fatalf("both targets should take jab damage: z1 %.1f->%.1f, z2 %.1f->%.1f", z1HPBefore, z1HPAfter, z2HPBefore, z2HPAfter)
	}

	// 冷却期间再次刺击应被拒绝。
	if again := s.performSpearJab(player); again != 0 {
		t.Fatalf("performSpearJab during cooldown = %d, want 0", again)
	}
}

func TestSpearChargeRelativeSpeedMultiHitDismountAndMotionSync(t *testing.T) {
	s := newHopperTestServer(t)
	floor := hopperTestPad(t, s, 0, 0, 12)
	top := float64(floor + 1)

	var captured bytes.Buffer
	player := newGlideTestSession(t, s, "ChargeTester", 93, &captured)
	player.setPlayerPosition(0.5, top, 0.5, 0, 0) // yaw=0 -> +Z

	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:netherite_spear", 1))

	// 验证前冲位移同步包。
	if !s.syncSpearForwardMotion(player, 0.38) {
		t.Fatal("syncSpearForwardMotion returned false")
	}
	wantVel := protocol.EncodeEntityVelocity(player.entityID, 0, 0, 0.38)
	if !bytes.Contains(captured.Bytes(), wantVel) {
		t.Fatal("syncSpearForwardMotion did not emit expected SetEntityMotion packet")
	}

	// 构造骑乘关系：僵尸骑在僵尸马上（位于前方 3.5 格）。
	horse := s.addMob(world.DimensionOverworld, mobZombieHorse, 0.5, top, 3.5)
	rider := s.addMob(world.DimensionOverworld, mobZombie, 0.5, top+0.8, 3.5)
	if horse == nil || rider == nil {
		t.Fatal("failed to spawn mount and rider")
	}
	s.entityMu.Lock()
	horse.MobPassengers = []*mob{rider}
	rider.PassengerParentID = horse.ID
	riderHPBefore := rider.Health
	s.entityMu.Unlock()

	player.spearCharging = true
	player.spearSlot = slot
	player.spearItemID = player.inventory.Get(slot).ItemID
	player.spearStart = time.Now().Add(-1 * time.Second) // 超过 netherite 8 tick 延迟

	// 以 0.5 格/tick（= 10 格/秒，超过 netherite dismount 7.0 与 damage 4.6 阈值）向前冲锋。
	s.worldAge.Store(100)
	hits := s.tickPlayerSpearCharge(player, 0, 0, 0.5)
	if hits < 1 {
		t.Fatalf("tickPlayerSpearCharge hits = %d, want >= 1", hits)
	}
	s.entityMu.Lock()
	riderHPAfter := rider.Health
	stillMounted := rider.PassengerParentID != 0 || len(horse.MobPassengers) != 0
	s.entityMu.Unlock()
	if stillMounted {
		t.Fatal("high-speed spear charge should dismount rider from mount")
	}
	// 伤害应显著高于基础伤害（包含相对速度加成）。
	baseDmg := spearAttackDamage(player.inventory.Get(slot))
	if riderHPBefore-riderHPAfter <= baseDmg {
		t.Fatalf("charge damage %.2f should exceed base damage %.2f at 10 blocks/s", riderHPBefore-riderHPAfter, baseDmg)
	}

	// 接触冷却（10 tick）内不重复命中同一目标；冷却过后可再次命中。
	s.worldAge.Store(105)
	if mid := s.tickPlayerSpearCharge(player, 0, 0, 0.5); mid != 0 {
		t.Fatalf("expected 0 hits during contact cooldown, got %d", mid)
	}
	s.entityMu.Lock()
	rider.HurtCooldown = 0
	horse.HurtCooldown = 0
	s.entityMu.Unlock()
	s.worldAge.Store(111)
	if after := s.tickPlayerSpearCharge(player, 0, 0, 0.5); after < 1 {
		t.Fatalf("expected multi-hit after contact cooldown elapsed, got %d", after)
	}
}

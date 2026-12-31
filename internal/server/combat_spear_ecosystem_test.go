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

func TestGoldenSpearAttractsPiglin(t *testing.T) {
	s := newHopperTestServer(t)
	s.itemsEnabled = true
	floor := hopperTestPad(t, s, 4, 4, 8)
	top := float64(floor + 1)

	goldenSpear := testStack(t, "minecraft:golden_spear", 1)
	if !isPiglinLovedItem(goldenSpear) {
		t.Fatal("minecraft:golden_spear should be in #minecraft:piglin_loved")
	}

	piglin := s.addMob(world.DimensionOverworld, mobPiglin, 4.5, top, 4.5)
	if piglin == nil {
		t.Fatal("failed to spawn piglin")
	}
	s.entityMu.Lock()
	piglin.Baby = false
	s.entityMu.Unlock()

	dropped := s.spawnItem(world.DimensionOverworld, goldenSpear, 4.7, top, 4.5, 0, 0, 0, 0)
	s.entityMu.Lock()
	_, picked := s.tickPiglinBarterPickupLocked(piglin)
	_, stillOnGround := s.items[dropped.ID]
	admireTicks := piglin.PiglinBarterTicks
	reward := piglin.PiglinBarterResult
	s.entityMu.Unlock()

	if !picked {
		t.Fatal("piglin should pick up dropped golden_spear")
	}
	if stillOnGround {
		t.Fatal("dropped golden_spear should be consumed by piglin")
	}
	if admireTicks <= 0 {
		t.Fatalf("piglin PiglinBarterTicks = %d, want > 0 (admiring)", admireTicks)
	}
	if !reward.IsEmpty() {
		t.Fatalf("golden_spear should distract piglin without rolling barter reward, got %+v", reward)
	}
}

func TestSkeletonVariantsAndDrownedRejectSpearPickup(t *testing.T) {
	spear := testStack(t, "minecraft:iron_spear", 1)
	bow := testStack(t, "minecraft:bow", 1)

	rejected := []mobKind{
		mobSkeleton,
		mobStray,
		mobBogged,
		mobWitherSkeleton,
		mobParched,
		mobDrowned,
	}
	for _, kind := range rejected {
		if mobCanPickUpItem(kind, spear) {
			t.Errorf("%v should NOT pick up spears", kind)
		}
		if !mobCanPickUpItem(kind, bow) {
			t.Errorf("%v should still be allowed to pick up non-spear items", kind)
		}
	}

	allowed := []mobKind{mobZombie, mobHusk, mobPiglin, mobZombifiedPiglin}
	for _, kind := range allowed {
		if !mobCanPickUpItem(kind, spear) {
			t.Errorf("%v should be allowed to pick up spears", kind)
		}
	}
}

func TestPiglinAndZombifiedPiglinSpearChargeAI(t *testing.T) {
	s := newHopperTestServer(t)
	floor := hopperTestPad(t, s, 8, 8, 12)
	top := float64(floor + 1)

	var buf bytes.Buffer
	target := newGlideTestSession(t, s, "PiglinSpearTarget", 95, &buf)
	target.setPlayerPosition(8.5, top, 11.5, 0, 0)

	for _, kind := range []mobKind{mobPiglin, mobZombifiedPiglin} {
		m := s.addMob(world.DimensionOverworld, kind, 8.5, top, 8.5)
		if m == nil {
			t.Fatalf("failed to spawn %v", kind)
		}
		s.entityMu.Lock()
		m.Baby = false
		m.Angry = true
		m.AttackCooldown = 0
		m.Equipment[protocol.EquipmentMainHand] = testStack(t, "minecraft:golden_spear", 1)
		ctx := &aiContext{
			s:                    s,
			w:                    s.worldFor(world.DimensionOverworld),
			m:                    m,
			stats:                mobKinds[kind],
			playerTarget:         target,
			playerTargetDistance: 3.0,
			targets:              []mobTargetPlayer{{player: target, dim: world.DimensionOverworld, x: 8.5, y: top, z: 11.5, attackable: true}},
		}
		s.senseMob(ctx)
		piglinCoreGoal.Tick(ctx)
		s.entityMu.Unlock()

		if len(ctx.q.attacks) != 1 || ctx.q.attacks[0].name != "a spear" {
			t.Fatalf("%v holding spear should queue spear attack, got %+v", kind, ctx.q.attacks)
		}
	}
}

func TestSpearDoesNotTriggerSculkVibration(t *testing.T) {
	s := newHopperTestServer(t)
	floor := hopperTestPad(t, s, 0, 0, 10)
	top := float64(floor + 1)

	spear := testStack(t, "minecraft:iron_spear", 1)
	if spearTriggersSculkVibration(spear) {
		t.Fatal("iron_spear should have interact_vibrations=false")
	}

	// 在玩家身旁放置幽匿感测体（默认 phase=inactive）。
	sensorX, sensorY, sensorZ := 2, floor+1, 0
	w := s.worldFor(world.DimensionOverworld)
	inactiveSensor := mustBlockState(t, "minecraft:sculk_sensor")
	w.SetBlock(sensorX, sensorY, sensorZ, inactiveSensor)

	var buf bytes.Buffer
	player := newGlideTestSession(t, s, "SculkSpearTester", 96, &buf)
	player.setPlayerPosition(0.5, top, 0.5, 0, 0)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, spear)

	// 开始使用长矛蓄力、执行刺击、释放长矛：均不应激活幽匿感测体。
	s.handleUseItem(player, 0)
	s.performSpearJab(player)
	player.spearStart = time.Now().Add(-1 * time.Second)
	s.releaseUseItem(player)

	if got := w.BlockAt(sensorX, sensorY, sensorZ); got != inactiveSensor {
		t.Fatalf("sculk_sensor activated by spear use: got state %d, want inactive %d", got, inactiveSensor)
	}
}

func TestPiercingArrowHitsMultipleMobsInSameCell(t *testing.T) {
	s := newHopperTestServer(t)
	s.arrowsEnabled = true
	floor := hopperTestPad(t, s, 0, 0, 12)
	top := float64(floor + 1)

	// 在完全相同的方块格内放置两只僵尸，验证刺穿箭单 tick 不漏击第二只。
	z1 := s.addMob(world.DimensionOverworld, mobZombie, 4.5, top, 0.5)
	z2 := s.addMob(world.DimensionOverworld, mobZombie, 4.5, top, 0.5)
	if z1 == nil || z2 == nil {
		t.Fatal("failed to spawn same-cell zombies")
	}
	s.entityMu.Lock()
	hp1Before, hp2Before := z1.Health, z2.Health
	s.entityMu.Unlock()

	arrow := s.spawnArrow(world.DimensionOverworld, 3.5, top+1.0, 0.5, 2.5, 0, 0, 4.0, 0, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow returned nil")
	}
	s.entityMu.Lock()
	arrow.Piercing = 3 // Piercing II = up to 3 entities
	s.entityMu.Unlock()

	s.tickArrows(nil)

	s.entityMu.Lock()
	hp1After, hp2After := z1.Health, z2.Health
	pierced := arrow.Pierced
	s.entityMu.Unlock()

	if pierced != 2 {
		t.Fatalf("piercing arrow Pierced = %d, want 2 (both same-cell mobs)", pierced)
	}
	if hp1After >= hp1Before || hp2After >= hp2Before {
		t.Fatalf("both same-cell mobs should take damage: z1 %.1f->%.1f, z2 %.1f->%.1f", hp1Before, hp1After, hp2Before, hp2After)
	}
}

func TestMultishotCrossbowSecondaryProjectilesIntangible(t *testing.T) {
	s := newHopperTestServer(t)
	s.arrowsEnabled = true
	player := newOfflineTestSession(t, s, "MultishotIntangible", 97, nil)
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	slot := player.selectedHotbarSlot()

	crossbow := testStack(t, "minecraft:crossbow", 1).WithEnchantment(enchants().multishot, 1)
	player.inventory.Set(slot, crossbow)
	player.inventory.Set(item.SlotHotbarStart+1, testStack(t, "minecraft:arrow", 2))
	player.crossbowSlot = slot
	player.crossbowItemID = crossbow.ItemID
	player.crossbowStart = time.Now().Add(-2 * time.Second)

	s.loadPlayerCrossbow(player)
	loadedCrossbow := player.inventory.Get(slot)
	projectiles, ok := loadedCrossbow.ChargedProjectiles()
	if !ok || len(projectiles) != 3 {
		t.Fatalf("multishot ChargedProjectiles = (%d, %v), want (3, true)", len(projectiles), ok)
	}
	if projectiles[0].IntangibleProjectile() {
		t.Fatal("primary multishot projectile should NOT be intangible")
	}
	if !projectiles[1].IntangibleProjectile() || !projectiles[2].IntangibleProjectile() {
		t.Fatal("secondary multishot projectiles MUST carry minecraft:intangible_projectile")
	}

	// 发射后验证两支侧翼箭标记为 NoDrop=true，中心箭可拾取。
	s.firePlayerCrossbow(player, slot)
	s.entityMu.Lock()
	noDropCount := 0
	pickableCount := 0
	for _, a := range s.arrows {
		if a.NoDrop {
			noDropCount++
		} else {
			pickableCount++
		}
	}
	s.entityMu.Unlock()
	if noDropCount != 2 || pickableCount != 1 {
		t.Fatalf("multishot arrows: noDrop=%d pickable=%d, want 2 and 1", noDropCount, pickableCount)
	}
	_ = registry.ItemInTag
}

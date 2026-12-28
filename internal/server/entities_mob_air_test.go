//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestMobAirDrownAndSurfaceRecovery 验证非玩家 LivingEntity 入水消耗氧气、
// 耗尽后按 20 tick 节奏受 2 点溺水伤害、浮出水面按 +4/tick 恢复以及
// Entity Data 索引 1（DATA_AIR_SUPPLY_ID）按步长同步。
func TestMobAirDrownAndSurfaceRecovery(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	m := &mob{
		ID:        42,
		Kind:      mobPig,
		Health:    10,
		Dim:       world.DimensionOverworld,
		X:         8,
		Y:         64,
		Z:         8,
		AirTicks:  21,
		AirSynced: 300,
	}
	w.SetBlock(8, 64, 8, world.WaterBlock)
	w.SetBlock(8, 65, 8, world.WaterBlock)
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}

	// 21 -> 20：跨过 20 tick 边界，应产生一条氧气元数据同步包，无伤害。
	instance.tickMobAir(w, m, &env)
	if m.AirTicks != 20 || m.Health != 10 {
		t.Fatalf("after 1 tick: air=%d health=%v, want 20/10", m.AirTicks, m.Health)
	}
	if len(env.packets) != 1 || m.AirSynced != 20 {
		t.Fatalf("20 tick 边界应同步一次氧气元数据: packets=%d synced=%d", len(env.packets), m.AirSynced)
	}

	// 20 -> 19：非边界 tick 不发冗余包。
	env.packets = nil
	instance.tickMobAir(w, m, &env)
	if m.AirTicks != 19 || len(env.packets) != 0 {
		t.Fatalf("非边界不应发包: air=%d packets=%d", m.AirTicks, len(env.packets))
	}

	// 消耗至 0：第 20 次 tick 耗尽到 0，下一次 tick 立刻触发 2 点溺水伤害并进入 20 tick 冷却。
	for i := 0; i < 19; i++ {
		instance.tickMobAir(w, m, &env)
	}
	if m.AirTicks != 0 || m.Health != 10 {
		t.Fatalf("刚耗尽氧气时: air=%d health=%v, want 0/10", m.AirTicks, m.Health)
	}
	instance.tickMobAir(w, m, &env)
	if m.Health != 8 || m.DrownCooldown != 20 {
		t.Fatalf("首次溺水: health=%v cooldown=%d, want 8/20", m.Health, m.DrownCooldown)
	}
	// 冷却期间不受伤，冷却结束的下一 tick 再次受 2 点伤害。
	for i := 0; i < 20; i++ {
		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		instance.tickMobAir(w, m, &env)
	}
	if m.Health != 8 {
		t.Fatalf("溺水冷却期间不应受伤: health=%v, want 8", m.Health)
	}
	instance.tickMobAir(w, m, &env)
	if m.Health != 6 {
		t.Fatalf("第 21 tick 应再次受 2 点溺水伤害: health=%v, want 6", m.Health)
	}

	// 浮出水面：按 +4/tick 恢复并重置溺水冷却。
	w.SetBlock(8, 64, 8, world.AirBlock)
	w.SetBlock(8, 65, 8, world.AirBlock)
	instance.tickMobAir(w, m, &env)
	if m.AirTicks != 4 || m.DrownCooldown != 0 {
		t.Fatalf("离水首 tick 恢复: air=%d cooldown=%d, want 4/0", m.AirTicks, m.DrownCooldown)
	}
	for i := 0; i < 100; i++ {
		instance.tickMobAir(w, m, &env)
	}
	if m.AirTicks != maxPlayerAir || m.AirSynced != maxPlayerAir {
		t.Fatalf("离水恢复上限: air=%d synced=%d, want %d", m.AirTicks, m.AirSynced, maxPlayerAir)
	}
}

// TestMobAirRespirationEffectsAndTagExemptions 验证头盔水下呼吸附魔提升氧气上限、
// 潮涌能量与水下呼吸效果豁免，以及 #minecraft:can_breathe_under_water 生物天然豁免。
func TestMobAirRespirationEffectsAndTagExemptions(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	w.SetBlock(8, 65, 8, world.WaterBlock)

	// 1. 头盔水下呼吸 III：上限 300 + 3*20 = 360。
	helmetID := registry.ItemIDs["minecraft:diamond_helmet"]
	respID, ok := registry.EnchantmentID("minecraft:respiration")
	if !ok {
		t.Fatal("缺少 minecraft:respiration 附魔")
	}
	z := &mob{
		ID:       100,
		Kind:     mobZombie,
		Health:   20,
		Dim:      world.DimensionOverworld,
		X:        8,
		Y:        64,
		Z:        8,
		AirTicks: 360,
	}
	z.Equipment[protocol.EquipmentHead] = item.Stack{ItemID: helmetID, Count: 1}.WithEnchantment(respID, 3)
	if got := mobMaxAirSupply(z); got != 360 {
		t.Fatalf("水下呼吸 III 氧气上限 = %d, want 360", got)
	}
	env := mobEnvironment{dim: z.Dim, kind: z.Kind, x: z.X, z: z.Z}
	instance.tickMobAir(w, z, &env)
	if z.AirTicks != 359 {
		t.Fatalf("带水下呼吸 III 入水 1 tick: air=%d, want 359", z.AirTicks)
	}

	// 2. 潮涌能量效果豁免并恢复至含附魔上限（360）。
	z.AirTicks = 10
	applyMobEffectInstance(&z.Effects, registry.MobEffectConduitPower, 200, 0)
	instance.tickMobAir(w, z, &env)
	if z.AirTicks != 360 || z.Health != 20 {
		t.Fatalf("潮涌能量未豁免/恢复氧气: air=%d health=%v", z.AirTicks, z.Health)
	}

	// 3. #minecraft:can_breathe_under_water（如骷髅）天然豁免溺水。
	sk := instance.addMob(world.DimensionOverworld, mobSkeleton, 8.5, 64, 8.5)
	if sk == nil {
		t.Fatal("addMob skeleton failed")
	}
	sk.Health = 20
	sk.AirTicks = 0
	instance.tickMobAir(w, sk, &env)
	if sk.Health != 20 {
		t.Fatalf("#can_breathe_under_water 生物不应溺水: health=%v", sk.Health)
	}
}

// TestMobAirPersistenceRoundTrip 验证非满氧气值通过 entities.json 存档与重载后保持一致。
func TestMobAirPersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir
	cfg.SpawnMonsters = false

	srv1, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	spx, spy, spz := srv1.spawnPositionFor(world.DimensionOverworld)
	m := srv1.addMob(world.DimensionOverworld, mobPig, spx+2, spy, spz+2)
	if m == nil {
		t.Fatal("addMob failed")
	}
	srv1.entityMu.Lock()
	m.PersistenceRequired = true
	m.AirTicks = 77
	m.AirSynced = 77
	srv1.entityMu.Unlock()
	if err := srv1.saveEntities(); err != nil {
		t.Fatalf("saveEntities: %v", err)
	}

	srv2, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	srv2.entityMu.Lock()
	defer srv2.entityMu.Unlock()
	var found *mob
	for _, candidate := range srv2.mobs {
		if candidate.Kind == mobPig && candidate.PersistenceRequired {
			found = candidate
			break
		}
	}
	if found == nil {
		t.Fatal("重载后未找到持久化猪实体")
	}
	if found.AirTicks != 77 || found.AirSynced != 77 {
		t.Fatalf("重载后 AirTicks/AirSynced = %d/%d, want 77/77", found.AirTicks, found.AirSynced)
	}
}

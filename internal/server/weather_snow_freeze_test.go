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

// 雪层融化与生物细雪冻结的测试。
//
// 原版对照（官方 1.21.11 服务端反编译）：
//   - SnowLayerBlock.randomTick：level.getBrightness(LightLayer.BLOCK, pos) > 11
//     时 dropResources + removeBlock（整格雪层一次移除，雪块 snow_block 无此随机刻）；
//   - PowderSnowBlock 的 InsideBlockEffectType.FREEZE（每个重叠方块 +1，上限 140）、
//     LivingEntity.tick 的 freezing 段（离开时 -2、每 40 tick 1 点 freeze 伤害）。

// TestSnowLayerMeltsInBlockLight 验证雪层随机刻的方块光门槛：
// 方块光 > 11 的雪层被移除，方块光不足的雪层保留，雪块不受影响。
func TestSnowLayerMeltsInBlockLight(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	snow, ok := snowLayerState(1)
	if !ok {
		t.Fatal("缺少雪层方块状态")
	}
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	snowBlock, err := registry.BlockStateID("minecraft:snow_block")
	if err != nil {
		t.Fatal(err)
	}

	// 亮处：雪层旁边放发光方块，雪层所在格的方块光为 14 > 11。
	if !w.SetBlock(baseX, floorY, baseZ, snow) {
		t.Fatal("放置雪层失败")
	}
	if !w.SetBlock(baseX+1, floorY, baseZ, glowstone) {
		t.Fatal("放置发光方块失败")
	}
	if light := w.LightAt(baseX, floorY, baseZ, false); light <= snowMeltBlockLight {
		t.Fatalf("亮处雪层方块光 = %d, want > %d", light, snowMeltBlockLight)
	}
	if !instance.trySnowMelt(w, baseX, baseZ) {
		t.Fatal("亮处雪层应融化（方块光 > 11）")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != world.AirBlock {
		t.Fatalf("融化后方块状态 = %d, want 空气", got)
	}

	// 暗处：同一平台里远离光源的列，方块光 ≤ 11，雪层保留
	// （该列天空光仍为 15，用于确认日光不会融雪）。
	darkX := baseX + 15
	if !w.SetBlock(darkX, floorY, baseZ, snow) {
		t.Fatal("放置暗处雪层失败")
	}
	if light := w.LightAt(darkX, floorY, baseZ, false); light > snowMeltBlockLight {
		t.Fatalf("暗处方块光 = %d, want ≤ %d", light, snowMeltBlockLight)
	}
	if instance.trySnowMelt(w, darkX, baseZ) {
		t.Fatal("暗处雪层不应融化")
	}
	if layers, isSnow := snowLayerCount(w.BlockAt(darkX, floorY, baseZ)); !isSnow || layers != 1 {
		t.Fatalf("暗处雪层 = %d 层 (isSnow=%v), want 1 层", layers, isSnow)
	}

	// 多层雪层一次全部移除（原版 removeBlock 直接删除整格方块）。
	deep, ok := snowLayerState(2)
	if !ok {
		t.Fatal("缺少两层雪层状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, deep) {
		t.Fatal("放置两层雪层失败")
	}
	if light := w.LightAt(baseX, floorY, baseZ, false); light <= snowMeltBlockLight {
		t.Fatalf("两层雪层方块光 = %d, want > %d", light, snowMeltBlockLight)
	}
	if !instance.trySnowMelt(w, baseX, baseZ) {
		t.Fatal("亮处两层雪层应融化")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != world.AirBlock {
		t.Fatalf("两层雪层融化后 = %d, want 空气（整格移除，不是逐层递减）", got)
	}

	// 雪块没有该随机刻，亮处也不被移除。
	if !w.SetBlock(baseX, floorY, baseZ, snowBlock) {
		t.Fatal("放置雪块失败")
	}
	if instance.trySnowMelt(w, baseX, baseZ) {
		t.Fatal("雪块不应被融化随机刻移除")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != snowBlock {
		t.Fatalf("雪块状态 = %d, want %d", got, snowBlock)
	}
}

// freezePowderSnowSetup 在石质平台上生成一只僵尸与两层细雪，返回服务器、
// 世界与该生物（细雪填满脚部与头部两格）。
func freezePowderSnowSetup(t *testing.T, name string, kind mobKind) (*Server, *world.World, *mob, [3]int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	powder, err := registry.BlockStateID("minecraft:powder_snow")
	if err != nil {
		t.Fatal(err)
	}
	m := instance.addMob(world.DimensionOverworld, kind, float64(baseX)+0.5, float64(floorY), float64(baseZ)+0.5)
	if m == nil {
		t.Fatal("addMob 失败")
	}
	// NoAI 固定位置（原版 NoAI 生物仍推进 baseTick/环境结算），
	// PersistenceRequired 避免按距离清除，并清空随机装备
	// （皮革靴子在 freeze_immune_wearables 标签里，会免疫冻结）。
	m.NoAI = true
	m.PersistenceRequired = true
	m.Equipment = [protocol.EquipmentSlotCount]item.Stack{}
	if !w.SetBlock(baseX, floorY, baseZ, powder) || !w.SetBlock(baseX, floorY+1, baseZ, powder) {
		t.Fatal("放置细雪失败")
	}
	return instance, w, m, [3]int{baseX, floorY, baseZ}
}

// tickFreeze 在 entityMu 下推进一次冻结结算（直接调用，用于只关心冻结状态的断言）。
func tickFreeze(instance *Server, w *world.World, m *mob) {
	instance.entityMu.Lock()
	instance.tickMobFreeze(w, m)
	instance.entityMu.Unlock()
}

// TestMobFreezeTicksInPowderSnow 验证生物在细雪中累计冻结 tick、完全冻结后
// 按周期受到冻结伤害，离开细雪后按每 tick 2 点衰减且不再受伤。
// 冻结通过完整 tick 推进，以覆盖 Tick 中对 tickMobFreeze 的接线。
func TestMobFreezeTicksInPowderSnow(t *testing.T) {
	instance, w, m, pos := freezePowderSnowSetup(t, "FreezeMob", mobZombie)
	// 固定为夜晚：白天阳光下僵尸会被点燃，干扰生命值断言。
	instance.worldAge.Store(worldNightStart + 1000)
	baseX, floorY, baseZ := pos[0], pos[1], pos[2]

	// 碰撞盒 0.6×1.95 与两层细雪重叠，原版对每个重叠方块应用一次 FREEZE，
	// 因此每 tick 累加 2；上限 140（原版 getTicksRequiredToFreeze）。
	for i := 0; i < mobFreezeTicksRequired/mobFreezeDecayPerTick; i++ {
		instance.tick()
	}
	if m.TicksFrozen != mobFreezeTicksRequired {
		t.Fatalf("细雪中冻结 tick = %d, want %d（两层细雪每 tick +2）",
			m.TicksFrozen, mobFreezeTicksRequired)
	}

	// 完全冻结后每 40 tick 受到 1 点冻结伤害。
	healthFrozen := m.Health
	for i := 0; i < mobFreezeHurtFrequency; i++ {
		instance.tick()
	}
	if want := healthFrozen - mobFreezeDamage; m.Health != want {
		t.Fatalf("完全冻结 %d tick 后生命值 = %v, want %v", mobFreezeHurtFrequency, m.Health, want)
	}

	// 离开细雪：每 tick 衰减 2，且不再受到冻结伤害。
	w.SetBlock(baseX, floorY, baseZ, world.AirBlock)
	w.SetBlock(baseX, floorY+1, baseZ, world.AirBlock)
	instance.tick()
	if want := mobFreezeTicksRequired - mobFreezeDecayPerTick; m.TicksFrozen != want {
		t.Fatalf("离开细雪后冻结 tick = %d, want %d", m.TicksFrozen, want)
	}
	healthAfterLeave := m.Health
	for i := 0; i < mobFreezeTicksRequired/mobFreezeDecayPerTick; i++ {
		instance.tick()
	}
	if m.TicksFrozen != 0 {
		t.Fatalf("离开细雪后冻结 tick = %d, want 0", m.TicksFrozen)
	}
	if m.Health != healthAfterLeave {
		t.Fatalf("离开细雪后生命值 %v 变化（离开时 %v）", m.Health, healthAfterLeave)
	}

	// 火方块注册的 CLEAR_FREEZE 会把冻结 tick 清零（原版 BaseFireBlock）。
	instance.entityMu.Lock()
	m.TicksFrozen = 100
	instance.entityMu.Unlock()
	if !instance.placeFireAt(w, world.DimensionOverworld, baseX, floorY, baseZ) {
		t.Fatal("placeFireAt = false, want true")
	}
	tickFreeze(instance, w, m)
	if m.TicksFrozen != 0 {
		t.Fatalf("火中冻结 tick = %d, want 0", m.TicksFrozen)
	}
}

// TestPowderSnowDoesNotFreezeImmuneMob 验证 freeze_immune_entity_types 生物
// （雪傀儡）与穿戴 freeze_immune_wearables（皮革靴子）的生物不累计冻结 tick。
func TestPowderSnowDoesNotFreezeImmuneMob(t *testing.T) {
	instance, w, golem, _ := freezePowderSnowSetup(t, "FreezeImmune", mobSnowGolem)
	for i := 0; i < mobFreezeTicksRequired; i++ {
		tickFreeze(instance, w, golem)
	}
	if golem.TicksFrozen != 0 {
		t.Fatalf("雪傀儡冻结 tick = %d, want 0（freeze_immune_entity_types）", golem.TicksFrozen)
	}

	boots, err := item.FromName("minecraft:leather_boots", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !registry.ItemInTag("minecraft:freeze_immune_wearables", boots.ItemID) {
		t.Fatalf("皮革靴子不在 freeze_immune_wearables 标签中（物品 ID %d）", boots.ItemID)
	}
	_, w2, zombie, _ := freezePowderSnowSetup(t, "FreezeBoots", mobZombie)
	instance.entityMu.Lock()
	zombie.Equipment[protocol.EquipmentFeet] = boots
	instance.entityMu.Unlock()
	for i := 0; i < mobFreezeTicksRequired; i++ {
		tickFreeze(instance, w2, zombie)
	}
	if zombie.TicksFrozen != 0 {
		t.Fatalf("穿皮革靴子生物的冻结 tick = %d, want 0（freeze_immune_wearables）", zombie.TicksFrozen)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 滴水石锥支撑与坠落石钟乳回归测试。
//
// 原版依据（1.21.11 PointedDripstoneBlock 反编译 efq）：
//   - 朝上石笋失去下方支撑后计划刻 1 tick 到期直接破坏并掉落；
//   - 朝下石钟乳失去上方支撑后计划刻 2 tick 到期，把整段同朝向锥体转为
//     falling_block，tip/tip_merge 实体带 hurtEntities 与按长度计算的伤害；
//   - falling_block 落地时若 pointed_dripstone 无法存活则不放置并掉落物品。

func TestPointedDripstoneStalagmiteDropsWhenSupportRemoved(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 8)
	x, z := 0, 0
	stone := registry.BlockStateIDs["minecraft:stone"]
	tipUp := dripstoneStateForTest(t, pointedDripstoneThicknessTip, false, false)
	supportY := groundY + 1
	tipY := supportY + 1
	if !w.SetBlock(x, supportY, z, stone) || !w.SetBlock(x, tipY, z, tipUp) {
		t.Fatal("搭建石笋测试结构失败")
	}

	w.SetBlock(x, supportY, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, supportY, z, int32(world.AirBlock))
	// 先调度 1 tick，尚未到期时仍保留原方块。
	if got := w.BlockAt(x, tipY, z); got != tipUp {
		t.Fatalf("调度后未到期即移除石笋：state=%d", got)
	}
	instance.tickRedstoneOnce()
	if got := w.BlockAt(x, tipY, z); got != world.AirBlock {
		t.Fatalf("石笋失去支撑后未移除：state=%d", got)
	}
	if got := specialSupportTestDropCount(t, instance, pointedDripstoneBlockName); got != 1 {
		t.Fatalf("石笋掉落 pointed_dripstone = %d，want 1", got)
	}
}

func TestPointedDripstoneStalactiteFallsWhenSupportRemoved(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 12)
	x, z := 0, 0
	stone := registry.BlockStateIDs["minecraft:stone"]
	base := dripstoneStateForTest(t, 4, true, false) // DOWN/base
	frustum := dripstoneStateForTest(t, 2, true, false)
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	ceilingY := groundY + 5
	baseY := groundY + 4
	tipY := groundY + 3
	if !w.SetBlock(x, ceilingY, z, stone) ||
		!w.SetBlock(x, baseY, z, base) ||
		!w.SetBlock(x, tipY, z, tip) {
		t.Fatal("搭建石钟乳测试结构失败")
	}

	// 支撑仍在时邻居更新不调度也不移除。
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, ceilingY, z, int32(stone))
	instance.tickRedstoneOnce()
	instance.tickRedstoneOnce()
	// 邻居更新会按相邻 tip 重算厚度：上方 base 段变为 frustum。
	if w.BlockAt(x, baseY, z) != frustum || w.BlockAt(x, tipY, z) != tip {
		t.Fatal("支撑仍在时石钟乳被误移除或厚度未重算")
	}

	w.SetBlock(x, ceilingY, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, ceilingY, z, int32(world.AirBlock))
	// 朝下石钟乳等待 2 tick。
	instance.tickRedstoneOnce()
	if w.BlockAt(x, baseY, z) != frustum {
		t.Fatal("石钟乳在 2 tick 延迟前就被移除")
	}
	instance.tickRedstoneOnce()
	if w.BlockAt(x, baseY, z) != world.AirBlock || w.BlockAt(x, tipY, z) != world.AirBlock {
		t.Fatal("石钟乳失去支撑后未转为 falling_block")
	}

	instance.entityMu.Lock()
	var falling []fallingBlock
	for _, f := range instance.fallingBlocks {
		falling = append(falling, *f)
	}
	instance.entityMu.Unlock()
	if len(falling) != 2 {
		t.Fatalf("坠落石钟乳实体数 = %d，want 2", len(falling))
	}
	hurtCount := 0
	for _, f := range falling {
		if !f.HurtEntities {
			continue
		}
		hurtCount++
		if f.FallDamagePerDistance != 6 || f.FallDamageMax != 40 {
			t.Fatalf("锥尖 hurt 参数 = %v/%v，want 6/40", f.FallDamagePerDistance, f.FallDamageMax)
		}
	}
	if hurtCount != 1 {
		t.Fatalf("带 hurtEntities 的锥尖实体 = %d，want 1", hurtCount)
	}

	// 落地时石钟乳无法存活：不放置方块，全部掉落物品。
	for i := 0; i < 200; i++ {
		instance.tickFallingBlocks()
		if fallingTestBlockCount(instance) == 0 {
			break
		}
	}
	if fallingTestBlockCount(instance) != 0 {
		t.Fatal("坠落石钟乳未在预期时间内落地")
	}
	for _, y := range []int{tipY, baseY} {
		if got := w.BlockAt(x, y, z); got != world.AirBlock {
			t.Fatalf("落地石钟乳不应放置为方块：(%d,%d) state=%d", x, y, got)
		}
	}
	if got := specialSupportTestDropCount(t, instance, pointedDripstoneBlockName); got != 2 {
		t.Fatalf("石钟乳落地掉落 pointed_dripstone = %d，want 2", got)
	}
}

func TestFallingStalactiteDamageUsesHurtFields(t *testing.T) {
	instance := newHopperTestServer(t)
	if id, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:falling_stalactite"); !ok ||
		instance.fallingStalactiteDamageTypeID() != id {
		t.Fatalf("falling_stalactite 伤害类型未解析：id=%v ok=%v", instance.fallingStalactiteDamageTypeID(), ok)
	}
	landY := fallingAnvilTestPad(t, instance, 8, 80, 8)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, float64(landY), 8.5)
	startHealth := zombie.Health
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	block := addFallingTestBlock(t, instance, pointedDripstoneBlockName, 8.5, float64(landY)+0.5, 8.5, 1.5)
	block.State = tip
	block.HurtEntities = true
	block.FallDamagePerDistance = 6
	block.FallDamageMax = 40

	instance.tickFallingBlocks()

	want := fallingBlockHurtDamage(block.FallDistance, 6, 40)
	if got := startHealth - zombie.Health; got != want {
		t.Fatalf("坠落石钟乳伤害 = %v，want %v", got, want)
	}
	if got := startHealth - zombie.Health; got != 6 {
		t.Fatalf("坠落石钟乳伤害 = %v，want 6", got)
	}
}

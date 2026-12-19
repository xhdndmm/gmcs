//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// 水炼药锅熄灭着火与清除细雪冻结的回归测试。
//
// 行为约定：玩家/生物站在任意水位（1–3）的水炼药锅里时熄灭火、清除冻结
// tick，且不受到伤害；空锅不产生任何效果；岩浆锅的点燃与伤害路径保持不变。
// 脚部高度沿用营火顶面（7/16）的近似值，与既有岩浆锅伤害测试一致，
// floor(y) 落在锅内方块。

// TestWaterCauldronExtinguishesPlayerFireAndFreeze 验证玩家在水炼药锅中
// （任意水位）着火 tick 与冻结 tick 都被清零且不掉血。
func TestWaterCauldronExtinguishesPlayerFireAndFreeze(t *testing.T) {
	spec := newCampfireTestSpec(t)
	player := spec.player
	player.health = maxPlayerHealth
	player.food = maxPlayerFood
	x, y, z := buildSpotNearSpawn(t, spec.server)
	for _, level := range []int{1, 3} {
		state := mustWaterCauldron(t, level)
		if !spec.server.testWorld().SetBlock(x, y, z, state) {
			t.Fatalf("放置水炼药锅 level=%d 失败", level)
		}
		player.setPlayerPosition(float64(x)+0.5, campfireTopY(y), float64(z)+0.5, 0, 0)
		player.fireTicks.Store(mobFireBlockTicks)
		player.ticksFrozen.Store(mobFreezeTicksRequired)

		player.tickEnvironment(spec.server, []*session{player})

		if ticks := player.fireTicks.Load(); ticks != 0 {
			t.Fatalf("水炼药锅 level=%d 中着火 tick = %d, want 0", level, ticks)
		}
		if frozen := player.ticksFrozen.Load(); frozen != 0 {
			t.Fatalf("水炼药锅 level=%d 中冻结 tick = %d, want 0", level, frozen)
		}
		if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
			t.Fatalf("水炼药锅 level=%d 造成伤害：health = %v, want %v",
				level, health, maxPlayerHealth)
		}
	}
}

// TestWaterCauldronExtinguishesMobFireAndFreeze 验证生物在水炼药锅中着火
// tick 与冻结 tick 都被清零且不掉血。
func TestWaterCauldronExtinguishesMobFireAndFreeze(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z, _ := cauldronTestBlock(t, spec, "minecraft:water_cauldron")
	m := spec.server.addMob(world.DimensionOverworld, mobPig,
		float64(x)+0.5, campfireTopY(y), float64(z)+0.5)
	if m == nil {
		t.Fatal("生成生物失败")
	}
	m.FireTicks = mobFireBlockTicks
	m.TicksFrozen = mobFreezeTicksRequired
	health := m.Health

	spec.server.entityMu.Lock()
	_, _ = spec.server.tickMobEnvironment(spec.server.testWorld(), m)
	_, _ = spec.server.tickMobFreeze(spec.server.testWorld(), m)
	spec.server.entityMu.Unlock()

	if m.FireTicks != 0 {
		t.Fatalf("水炼药锅中生物着火 tick = %d, want 0", m.FireTicks)
	}
	if m.TicksFrozen != 0 {
		t.Fatalf("水炼药锅中生物冻结 tick = %d, want 0", m.TicksFrozen)
	}
	if m.Health != health {
		t.Fatalf("水炼药锅中生物受到伤害：health = %v, want %v", m.Health, health)
	}
}

// TestEmptyCauldronDoesNotExtinguish 验证空炼药锅不会熄灭火，也不会清除
// 冻结 tick。
func TestEmptyCauldronDoesNotExtinguish(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z, _ := cauldronTestBlock(t, spec, "minecraft:cauldron")
	player := spec.player
	player.health = maxPlayerHealth
	player.food = maxPlayerFood
	player.setPlayerPosition(float64(x)+0.5, campfireTopY(y), float64(z)+0.5, 0, 0)
	// 101 tick 不落在每秒火焰伤害的结算点上，避免无关掉血干扰断言。
	player.fireTicks.Store(101)
	player.ticksFrozen.Store(100)

	player.tickEnvironment(spec.server, []*session{player})

	if ticks := player.fireTicks.Load(); ticks != 100 {
		t.Fatalf("空炼药锅中着火 tick = %d, want 100（仅自然递减）", ticks)
	}
	if frozen := player.ticksFrozen.Load(); frozen != 98 {
		t.Fatalf("空炼药锅中冻结 tick = %d, want 98（仅自然衰减）", frozen)
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("空炼药锅造成伤害：health = %v, want %v", health, maxPlayerHealth)
	}
}

// TestLavaCauldronStillDamagesPlayer 验证岩浆锅行为不变：站入后受到岩浆伤害
// 并被点燃。
func TestLavaCauldronStillDamagesPlayer(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z, _ := cauldronTestBlock(t, spec, "minecraft:lava_cauldron")
	player := spec.player
	player.health = maxPlayerHealth
	player.food = maxPlayerFood
	player.setPlayerPosition(float64(x)+0.5, campfireTopY(y), float64(z)+0.5, 0, 0)

	player.tickEnvironment(spec.server, []*session{player})

	health, _, _ := player.healthStatus()
	if got := maxPlayerHealth - health; got != envLavaCauldronDamage {
		t.Fatalf("岩浆锅伤害 = %v, want %v", got, envLavaCauldronDamage)
	}
	if player.fireTicks.Load() <= 0 {
		t.Fatal("进入岩浆锅后未着火")
	}
}

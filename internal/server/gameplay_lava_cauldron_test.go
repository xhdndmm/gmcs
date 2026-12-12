//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"
)

// 岩浆炼药锅（minecraft:lava_cauldron）伤害节奏回归测试。
//
// 岩浆锅的伤害/点燃逻辑已在 environment.go（玩家）与 mob_fire.go（生物）中实现，
// 并由 TestLavaCauldronBurnsPlayerAndMob / TestLavaCauldronStillDamagesPlayer 覆盖。
// 这里只固定题目要求的节奏：非抗火实体每次结算 1 点岩浆伤害并被点燃，实际频率由
// 0.5 秒（10 tick）受击无敌帧限制，也就是“约 1 点 / 10 tick”。

// TestLavaCauldronDamageCadence 验证站在岩浆锅里连续 tick 只会在无敌帧允许时
// 结算岩浆伤害：同一无敌帧内多次环境结算只生效一次，无敌帧结束后再结算一次。
func TestLavaCauldronDamageCadence(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z, _ := cauldronTestBlock(t, spec, "minecraft:lava_cauldron")
	player := spec.player
	player.health = maxPlayerHealth
	player.food = maxPlayerFood
	player.setPlayerPosition(float64(x)+0.5, campfireTopY(y), float64(z)+0.5, 0, 0)

	// 连续 10 tick 的环境结算：无敌帧只允许第一次生效。
	for tick := 0; tick < 10; tick++ {
		player.tickEnvironment(spec.server, []*session{player})
	}
	health, _, _ := player.healthStatus()
	if got := maxPlayerHealth - health; got != envLavaCauldronDamage {
		t.Fatalf("无敌帧内的岩浆锅累计伤害 = %v, want %v（每次结算 %v 点）",
			got, envLavaCauldronDamage, envLavaCauldronDamage)
	}
	if player.fireTicks.Load() <= 0 {
		t.Fatal("站在岩浆锅里未被点燃")
	}

	// 无敌帧过期后再结算一次：累计 2 次伤害。
	player.lastHurt = time.Now().Add(-playerHurtCooldown - time.Millisecond)
	player.tickEnvironment(spec.server, []*session{player})
	health, _, _ = player.healthStatus()
	if got := maxPlayerHealth - health; got != 2*envLavaCauldronDamage {
		t.Fatalf("无敌帧过期后的累计伤害 = %v, want %v", got, 2*envLavaCauldronDamage)
	}
}

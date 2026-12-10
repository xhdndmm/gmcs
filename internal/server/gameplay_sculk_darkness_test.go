//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 幽匿尖啸者 Darkness 回归测试：第 3 级警告前不施加、第 3 级施加、重复触发
// 只刷新时长，且创造/旁观者与半径外玩家不受影响。

// sculkDarknessRemaining 返回玩家当前 Darkness 的剩余持续时间（0 表示不存在）。
func sculkDarknessRemaining(player *session) int32 {
	for _, effect := range player.activeEffects() {
		if effect.ID == registry.MobEffectDarkness {
			return effect.Duration
		}
	}
	return 0
}

// sculkShriekerTestPos 返回玩家脚下所在方块坐标，作为尖啸者位置（距离 0，
// 一定落在 Darkness 作用半径内）。
func sculkShriekerTestPos(player *session) [3]int {
	x, y, z, _, _ := player.playerPosition()
	return [3]int{int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))}
}

// TestSculkShriekerDarknessOnThirdWarning 验证第 3 级警告施加 Darkness，
// 且再次到达第 3 级只把时长刷新回 sculkShriekerDarknessTicks（不叠加）。
func TestSculkShriekerDarknessOnThirdWarning(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ShriekerDarkness")
	player := findSession(t, instance, "ShriekerDarkness")
	shriekerState, ok := sculkShriekerStateFor(true, false, false)
	if !ok {
		t.Fatal("无法构造 can_summon 尖啸者状态")
	}
	pos := sculkShriekerTestPos(player)

	instance.respondToShrieker(world.DimensionOverworld, pos, shriekerState)
	if player.hasEffect(registry.MobEffectDarkness) {
		t.Fatal("第 1 级警告不应施加 Darkness")
	}
	instance.respondToShrieker(world.DimensionOverworld, pos, shriekerState)
	if player.hasEffect(registry.MobEffectDarkness) {
		t.Fatal("第 2 级警告不应施加 Darkness")
	}
	instance.respondToShrieker(world.DimensionOverworld, pos, shriekerState)
	if got := sculkDarknessRemaining(player); got != sculkShriekerDarknessTicks {
		t.Fatalf("第 3 级警告的 Darkness 时长 = %d, want %d", got, sculkShriekerDarknessTicks)
	}

	// 时长衰减后，再走一整轮警告（第 4 级召唤并清零 → 1 → 2 → 3 级）。
	advanceEffectDuration(player, 100)
	if got := sculkDarknessRemaining(player); got != sculkShriekerDarknessTicks-100 {
		t.Fatalf("Darkness 衰减后时长 = %d, want %d", got, sculkShriekerDarknessTicks-100)
	}
	for i := 0; i < sculkShriekerMaxWarningLevel; i++ {
		instance.respondToShrieker(world.DimensionOverworld, pos, shriekerState)
	}
	if got := sculkDarknessRemaining(player); got != sculkShriekerDarknessTicks {
		t.Fatalf("再次触发后的 Darkness 时长 = %d, want %d（应刷新而非叠加）", got, sculkShriekerDarknessTicks)
	}
}

// TestSculkShriekerDarknessSkipsUnaffectedPlayers 验证创造/旁观玩家与半径外
// 玩家不会被第 3 级警告施加 Darkness。
func TestSculkShriekerDarknessSkipsUnaffectedPlayers(t *testing.T) {
	// 子测试名同时用作玩家名，必须遵守原版 16 字符用户名上限（见
	// session_part3.go 的登录名校验）。
	cases := []struct {
		name string
		mode config.GameMode
		far  bool
	}{
		{name: "SculkSpectator", mode: config.GameModeSpectator},
		{name: "SculkCreative", mode: config.GameModeCreative},
		{name: "SculkFarPlayer", mode: config.GameModeSurvival, far: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			instance, _ := joinServer(t, cfg, tc.name)
			player := findSession(t, instance, tc.name)
			player.setGameMode(uint8(tc.mode))
			shriekerState, ok := sculkShriekerStateFor(true, false, false)
			if !ok {
				t.Fatal("无法构造 can_summon 尖啸者状态")
			}
			pos := sculkShriekerTestPos(player)
			if tc.far {
				x, y, z, _, _ := player.playerPosition()
				offset := float64(sculkShriekerDarknessRadius + 8)
				player.setPlayerPosition(x+offset, y, z, 0, 0)
			}
			// 走满一整轮警告（含第 3 级）也应不受影响。
			for i := 0; i < sculkShriekerMaxWarningLevel; i++ {
				instance.respondToShrieker(world.DimensionOverworld, pos, shriekerState)
			}
			if player.hasEffect(registry.MobEffectDarkness) {
				t.Fatalf("玩家（mode=%d far=%v）不应获得 Darkness", tc.mode, tc.far)
			}
		})
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 攻击距离回归测试：玩家攻击实体按原版实体交互距离上限校验（生存/冒险 3 格、
// 创造 5 格，水平与竖直分量都不超过上限），超出距离的攻击被丢弃，不产生
// 伤害与击退。
//
// 未验证项：gmcs 的近战攻击目前不消耗武器耐久（damageInventoryItem 只用于
// 盾牌/护甲/工具使用路径），因此“不产生耐久损耗”由提前返回保证，没有可断言
// 的武器耐久变化。

// TestAttackReachBounds 验证 attackInReach 的边界值：生存 3 格、创造 5 格，
// 水平与竖直分量分别比较（斜向目标按分量而非 3D 距离判定，见 attackInReach
// 的近似说明）。
func TestAttackReachBounds(t *testing.T) {
	_, player, _ := newExecuteTestServer(t)
	player.setPlayerPosition(0, 64, 0, 0, 0)
	cases := []struct {
		name   string
		dx, dy float64
		want   bool
	}{
		{name: "horizontal-inside", dx: 2.9, want: true},
		{name: "horizontal-outside", dx: 3.1},
		{name: "vertical-inside", dy: 2.9, want: true},
		{name: "vertical-outside", dy: 3.1},
		{name: "diagonal", dx: 2, dy: 2, want: true},
	}
	for _, tc := range cases {
		if got := attackInReach(player, 0, 64, 0, tc.dx, 64+tc.dy, 0); got != tc.want {
			t.Fatalf("生存 %s: attackInReach = %v, want %v", tc.name, got, tc.want)
		}
	}

	player.setGameMode(uint8(config.GameModeCreative))
	creative := []struct {
		name   string
		dx, dy float64
		want   bool
	}{
		{name: "horizontal-inside", dx: 4.9, want: true},
		{name: "horizontal-outside", dx: 5.1},
		{name: "vertical-inside", dy: 4.9, want: true},
		{name: "vertical-outside", dy: 5.1},
	}
	for _, tc := range creative {
		if got := attackInReach(player, 0, 64, 0, tc.dx, 64+tc.dy, 0); got != tc.want {
			t.Fatalf("创造 %s: attackInReach = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAttackOutOfReachDiscarded 验证 handleAttack 对超出交互距离的目标直接
// 丢弃：生命值不变、位置（击退）不变；距离内的同一目标正常扣血。竖直方向
// 使用同一上限：创造 5 格内可以攻击头顶 4 格的生物，生存 3 格上限仍然丢弃。
func TestAttackOutOfReachDiscarded(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)
	baseX, floorY, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnY))-1, int(math.Floor(spawnZ))
	clearCorridor(instance, baseX, floorY, baseZ, 5, 8)
	// 竖直方向的攻击路径需要更高的通空气柱（头顶 4 格的生物）。
	for dy := 5; dy <= 7; dy++ {
		for dx := -1; dx <= 1; dx++ {
			instance.testWorld().SetBlock(baseX+dx, floorY+dy, baseZ, world.AirBlock)
		}
	}

	// hitAt 把僵尸放到指定偏移、重置受击状态后攻击，返回剩余生命与击退位移。
	hitAt := func(dx, dy float64, creative bool) (float32, float64) {
		t.Helper()
		m := instance.addMob(world.DimensionOverworld, mobZombie, spawnX+dx, spawnY+dy, spawnZ)
		if m == nil {
			t.Fatal("生成测试僵尸失败")
		}
		if creative {
			player.setGameMode(uint8(config.GameModeCreative))
		} else {
			player.setGameMode(uint8(config.GameModeSurvival))
		}
		instance.handleAttack(player, m.ID)
		instance.entityMu.Lock()
		health, knockback := m.Health, math.Hypot(m.X-(spawnX+dx), m.Z-spawnZ)
		instance.entityMu.Unlock()
		// 清理本次生成的生物，避免影响后续场景的距离判定。
		instance.entityMu.Lock()
		delete(instance.mobs, m.ID)
		instance.entityMu.Unlock()
		return health, knockback
	}

	if health, _ := hitAt(2.5, 0, false); health >= mobKinds[mobZombie].health {
		t.Fatalf("生存 2.5 格攻击未造成伤害：health=%v", health)
	}
	if health, knockback := hitAt(3.5, 0, false); health != mobKinds[mobZombie].health || knockback > 0 {
		t.Fatalf("生存 3.5 格攻击未被丢弃：health=%v knockback=%v", health, knockback)
	}
	if health, _ := hitAt(4.5, 0, true); health >= mobKinds[mobZombie].health {
		t.Fatalf("创造 4.5 格攻击未造成伤害：health=%v", health)
	}
	if health, knockback := hitAt(5.5, 0, true); health != mobKinds[mobZombie].health || knockback > 0 {
		t.Fatalf("创造 5.5 格攻击未被丢弃：health=%v knockback=%v", health, knockback)
	}
	if health, _ := hitAt(0, 4, true); health >= mobKinds[mobZombie].health {
		t.Fatalf("创造模式头顶 4 格攻击未造成伤害：health=%v", health)
	}
	if health, knockback := hitAt(0, 4, false); health != mobKinds[mobZombie].health || knockback > 0 {
		t.Fatalf("生存模式头顶 4 格攻击未被丢弃：health=%v knockback=%v", health, knockback)
	}
}

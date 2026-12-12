//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海豚的恩惠（minecraft:dolphins_grace）：水中玩家位于海豚 10 格内时获得
// 100 tick 的 I 级效果并周期刷新；离开范围或上岸后不再刷新、效果自然到期。

// dolphinGraceEffect 返回玩家身上“海豚的恩惠”的持续时间与等级。
func dolphinGraceEffect(player *session) (duration, amplifier int32, ok bool) {
	for _, effect := range player.activeEffects() {
		if effect.ID == registry.MobEffectDolphinsGrace {
			return effect.Duration, effect.Amplifier, true
		}
	}
	return 0, 0, false
}

// dolphinGraceMobsTick 只推进一帧生物 Tick（施加/刷新效果，不递减效果时长）。
func dolphinGraceMobsTick(instance *Server, player *session) {
	instance.tickMobs([]*session{player})
}

// dolphinGraceFullTick 推进一帧生物 Tick 与玩家效果结算（等价于完整一帧中
// 与海豚的恩惠相关的部分）。
func dolphinGraceFullTick(instance *Server, player *session) {
	instance.tickMobs([]*session{player})
	instance.tickPlayerEffects([]*session{player})
}

// dolphinGraceRig 在测试场上放置一只静止海豚与一名站在水中的玩家，返回
// 服务器、玩家、海豚与水方块坐标。
func dolphinGraceRig(t *testing.T) (*Server, *session, *mob, [3]int) {
	t.Helper()
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	dolphin := instance.addMob(world.DimensionOverworld, mobDolphin, 10.5, float64(groundY+1), 8.5)
	if dolphin == nil {
		t.Skip("注册表缺少海豚实体类型")
	}
	instance.entityMu.Lock()
	dolphin.NoAI = true // 固定位置：恩惠的距离/范围断言不应受游动影响
	instance.entityMu.Unlock()
	water := [3]int{8, groundY + 1, 8}
	if !instance.testWorld().SetBlock(water[0], water[1], water[2], world.WaterBlock) {
		t.Fatalf("放置水失败：%v", water)
	}
	return instance, player, dolphin, water
}

// TestDolphinGrantsGraceToNearbySwimmingPlayer 验证水中且在海豚 10 格内的玩家
// 获得 100 tick 的 I 级海豚的恩惠，并在停留期间被周期刷新。
func TestDolphinGrantsGraceToNearbySwimmingPlayer(t *testing.T) {
	instance, player, _, _ := dolphinGraceRig(t)

	dolphinGraceMobsTick(instance, player)
	duration, amplifier, ok := dolphinGraceEffect(player)
	if !ok {
		t.Fatal("水中的玩家没有获得海豚的恩惠")
	}
	if amplifier != 0 {
		t.Fatalf("海豚的恩惠等级 = %d, want 0（I 级）", amplifier+1)
	}
	if duration != dolphinGraceTicks {
		t.Fatalf("海豚的恩惠持续时间 = %d, want %d", duration, dolphinGraceTicks)
	}

	// 停留在范围内：效果被刷新，不会在 100 tick 内到期。
	for i := 0; i < 30; i++ {
		dolphinGraceFullTick(instance, player)
	}
	duration, _, ok = dolphinGraceEffect(player)
	if !ok {
		t.Fatal("停留在海豚附近时海豚的恩惠提前到期")
	}
	if duration <= dolphinGraceTicks-int32(dolphinGraceRefreshTicks)*2 {
		t.Fatalf("刷新后的持续时间 = %d, want > %d", duration,
			dolphinGraceTicks-int32(dolphinGraceRefreshTicks)*2)
	}
}

// TestDolphinGraceExpiresOutOfWaterAndOutOfRange 验证玩家上岸、离海豚超过
// 10 格或海豚远离后不再刷新效果，已有效果会在持续时间内自然到期。
func TestDolphinGraceExpiresOutOfWaterAndOutOfRange(t *testing.T) {
	instance, player, dolphin, water := dolphinGraceRig(t)
	w := instance.testWorld()

	dolphinGraceMobsTick(instance, player)
	if _, _, ok := dolphinGraceEffect(player); !ok {
		t.Fatal("水中的玩家没有获得海豚的恩惠")
	}

	// 上岸：移走玩家脚下的水，效果不再刷新，按剩余时长自然到期。
	if !w.SetBlock(water[0], water[1], water[2], world.AirBlock) {
		t.Fatalf("移除水失败：%v", water)
	}
	for i := 0; i < int(dolphinGraceTicks)+40; i++ {
		dolphinGraceFullTick(instance, player)
	}
	if _, _, ok := dolphinGraceEffect(player); ok {
		t.Fatal("上岸后海豚的恩惠没有到期")
	}

	// 重新入水但海豚在 10 格之外：不再获得效果（垂直方向相隔 11 格，避免
	// 改变水平坐标影响其它断言）。
	if !w.SetBlock(water[0], water[1], water[2], world.WaterBlock) {
		t.Fatalf("重新放置水失败：%v", water)
	}
	instance.entityMu.Lock()
	dolphin.Y = float64(water[1] + dolphinGraceRadius + 1)
	instance.entityMu.Unlock()
	for i := 0; i < 40; i++ {
		dolphinGraceFullTick(instance, player)
	}
	if _, _, ok := dolphinGraceEffect(player); ok {
		t.Fatal("超出 10 格范围仍获得了海豚的恩惠")
	}

	// 海豚回到范围内：效果重新出现（距离判定生效而非被永久禁用）。
	instance.entityMu.Lock()
	dolphin.Y = float64(water[1])
	instance.entityMu.Unlock()
	dolphinGraceMobsTick(instance, player)
	if _, _, ok := dolphinGraceEffect(player); !ok {
		t.Fatal("海豚回到范围内后没有重新施加海豚的恩惠")
	}
}

// TestDolphinGraceStopsWhenDolphinDies 验证海豚死亡后不再给玩家施加效果。
func TestDolphinGraceStopsWhenDolphinDies(t *testing.T) {
	instance, player, dolphin, _ := dolphinGraceRig(t)
	instance.entityMu.Lock()
	dolphin.Dead = true
	instance.entityMu.Unlock()
	for i := 0; i < 40; i++ {
		dolphinGraceFullTick(instance, player)
	}
	if _, _, ok := dolphinGraceEffect(player); ok {
		t.Fatal("海豚死亡后仍施加了海豚的恩惠")
	}
}

// TestDolphinGraceIgnoresFarPlayerBeforeGrant 验证距离判定使用 10 格阈值：
// 玩家在水中但与海豚相隔超过 10 格时不会获得效果（dolphinGraceRadius 的
// 边界由本用例与上一个用例共同覆盖）。
func TestDolphinGraceIgnoresFarPlayerBeforeGrant(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	player := trialChamberTestPlayer(t, instance, 8.5, float64(groundY+1), 8.5)
	if !instance.testWorld().SetBlock(8, groundY+1, 8, world.WaterBlock) {
		t.Fatal("放置水失败")
	}
	far := instance.addMob(world.DimensionOverworld, mobDolphin, 8.5,
		float64(groundY+1+dolphinGraceRadius+1), 8.5)
	if far == nil {
		t.Skip("注册表缺少海豚实体类型")
	}
	instance.entityMu.Lock()
	far.NoAI = true
	instance.entityMu.Unlock()
	dolphinGraceMobsTick(instance, player)
	if duration, _, ok := dolphinGraceEffect(player); ok {
		t.Fatalf("超出范围获得了海豚的恩惠，持续时间 = %d", duration)
	}
}

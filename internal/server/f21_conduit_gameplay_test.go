//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f21ConduitFillWaterAtPlayer 在玩家头部附近填出 3×3×2 的水体，用于验证
// 潮涌能量下发的水下呼吸确实阻止氧气下降。
func f21ConduitFillWaterAtPlayer(t *testing.T, spec conduitTestSpec) {
	t.Helper()
	px, py, pz, _, _ := spec.player.playerPosition()
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	w := spec.server.testWorld()
	baseX, baseY, baseZ := int(math.Floor(px)), int(math.Floor(py)), int(math.Floor(pz))
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 1; dy <= 2; dy++ {
				if !w.SetBlock(baseX+dx, baseY+dy, baseZ+dz, water) {
					t.Fatalf("写入测试水体失败 (%d, %d, %d)", baseX+dx, baseY+dy, baseZ+dz)
				}
			}
		}
	}
}

// TestF21ConduitPowerGameplayEffects 验证潮涌核心的“潮涌能量”不只是效果
// 图标：挖掘加速按原版急迫每级 +20% 提高挖掘速度，水下呼吸让头部浸水的
// 玩家氧气保持在满值；同时潮涌能量/夜视/水下呼吸/急迫四个客户端可见效果
// 都有 Update Mob Effect 包。
//
// 原版只同步潮涌能量一个效果，三项收益由客户端派生；gmcs 按独立效果 ID
// 结算，因此这里同时断言四包是当前实现的兼容性近似（见 effects.go）。
func TestF21ConduitPowerGameplayEffects(t *testing.T) {
	spec := newConduitTestSpec(t)
	setConduitBlock(t, spec, true)
	placeConduitFrame(t, spec, "minecraft:prismarine", conduitFrameMinBlocks)

	pickaxe, err := item.FromName("minecraft:stone_pickaxe", 1)
	if err != nil {
		t.Fatal(err)
	}
	baseSpeed := spec.server.miningSpeedFor(spec.player, pickaxe, world.StoneBlock)

	tickConduit(spec)
	for _, id := range conduitPowerEffects {
		if got := conduitEffectDuration(spec.player, id); got != conduitPowerDuration {
			t.Fatalf("效果 %d 的 duration = %d, want %d", id, got, conduitPowerDuration)
		}
	}
	hasteSpeed := spec.server.miningSpeedFor(spec.player, pickaxe, world.StoneBlock)
	wantHaste := baseSpeed * 1.2
	if math.Abs(float64(hasteSpeed-wantHaste)) > 0.001 {
		t.Fatalf("潮涌能量下挖掘速度 = %v, want %v（急迫 I +20%%）", hasteSpeed, wantHaste)
	}

	// applyConduitPower 的返回值就是 tickConduitAt 下发给客户端的效果包；
	// 四个效果必须各有一包，否则客户端看不到完整收益。
	if packets := spec.player.applyConduitPower(conduitPowerDuration); len(packets) != len(conduitPowerEffects) {
		t.Fatalf("潮涌能量下发 %d 个效果包, want %d", len(packets), len(conduitPowerEffects))
	}

	// 先移除水下呼吸，确认头部浸水时氧气确实下降；再刷新潮涌能量，
	// 氧气应被恢复到上限。
	f21ConduitFillWaterAtPlayer(t, spec)
	spec.player.removeEffect(registry.MobEffectWaterBreathing)
	spec.player.air.Store(100)
	spec.player.tickEnvironment(spec.server, []*session{spec.player})
	if got := spec.player.air.Load(); got >= 100 {
		t.Fatalf("无水下呼吸时氧气 = %d, want < 100", got)
	}
	spec.player.applyConduitPower(conduitPowerDuration)
	spec.player.air.Store(100)
	spec.player.tickEnvironment(spec.server, []*session{spec.player})
	if got, want := spec.player.air.Load(), int32(spec.player.airCapacityValue()); got != want {
		t.Fatalf("潮涌能量水下呼吸后氧气 = %d, want %d", got, want)
	}
}

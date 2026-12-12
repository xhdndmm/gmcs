//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/world"
)

// 商队羊驼跟随流浪商人测试。

// TestTraderLlamaFollowsTrader 验证羊驼向商人移动。
func TestTraderLlamaFollowsTrader(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	trader := instance.addMob(world.DimensionOverworld, mobWanderingTrader, 10.5, float64(groundY+1), 8.5)
	llama := instance.addMob(world.DimensionOverworld, mobTraderLlama, 4.5, float64(groundY+1), 8.5)
	if trader == nil || llama == nil {
		t.Fatal("生成商人/羊驼失败")
	}
	instance.entityMu.Lock()
	llama.NoAI = true
	before := math.Hypot(llama.X-trader.X, llama.Z-trader.Z)
	var moves []pendingMove
	var links []pendingPacket
	instance.tickTraderLlamaFollow(instance.testWorld(), llama, &moves, &links)
	after := math.Hypot(llama.X-trader.X, llama.Z-trader.Z)
	instance.entityMu.Unlock()
	if after >= before {
		t.Fatalf("商队羊驼未靠近商人：%v → %v", before, after)
	}
}

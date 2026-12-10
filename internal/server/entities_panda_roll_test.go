//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/world"
)

// 熊猫翻滚测试：PandaRollTicks 期间实际改变位置，而不是只同步动画元数据。

// TestPandaRollMovesEntity 验证翻滚期间位置变化。
func TestPandaRollMovesEntity(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	panda := instance.addMob(world.DimensionOverworld, mobPanda, 8.5, float64(groundY+1), 8.5)
	if panda == nil {
		t.Fatal("生成熊猫失败")
	}
	instance.entityMu.Lock()
	panda.PandaVariant = 3
	panda.PandaFlags = 4
	panda.PandaRollTicks = 40
	panda.NoAI = true
	beforeX, beforeZ := panda.X, panda.Z
	instance.entityMu.Unlock()
	for i := 0; i < 4; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	afterX, afterZ := panda.X, panda.Z
	instance.entityMu.Unlock()
	if math.Abs(afterX-beforeX) < 1e-9 && math.Abs(afterZ-beforeZ) < 1e-9 {
		t.Fatalf("熊猫翻滚未移动：(%.3f,%.3f) → (%.3f,%.3f)", beforeX, beforeZ, afterX, afterZ)
	}
}

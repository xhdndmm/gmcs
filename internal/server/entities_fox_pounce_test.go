//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// 狐狸扑击测试：近身范围内会伤害鸡/兔子。

// TestFoxPounceDamagesPrey 验证狐狸近身攻击猎物。
func TestFoxPounceDamagesPrey(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	fox := instance.addMob(world.DimensionOverworld, mobFox, 8.5, float64(groundY+1), 8.5)
	chicken := instance.addMob(world.DimensionOverworld, mobChicken, 9.5, float64(groundY+1), 8.5)
	if fox == nil || chicken == nil {
		t.Fatal("生成狐狸/鸡失败")
	}
	instance.entityMu.Lock()
	before := chicken.Health
	var moves []pendingMove
	var envs []mobEnvironment
	instance.tickFoxPounce(instance.testWorld(), fox, &moves, &envs)
	after := chicken.Health
	instance.entityMu.Unlock()
	if after >= before {
		t.Fatalf("狐狸扑击后鸡生命 = %v → %v, want 减少", before, after)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/world"
)

// TestEvokerFangsExactLifecycle 对齐 1.21.11 EvokerFangs.tick：
// 生成后下一 tick 开始 --Warmup；Warmup<0 广播事件 4 并激活；Warmup==-8
// 结算伤害；激活 22 tick 后（Life<0）移除。
func TestEvokerFangsExactLifecycle(t *testing.T) {
	instance := &Server{evokerFangs: map[int32]*evokerFang{}}
	player := &session{server: instance, writer: &bytes.Buffer{}, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0.5, y: 70, z: 0.5})
	players := []*session{player}
	fang := &evokerFang{
		ID: 7, Dim: world.DimensionOverworld, X: 0.5, Y: 70, Z: 0.5,
		Warmup: 0, Life: evokerFangActiveTicks,
	}
	instance.evokerFangs[fang.ID] = fang

	for i := 1; i <= 7; i++ {
		instance.tickEvokerFangs(players)
		if !fang.Activated {
			t.Fatalf("tick %d: 尖牙未激活", i)
		}
		if _, alive := instance.evokerFangs[fang.ID]; !alive {
			t.Fatalf("tick %d: 尖牙过早移除", i)
		}
		if player.health != maxPlayerHealth {
			t.Fatalf("tick %d: 提前造成伤害 health=%v", i, player.health)
		}
	}
	// 第 8 tick Warmup == -8：6 点伤害。
	instance.tickEvokerFangs(players)
	if want := float32(maxPlayerHealth - evokerFangDamage); player.health != want {
		t.Fatalf("第 8 tick 伤害后 health=%v, want %v", player.health, want)
	}
	// 激活后 22 tick 内保持存在，第 23 tick 移除。
	for i := 9; i <= 22; i++ {
		instance.tickEvokerFangs(players)
		if _, alive := instance.evokerFangs[fang.ID]; !alive {
			t.Fatalf("第 %d tick 尖牙过早移除", i)
		}
	}
	instance.tickEvokerFangs(players)
	if _, alive := instance.evokerFangs[fang.ID]; alive {
		t.Fatal("第 23 tick 尖牙未被移除")
	}
}

// TestEvokerFangsHitBox 验证尖牙受击盒为水平半宽 0.45、高度 0.8：
// 水平 0.8 格外或高于尖牙 1 格不被命中。
func TestEvokerFangsHitBox(t *testing.T) {
	cases := []struct {
		name string
		x, y float64
		hit  bool
	}{
		{"overlap", 0.5, 70, true},
		{"horizontal_far", 1.4, 70, false},
		{"too_high", 0.5, 71, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := &Server{evokerFangs: map[int32]*evokerFang{}}
			player := &session{server: instance, writer: &bytes.Buffer{}, health: maxPlayerHealth, food: maxPlayerFood}
			player.joined.Store(true)
			player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: tc.x, y: tc.y, z: 0.5})
			fang := &evokerFang{
				ID: 8, Dim: world.DimensionOverworld, X: 0.5, Y: 70, Z: 0.5,
				Warmup: evokerFangDamageWarmup + 1, Life: 10, Activated: true,
			}
			instance.evokerFangs[fang.ID] = fang
			instance.tickEvokerFangs([]*session{player})
			damaged := player.health != maxPlayerHealth
			if damaged != tc.hit {
				t.Fatalf("damaged=%v, want %v (health=%v)", damaged, tc.hit, player.health)
			}
		})
	}
}

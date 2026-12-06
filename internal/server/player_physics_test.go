//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestPlayerCrawlingCollisionHeight 验证爬行姿态使用 0.6 高碰撞盒：
// 站立盒子被 1 格净空挡住时，0.6 盒子应能通过，服务端移动校验不能
// 继续按 1.8 拒绝。
func TestPlayerCrawlingCollisionHeight(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 8.5, 64.0, 8.5
	w.SetBlock(8, 63, 8, world.StoneBlock)
	w.SetBlock(8, 64, 8, world.AirBlock)
	w.SetBlock(8, 65, 8, world.StoneBlock)
	if positionClearHeight(w, x, y, z, 1.8) {
		t.Fatal("1 格净空不应容纳站立碰撞盒")
	}
	if !positionClearHeight(w, x, y, z, 0.6) {
		t.Fatal("1 格净空应容纳爬行碰撞盒")
	}
	session := &session{}
	session.poseState.Store(uint32(playerPoseCrawling + 1))
	if got := session.movementCollisionHeight(w, x, y, z); got != 0.6 {
		t.Fatalf("爬行 collision height = %v, want 0.6", got)
	}
}

// TestPlayerSlowFallingGravity 验证缓降只降低服务端补算重力，不改变
// 普通状态的重力常量。
func TestPlayerSlowFallingGravity(t *testing.T) {
	player := &session{}
	if got := player.playerGravity(); got != playerGravity {
		t.Fatalf("普通重力 = %v, want %v", got, playerGravity)
	}
	player.applyEffect(registry.MobEffectSlowFalling, 200, 0, false)
	if got := player.playerGravity(); got != playerSlowFallingGravity {
		t.Fatalf("缓降重力 = %v, want %v", got, playerSlowFallingGravity)
	}
}

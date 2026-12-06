//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
)

// TestWorldBorderCommand 验证 /worldborder set/add/center/get 的运行时状态。
func TestWorldBorderCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"BorderOp"}
	instance, conn := joinServer(t, cfg, "BorderOp")
	defer conn.Close()
	processBarrier(t, conn)

	sendChatCommand(t, conn, "/worldborder set 100")
	expectSystemChat(t, conn, "世界边界尺寸已设置为 100.00")
	if !instance.insideBorder(50, 50) || instance.insideBorder(50.01, 0) {
		t.Fatal("size 100 border bounds incorrect")
	}
	sendChatCommand(t, conn, "/worldborder center 1000 0")
	expectSystemChat(t, conn, "世界边界中心已设置为 (1000.00, 0.00)")
	if !instance.insideBorder(1050, 0) || instance.insideBorder(1050.01, 0) {
		t.Fatal("centered border bounds incorrect")
	}
	sendChatCommand(t, conn, "/worldborder add 20")
	expectSystemChat(t, conn, "世界边界尺寸已设置为 120.00")
	sendChatCommand(t, conn, "/worldborder get")
	expectSystemChat(t, conn, "世界边界：中心 (1000.00, 0.00)，尺寸 120.00")
	sendChatCommand(t, conn, "/worldborder damage amount 1")
	expectSystemChat(t, conn, "世界边界伤害参数已更新")
	if amount, buffer := instance.worldBorderDamageConfig(); amount != 1 || buffer != 5 {
		t.Fatalf("border damage = %v/%v, want 1/5", amount, buffer)
	}
	sendChatCommand(t, conn, "/worldborder damage buffer 0")
	expectSystemChat(t, conn, "世界边界伤害参数已更新")
	if amount, buffer := instance.worldBorderDamageConfig(); amount != 1 || buffer != 0 {
		t.Fatalf("border damage = %v/%v, want 1/0", amount, buffer)
	}
	sendChatCommand(t, conn, "/worldborder warning distance 10")
	expectSystemChat(t, conn, "世界边界警告参数已更新")
	instance.borderMu.RLock()
	warnDistance := instance.borderWarningBlocks
	instance.borderMu.RUnlock()
	if warnDistance != 10 {
		t.Fatalf("border warning distance = %d, want 10", warnDistance)
	}
}

// TestWorldBorderDamage 验证越过伤害缓冲区后每秒结算边界伤害。
func TestWorldBorderDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BorderDamage")
	defer conn.Close()
	player := findSession(t, instance, "BorderDamage")
	instance.setWorldBorder(0, 0, 10)
	instance.setWorldBorderSettings(1, 0, 5, 15)
	instance.worldAge.Store(20)
	before, _, _ := player.healthStatus()
	player.tickWorldBorderDamage(instance, 20, 0)
	after, _, _ := player.healthStatus()
	if after >= before {
		t.Fatalf("world border damage health = %v -> %v, want damage", before, after)
	}
}

// TestWorldBorderTimedShrink 验证定时收缩在指定 tick 内线性改变服务端边界。
func TestWorldBorderTimedShrink(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.setWorldBorder(0, 0, 100)
	packet := instance.setWorldBorderTimed(0, 0, 20, 20)
	if len(packet) == 0 {
		t.Fatal("timed world border packet is empty")
	}
	for i := 0; i < 10; i++ {
		instance.tickWorldBorder()
	}
	_, _, half := instance.worldBorderSnapshot()
	if half <= 10 || half >= 50 {
		t.Fatalf("mid-shrink half = %v, want between 10 and 50", half)
	}
	for i := 0; i < 10; i++ {
		instance.tickWorldBorder()
	}
	_, _, half = instance.worldBorderSnapshot()
	if half != 10 {
		t.Fatalf("final half = %v, want 10", half)
	}
}

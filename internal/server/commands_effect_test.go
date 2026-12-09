//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
)

// TestEffectCommand 验证 /effect give 与 /effect clear。
func TestEffectCommand(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg), players: make(map[[16]byte]*session)}
	var adminBuffer, targetBuffer bytes.Buffer
	admin := &session{server: instance, writer: &adminBuffer, name: "Admin"}
	target := &session{server: instance, writer: &targetBuffer, name: "Tester"}
	target.joined.Store(true)
	instance.players[admin.uuid] = admin
	instance.players[target.uuid] = target
	speed, ok := registry.MobEffectIDs["minecraft:speed"]
	if !ok {
		t.Fatal("缺少速度效果")
	}

	instance.handleCommand(admin, "/effect give Tester minecraft:speed 60 2")
	if !target.hasEffect(speed) {
		t.Fatal("effect give 未施加效果")
	}
	instance.handleCommand(admin, "/effect give Tester minecraft:speed 60 0 true")
	target.stateMu.Lock()
	hidden := !target.effects[speed].visible
	target.stateMu.Unlock()
	if !hidden {
		t.Fatal("effect give hideParticles=true 仍显示粒子")
	}
	instance.handleCommand(admin, "/effect give Tester minecraft:speed infinite 2")
	target.stateMu.Lock()
	infinite := target.effects[speed].duration == -1
	target.stateMu.Unlock()
	if !infinite {
		t.Fatal("effect give infinite 未设置 -1 时长")
	}
	target.tickEffects()
	if !target.hasEffect(speed) {
		t.Fatal("无限时长效果在 tick 后消失")
	}
	instance.handleCommand(admin, "/effect clear Tester")
	if target.hasEffect(speed) {
		t.Fatal("effect clear 未移除效果")
	}
	instance.handleCommand(admin, "/effect give Nobody minecraft:speed")
	if text := sessionOutputText(t, adminBuffer.Bytes()); text == "" {
		t.Fatal("目标不存在应有错误输出")
	}
}

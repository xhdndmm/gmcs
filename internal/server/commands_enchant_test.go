//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// TestEnchantCommand 验证 /enchant 给主手物品附加附魔。
func TestEnchantCommand(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg), players: make(map[[16]byte]*session)}
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Admin"}
	sword, err := item.FromName("minecraft:iron_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(item.SlotHotbarStart, sword)
	instance.handleCommand(player, "/enchant minecraft:sharpness 3")
	sharpness, ok := registry.EnchantmentID("minecraft:sharpness")
	if !ok {
		t.Fatal("缺少锋利附魔")
	}
	if got := player.inventory.Get(item.SlotHotbarStart).EnchantmentLevel(sharpness); got != 3 {
		t.Fatalf("锋利等级 = %d, want 3", got)
	}
	buffer.Reset()
	instance.handleCommand(player, "/enchant minecraft:sharpness 0")
	if text := sessionOutputText(t, buffer.Bytes()); text == "" {
		t.Fatal("非法等级应有错误输出")
	}
}

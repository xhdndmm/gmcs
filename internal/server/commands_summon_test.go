//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
)

// TestSummonCommand 验证 /summon 生成已支持的生物并支持坐标。
func TestSummonCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Admin"}
	instance.handleCommand(player, "/summon minecraft:zombie 0 70 0")
	instance.entityMu.Lock()
	found := false
	for _, m := range instance.mobs {
		if m.Kind == mobZombie && m.X == 0.5 && m.Y == 70 && m.Z == 0.5 {
			found = true
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("summon 未生成指定坐标的僵尸")
	}
	buffer.Reset()
	instance.handleCommand(player, "/summon minecraft:not_a_mob")
	if text := sessionOutputText(t, buffer.Bytes()); text == "" {
		t.Fatal("未知实体应有错误输出")
	}
}

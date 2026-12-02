//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
)

// TestFillCommand 验证 /fill 区域填充、keep 与体积上限。
func TestFillCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	w := instance.testWorld()

	instance.handleCommand(player, "/fill 0 100 0 2 100 2 minecraft:stone")
	stone := registry.BlockStateIDs["minecraft:stone"]
	for x := 0; x <= 2; x++ {
		for z := 0; z <= 2; z++ {
			if got := w.BlockAt(x, 100, z); got != stone {
				t.Fatalf("(%d,100,%d) = %d, want stone", x, z, got)
			}
		}
	}
	// keep 不应替换已有石头。
	instance.handleCommand(player, "/fill 0 100 0 1 100 1 minecraft:dirt keep")
	if got := w.BlockAt(0, 100, 0); got != stone {
		t.Fatalf("keep 模式替换了已有方块：%d", got)
	}
	// 超大区域应拒绝。
	buffer.Reset()
	instance.handleCommand(player, "/fill 0 0 0 100 100 100 minecraft:stone")
	if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "超出上限") {
		t.Fatalf("超限输出 = %q", text)
	}
}

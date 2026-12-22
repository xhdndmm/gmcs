//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestLocateStructureUsesExtendedSearchRadius 验证 /locate structure 使用
// 扩展后的 64 区块搜索半径，能在更远距离找到最近结构（固定种子 4321 的村庄）。
func TestLocateStructureUsesExtendedSearchRadius(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.WorldSeed = 4321
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	buffer := &bytes.Buffer{}
	player := &session{server: instance, writer: buffer, name: "Builder"}
	player.setPlayerPosition(0.5, 64, 0.5, 0, 0)
	player.setDimension(world.DimensionOverworld)
	instance.handleCommand(player, "/locate structure minecraft:village")
	out := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(out, "minecraft:village") || !strings.Contains(out, "位于") {
		t.Fatalf("/locate structure village output = %q (want found within 1024 blocks)", out)
	}
	// 未知结构不应误报找到。
	buffer.Reset()
	instance.handleCommand(player, "/locate structure minecraft:does_not_exist")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "没有找到") {
		t.Fatalf("未知结构输出 = %q, want 没有找到", out)
	}
}

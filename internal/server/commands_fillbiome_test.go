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
	"gmcs/internal/world"
)

// TestFillBiomeCommand 验证 /fillbiome 按 4×4 群系单元批量写入、把修改
// 持久化到区块，并拒绝未知群系与越界坐标。
func TestFillBiomeCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}

	instance.handleCommand(player, "/fillbiome 0 64 0 7 64 7 minecraft:desert")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已将 4 个群系单元") {
		t.Fatalf("fillbiome output = %q", output)
	}
	desert, ok := registry.SyncEntryID("minecraft:worldgen/biome", "minecraft:desert")
	if !ok {
		t.Fatal("missing biome minecraft:desert")
	}
	plains, ok := registry.SyncEntryID("minecraft:worldgen/biome", "minecraft:plains")
	if !ok {
		t.Fatal("missing biome minecraft:plains")
	}
	for _, pos := range [][2]int{{0, 0}, {3, 3}, {4, 4}, {7, 7}} {
		if got, loaded := w.BiomeAt(pos[0], pos[1]); !loaded || got != uint16(desert) {
			t.Fatalf("BiomeAt(%d,%d) = %d,%v, want desert", pos[0], pos[1], got, loaded)
		}
	}
	for _, pos := range [][2]int{{8, 0}, {15, 15}} {
		if got, loaded := w.BiomeAt(pos[0], pos[1]); !loaded || got != uint16(plains) {
			t.Fatalf("BiomeAt(%d,%d) = %d,%v, want unchanged plains", pos[0], pos[1], got, loaded)
		}
	}
	if w.DirtyCount() == 0 {
		t.Fatal("fillbiome should mark the chunk dirty for persistence")
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	reopened, err := world.OpenDimension(cfg.WorldDir, testGenerator{}, world.DimensionOverworld)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, err := reopened.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	if got, loaded := reopened.BiomeAt(0, 0); !loaded || got != uint16(desert) {
		t.Fatalf("persisted BiomeAt(0,0) = %d,%v, want desert", got, loaded)
	}

	buffer.Reset()
	instance.handleCommand(player, "/fillbiome 0 64 0 1 64 1 minecraft:not_a_biome")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知群系") {
		t.Fatalf("unknown biome output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/fillbiome 0 9999 0 1 9999 1 minecraft:plains")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "超出世界范围") {
		t.Fatalf("out of bounds output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/fillbiome 0 64 0 1000 64 1000 minecraft:plains")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "超出上限") {
		t.Fatalf("oversized output = %q", output)
	}
}

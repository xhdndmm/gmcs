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

// TestPlaceFeatureCommand 验证 /place feature 使用原版 configured feature
// 产生方块变化，并对未知地物报错。
func TestPlaceFeatureCommand(t *testing.T) {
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

	instance.handleCommand(player, "/place feature minecraft:single_piece_of_grass 0 65 0")
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "已放置地物") {
		t.Fatalf("place feature output = %q", output)
	}
	grass, ok := registry.BlockStateIDs["minecraft:short_grass"]
	if !ok {
		t.Fatal("missing block minecraft:short_grass")
	}
	if got := w.BlockAt(0, 65, 0); got != grass {
		t.Fatalf("placed block = %d, want short_grass %d", got, grass)
	}

	buffer.Reset()
	instance.handleCommand(player, "/place feature minecraft:not_a_feature 0 65 0")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知地物") {
		t.Fatalf("unknown feature output = %q", output)
	}
}

// TestPlaceStructureCommand 验证 /place structure 复用结构起点生成，在
// 目标区块产生方块，并对未知结构报错。
func TestPlaceStructureCommand(t *testing.T) {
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

	instance.handleCommand(player, "/place structure minecraft:buried_treasure 0 64 0")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已放置结构") {
		t.Fatalf("place structure output = %q", output)
	}
	chest, ok := registry.BlockStateIDs["minecraft:chest"]
	if !ok {
		t.Fatal("missing block minecraft:chest")
	}
	// buried_treasure 的实际 Y 由目标区块的 OCEAN_FLOOR_WG 高度图决定；
	// testGenerator 的地形高度与旧测试的固定 48 不一致。这里验证 x=8,z=8
	// 列上确实生成了箱子，而不是把测试生成器的地形高度硬编码进断言。
	foundChest := false
	for y := world.WorldMinY; y < world.WorldMinY+world.WorldHeight; y++ {
		if w.BlockAt(8, y, 8) == chest {
			foundChest = true
			break
		}
	}
	if !foundChest {
		t.Fatal("structure did not place a chest at (8, *, 8)")
	}

	buffer.Reset()
	instance.handleCommand(player, "/place structure minecraft:not_a_structure 0 64 0")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知结构") {
		t.Fatalf("unknown structure output = %q", output)
	}
}

// TestPlaceAndFillBiomeSuggestions 验证 /place 与 /fillbiome 的子命令/参数补全。
func TestPlaceAndFillBiomeSuggestions(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Op"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	op := &session{name: "Op"}
	if matches, _, _ := instance.commandSuggestions(op, "/place "); len(matches) != 4 ||
		matches[0] != "feature" || matches[1] != "jigsaw" || matches[2] != "structure" || matches[3] != "template" {
		t.Fatalf("/place suggestions = %v", matches)
	}
	if matches, _, _ := instance.commandSuggestions(op, "/place feature "); len(matches) == 0 {
		t.Fatal("/place feature should suggest loaded feature names")
	} else {
		found := false
		for _, match := range matches {
			if match == "single_piece_of_grass" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("/place feature suggestions missing single_piece_of_grass: %v", matches)
		}
	}
	if matches, _, _ := instance.commandSuggestions(op, "/place structure "); len(matches) == 0 {
		t.Fatal("/place structure should suggest loaded structure names")
	}
	if matches, _, _ := instance.commandSuggestions(op, "/place jigsaw "); len(matches) == 0 {
		t.Fatal("/place jigsaw should suggest loaded template pool names")
	} else {
		found := false
		for _, match := range matches {
			if match == "village/plains/town_centers" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("/place jigsaw suggestions missing village/plains/town_centers: %v", matches)
		}
	}
	if matches, _, _ := instance.commandSuggestions(op, "/place jigsaw minecraft:village/plains/town_centers "); len(matches) == 0 {
		t.Fatal("/place jigsaw should suggest target pool names after the start pool")
	}
	if matches, _, _ := instance.commandSuggestions(op, "/fillbiome 0 64 0 1 64 1 "); len(matches) == 0 {
		t.Fatal("/fillbiome should suggest biome names")
	} else {
		found := false
		for _, match := range matches {
			if match == "desert" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("/fillbiome suggestions missing desert: %v", matches)
		}
	}
}

// TestPlaceJigsawCommand 验证 /place jigsaw 在指定位置放置村庄模板池起点，
// 产生方块变化，并对未知起点/目标池报错。
func TestPlaceJigsawCommand(t *testing.T) {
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
	for x := -8; x <= 8; x++ {
		for z := -8; z <= 8; z++ {
			for y := 60; y <= 80; y++ {
				w.SetBlock(x, y, z, world.AirBlock)
			}
		}
	}

	instance.handleCommand(player, "/place jigsaw minecraft:village/plains/town_centers minecraft:village/plains/houses 0 64 0")
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "已放置拼图结构") {
		t.Fatalf("place jigsaw output = %q", output)
	}
	blocks := 0
	for x := -8; x <= 8; x++ {
		for z := -8; z <= 8; z++ {
			for y := 60; y <= 80; y++ {
				if w.BlockAt(x, y, z) != world.AirBlock {
					blocks++
				}
			}
		}
	}
	if blocks == 0 {
		t.Fatal("place jigsaw did not change any blocks")
	}

	buffer.Reset()
	instance.handleCommand(player, "/place jigsaw minecraft:no_such_template_pool minecraft:village/plains/houses 0 64 0")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知模板池") {
		t.Fatalf("unknown start pool output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/place jigsaw minecraft:village/plains/town_centers minecraft:no_such_template_pool 0 64 0")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知模板池") {
		t.Fatalf("unknown target pool output = %q", output)
	}
}

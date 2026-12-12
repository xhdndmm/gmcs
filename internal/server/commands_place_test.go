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
	if got := w.BlockAt(8, 48, 8); got != chest {
		t.Fatalf("structure block at (8,48,8) = %d, want chest %d", got, chest)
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
	if matches, _, _ := instance.commandSuggestions(op, "/place "); len(matches) != 2 ||
		matches[0] != "feature" || matches[1] != "structure" {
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

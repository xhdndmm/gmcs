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

func TestPlaceTemplateCommandRotationMirrorAndFlags(t *testing.T) {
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
	for x := -16; x <= 32; x++ {
		for z := -16; z <= 32; z++ {
			for y := 60; y <= 90; y++ {
				w.SetBlock(x, y, z, world.AirBlock)
			}
		}
	}
	countBlocks := func() int {
		count := 0
		for x := -16; x <= 32; x++ {
			for z := -16; z <= 32; z++ {
				for y := 60; y <= 90; y++ {
					if w.BlockAt(x, y, z) != world.AirBlock {
						count++
					}
				}
			}
		}
		return count
	}

	tmpl := "minecraft:village/plains/houses/plains_small_house_1"
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已放置模板") {
		t.Fatalf("place template output = %q", out)
	}
	baseCount := countBlocks()
	if baseCount == 0 {
		t.Fatal("place template placed no blocks")
	}

	// rotation/mirror 与 blocks 标志均被接受并产生方块。
	for _, args := range []string{"clockwise_90", "180 left_right", "counterclockwise_90 front_back"} {
		buffer.Reset()
		instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 "+args+" blocks")
		if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已放置模板") {
			t.Fatalf("place template %s output = %q", args, out)
		}
	}

	// entities-only 不写入方块。
	for x := -16; x <= 32; x++ {
		for z := -16; z <= 32; z++ {
			for y := 60; y <= 90; y++ {
				w.SetBlock(x, y, z, world.AirBlock)
			}
		}
	}
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 entities")
	if got := countBlocks(); got != 0 {
		t.Fatalf("entities-only placed %d blocks, want 0", got)
	}

	buffer.Reset()
	instance.handleCommand(player, "/place template minecraft:not_a_template 0 64 0")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "未知模板") {
		t.Fatalf("unknown template output = %q", out)
	}
}

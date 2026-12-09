//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newCloneTestServer(t *testing.T) (*Server, *session, *world.World) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	player := &session{server: instance, writer: &bytes.Buffer{}, name: "Builder"}
	return instance, player, instance.testWorld()
}

func TestCloneCommandReplaceAndMasked(t *testing.T) {
	instance, player, w := newCloneTestServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	for x := 0; x <= 1; x++ {
		for z := 0; z <= 1; z++ {
			if !w.SetBlock(x, 100, z, stone) {
				t.Fatal("放置源方块失败")
			}
		}
	}
	instance.handleCommand(player, "/clone 0 100 0 1 100 1 4 100 0")
	for x := 4; x <= 5; x++ {
		for z := 0; z <= 1; z++ {
			if got := w.BlockAt(x, 100, z); got != stone {
				t.Fatalf("clone replace (%d,100,%d) = %d, want stone", x, z, got)
			}
		}
	}

	// masked：目标已有方块时不覆盖。
	w.SetBlock(4, 100, 0, dirt)
	instance.handleCommand(player, "/clone 0 100 0 1 100 1 4 100 0 masked")
	if got := w.BlockAt(4, 100, 0); got != dirt {
		t.Fatalf("masked 覆盖了已有方块: %d", got)
	}
	if got := w.BlockAt(5, 100, 0); got != stone {
		t.Fatalf("masked 没有复制空目标: %d", got)
	}
}

func TestCloneCommandCopiesBlockEntity(t *testing.T) {
	instance, player, w := newCloneTestServer(t)
	chest := registry.BlockStateIDs["minecraft:chest"]
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	w.SetBlock(0, 100, 0, chest)
	if err := w.SetBlockEntity(0, 100, 0, world.BlockEntity{
		LootTable: "minecraft:chests/simple_dungeon",
		Items:     []world.ContainerItem{{ItemID: stone, Count: 3}},
	}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, "/clone 0 100 0 0 100 0 4 100 0")
	entity, err := w.BlockEntityAt(4, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if entity.LootTable != "minecraft:chests/simple_dungeon" {
		t.Fatalf("clone 方块实体 = %+v", entity)
	}
	// 修改目标实体 slice 不应影响源实体。
	entity.Items[0].Count = 9
	source, err := w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if source.Items[0].Count != 3 {
		t.Fatalf("clone 共享了 Items slice：源数量 = %d", source.Items[0].Count)
	}
}

func TestCloneCommandFiltered(t *testing.T) {
	instance, player, w := newCloneTestServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	air := registry.BlockStateIDs["minecraft:air"]
	w.SetBlock(0, 100, 0, stone)
	w.SetBlock(1, 100, 0, dirt)
	w.SetBlock(4, 100, 0, air)
	w.SetBlock(5, 100, 0, air)
	instance.handleCommand(player, "/clone 0 100 0 1 100 0 4 100 0 filtered minecraft:stone")
	if got := w.BlockAt(4, 100, 0); got != stone {
		t.Fatalf("filtered 没有复制 stone: %d", got)
	}
	if got := w.BlockAt(5, 100, 0); got != air {
		t.Fatalf("filtered 复制了非匹配方块: %d", got)
	}
}

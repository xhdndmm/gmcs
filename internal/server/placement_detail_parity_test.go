//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestBlocksDetailParity_DoorHingeFloorPlacementAndNonPlayerHeads(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	w := s.worldFor(world.DimensionOverworld)
	defer w.Close()
	stone := registry.BlockStateIDs["minecraft:stone"]

	// 1. 门铰链侧：放置在地面（Direction=1/up）时按玩家水平朝向判定左右墙与光标位置。
	// 朝向 north 时，逆时针(左)=west(x-1)，顺时针(右)=east(x+1)。
	x, y, z := 10, 65, 10
	w.SetBlock(x+1, y, z, stone)
	w.SetBlock(x+1, y+1, z, stone)
	floorUse := protocol.UseItemOn{X: x, Y: y - 1, Z: z, Direction: 1, CursorX: 0.2, CursorY: 1.0, CursorZ: 0.5}
	if got := s.doorHingeForFacing(w, floorUse, "north", x, y, z); got != 1 {
		t.Fatalf("floor door facing north with east wall: hinge = %d, want 1 (right)", got)
	}
	w.SetBlock(x+1, y, z, world.AirBlock)
	w.SetBlock(x+1, y+1, z, world.AirBlock)
	// 无墙时按光标偏移：facing=north (stepZ=-1), CursorX > 0.5 -> right(1), CursorX < 0.5 -> left(0)
	floorRight := protocol.UseItemOn{X: x, Y: y - 1, Z: z, Direction: 1, CursorX: 0.8, CursorY: 1.0, CursorZ: 0.5}
	if got := s.doorHingeForFacing(w, floorRight, "north", x, y, z); got != 1 {
		t.Fatalf("floor door cursor right: hinge = %d, want 1", got)
	}
	floorLeft := protocol.UseItemOn{X: x, Y: y - 1, Z: z, Direction: 1, CursorX: 0.2, CursorY: 1.0, CursorZ: 0.5}
	if got := s.doorHingeForFacing(w, floorLeft, "north", x, y, z); got != 0 {
		t.Fatalf("floor door cursor left: hinge = %d, want 0", got)
	}

	// 2. 非玩家头颅细粒度状态：地面 16 向旋转、墙面 4 向、红石通电/断电切换 powered。
	for _, headName := range []string{
		"minecraft:skeleton_skull", "minecraft:wither_skeleton_skull",
		"minecraft:zombie_head", "minecraft:creeper_head",
		"minecraft:dragon_head", "minecraft:piglin_head",
	} {
		st, placedName, ok := headPlacementState(headName, 90, protocol.UseItemOn{Direction: 1})
		if !ok || placedName != headName {
			t.Fatalf("standing headPlacementState(%s) failed", headName)
		}
		if p, ok := headStateIsPowered(st); !ok || p {
			t.Fatalf("%s initial powered = (%v, %v), want (false, true)", headName, p, ok)
		}
		wallSt, wallName, ok := headPlacementState(headName, 0, protocol.UseItemOn{Direction: 4}) // west
		if !ok || wallName == headName {
			t.Fatalf("wall headPlacementState(%s) failed", headName)
		}
		if f, ok := wallHeadFacingOf(wallSt); !ok || f != "west" {
			t.Fatalf("wall head facing = (%q, %v), want (west, true)", f, ok)
		}
	}

	// 红石供电与断电驱动龙首 powered 翻转。
	hx, hy, hz := 20, 65, 20
	dragonState, _, ok := headPlacementState("minecraft:dragon_head", 0, protocol.UseItemOn{Direction: 1})
	if !ok {
		t.Fatal("missing dragon_head placement state")
	}
	w.SetBlock(hx, hy, hz, dragonState)
	redstoneBlock := registry.BlockStateIDs["minecraft:redstone_block"]
	w.SetBlock(hx+1, hy, hz, redstoneBlock)
	s.updateRedstoneAround(world.DimensionOverworld, hx+1, hy, hz)
	if p, ok := headStateIsPowered(w.BlockAtNoLoad(hx, hy, hz)); !ok || !p {
		t.Fatalf("dragon_head should become powered=true next to redstone_block, got (%v, %v)", p, ok)
	}
	w.SetBlock(hx+1, hy, hz, world.AirBlock)
	s.updateRedstoneAround(world.DimensionOverworld, hx+1, hy, hz)
	if p, ok := headStateIsPowered(w.BlockAtNoLoad(hx, hy, hz)); !ok || p {
		t.Fatalf("dragon_head should return to powered=false after removing power, got (%v, %v)", p, ok)
	}
}

func TestBlocksDetailParity_SpecialContainerExplosion(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	w := s.worldFor(world.DimensionOverworld)
	defer w.Close()
	dim := world.DimensionOverworld

	// 1. 潜影盒爆炸：内容保留在掉落的潜影盒物品内，不重复散落到地面。
	sx, sy, sz := 30, 65, 30
	shulkerState := registry.BlockStateIDs["minecraft:shulker_box"]
	w.SetBlock(sx, sy, sz, shulkerState)
	diamondID, _ := registry.ItemID("minecraft:diamond")
	shulkerTypeID, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:shulker_box")
	_ = w.SetBlockEntity(sx, sy, sz, world.BlockEntity{
		TypeID: shulkerTypeID,
		Items:  []world.ContainerItem{{ItemID: diamondID, Count: 5}},
	})

	// 2. 唱片机爆炸：掉出唱片并清除方块实体。
	jx, jy, jz := 31, 65, 30
	jbState, _ := jukeboxState(true)
	w.SetBlock(jx, jy, jz, jbState)
	discID, _ := registry.ItemID("minecraft:music_disc_cat")
	jbTypeID, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:jukebox")
	_ = w.SetBlockEntity(jx, jy, jz, world.BlockEntity{
		TypeID: jbTypeID,
		Items:  []world.ContainerItem{{ItemID: discID, Count: 1}},
	})

	// 3. 雕纹书架爆炸：掉出书本并清除方块实体。
	bx, by, bz := 32, 65, 30
	bsState := registry.BlockStateIDs["minecraft:chiseled_bookshelf"]
	w.SetBlock(bx, by, bz, bsState)
	bookID, _ := registry.ItemID("minecraft:book")
	bsTypeID, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:chiseled_bookshelf")
	_ = w.SetBlockEntity(bx, by, bz, world.BlockEntity{
		TypeID: bsTypeID,
		Items:  []world.ContainerItem{{ItemID: bookID, Count: 1}},
	})

	// 触发爆炸（按 explode 顺序：先 dropBlockItem 再 destroyBlockByExplosion）
	for _, pos := range [][3]int{{sx, sy, sz}, {jx, jy, jz}, {bx, by, bz}} {
		st := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
		w.SetBlock(pos[0], pos[1], pos[2], world.AirBlock)
		s.dropBlockItem(dim, st, pos[0], pos[1], pos[2], item.Empty())
		s.destroyBlockByExplosion(dim, w, pos[0], pos[1], pos[2], st)
	}

	s.entityMu.Lock()
	var shulkerDrops, diamondDrops, discDrops, bookDrops int
	for _, e := range s.items {
		name, _ := registry.ItemName(e.Stack.ItemID)
		switch name {
		case "minecraft:shulker_box":
			shulkerDrops++
		case "minecraft:diamond":
			diamondDrops += int(e.Stack.Count)
		case "minecraft:music_disc_cat":
			discDrops += int(e.Stack.Count)
		case "minecraft:book":
			bookDrops += int(e.Stack.Count)
		}
	}
	s.entityMu.Unlock()

	if shulkerDrops != 1 || diamondDrops != 0 {
		t.Fatalf("shulker explosion: shulkerDrops=%d (want 1), loose diamondDrops=%d (want 0)", shulkerDrops, diamondDrops)
	}
	if discDrops != 1 {
		t.Fatalf("jukebox explosion: discDrops=%d, want 1", discDrops)
	}
	if bookDrops != 1 {
		t.Fatalf("chiseled_bookshelf explosion: bookDrops=%d, want 1", bookDrops)
	}
}

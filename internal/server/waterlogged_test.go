//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newWaterloggedTestConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	return cfg
}

func TestWaterloggedStateAndEnvironment(t *testing.T) {
	dry, ok := registry.StairState("minecraft:oak_stairs", map[string]string{
		"facing": "north", "half": "bottom", "shape": "straight",
	})
	if !ok {
		t.Fatal("oak stairs dry state unavailable")
	}
	wet, ok := registry.WaterloggedState(dry, true)
	if !ok || !registry.IsWaterloggedState(wet) {
		t.Fatalf("waterlogged state = %d, ok=%v", wet, ok)
	}
	if next, ok := registry.WaterloggedState(wet, false); !ok || next != dry {
		t.Fatalf("dry state = %d, ok=%v, want %d", next, ok, dry)
	}
	cfg := newWaterloggedTestConfig(t)
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	instance.testWorld().SetBlock(4, 100, 4, wet)
	box := world.Box{MinX: 4.1, MinY: 100.1, MinZ: 4.1, MaxX: 4.9, MaxY: 100.9, MaxZ: 4.9}
	if blocks := environmentInBox(instance.testWorld(), box); !blocks.water {
		t.Fatal("waterlogged block was not detected as water")
	}
}

// TestPlaceStairsInWaterKeepsWaterlogged 校验玩家在水中放置台阶时，
// 目标方块变为 waterlogged=true 的台阶，而不是把水源替换成 dry 台阶。
func TestPlaceStairsInWaterKeepsWaterlogged(t *testing.T) {
	cfg := newWaterloggedTestConfig(t)
	instance, _ := joinServer(t, cfg, "WaterBuilder")
	player := findSession(t, instance, "WaterBuilder")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()

	w.SetBlock(baseX, floorY-1, baseZ, world.StoneBlock)
	water := registry.BlockStateIDs["minecraft:water"]
	w.SetBlock(baseX, floorY, baseZ, water)
	player.setPlayerPosition(float64(baseX)+0.5, float64(floorY), float64(baseZ)+1.5, 0, 0)
	stairID, err := registry.ItemID("minecraft:oak_stairs")
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, item.Stack{ItemID: stairID, Count: 4})
	player.setSelectedHotbarSlot(0)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		X: baseX, Y: floorY - 1, Z: baseZ, Direction: 1,
	})
	state := w.BlockAt(baseX, floorY, baseZ)
	name, ok := registry.BlockNameByState(state)
	if !ok || name != "minecraft:oak_stairs" {
		t.Fatalf("placed state = %d (%s), want oak_stairs", state, name)
	}
	if !registry.IsWaterloggedState(state) {
		t.Fatalf("水中放置的台阶 state=%d 不是 waterlogged", state)
	}
}

// TestPlaceDoorInWater 校验门（无 waterlogged 属性）可以在水中放置并替换
// 水源；门保持 dry 状态，不会凭空变成含水门。
func TestPlaceDoorInWater(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 74, 74
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	water := registry.BlockStateIDs["minecraft:water"]
	w.SetBlock(x, groundY+1, z, water)
	w.SetBlock(x, groundY+2, z, water)
	player := &session{server: instance, name: "DoorWater"}
	player.setPlayerPosition(float64(x)+0.5, float64(groundY+1), float64(z)+0.5, 0, 0)
	use := protocol.UseItemOn{X: x, Y: groundY, Z: z, CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Direction: 1}
	if !instance.placeDoor(player, w, world.DimensionOverworld, use, "minecraft:oak_door") {
		t.Fatal("水中门放置失败")
	}
	for _, y := range []int{groundY + 1, groundY + 2} {
		state := w.BlockAt(x, y, z)
		name, ok := registry.BlockNameByState(state)
		if !ok || name != "minecraft:oak_door" {
			t.Fatalf("门 (%d) = %s, want oak_door", y, name)
		}
		if registry.IsWaterloggedState(state) {
			t.Fatalf("门不应是 waterlogged: %d", state)
		}
	}
}

// TestBucketRemovesWaterloggedStair 校验空桶从含水台阶取水：方块变为 dry
// 台阶而不是空气，玩家获得水桶。
func TestBucketRemovesWaterloggedStair(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	wet := registry.PlacementStairsShapeWaterlogged["minecraft:oak_stairs"][0][0][0]
	dry := registry.PlacementStairsShape["minecraft:oak_stairs"][0][0][0]
	if !w.SetBlock(20, 100, 20, wet) {
		t.Fatal("无法放置含水台阶")
	}
	player := &session{server: instance, name: "BucketWater", writer: &bytes.Buffer{}}
	bucketID, err := registry.ItemID(bucketItemName)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, item.Stack{ItemID: bucketID, Count: 1})
	player.setSelectedHotbarSlot(0)
	if !instance.tryUseBucket(player, w, protocol.UseItemOn{X: 20, Y: 100, Z: 20, Direction: 1}) {
		t.Fatal("空桶取水失败")
	}
	if got := w.BlockAt(20, 100, 20); got != dry {
		t.Fatalf("取水后台阶 = %d, want dry=%d", got, dry)
	}
	wantBucket, err := registry.ItemID(waterBucketItemName)
	if err != nil {
		t.Fatal(err)
	}
	if got := player.inventory.Get(0); got.ItemID != wantBucket {
		t.Fatalf("取水后物品 = %d, want water bucket %d", got.ItemID, wantBucket)
	}
}

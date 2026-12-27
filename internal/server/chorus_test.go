//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestChorusFlowerGrowsToPlant(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 13, 90, 13
	w.SetBlock(x, y-1, z, registry.BlockStateIDs["minecraft:end_stone"])
	flower, ok := registry.BlockStateWithProps(chorusFlowerName, map[string]string{"age": "0"})
	if !ok {
		t.Fatal("chorus flower state missing")
	}
	w.SetBlock(x, y, z, flower)
	instance.entityMu.Lock()
	// 直接调用确定性生长辅助函数，避免随机刻概率使测试不稳定。
	instance.growChorusFlower(w, world.DimensionOverworld, [3]int{x, y + 1, z}, 1)
	instance.entityMu.Unlock()
	_, props, ok := registry.StateProps(w.BlockAt(x, y+1, z))
	if !ok || props["age"] != "1" {
		t.Fatalf("new flower age=%q, want 1", props["age"])
	}
}

func TestChorusBreakRemovesConnectedStructure(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 14, 90, 14
	plant, ok := registry.BlockStateWithProps(chorusPlantName, map[string]string{
		"up": "true", "down": "false", "north": "false", "east": "false", "south": "false", "west": "false",
	})
	if !ok {
		t.Fatal("chorus plant state missing")
	}
	w.SetBlock(x, y, z, plant)
	w.SetBlock(x, y+1, z, plant)
	flower, ok := registry.BlockStateWithProps(chorusFlowerName, map[string]string{"age": "5"})
	if !ok {
		t.Fatal("chorus flower state missing")
	}
	w.SetBlock(x, y+2, z, flower)
	w.SetBlock(x, y, z, world.AirBlock)
	instance.removeChorusConnected(w, world.DimensionOverworld, x, y, z)
	for dy := 0; dy <= 2; dy++ {
		if got := w.BlockAt(x, y+dy, z); got != world.AirBlock {
			t.Fatalf("chorus y+%d = %d, want air", dy, got)
		}
	}
}

func TestChorusFlowerDropsSelf(t *testing.T) {
	instance := newHopperTestServer(t)
	flower, ok := registry.BlockStateWithProps(chorusFlowerName, map[string]string{"age": "5"})
	if !ok {
		t.Fatal("chorus flower state missing")
	}
	drops := instance.blockDrops(flower, item.Empty())
	if len(drops) != 1 || drops[0].Item != chorusFlowerName || drops[0].Count != 1 {
		t.Fatalf("chorus flower drops = %#v", drops)
	}
}

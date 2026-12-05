//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// TestFlowerPotInsertAndRemove 验证花盆放入/取出植物的状态转换。
func TestFlowerPotInsertAndRemove(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	player := &session{server: instance, name: "Pot", writer: io.Discard}
	w := instance.testWorld()
	x, y, z := 4, 100, 4
	pot := registry.BlockStateIDs["minecraft:flower_pot"]
	w.SetBlock(x, y, z, pot)
	dandelion, _ := item.FromName("minecraft:dandelion", 2)
	player.inventory.Set(player.selectedHotbarSlot(), dandelion)
	if !instance.tryUseFlowerPot(player, w,
		protocol.UseItemOn{X: x, Y: y, Z: z}, pot) {
		t.Fatal("flower pot insert was not handled")
	}
	if name, _ := instance.blockNameOf(w.BlockAt(x, y, z)); name != "minecraft:potted_dandelion" {
		t.Fatalf("potted = %s, want potted_dandelion", name)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 1 {
		t.Fatalf("dandelion count = %d, want 1", got)
	}
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
	if !instance.tryUseFlowerPot(player, w,
		protocol.UseItemOn{X: x, Y: y, Z: z}, w.BlockAt(x, y, z)) {
		t.Fatal("flower pot remove was not handled")
	}
	if name, _ := instance.blockNameOf(w.BlockAt(x, y, z)); name != "minecraft:flower_pot" {
		t.Fatalf("after remove = %s, want flower_pot", name)
	}
	potted := registry.BlockStateIDs["minecraft:potted_dandelion"]
	drops := instance.blockDrops(potted, item.Empty())
	if len(drops) != 2 || drops[0].Item != "minecraft:flower_pot" || drops[1].Item != "minecraft:dandelion" {
		t.Fatalf("potted drops = %+v", drops)
	}
}

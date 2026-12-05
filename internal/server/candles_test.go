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

// TestCandleStackAndLight 验证蜡烛叠加与打火石点燃。
func TestCandleStackAndLight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	player := &session{server: instance, name: "Candle", writer: io.Discard}
	w := instance.testWorld()
	x, y, z := 5, 100, 5
	candle := registry.BlockStateIDs["minecraft:candle"]
	w.SetBlock(x, y, z, candle)
	itemCandle, _ := item.FromName("minecraft:candle", 2)
	player.inventory.Set(player.selectedHotbarSlot(), itemCandle)
	if !instance.tryUseCandle(player, w, protocol.UseItemOn{X: x, Y: y, Z: z}, candle) {
		t.Fatal("candle stacking was not handled")
	}
	_, props, _ := registry.StateProps(w.BlockAt(x, y, z))
	if props["candles"] != "2" {
		t.Fatalf("candles = %q, want 2", props["candles"])
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 1 {
		t.Fatalf("candle item count = %d, want 1", got)
	}
	flint, _ := item.FromName("minecraft:flint_and_steel", 1)
	player.inventory.Set(player.selectedHotbarSlot(), flint)
	if !instance.tryUseCandle(player, w, protocol.UseItemOn{X: x, Y: y, Z: z}, w.BlockAt(x, y, z)) {
		t.Fatal("candle lighting was not handled")
	}
	_, props, _ = registry.StateProps(w.BlockAt(x, y, z))
	if props["lit"] != "true" {
		t.Fatalf("candle lit = %q, want true", props["lit"])
	}
	drops := instance.blockDrops(w.BlockAt(x, y, z), item.Empty())
	if len(drops) != 1 || drops[0].Item != "minecraft:candle" || drops[0].Count != 2 {
		t.Fatalf("candle drops = %+v", drops)
	}
}

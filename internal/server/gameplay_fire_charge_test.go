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

// 火焰弹方块交互测试：点燃 TNT、未点燃的营火、蜡烛与蜡烛蛋糕，并消耗 1 个
// 火焰弹（创造模式不消耗）。

func fireChargeServer(t *testing.T, name string) (*Server, *session, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	x, y, z := spawnAreaBlock(t, instance, 2, 0)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	charge, err := item.FromName("minecraft:fire_charge", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), charge)
	return instance, player, x, y, z
}

// TestFireChargeIgnitesTNT 验证火焰弹点燃 TNT。
func TestFireChargeIgnitesTNT(t *testing.T) {
	instance, player, x, y, z := fireChargeServer(t, "FireTNT")
	state, ok := registry.BlockStateIDs["minecraft:tnt"]
	if !ok || !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatal("无法放置 TNT")
	}
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	if got := instance.testWorld().BlockAt(x, y, z); got != world.AirBlock {
		t.Fatal("火焰弹没有移除 TNT 方块")
	}
	instance.entityMu.Lock()
	count := len(instance.tnts)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("点燃 TNT 数量 = %d, want 1", count)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("火焰弹未被消耗：%+v", got)
	}
}

// TestFireChargeLightsCampfire 验证火焰弹点燃未点燃的营火。
func TestFireChargeLightsCampfire(t *testing.T) {
	instance, player, x, y, z := fireChargeServer(t, "FireCamp")
	lit, ok := registry.BlockStateIDs["minecraft:campfire"]
	if !ok {
		t.Fatal("缺少营火状态")
	}
	unlit, ok := campfireLitState(lit, false)
	if !ok || !instance.testWorld().SetBlock(x, y, z, unlit) {
		t.Fatal("无法放置未点燃营火")
	}
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	if got := instance.testWorld().BlockAt(x, y, z); !campfireLitOf(got) {
		t.Fatal("营火未被点燃")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("火焰弹未被消耗：%+v", got)
	}
}

// TestFireChargeLightsCandleAndCake 验证火焰弹点燃蜡烛与蜡烛蛋糕。
func TestFireChargeLightsCandleAndCake(t *testing.T) {
	instance, player, x, y, z := fireChargeServer(t, "FireCandle")
	candle, ok := registry.BlockStateIDs["minecraft:candle"]
	if !ok || !instance.testWorld().SetBlock(x, y, z, candle) {
		t.Fatal("无法放置蜡烛")
	}
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	_, props, ok := registry.StateProps(instance.testWorld().BlockAt(x, y, z))
	if !ok || props["lit"] != "true" {
		t.Fatalf("火焰弹后蜡烛 = %+v, want lit=true", props)
	}

	cake, ok := candleCakeStateWithLit("minecraft:candle_cake", false)
	if !ok || !instance.testWorld().SetBlock(x, y, z, cake) {
		t.Fatal("无法放置蜡烛蛋糕")
	}
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: mustItemID(t, "minecraft:fire_charge"), Count: 1})
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	lit, litOK := candleCakeLitOf(instance.testWorld().BlockAt(x, y, z))
	if !litOK || !lit {
		t.Fatal("火焰弹没有点燃蜡烛蛋糕")
	}
}

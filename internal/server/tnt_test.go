//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestFlintPrimesTntRemovesBlock 验证打火石点燃 TNT 后方块立即变为空气，
// 同时只生成一只点燃的 TNT 实体。客户端若仍看到方块，应先检查这条路径。
func TestFlintPrimesTntRemovesBlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "TntFlint")
	player := findSession(t, instance, "TntFlint")
	w := instance.testWorld()
	x, y, z := 8, 65, 8
	tntState, err := registry.BlockStateID("minecraft:tnt")
	if err != nil {
		t.Fatal(err)
	}
	w.SetBlock(x, y, z, tntState)
	use := protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}
	if !instance.tryUseFlintAndSteelFire(player, w, use, tntState) {
		t.Fatal("flint did not handle TNT")
	}
	// 客户端必须先收到方块变为空气的 Block Update，再收到 TNT 实体。
	expectPlayPacket(t, conn, protocol.PlayPacketIDBlockUpdate)
	if got := w.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("TNT block after prime = %d, want air", got)
	}
	instance.entityMu.Lock()
	count := len(instance.tnts)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("primed TNT count = %d, want 1", count)
	}
}

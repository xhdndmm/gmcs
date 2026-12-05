//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestEndGatewayExactExitPortal 验证 exact=true 的折跃门直接使用 NBT ExitPortal。
func TestEndGatewayExactExitPortal(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "GatewayUser")
	player := findSession(t, instance, "GatewayUser")
	end := instance.worldFor(world.DimensionEnd)
	player.setDimension(world.DimensionEnd)
	x, y, z := 0, 80, 0
	gateway, err := registry.BlockStateID("minecraft:end_gateway")
	if err != nil {
		t.Fatal(err)
	}
	end.SetBlock(x, y, z, gateway)
	if err := end.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: 1, GatewayExact: true, GatewayExit: [3]int{123, 50, -45},
	}); err != nil {
		t.Fatal(err)
	}
	instance.travelThroughEndGateway(player, float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	px, py, pz, _, _ := player.playerPosition()
	if math.Abs(px-123.5) > 1e-9 || math.Abs(py-float64(endPlatformY)) > 1e-9 || math.Abs(pz+44.5) > 1e-9 {
		t.Fatalf("exact gateway destination = (%v,%v,%v), want (123.5,%d,-44.5)", px, py, pz, endPlatformY)
	}
}

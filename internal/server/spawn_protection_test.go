//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestSpawnProtectionBlocksNonOp 验证出生点保护拒绝非 OP 破坏，OP 不受限制。
func TestSpawnProtectionBlocksNonOp(t *testing.T) {
	for _, tc := range []struct {
		name string
		op   bool
		want bool // 方块是否应被移除
	}{
		{name: "Protected", op: false, want: false},
		{name: "Builder", op: true, want: true},
	} {
		cfg := config.Default()
		cfg.WorldDir = t.TempDir()
		cfg.SpawnMonsters = false
		cfg.GameMode = "creative"
		cfg.SpawnProtectionRadius = 32
		if tc.op {
			cfg.Ops = []string{tc.name}
		}
		instance, _ := joinServer(t, cfg, tc.name)
		player := findSession(t, instance, tc.name)
		x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
		bx, by, bz := int(x), int(y), int(z)
		state := registry.BlockStateIDs["minecraft:stone"]
		instance.testWorld().SetBlock(bx, by, bz, state)
		instance.destroyBlockByPlayer(player, item.Empty(), world.DimensionOverworld, bx, by, bz, state)
		removed := instance.testWorld().BlockAt(bx, by, bz) == world.AirBlock
		if removed != tc.want {
			t.Fatalf("%s removed=%v, want %v (spawn=%d,%d,%d)", tc.name, removed, tc.want, bx, by, bz)
		}
		instance.closeWorlds()
	}
}

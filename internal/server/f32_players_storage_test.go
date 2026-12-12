//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// TestF32StorageForcedSpawnRestore 验证 /spawnpoint 的 forced 记录经
// players.json 往返后仍是不依赖床/锚的强制重生点，且允许非主世界维度。
// 原版 ServerPlayer 以 respawn_forced 标记该状态。
func TestF32StorageForcedSpawnRestore(t *testing.T) {
	for _, dim := range []world.Dimension{world.DimensionOverworld, world.DimensionNether} {
		t.Run(dim.Name(), func(t *testing.T) {
			want := bedSpawnPoint{Dim: dim, X: 10.5, Y: 70, Z: -4.5, Forced: true}
			var player session
			player.applyPlayerRecord(playerRecord{Dimension: dim.Name(), Spawn: &spawnRecord{
				Dimension: dim.Name(), X: want.X, Y: want.Y, Z: want.Z, Kind: "forced",
			}})
			got, ok := player.bedSpawnSnapshot()
			if !ok {
				t.Fatalf("forced 重生点未恢复（维度 %s）", dim.Name())
			}
			if got != want {
				t.Fatalf("恢复后的重生点 = %+v, want %+v", got, want)
			}
		})
	}
}

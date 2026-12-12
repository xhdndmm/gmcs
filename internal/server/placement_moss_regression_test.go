//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// TestPlaceBlockOnMoss 回归：手持方块点击苔藓方块/苔藓地毯的上表面时，
// 新方块应落在其上方一格，不能被误判为“目标位置不可替换”而丢弃。
func TestPlaceBlockOnMoss(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block string
		dy    int
	}{
		{name: "moss_block", block: "minecraft:moss_block", dy: 0},
		{name: "moss_carpet", block: "minecraft:moss_carpet", dy: 1},
		{name: "pale_moss_block", block: "minecraft:pale_moss_block", dy: 0},
		{name: "pale_moss_carpet", block: "minecraft:pale_moss_carpet", dy: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			instance, conn := joinServer(t, cfg, "MossPlacer")
			defer conn.Close()
			player := activeSession(t, instance, "MossPlacer")
			x, groundY, z := farmTestSpot(t, instance)
			w := instance.testWorld()
			state, ok := registry.BlockStateIDs[tc.block]
			if !ok {
				t.Fatalf("缺少 %s 方块状态", tc.block)
			}
			clickY := groundY + tc.dy
			if replaceableClickedBlock(state, "minecraft:stone") {
				t.Fatalf("%s 被错误判定为可替换方块", tc.block)
			}
			w.SetBlock(x, clickY, z, state)
			player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:stone", 1))
			sendUseItemOn(t, conn, x, clickY, z, 1)
			want, ok := registry.BlockStateIDs["minecraft:stone"]
			if !ok {
				t.Fatal("缺少石头方块状态")
			}
			waitFor(t, func() bool {
				return w.BlockAt(x, clickY+1, z) == want
			}, "方块没有放置到苔藓上方")
		})
	}
}

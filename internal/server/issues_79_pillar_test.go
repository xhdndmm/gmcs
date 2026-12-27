//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestIssue79PillarJump(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{"minecraft:stone*64"}
	instance, conn := joinServer(t, cfg, "Pillar")
	player := findSession(t, instance, "Pillar")
	x, y, z, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	flattenTestArea(instance, baseX, baseY, baseZ, 6)

	for step := 0; step < 3; step++ {
		// 跳跃到方块顶面上方 0.2 格，在脚下放置方块，然后落到新方块顶面。
		sendPlayerPosition(t, conn, x, y+1.2, z, false)
		// 点击脚下当前方块的顶面，把新方块放到脚部将落下的位置。
		sendUseItemOn(t, conn, baseX, baseY-1, baseZ, 1)
		sendPlayerPosition(t, conn, x, y+1.0, z, true)
		processBarrier(t, conn)
		px, py, pz, _, _ := player.playerPosition()
		if math.Abs(px-x) > 1e-6 || math.Abs(pz-z) > 1e-6 || math.Abs(py-(y+1)) > 1e-6 {
			t.Fatalf("step %d position = (%.3f,%.3f,%.3f), want (%.3f,%.3f,%.3f)",
				step, px, py, pz, x, y+1, z)
		}
		if got := instance.testWorld().BlockAt(baseX, baseY, baseZ); got != world.StoneBlock {
			t.Fatalf("step %d 方块 = %d, want stone", step, got)
		}
		y += 1
		baseY += 1
	}
}

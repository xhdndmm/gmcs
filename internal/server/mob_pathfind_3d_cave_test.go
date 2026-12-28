//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestPathfind3DHorizontalCaveTunnelAndIndoorDoor(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	w := instance.testWorld()
	stone := registry.BlockStateIDs["minecraft:stone"]
	caveY := groundY + 1

	// 构造一条有实心顶棚覆盖的水平洞穴走廊（x=4..12, z=8, 地板=groundY, 通道=caveY..caveY+1, 顶棚=caveY+2..caveY+3）
	for x := 3; x <= 13; x++ {
		for z := 7; z <= 9; z++ {
			w.SetBlock(x, groundY, z, stone)
			w.SetBlock(x, caveY+2, z, stone)
			w.SetBlock(x, caveY+3, z, stone)
			if z == 7 || z == 9 || x == 3 || x == 13 {
				w.SetBlock(x, caveY, z, stone)
				w.SetBlock(x, caveY+1, z, stone)
			} else {
				w.SetBlock(x, caveY, z, 0)
				w.SetBlock(x, caveY+1, z, 0)
			}
		}
	}

	// 1. 起点与终点同高度但在洞穴顶棚下，mobInCaveOrCovered 应返回 true，
	// 并且地面 3D 洞穴寻路应成功规划路径。
	if !instance.mobInCaveOrCovered(w, 5, caveY, 8) {
		t.Fatal("洞穴内节点应被识别为 mobInCaveOrCovered")
	}
	v := instance.addMob(world.DimensionOverworld, mobVillager, 5.5, float64(caveY), 8.5)
	if v == nil {
		t.Fatal("生成测试村民失败")
	}
	// 在走廊中间 x=8 放置关闭的橡木门，验证门前路径覆盖（Openable 代价 + 仍可通行）
	doorLower := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	doorUpper := registry.PlacementDoors["minecraft:oak_door"][1][0][0]
	if doorLower == 0 || doorUpper == 0 {
		t.Fatal("构造橡木门状态失败")
	}
	w.SetBlock(8, caveY, 8, doorLower)
	w.SetBlock(8, caveY+1, 8, doorUpper)

	limits := world.DefaultPath3DLimits()
	limits.GroundMode = true
	cost := instance.mobPath3DCostForMode(w, v, mobPathModeGround3D)
	if cost == nil || cost.JumpCost <= 0 || cost.Openable == nil {
		t.Fatalf("地面 3D 代价模型应包含 JumpCost 与 Openable：%+v", cost)
	}
	if !cost.Openable(8, caveY, 8) {
		t.Fatal("洞穴内关闭的木门节点应被 Openable 识别")
	}
	path := instance.planMobPath3DWithCosts(v, instance.withPathCheck(w, v.Kind, mobPathModeGround3D),
		cost, world.PathNode{X: 5, Y: caveY, Z: 8}, world.PathNode{X: 11, Y: caveY, Z: 8}, limits)
	if len(path) == 0 {
		t.Fatal("村民应在有顶棚的水平洞穴走廊中规划出穿门 3D 路径")
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestMobPathWalkAndFlyEvaluatorsAndFallback(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 8)
	x, z := f32PathPadX, f32PathPadZ
	feet := groundY + 1

	// 1. WalkNodeEvaluator: 特殊方块 PathType 与默认 malus 对拍
	walkCases := []struct {
		block string
		want  pathType
		malus float64
	}{
		{"minecraft:air", pathTypeOpen, 0},
		{"minecraft:fire", pathTypeDamageFire, 16},
		{"minecraft:soul_fire", pathTypeDamageFire, 16},
		{"minecraft:campfire", pathTypeDamageFire, 16},
		{"minecraft:magma_block", pathTypeDamageFire, 16},
		{"minecraft:cactus", pathTypeDamageOther, -1},
		{"minecraft:wither_rose", pathTypeDamageOther, -1},
		{"minecraft:sweet_berry_bush", pathTypeDamageOther, -1},
		{"minecraft:powder_snow", pathTypePowderSnow, -1},
		{"minecraft:honey_block", pathTypeStickyHoney, 8},
		{"minecraft:oak_leaves", pathTypeLeaves, -1},
		{"minecraft:oak_fence", pathTypeFence, -1},
		{"minecraft:cobblestone_wall", pathTypeFence, -1},
		{"minecraft:rail", pathTypeRail, 0},
		{"minecraft:oak_trapdoor", pathTypeTrapdoor, 0},
		{"minecraft:iron_door", pathTypeDoorIronClosed, -1},
		{"minecraft:oak_door", pathTypeDoorWoodClosed, -1},
	}
	for _, tc := range walkCases {
		st, ok := registry.BlockStateIDs[tc.block]
		if !ok {
			t.Fatalf("missing block state %s", tc.block)
		}
		got := walkPathTypeFromState(st)
		if got != tc.want {
			t.Fatalf("walkPathTypeFromState(%s) = %d, want %d", tc.block, got, tc.want)
		}
		if m := pathTypeDefaultMalus(got); m != tc.malus {
			t.Fatalf("pathTypeDefaultMalus(%s) = %v, want %v", tc.block, m, tc.malus)
		}
	}

	// 2. WalkNodeEvaluator: 水平 8 邻域危险检测（DANGER_FIRE / DANGER_OTHER / WATER_BORDER）
	terrain3D := instance.mobPathTerrainCost3D(w)
	if got := terrain3D(x, feet, z); got != 0 {
		t.Fatalf("clean stone pad cost = %v, want 0", got)
	}
	placeBlockAt(t, instance, x+1, feet, z, "minecraft:campfire")
	if got := terrain3D(x, feet, z); got != 8 {
		t.Fatalf("adjacent to campfire DANGER_FIRE = %v, want 8", got)
	}
	placeBlockAt(t, instance, x+1, feet, z, "minecraft:cactus")
	if got := terrain3D(x, feet, z); got != 8 {
		t.Fatalf("adjacent to cactus DANGER_OTHER = %v, want 8", got)
	}
	placeBlockAt(t, instance, x+1, feet, z, "minecraft:water")
	if got := terrain3D(x, feet, z); got != 8 {
		t.Fatalf("adjacent to water WATER_BORDER = %v, want 8", got)
	}
	placeBlockAt(t, instance, x+1, feet, z, "minecraft:air")

	// 3. FlyNodeEvaluator 与 Allay 三维空气节点代价建模
	airY := feet + 4
	if got := flyNodeMalusAt(w, x, airY, z, false); got != 0 {
		t.Fatalf("open air fly malus = %v, want 0", got)
	}
	if got := flyNodeMalusAt(w, x, airY, z, true); got != 0 {
		t.Fatalf("open air allay malus = %v, want 0", got)
	}
	// 贴近实心方块下方/上方时 Allay 有轻微 0.25 偏好代价，常规飞行生物无此项
	placeBlockAt(t, instance, x, airY+1, z, "minecraft:stone")
	if got := flyNodeMalusAt(w, x, airY, z, true); got != 0.25 {
		t.Fatalf("allay brushing ceiling malus = %v, want 0.25", got)
	}
	if got := flyNodeMalusAt(w, x, airY, z, false); got != 0 {
		t.Fatalf("normal flyer brushing ceiling malus = %v, want 0", got)
	}
	placeBlockAt(t, instance, x, airY+1, z, "minecraft:air")

	// 邻近火焰节点在三维空气中触发 DANGER_FIRE (8)
	placeBlockAt(t, instance, x, airY-1, z, "minecraft:fire")
	if got := flyNodeMalusAt(w, x, airY, z, false); got != 8 {
		t.Fatalf("fly node above fire malus = %v, want 8", got)
	}
	placeBlockAt(t, instance, x, airY-1, z, "minecraft:air")

	// 4. 寻路失败回退对齐：被完全封闭的墙隔开时，飞行生物与 Allay 均不再盲目直线冲向远处目标
	boxX, boxY, boxZ := x-4, feet+3, z-4
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				placeBlockAt(t, instance, boxX+dx, boxY+dy, boxZ+dz, "minecraft:stone")
			}
		}
	}
	bee := instance.addMob(world.DimensionOverworld, mobBee, float64(boxX)+0.5, float64(boxY)+0.5, float64(boxZ)+0.5)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, float64(boxX)+0.5, float64(boxY)+0.5, float64(boxZ)+0.5)
	if bee == nil || allay == nil {
		t.Fatal("failed to spawn bee/allay")
	}
	instance.entityMu.Lock()
	beeMoved := instance.moveFlyingMobTowardWorld(w, bee, float64(boxX+6)+0.5, float64(boxY)+0.5, float64(boxZ)+0.5, 0.1)
	allayMoved := instance.moveAllayFlightToward(w, allay, float64(boxX+6)+0.5, float64(boxY)+0.5, float64(boxZ)+0.5, 0.1)
	instance.entityMu.Unlock()
	if beeMoved {
		t.Fatal("walled-off bee should not fall back to distant straight-line flight when A* fails")
	}
	if allayMoved {
		t.Fatal("walled-off allay should not fall back to distant straight-line flight when A* fails")
	}
}

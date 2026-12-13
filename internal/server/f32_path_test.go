//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f32Path 前缀的寻路/AI 移动残差测试：
//   - 地面洞穴 3D 网格的支撑与门判定；
//   - 门/栅栏门的地面扫描与村民开门；
//   - 飞行生物的寻路碰撞盒与直线飞行碰撞；
//   - 卡住时的侧移与路径重算；
//   - 两栖生物（青蛙）的涉水寻路网格。

// f32PathPad 是测试场地中心列（hopperTestPad 会清出 5×5 的场地）。
const (
	f32PathPadX = 8
	f32PathPadZ = 8
)

// f32PathMob 构造一个只填了移动相关字段的生物（用于不经过 addMob 的判定测试）。
func f32PathMob(kind mobKind, x, y, z float64) *mob {
	return &mob{Kind: kind, Dim: world.DimensionOverworld, X: x, Y: y, Z: z}
}

// TestF32PathCaveGridSupportAndDoor 验证洞穴 3D 网格：只有顶面满格的碰撞
// 形状能作为脚部支撑（原版 WalkNodeEvaluator 用方块碰撞形状判断支撑，gmcs
// 用碰撞盒顶面近似），打开的门没有碰撞可以直接穿过，关闭的门阻挡；身体按
// mobBodyHeight 逐格检查。
func TestF32PathCaveGridSupportAndDoor(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 4)
	x, z := f32PathPadX, f32PathPadZ
	feet := groundY + 1

	if !instance.mobGround3DGrid(w, mobZombie)(x, feet, z) {
		t.Fatal("石地板上的脚部节点应可通行")
	}
	// 栅栏顶面只有 4×4（1/16 单位）的柱截面，不能作为寻路支撑。
	placeBlockAt(t, instance, x, groundY, z, "minecraft:oak_fence")
	if instance.mobGround3DGrid(w, mobZombie)(x, feet, z) {
		t.Fatal("栅栏顶面不应作为寻路支撑")
	}
	placeBlockAt(t, instance, x, groundY, z, "minecraft:stone")

	closedLower := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	closedUpper := registry.PlacementDoors["minecraft:oak_door"][1][0][0]
	openLower := registry.PlacementDoorsOpen["minecraft:oak_door"][0][0][0]
	openUpper := registry.PlacementDoorsOpen["minecraft:oak_door"][1][0][0]
	if !w.SetBlock(x, feet, z, closedLower) || !w.SetBlock(x, feet+1, z, closedUpper) {
		t.Fatal("放置关闭的门失败")
	}
	if instance.mobGround3DGrid(w, mobZombie)(x, feet, z) {
		t.Fatal("关闭的门不应作为可通行节点")
	}
	if !w.SetBlock(x, feet, z, openLower) || !w.SetBlock(x, feet+1, z, openUpper) {
		t.Fatal("设置打开的门失败")
	}
	if !instance.mobGround3DGrid(w, mobZombie)(x, feet, z) {
		t.Fatal("打开的门碰撞形状为空，应可穿过")
	}
	// 2 格高的门洞：2 格高生物可以通过，3 格高（末影人）不行。
	if !w.SetBlock(x, feet+2, z, world.StoneBlock) {
		t.Fatal("放置门洞顶失败")
	}
	if !instance.mobGround3DGrid(w, mobZombie)(x, feet, z) {
		t.Fatal("2 格高生物应能通过 2 格高的门洞")
	}
	if instance.mobGround3DGrid(w, mobEnderman)(x, feet, z) {
		t.Fatal("3 格高生物不应通过 2 格高的门洞")
	}
}

// TestF32PathMobGroundYOpenables 验证地面判定的门/栅栏门语义：打开的门正下方
// 就是地面时仍要能找到地面（旧实现会把该列一直扫到基岩并返回失败，生物因此
// 走不过打开的门）；关闭的门/栅栏门碰撞形状满格，完全阻挡移动。
func TestF32PathMobGroundYOpenables(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 4)
	x, z := f32PathPadX, f32PathPadZ
	feet := float64(groundY + 1)
	zombie := f32PathMob(mobZombie, float64(x)+0.5, feet, float64(z)+0.5)

	closedLower := registry.PlacementDoors["minecraft:oak_door"][0][0][0]
	openLower := registry.PlacementDoorsOpen["minecraft:oak_door"][0][0][0]
	openUpper := registry.PlacementDoorsOpen["minecraft:oak_door"][1][0][0]
	if !w.SetBlock(x, groundY+1, z, closedLower) {
		t.Fatal("放置关闭的门失败")
	}
	if ground, ok := instance.mobGroundY(w, zombie, x, z, zombie.Y); ok {
		t.Fatalf("关闭的门应阻挡移动，groundY = %v", ground)
	}
	if !w.SetBlock(x, groundY+1, z, openLower) || !w.SetBlock(x, groundY+2, z, openUpper) {
		t.Fatal("设置打开的门失败")
	}
	if ground, ok := instance.mobGroundY(w, zombie, x, z, zombie.Y); !ok || ground != feet {
		t.Fatalf("打开的门下方地面 = (%v, %v), want (%v, true)", ground, ok, feet)
	}

	// 栅栏门：关闭阻挡，打开可穿过。
	closedGate := registry.PlacementFenceGates["minecraft:oak_fence_gate"][0][0]
	openGate := registry.PlacementFenceGatesOpen["minecraft:oak_fence_gate"][0][0]
	if !w.SetBlock(x, groundY+1, z, closedGate) || !w.SetBlock(x, groundY+2, z, world.AirBlock) {
		t.Fatal("放置关闭的栅栏门失败")
	}
	if ground, ok := instance.mobGroundY(w, zombie, x, z, zombie.Y); ok {
		t.Fatalf("关闭的栅栏门应阻挡移动，groundY = %v", ground)
	}
	if !w.SetBlock(x, groundY+1, z, openGate) {
		t.Fatal("设置打开的栅栏门失败")
	}
	if ground, ok := instance.mobGroundY(w, zombie, x, z, zombie.Y); !ok || ground != feet {
		t.Fatalf("打开的栅栏门下方地面 = (%v, %v), want (%v, true)", ground, ok, feet)
	}

	// 活板门不参与开门（原版 InteractWithDoor 只看 DoorBlock/FenceGateBlock），
	// 打开的活板门仍有碰撞，因此不能当成可穿过的方块。
	openTrapdoor := registry.PlacementTrapdoorsOpen["minecraft:oak_trapdoor"][0][0]
	if instance.mobOpenablePassable("minecraft:oak_trapdoor", openTrapdoor) {
		t.Fatal("打开的活板门不应被视为无碰撞的可穿过方块")
	}
}

// TestF32PathVillagerOpensFenceGate 验证栅栏门的 AI 交互：村民会打开木栅栏门
// （原版 InteractWithDoor 同时处理 DoorBlock 与 FenceGateBlock），僵尸不会；
// 寻路网格对能开门的生物把关闭的栅栏门视为可通行，对普通生物视为不可通行
// （否则网格会把 1.5 格高的门顶当成一格台阶）。
func TestF32PathVillagerOpensFenceGate(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 4)
	x, z := f32PathPadX, f32PathPadZ
	feet := float64(groundY + 1)
	closedGate := registry.PlacementFenceGates["minecraft:oak_fence_gate"][0][0]
	openGate := registry.PlacementFenceGatesOpen["minecraft:oak_fence_gate"][0][0]
	if !w.SetBlock(x, groundY+1, z, closedGate) {
		t.Fatal("放置栅栏门失败")
	}
	villager := f32PathMob(mobVillager, float64(x)+2.5, feet, float64(z)+0.5)
	zombie := f32PathMob(mobZombie, float64(x)+2.5, feet, float64(z)+0.5)
	if instance.openDoorForMob(w, zombie, x, z) {
		t.Fatal("僵尸不应打开栅栏门")
	}
	if gridFeet, ok := instance.mobPathGrid(w, zombie)(x, z); ok {
		t.Fatalf("关闭的栅栏门对僵尸不可通行，feet = %d", gridFeet)
	}
	if !instance.openDoorForMob(w, villager, x, z) {
		t.Fatal("村民没有打开栅栏门")
	}
	if state := w.BlockAtNoLoad(x, groundY+1, z); state != openGate {
		t.Fatalf("栅栏门状态 = %d, want %d（打开）", state, openGate)
	}
	if gridFeet, ok := instance.mobPathGrid(w, villager)(x, z); !ok || gridFeet != groundY+1 {
		t.Fatalf("打开后村民网格 feet = (%d, %v), want (%d, true)", gridFeet, ok, groundY+1)
	}
}

// TestF32PathFlyingNodeClearance 验证飞行寻路的碰撞盒：小型飞行生物只占 1 格
// （原版 Allay 0.35×0.6、Phantom 0.9×0.5 都不到 1 格宽、不足 2 格高），因此
// 能从 1 格高的缝隙飞过；恶魂 4×4 的碰撞盒按 3×3×3 网格近似，需要完整空间。
func TestF32PathFlyingNodeClearance(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 5)
	x, z := f32PathPadX, f32PathPadZ
	feet := groundY + 1
	if !instance.mobFlyingNodeClear(w, x, feet, z, mobAllay) {
		t.Fatal("清空场地中 Allay 应可通行")
	}
	if !instance.mobFlyingNodeClear(w, x, feet, z, mobGhast) {
		t.Fatal("清空场地中恶魂应可通行")
	}
	// 脚部上方第 2 格加天花板：1 格高的飞行生物仍可飞过，恶魂不行。
	placeBlockAt(t, instance, x, feet+1, z, "minecraft:stone")
	if !instance.mobFlyingNodeClear(w, x, feet, z, mobAllay) {
		t.Fatal("Allay 应能飞过 1 格高的缝隙")
	}
	if instance.mobFlyingNodeClear(w, x, feet, z, mobGhast) {
		t.Fatal("恶魂不应通过 1 格高的空间")
	}
}

// TestF32PathFlyingStraightMoveKeepsClear 验证直线飞行回退也遵守碰撞盒：A* 得
// 不到路径时旧实现直接沿直线穿墙，现在撞墙就停在原地（原版飞行生物仍然与
// 方块碰撞；恶魂 4×4 碰撞盒用 3×3×3 近似）。
func TestF32PathFlyingStraightMoveKeepsClear(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 6)
	x, z := f32PathPadX, f32PathPadZ
	feet := groundY + 1
	// 目标方向（+x）在场地边缘立一堵 4 格高的墙。
	for dy := 0; dy < 4; dy++ {
		placeBlockAt(t, instance, x+2, feet+dy, z, "minecraft:stone")
	}
	ghast := instance.addMob(world.DimensionOverworld, mobGhast, float64(x)+0.5, float64(feet), float64(z)+0.5)
	if ghast == nil {
		t.Fatal("生成恶魂失败")
	}
	instance.entityMu.Lock()
	var blockedAt [3]float64
	intruded := false
	for i := 0; i < 40; i++ {
		instance.moveFlyingMobTowardWorld(w, ghast, float64(x+6)+0.5, float64(feet), float64(z)+0.5, 0.1)
		bx, by, bz := int(math.Floor(ghast.X)), int(math.Floor(ghast.Y)), int(math.Floor(ghast.Z))
		if !instance.mobFlyingNodeClear(w, bx, by, bz, mobGhast) {
			intruded = true
			blockedAt = [3]float64{ghast.X, ghast.Y, ghast.Z}
			break
		}
	}
	instance.entityMu.Unlock()
	if intruded {
		t.Fatalf("恶魂移动进了方块内: (%v, %v, %v)", blockedAt[0], blockedAt[1], blockedAt[2])
	}
}

// TestF32PathSideStepClearsStalePath 验证卡住时的侧移会丢弃旧路径并清空寻路
// 冷却：旧路径的下一节点是相对被挡住的位置算出来的，继续沿它走会把生物又
// 拉回障碍。原版靠 PathNavigation 每 tick 重算路径，gmcs 用侧移近似。
func TestF32PathSideStepClearsStalePath(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 4)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie,
		float64(f32PathPadX)+0.5, float64(groundY+1), float64(f32PathPadZ)+0.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.Path = []world.PathNode{{X: f32PathPadX + 3, Y: groundY + 1, Z: f32PathPadZ}}
	zombie.PathStep = 0
	zombie.Path3D = true
	zombie.PathCooldown = 7
	beforeX, beforeZ := zombie.X, zombie.Z
	moved := instance.trySideStep(instance.testWorld(), zombie)
	afterX, afterZ := zombie.X, zombie.Z
	path, step, is3D, cooldown := zombie.Path, zombie.PathStep, zombie.Path3D, zombie.PathCooldown
	instance.entityMu.Unlock()
	if !moved {
		t.Fatal("开阔场地上应能找到合法的侧移落点")
	}
	if path != nil || step != 0 || is3D || cooldown != 0 {
		t.Fatalf("侧移后应清空路径状态：path=%v step=%d 3d=%v cooldown=%d", path, step, is3D, cooldown)
	}
	if math.Abs(afterX-beforeX) < 1e-9 && math.Abs(afterZ-beforeZ) < 1e-9 {
		t.Fatal("侧移没有改变位置")
	}
}

// TestF32PathSideStepOffsets 验证侧移方向表：前 4 个是轴对齐方向（优先尝试），
// 后 4 个是对角方向（用于两侧都被挡住、只有斜前方开放的角落），每个分量的
// 步长都是 mobSideStep。
func TestF32PathSideStepOffsets(t *testing.T) {
	if len(mobSideStepOffsets) != 8 {
		t.Fatalf("侧移方向数 = %d, want 8", len(mobSideStepOffsets))
	}
	for i, offset := range mobSideStepOffsets {
		diagonal := offset[0] != 0 && offset[1] != 0
		if i < 4 && diagonal {
			t.Fatalf("方向 %d 应为轴对齐：%v", i, offset)
		}
		if i >= 4 && !diagonal {
			t.Fatalf("方向 %d 应为对角：%v", i, offset)
		}
		for axis, value := range offset {
			if value == 0 {
				continue
			}
			if math.Abs(math.Abs(value)-mobSideStep) > 1e-9 {
				t.Fatalf("方向 %d 的第 %d 个分量 = %v, want ±%v", i, axis, value, mobSideStep)
			}
		}
	}
}

// TestF32PathFrogGridCrossesWater 验证两栖生物的寻路网格允许涉水：原版青蛙
// 使用 AmphibiousPathNavigation，可以在水中寻路；gmcs 近似为贴水面移动。
// 僵尸等陆生生物的网格仍然把水面列视为不可通行，地面判定（mobGroundY）也必须
// 给出与网格一致的脚部高度。
func TestF32PathFrogGridCrossesWater(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, f32PathPadX, f32PathPadZ, 4)
	x, z := f32PathPadX, f32PathPadZ
	water, ok := registry.BlockStateIDs["minecraft:water"]
	if !ok {
		t.Fatal("missing minecraft:water state")
	}
	// 挖一个 2 格深的水池：水面与场地地面同高。
	if !w.SetBlock(x, groundY, z, water) || !w.SetBlock(x, groundY-1, z, water) {
		t.Fatal("放置水失败")
	}
	frog := f32PathMob(mobFrog, float64(x)+0.5, float64(groundY+1), float64(z)+0.5)
	zombie := f32PathMob(mobZombie, float64(x)+0.5, float64(groundY+1), float64(z)+0.5)
	if gridFeet, ok := instance.mobPathGrid(w, frog)(x, z); !ok || gridFeet != groundY+1 {
		t.Fatalf("青蛙网格应能涉水，feet = (%d, %v), want (%d, true)", gridFeet, ok, groundY+1)
	}
	if ground, ok := instance.mobGroundY(w, frog, x, z, frog.Y); !ok || ground != float64(groundY+1) {
		t.Fatalf("青蛙水面地面 = (%v, %v), want (%d, true)", ground, ok, groundY+1)
	}
	if gridFeet, ok := instance.mobPathGrid(w, zombie)(x, z); ok {
		t.Fatalf("僵尸网格不应把水柱视为可通行，feet = %d", gridFeet)
	}
}

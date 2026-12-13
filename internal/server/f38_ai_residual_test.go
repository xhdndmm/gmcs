//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/world"
)

// f38 批次 AI 残差测试：
//   - 苦力怕膨胀在 3 格外逐步衰减、3–7 格保持膨胀；
//   - 骷髅射击时的侧向走位；
//   - 蜘蛛贴墙攀爬并在墙顶停止；
//   - 末影人放置携带方块；
//   - 僵尸破坏海龟蛋。
//
// 审计发现苦力怕爆炸、末影人传送与僵尸破门在基线中已经实现（见
// entity.go/enderman.go/mob_ai.go），因此按同子系统替换为上述未实现的
// 残差。原版依据与近似写在对应实现文件的注释中；本文件只锁定可观察行为。

// f38AIPad 在 (cx, cz) 周围铺石质地面并清空上方空气，返回地面方块 Y。
func f38AIPad(t *testing.T, instance *Server, cx, cz, radius, height int) int {
	t.Helper()
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	w := instance.testWorld()
	groundYf, ok := w.GroundY(cx, cz)
	if !ok {
		t.Fatalf("(%d,%d) 没有地面", cx, cz)
	}
	groundY := int(math.Floor(groundYf))
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if !w.SetBlock(cx+dx, groundY, cz+dz, world.StoneBlock) {
				t.Fatalf("铺设地面失败: (%d,%d)", cx+dx, cz+dz)
			}
			for dy := 1; dy <= height; dy++ {
				w.SetBlock(cx+dx, groundY+dy, cz+dz, world.AirBlock)
			}
		}
	}
	return groundY
}

// TestF38AICreeperSwellStartsAndRequiresSight 验证 3 格内开始膨胀、3 格外
// 且尚未膨胀时不会开始，以及失去视线时不推进。
func TestF38AICreeperSwellStartsAndRequiresSight(t *testing.T) {
	m := &mob{ID: 1, Kind: mobCreeper}
	swell, primed, exploded := creeperSwellStep(m, 2.9, true)
	if swell != 1 || !primed || exploded {
		t.Fatalf("2.9 格首次膨胀 = (%d, primed=%v, exploded=%v), want (1, true, false)",
			swell, primed, exploded)
	}
	if second, primed2, _ := creeperSwellStep(m, 3.0, true); second != 2 || primed2 {
		t.Fatalf("3.0 格继续膨胀 = (%d, primed=%v), want (2, false)", second, primed2)
	}

	m = &mob{ID: 2, Kind: mobCreeper}
	if swell, primed, _ := creeperSwellStep(m, 4.0, true); swell != 0 || primed {
		t.Fatalf("3–7 格且未膨胀 = (%d, primed=%v), want (0, false)", swell, primed)
	}

	m = &mob{ID: 3, Kind: mobCreeper}
	if swell, primed, _ := creeperSwellStep(m, 2.0, false); swell != 0 || primed {
		t.Fatalf("无视线 = (%d, primed=%v), want (0, false)", swell, primed)
	}
}

// TestF38AICreeperSwellDecaysInsteadOfReset 验证离开 3 格后膨胀进度每 tick
// 衰减 1，而不是立即清零；3–7 格且已膨胀时保持 +1；超过 7 格衰减。
func TestF38AICreeperSwellDecaysInsteadOfReset(t *testing.T) {
	m := &mob{ID: 1, Kind: mobCreeper, Fuse: 5}
	if swell, _, _ := creeperSwellStep(m, 4.0, true); swell != 6 {
		t.Fatalf("4 格保持膨胀 = %d, want 6", swell)
	}
	if swell, _, _ := creeperSwellStep(m, 7.0, true); swell != 7 {
		t.Fatalf("7.0 格保持膨胀 = %d, want 7", swell)
	}
	if swell, _, _ := creeperSwellStep(m, 7.1, true); swell != 6 {
		t.Fatalf("7.1 格衰减 = %d, want 6", swell)
	}
	m.Fuse = 1
	if swell, _, exploded := creeperSwellStep(m, 20, true); swell != 0 || exploded {
		t.Fatalf("远距离衰减 = (%d, exploded=%v), want (0, false)", swell, exploded)
	}
}

// TestF38AICreeperSwellExplodesAtMax 验证膨胀达到 30 tick 时返回引爆信号，
// 非苦力怕/已死亡实体不改变状态。
func TestF38AICreeperSwellExplodesAtMax(t *testing.T) {
	m := &mob{ID: 1, Kind: mobCreeper, Fuse: creeperFuseTicks - 1}
	swell, primed, exploded := creeperSwellStep(m, 2.0, true)
	if swell != creeperFuseTicks || primed || !exploded {
		t.Fatalf("达到上限 = (%d, primed=%v, exploded=%v), want (%d, false, true)",
			swell, primed, exploded, creeperFuseTicks)
	}

	other := &mob{ID: 2, Kind: mobZombie, Fuse: 5}
	if swell, _, exploded := creeperSwellStep(other, 1.0, true); swell != 0 || exploded || other.Fuse != 5 {
		t.Fatalf("非苦力怕被修改: swell=%d exploded=%v fuse=%d", swell, exploded, other.Fuse)
	}
	dead := &mob{ID: 3, Kind: mobCreeper, Fuse: 5, Dead: true}
	if swell, _, exploded := creeperSwellStep(dead, 1.0, true); swell != 0 || exploded || dead.Fuse != 5 {
		t.Fatalf("死亡苦力怕被修改: swell=%d exploded=%v fuse=%d", swell, exploded, dead.Fuse)
	}
}

// TestF38AISkeletonStrafePerpendicular 验证走位方向与目标方向垂直、步长
// 为 walkSpeed 的一半，且不同 ID 的奇偶决定相反的绕行方向。
func TestF38AISkeletonStrafePerpendicular(t *testing.T) {
	m := &mob{ID: 1, Kind: mobSkeleton, X: 0, Z: 0}
	dx, dz := skeletonStrafeStep(m, 10, 0, 0.05)
	if math.Abs(dx) > 1e-9 || math.Abs(dz-0.025) > 1e-9 {
		t.Fatalf("奇数 ID 走位 = (%.4f, %.4f), want (0, 0.025)", dx, dz)
	}
	if dot := dx*10 + dz*0; math.Abs(dot) > 1e-9 {
		t.Fatalf("走位与目标方向点积 = %v, want 0", dot)
	}
	if length := math.Hypot(dx, dz); math.Abs(length-0.025) > 1e-9 {
		t.Fatalf("走位长度 = %v, want 0.025", length)
	}

	m.ID = 2
	dx, dz = skeletonStrafeStep(m, 10, 0, 0.05)
	if math.Abs(dx) > 1e-9 || math.Abs(dz+0.025) > 1e-9 {
		t.Fatalf("偶数 ID 走位 = (%.4f, %.4f), want (0, -0.025)", dx, dz)
	}
}

// TestF38AISkeletonStrafeRangeAndKind 验证只有射程内的弓骷髅会走位，
// 近战骷髅（凋灵骷髅）与非法速度不产生位移。
func TestF38AISkeletonStrafeRangeAndKind(t *testing.T) {
	m := &mob{ID: 1, Kind: mobSkeleton, X: 0, Z: 0}
	for _, distance := range []float64{2.9, 16.1} {
		if dx, dz := skeletonStrafeStep(m, distance, 0, 0.05); dx != 0 || dz != 0 {
			t.Fatalf("距离 %.1f 仍走位: (%v, %v)", distance, dx, dz)
		}
	}
	m.Kind = mobWitherSkeleton
	if dx, dz := skeletonStrafeStep(m, 10, 0, 0.05); dx != 0 || dz != 0 {
		t.Fatalf("凋灵骷髅走位: (%v, %v)", dx, dz)
	}
	m.Kind = mobStray
	if dx, dz := skeletonStrafeStep(m, 0, 0, 0.05); dx != 0 || dz != 0 {
		t.Fatalf("目标重合时走位: (%v, %v)", dx, dz)
	}
	if dx, dz := skeletonStrafeStep(m, 10, 0, 0); dx != 0 || dz != 0 {
		t.Fatalf("零速度走位: (%v, %v)", dx, dz)
	}
}

// TestF38AISpiderClimbsWall 验证蜘蛛与洞穴蜘蛛贴墙时每 tick 上升 0.2 格，
// 到达墙顶后停止，不会继续穿过上方空气。
func TestF38AISpiderClimbsWall(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := f38AIPad(t, instance, 8, 8, 5, 8)
	w := instance.testWorld()
	for dy := 1; dy <= 4; dy++ {
		if !w.SetBlock(9, groundY+dy, 8, world.StoneBlock) {
			t.Fatalf("放置攀爬墙失败: y=%d", groundY+dy)
		}
	}
	for _, kind := range []mobKind{mobSpider, mobCaveSpider} {
		spider := &mob{
			ID: 1, Kind: kind, Dim: world.DimensionOverworld,
			X: 8.5, Y: float64(groundY + 1), Z: 8.5, Yaw: -90,
		}
		startY := spider.Y
		for i := 0; i < 40; i++ {
			instance.entityMu.Lock()
			moved := instance.spiderClimbStep(w, spider)
			instance.entityMu.Unlock()
			if !moved && i < 19 {
				t.Fatalf("%s 第 %d tick 未攀爬（Y=%v）", mobKinds[kind].name, i, spider.Y)
			}
		}
		if spider.Y <= startY {
			t.Fatalf("%s 没有上升: Y=%v start=%v", mobKinds[kind].name, spider.Y, startY)
		}
		if spider.Y > float64(groundY+5)+1e-6 {
			t.Fatalf("%s 穿过墙顶: Y=%v, 墙顶=%d", mobKinds[kind].name, spider.Y, groundY+5)
		}
		instance.entityMu.Lock()
		stillClimbing := instance.spiderClimbStep(w, spider)
		instance.entityMu.Unlock()
		if stillClimbing {
			t.Fatalf("%s 到达墙顶后仍攀爬: Y=%v", mobKinds[kind].name, spider.Y)
		}
		// 下一只蜘蛛从地面重新开始。
	}
}

// TestF38AISpiderClimbStopsInWater 验证水中的蜘蛛不触发攀爬，非蜘蛛也
// 不会被该函数移动。
func TestF38AISpiderClimbStopsInWater(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := f38AIPad(t, instance, 8, 8, 4, 6)
	w := instance.testWorld()
	for dy := 1; dy <= 3; dy++ {
		w.SetBlock(9, groundY+dy, 8, world.StoneBlock)
	}
	w.SetBlock(8, groundY+1, 8, world.WaterBlock)
	w.SetBlock(8, groundY+2, 8, world.WaterBlock)

	spider := &mob{
		ID: 1, Kind: mobSpider, Dim: world.DimensionOverworld,
		X: 8.5, Y: float64(groundY + 1), Z: 8.5, Yaw: -90,
	}
	instance.entityMu.Lock()
	moved := instance.spiderClimbStep(w, spider)
	instance.entityMu.Unlock()
	if moved || spider.Y != float64(groundY+1) {
		t.Fatalf("水中蜘蛛攀爬: moved=%v Y=%v", moved, spider.Y)
	}

	zombie := &mob{
		ID: 2, Kind: mobZombie, Dim: world.DimensionOverworld,
		X: 8.5, Y: float64(groundY + 3), Z: 8.5, Yaw: -90,
	}
	instance.entityMu.Lock()
	moved = instance.spiderClimbStep(w, zombie)
	instance.entityMu.Unlock()
	if moved || zombie.Y != float64(groundY+3) {
		t.Fatalf("僵尸被蜘蛛攀爬逻辑移动: moved=%v Y=%v", moved, zombie.Y)
	}
}

// TestF38AIEndermanPlacesCarriedBlock 验证末影人可以把携带方块放到空气
// 格，且占用格/无支撑格被拒绝。
func TestF38AIEndermanPlacesCarriedBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := f38AIPad(t, instance, 8, 8, 4, 6)
	w := instance.testWorld()
	m := &mob{
		ID: 1, Kind: mobEnderman, Dim: world.DimensionOverworld,
		X: 8.5, Y: float64(groundY + 1), Z: 8.5, CarriedBlock: world.StoneBlock,
	}
	if !instance.endermanCanPlaceCarried(w, 7, groundY+1, 8, world.StoneBlock) {
		t.Fatal("空气格 + 石质支撑应允许放置")
	}
	if instance.endermanCanPlaceCarried(w, 7, groundY, 8, world.StoneBlock) {
		t.Fatal("地面方块所在格不应允许放置")
	}
	if instance.endermanCanPlaceCarried(w, 7, groundY+4, 8, world.StoneBlock) {
		t.Fatal("无支撑的空气格不应允许放置")
	}
	instance.entityMu.Lock()
	placed := instance.endermanPlaceCarriedAt(w, m, 7, groundY+1, 8)
	instance.entityMu.Unlock()
	if !placed || m.CarriedBlock != 0 {
		t.Fatalf("放置失败: placed=%v carried=%d", placed, m.CarriedBlock)
	}
	if got := w.BlockAtNoLoad(7, groundY+1, 8); got != world.StoneBlock {
		t.Fatalf("放置后方块 = %d, want stone %d", got, world.StoneBlock)
	}
	instance.entityMu.Lock()
	again := instance.endermanPlaceCarriedAt(w, m, 8, groundY+1, 8)
	instance.entityMu.Unlock()
	if again {
		t.Fatal("空手末影人不应继续放置")
	}
}

// TestF38AIEndermanLeaveRequiresGriefingAndRoll 验证放置的 mobGriefing 与
// 1/2000 概率门，以及成功放置后清空携带状态并返回待广播位置。
func TestF38AIEndermanLeaveRequiresGriefingAndRoll(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.rules.mobGriefing.Store(true)
	groundY := f38AIPad(t, instance, 8, 8, 4, 6)
	w := instance.testWorld()
	m := &mob{
		ID: 2, Kind: mobEnderman, Dim: world.DimensionOverworld,
		X: 8.5, Y: float64(groundY + 1), Z: 8.5, CarriedBlock: world.StoneBlock,
	}
	instance.rules.mobGriefing.Store(false)
	instance.entityMu.Lock()
	_, placed := instance.endermanLeaveBlockStep(w, m, 0)
	instance.entityMu.Unlock()
	if placed || m.CarriedBlock != world.StoneBlock {
		t.Fatal("mobGriefing=false 时不应放置")
	}
	instance.rules.mobGriefing.Store(true)

	instance.entityMu.Lock()
	_, placed = instance.endermanLeaveBlockStep(w, m, 1)
	instance.entityMu.Unlock()
	if placed || m.CarriedBlock != world.StoneBlock {
		t.Fatal("roll=1 时不应通过 1/2000 概率门")
	}

	instance.entityMu.Lock()
	place, placed := instance.endermanLeaveBlockStep(w, m, 0)
	instance.entityMu.Unlock()
	if !placed || m.CarriedBlock != 0 {
		t.Fatalf("roll=0 应放置: placed=%v carried=%d", placed, m.CarriedBlock)
	}
	if got := w.BlockAtNoLoad(place.x, place.y, place.z); got != world.StoneBlock {
		t.Fatalf("放置位置方块 = %d, want stone %d", got, world.StoneBlock)
	}
	instance.applyEndermanBlockPlace(place)
}

// TestF38AIZombieBreaksTurtleEgg 验证僵尸对海龟蛋累计 240 tick 后移除
// 蛋块，期间广播破坏进度，且不产生掉落。
func TestF38AIZombieBreaksTurtleEgg(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.rules.mobGriefing.Store(true)
	groundY := f38AIPad(t, instance, 8, 8, 4, 6)
	w := instance.testWorld()
	placeBlockAt(t, instance, 8, groundY+1, 8, "minecraft:turtle_egg")
	zombie := &mob{
		ID: 5, Kind: mobZombie, Dim: world.DimensionOverworld,
		X: 7.5, Y: float64(groundY + 1), Z: 8.5,
	}
	state := &zombieTurtleEggBreakState{}
	var broken *pendingZombieTurtleEggBreak
	for i := 0; i < zombieTurtleEggBreakTicks; i++ {
		instance.entityMu.Lock()
		packets, result := instance.zombieTurtleEggBreakStepLocked(w, zombie, state)
		instance.entityMu.Unlock()
		if i == 0 && len(packets) == 0 {
			t.Fatal("首次破坏没有广播进度")
		}
		if i < zombieTurtleEggBreakTicks-1 && result != nil {
			t.Fatalf("第 %d tick 提前破坏", i)
		}
		if i == zombieTurtleEggBreakTicks-1 {
			broken = result
		}
	}
	if broken == nil {
		t.Fatalf("%d tick 后没有破坏海龟蛋", zombieTurtleEggBreakTicks)
	}
	if state.Ticks != 0 || state.Progress != -1 {
		t.Fatalf("破坏完成后状态未复位: ticks=%d progress=%d", state.Ticks, state.Progress)
	}
	instance.applyZombieTurtleEggBreak(*broken)
	if got := w.BlockAtNoLoad(8, groundY+1, 8); got != world.AirBlock {
		t.Fatalf("海龟蛋未被移除: state=%d", got)
	}
}

// TestF38AIZombieTurtleEggBreakResetsWhenTargetLost 验证蛋被移除后破坏
// 进度清除并广播 -1 动画。
func TestF38AIZombieTurtleEggBreakResetsWhenTargetLost(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.rules.mobGriefing.Store(true)
	groundY := f38AIPad(t, instance, 8, 8, 4, 6)
	w := instance.testWorld()
	placeBlockAt(t, instance, 8, groundY+1, 8, "minecraft:turtle_egg")
	zombie := &mob{
		ID: 6, Kind: mobHusk, Dim: world.DimensionOverworld,
		X: 7.5, Y: float64(groundY + 1), Z: 8.5,
	}
	state := &zombieTurtleEggBreakState{}
	for i := 0; i < 10; i++ {
		instance.entityMu.Lock()
		instance.zombieTurtleEggBreakStepLocked(w, zombie, state)
		instance.entityMu.Unlock()
	}
	if state.Ticks != 10 {
		t.Fatalf("10 tick 后进度 = %d, want 10", state.Ticks)
	}
	w.SetBlock(8, groundY+1, 8, world.AirBlock)
	instance.entityMu.Lock()
	packets, broken := instance.zombieTurtleEggBreakStepLocked(w, zombie, state)
	instance.entityMu.Unlock()
	if broken != nil || state.Ticks != 0 || len(packets) != 1 {
		t.Fatalf("目标丢失未复位: broken=%v ticks=%d packets=%d",
			broken, state.Ticks, len(packets))
	}
}

// TestF38AIZombieTurtleEggBreakRequiresZombieAndReach 验证非僵尸家族与
// 超出 1.5 格的蛋都不会推进破坏；mobGriefing 关闭时同样不推进。
func TestF38AIZombieTurtleEggBreakRequiresZombieAndReach(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.rules.mobGriefing.Store(true)
	groundY := f38AIPad(t, instance, 8, 8, 6, 6)
	w := instance.testWorld()
	placeBlockAt(t, instance, 8, groundY+1, 8, "minecraft:turtle_egg")
	state := &zombieTurtleEggBreakState{}

	skeleton := &mob{
		ID: 7, Kind: mobSkeleton, Dim: world.DimensionOverworld,
		X: 7.5, Y: float64(groundY + 1), Z: 8.5,
	}
	instance.entityMu.Lock()
	instance.zombieTurtleEggBreakStepLocked(w, skeleton, state)
	instance.entityMu.Unlock()
	if state.Ticks != 0 {
		t.Fatalf("骷髅推进了海龟蛋破坏: %d", state.Ticks)
	}

	far := &mob{
		ID: 8, Kind: mobZombie, Dim: world.DimensionOverworld,
		X: 4.5, Y: float64(groundY + 1), Z: 8.5,
	}
	instance.entityMu.Lock()
	instance.zombieTurtleEggBreakStepLocked(w, far, state)
	instance.entityMu.Unlock()
	if state.Ticks != 0 {
		t.Fatalf("超距僵尸推进了海龟蛋破坏: %d", state.Ticks)
	}

	near := &mob{
		ID: 9, Kind: mobZombie, Dim: world.DimensionOverworld,
		X: 7.5, Y: float64(groundY + 1), Z: 8.5,
	}
	instance.rules.mobGriefing.Store(false)
	instance.entityMu.Lock()
	instance.zombieTurtleEggBreakStepLocked(w, near, state)
	instance.entityMu.Unlock()
	if state.Ticks != 0 {
		t.Fatalf("mobGriefing=false 时推进了破坏: %d", state.Ticks)
	}
	instance.rules.mobGriefing.Store(true)
	instance.entityMu.Lock()
	instance.zombieTurtleEggBreakStepLocked(w, near, state)
	instance.entityMu.Unlock()
	if state.Ticks != 1 {
		t.Fatalf("mobGriefing=true 后进度 = %d, want 1", state.Ticks)
	}
}

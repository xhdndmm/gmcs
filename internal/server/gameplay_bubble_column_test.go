//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 气泡柱物理（灵魂沙上推 / 岩浆块下拽）的回归测试：
//   - 生物与掉落物在灵魂沙柱内上升、岩浆柱内下沉，单 tick 位移有界；
//   - 柱体外的实体完全不受影响；
//   - 离开柱体后残余垂直速度按阻力衰减到零（推力终止）；
//   - 玩家在客户端静默时由 tickPlayerGravity 补算下沉/上升。

// bubbleColumnTestSetup 创建一个带加入玩家的测试服务器，并返回一个远离玩家
// 出生点（避免掉落物被拾取）的柱体坐标 (x, base, z)：base 是柱底方块所在层，
// 柱体从 base+1 开始。
func bubbleColumnTestSetup(t *testing.T) (*Server, *world.World, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BubbleColumn")
	t.Cleanup(func() { _ = conn.Close() })
	instance.itemsEnabled = true
	w := instance.testWorld()
	player := instance.playerSnapshot()[0]
	px, py, pz, _, _ := player.playerPosition()
	x := int(math.Floor(px)) + 3
	z := int(math.Floor(pz)) + 3
	return instance, w, x, int(math.Floor(py)), z
}

// buildBubbleColumn 在 (x, base, z) 放置柱底方块，并在上方堆叠 depth 格气泡柱；
// 柱体周围的 3×3×depth+6 区域清成空气，避免地形方块干扰位移断言。
func buildBubbleColumn(t *testing.T, w *world.World, x, base, z, depth int, baseName string) {
	t.Helper()
	baseState, ok := registry.BlockStateIDs[baseName]
	if !ok {
		t.Fatalf("missing block state %s", baseName)
	}
	bubble, ok := registry.BlockStateIDs[bubbleColumnBlockName]
	if !ok {
		t.Fatalf("missing block state %s", bubbleColumnBlockName)
	}
	w.SetBlock(x, base, z, baseState)
	for dy := 1; dy <= depth; dy++ {
		w.SetBlock(x, base+dy, z, bubble)
	}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := 1; dy <= depth+6; dy++ {
				if dx == 0 && dz == 0 && dy <= depth {
					continue
				}
				w.SetBlock(x+dx, base+dy, z+dz, world.AirBlock)
			}
		}
	}
}

// newBubbleTestMob 返回一只放在 (x, y, z) 的僵尸，用于推动断言。
func newBubbleTestMob(x, y, z float64) *mob {
	return &mob{
		ID: 1, Kind: mobZombie, Dim: world.DimensionOverworld,
		X: x, Y: y, Z: z, Health: 20,
	}
}

func TestBubbleColumnAtDirection(t *testing.T) {
	_, w, x, base, z := bubbleColumnTestSetup(t)
	buildBubbleColumn(t, w, x, base, z, 3, "minecraft:soul_sand")
	if inColumn, upward := bubbleColumnAt(w, float64(x)+0.5, float64(base+1), float64(z)+0.5); !inColumn || !upward {
		t.Fatalf("soul sand column: inColumn=%v upward=%v, want true/true", inColumn, upward)
	}
	// 柱体中上部也要能沿柱体找到柱底方向。
	if inColumn, upward := bubbleColumnAt(w, float64(x)+0.5, float64(base)+2.5, float64(z)+0.5); !inColumn || !upward {
		t.Fatalf("soul sand column upper part: inColumn=%v upward=%v, want true/true", inColumn, upward)
	}
	// 站在柱顶方块上方不算在柱内（脚部判定抬高 0.1）。
	if inColumn, _ := bubbleColumnAt(w, float64(x)+0.5, float64(base+4), float64(z)+0.5); inColumn {
		t.Fatal("standing on top of bubble column counted as inside the column")
	}
	// 岩浆块柱底：向下拽。
	buildBubbleColumn(t, w, x, base, z, 3, "minecraft:magma_block")
	if inColumn, upward := bubbleColumnAt(w, float64(x)+0.5, float64(base+2), float64(z)+0.5); !inColumn || upward {
		t.Fatalf("magma column: inColumn=%v upward=%v, want true/false", inColumn, upward)
	}
	// 柱体外的空气：不受影响。
	if inColumn, _ := bubbleColumnAt(w, float64(x)+0.5, float64(base+10), float64(z)+0.5); inColumn {
		t.Fatal("air counted as inside a bubble column")
	}
}

func TestBubbleColumnSoulSandRaisesMob(t *testing.T) {
	_, w, x, base, z := bubbleColumnTestSetup(t)
	buildBubbleColumn(t, w, x, base, z, 4, "minecraft:soul_sand")
	m := newBubbleTestMob(float64(x)+0.5, float64(base+1), float64(z)+0.5)
	startY := m.Y
	for tick := 0; tick < 10; tick++ {
		before := m.Y
		if !mobBubbleColumnStep(w, m) {
			t.Fatalf("tick %d: mob not pushed in soul sand column (y=%v)", tick, m.Y)
		}
		if rise := m.Y - before; rise > mobBubbleRiseMax+1e-9 {
			t.Fatalf("tick %d: rise %v exceeds cap %v", tick, rise, mobBubbleRiseMax)
		}
	}
	if m.Y <= startY {
		t.Fatalf("mob did not rise in soul sand column: start=%v now=%v", startY, m.Y)
	}
	if m.BubbleColumnVelY > mobBubbleRiseMax+1e-9 {
		t.Fatalf("mob vertical velocity %v exceeds cap %v", m.BubbleColumnVelY, mobBubbleRiseMax)
	}
}

func TestBubbleColumnMagmaLowersMob(t *testing.T) {
	_, w, x, base, z := bubbleColumnTestSetup(t)
	buildBubbleColumn(t, w, x, base, z, 4, "minecraft:magma_block")
	m := newBubbleTestMob(float64(x)+0.5, float64(base+4), float64(z)+0.5)
	startY := m.Y
	for tick := 0; tick < 10; tick++ {
		before := m.Y
		mobBubbleColumnStep(w, m)
		if sink := before - m.Y; sink > mobBubbleSinkMax+1e-9 {
			t.Fatalf("tick %d: sink %v exceeds cap %v", tick, sink, mobBubbleSinkMax)
		}
	}
	if m.Y >= startY {
		t.Fatalf("mob did not sink in magma column: start=%v now=%v", startY, m.Y)
	}
	// 柱底岩浆块是实心方块：继续下拽会被碰撞裁剪停住，不会穿模。
	if m.Y < float64(base+1)-1e-9 {
		t.Fatalf("mob sank through magma block: y=%v base=%v", m.Y, base)
	}
	if m.BubbleColumnVelY < -mobBubbleSinkMax-1e-9 {
		t.Fatalf("mob vertical velocity %v below cap %v", m.BubbleColumnVelY, -mobBubbleSinkMax)
	}
}

func TestBubbleColumnOutsideColumnUnchanged(t *testing.T) {
	_, w, x, base, z := bubbleColumnTestSetup(t)
	buildBubbleColumn(t, w, x, base, z, 4, "minecraft:soul_sand")
	m := newBubbleTestMob(float64(x)+0.5, float64(base+12), float64(z)+0.5)
	startY := m.Y
	for tick := 0; tick < 5; tick++ {
		if mobBubbleColumnStep(w, m) {
			t.Fatalf("tick %d: mob outside the column was pushed (y=%v)", tick, m.Y)
		}
	}
	if m.Y != startY {
		t.Fatalf("mob outside the column moved: start=%v now=%v", startY, m.Y)
	}
	if m.BubbleColumnVelY != 0 {
		t.Fatalf("mob outside the column keeps velocity %v", m.BubbleColumnVelY)
	}
}

func TestBubbleColumnPushTerminates(t *testing.T) {
	_, w, x, base, z := bubbleColumnTestSetup(t)
	buildBubbleColumn(t, w, x, base, z, 4, "minecraft:soul_sand")
	// 先在柱体内把速度加到上限，再移到柱顶上方，验证残余速度按阻力衰减。
	m := newBubbleTestMob(float64(x)+0.5, float64(base+1), float64(z)+0.5)
	for tick := 0; tick < 12; tick++ {
		mobBubbleColumnStep(w, m)
	}
	if m.BubbleColumnVelY <= 0 {
		t.Fatalf("mob did not gain upward velocity in the column: %v", m.BubbleColumnVelY)
	}
	m.Y = float64(base+5) + 0.5
	moved := 0.0
	for tick := 0; tick < 100; tick++ {
		before := m.Y
		if !mobBubbleColumnStep(w, m) {
			break
		}
		moved += m.Y - before
		if m.Y-before > mobBubbleRiseMax+1e-9 {
			t.Fatalf("tick %d: coasting step %v exceeds cap %v", tick, m.Y-before, mobBubbleRiseMax)
		}
	}
	if m.BubbleColumnVelY != 0 {
		t.Fatalf("residual velocity did not decay to zero: %v", m.BubbleColumnVelY)
	}
	if moved > 3 {
		t.Fatalf("coasting distance %v is not bounded after leaving the column", moved)
	}
}

func TestBubbleColumnSoulSandRaisesItem(t *testing.T) {
	instance, w, x, base, z := bubbleColumnTestSetup(t)
	buildBubbleColumn(t, w, x, base, z, 4, "minecraft:soul_sand")
	drop := &itemEntity{
		ID: instance.entityIDs.Add(1), UUID: newEntityUUID(), Stack: item.Empty(),
		Dim: world.DimensionOverworld,
		X:   float64(x) + 0.5, Y: float64(base + 1), Z: float64(z) + 0.5,
		PickupDelayTicks: itemDespawnTicks,
	}
	instance.entityMu.Lock()
	if instance.items == nil {
		instance.items = make(map[int32]*itemEntity)
	}
	instance.items[drop.ID] = drop
	instance.entityMu.Unlock()
	startY := drop.Y
	for tick := 0; tick < 20; tick++ {
		instance.tickItems(instance.playerSnapshot())
	}
	if drop.Y <= startY {
		t.Fatalf("item did not rise in soul sand column: start=%v now=%v", startY, drop.Y)
	}
	if drop.VelY > itemBubbleRiseMax+1e-9 {
		t.Fatalf("item upward velocity %v exceeds cap %v", drop.VelY, itemBubbleRiseMax)
	}
}

func TestBubbleColumnMagmaLowersItem(t *testing.T) {
	instance, w, x, base, z := bubbleColumnTestSetup(t)
	buildBubbleColumn(t, w, x, base, z, 4, "minecraft:magma_block")
	drop := &itemEntity{
		ID: instance.entityIDs.Add(1), UUID: newEntityUUID(), Stack: item.Empty(),
		Dim: world.DimensionOverworld,
		X:   float64(x) + 0.5, Y: float64(base + 4), Z: float64(z) + 0.5,
		PickupDelayTicks: itemDespawnTicks,
	}
	instance.entityMu.Lock()
	if instance.items == nil {
		instance.items = make(map[int32]*itemEntity)
	}
	instance.items[drop.ID] = drop
	instance.entityMu.Unlock()
	startY := drop.Y
	for tick := 0; tick < 20; tick++ {
		instance.tickItems(instance.playerSnapshot())
	}
	if drop.Y >= startY {
		t.Fatalf("item did not sink in magma column: start=%v now=%v", startY, drop.Y)
	}
	if drop.Y < float64(base+1)-1e-9 {
		t.Fatalf("item sank through the magma block: y=%v base=%v", drop.Y, base)
	}
}

// handOverPlayerPhysics 让服务端物理接管玩家：清空“最近位置包”时间戳（否则
// tickPlayerGravity 会因客户端仍在上报而跳过补算），并置为腾空状态。
func handOverPlayerPhysics(player *session) {
	player.physicsMu.Lock()
	player.lastPhysicsMove = time.Time{}
	player.verticalVelocity = 0
	player.physicsMu.Unlock()
	player.airborne.Store(true)
}

func TestBubbleColumnPlayerServerFallback(t *testing.T) {
	t.Run("magma", func(t *testing.T) {
		instance, w, x, base, z := bubbleColumnTestSetup(t)
		buildBubbleColumn(t, w, x, base, z, 5, "minecraft:magma_block")
		player := instance.playerSnapshot()[0]
		startY := float64(base + 5)
		player.setPlayerPosition(float64(x)+0.5, startY, float64(z)+0.5, 0, 0)
		handOverPlayerPhysics(player)
		instance.tickPlayerGravity(instance.playerSnapshot())
		_, y, _, _, _ := player.playerPosition()
		if y >= startY {
			t.Fatalf("player did not sink in magma column: start=%v now=%v", startY, y)
		}
		if sink := startY - y; sink > playerBubbleSinkMax+1e-9 {
			t.Fatalf("player sink %v exceeds cap %v", sink, playerBubbleSinkMax)
		}
	})
	t.Run("soulsand", func(t *testing.T) {
		instance, w, x, base, z := bubbleColumnTestSetup(t)
		buildBubbleColumn(t, w, x, base, z, 5, "minecraft:soul_sand")
		player := instance.playerSnapshot()[0]
		startY := float64(base + 2)
		player.setPlayerPosition(float64(x)+0.5, startY, float64(z)+0.5, 0, 0)
		handOverPlayerPhysics(player)
		instance.tickPlayerGravity(instance.playerSnapshot())
		_, y, _, _, _ := player.playerPosition()
		if y <= startY {
			t.Fatalf("player did not rise in soul sand column: start=%v now=%v", startY, y)
		}
		if rise := y - startY; rise > playerBubbleRiseMax+1e-9 {
			t.Fatalf("player rise %v exceeds cap %v", rise, playerBubbleRiseMax)
		}
	})
}

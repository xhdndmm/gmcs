//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f21LeashFixture 是一次栅栏绳结测试的服务器、玩家、栅栏坐标与已拴生物。
type f21LeashFixture struct {
	server  *Server
	player  *session
	world   *world.World
	x, y, z int
	mobs    []*mob
	slot    int
}

// f21LeashSetup 在出生点旁放置栅栏，给玩家拴绳，并按 count 创建已拴到
// 玩家身上的牛（模拟玩家已经用拴绳牵着的状态）。
func f21LeashSetup(t *testing.T, name string, count int) f21LeashFixture {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	w := instance.testWorld()
	sx, sy, sz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(sx)+2, int(sy), int(sz)
	fence, ok := registry.BlockStateIDs["minecraft:oak_fence"]
	if !ok {
		t.Fatal("缺少 minecraft:oak_fence")
	}
	// 清出 7×3×7 空间，避免天然地形把生物挤出绑定范围或挡住玩家视线。
	for dx := -3; dx <= 4; dx++ {
		for dy := 0; dy <= 2; dy++ {
			for dz := -3; dz <= 3; dz++ {
				if !w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock) {
					t.Fatalf("清空绳结测试空间失败 (%d, %d, %d)", x+dx, y+dy, z+dz)
				}
			}
		}
	}
	if !w.SetBlock(x, y, z, fence) {
		t.Fatal("放置栅栏失败")
	}
	player.setPlayerPosition(float64(sx)+0.5, float64(sy), float64(sz)+0.5, 0, 0)
	slot := player.selectedHotbarSlot()
	lead, err := item.FromName("minecraft:lead", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, lead)

	fixture := f21LeashFixture{server: instance, player: player, world: w, x: x, y: y, z: z, slot: slot}
	for i := 0; i < count; i++ {
		m := instance.addMob(world.DimensionOverworld, mobCow,
			float64(x)+1.5+float64(i), float64(y), float64(z)+0.5)
		if m == nil {
			t.Fatalf("生成第 %d 只测试牛失败", i)
		}
		fixture.mobs = append(fixture.mobs, m)
	}
	instance.entityMu.Lock()
	for _, m := range fixture.mobs {
		m.LeashHolder = player.uuid
		m.LeashHolderID = player.entityID
	}
	instance.entityMu.Unlock()
	return fixture
}

// f21LeashUseFence 模拟玩家用主手拴绳右键栅栏。
func f21LeashUseFence(fixture f21LeashFixture) {
	fixture.server.handleUseItemOn(fixture.player, protocol.UseItemOn{
		Hand: 0, X: fixture.x, Y: fixture.y, Z: fixture.z, Direction: 1,
	})
}

// f21LeashKnotAt 返回栅栏位置的绳结（没有则为 nil），读取时持绳结表锁。
func f21LeashKnotAt(instance *Server, dim world.Dimension, x, y, z int) *leashKnot {
	table := leashKnotTableIfExists(instance)
	if table == nil {
		return nil
	}
	table.mu.Lock()
	defer table.mu.Unlock()
	return table.knots[containerKey{dim: dim, x: x, y: y, z: z}]
}

// f21LeashMobHolder 读取生物当前牵引持有者。
func f21LeashMobHolder(instance *Server, m *mob) ([16]byte, int32) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.LeashHolder, m.LeashHolderID
}

// f21LeashLeadItems 统计世界中掉落的拴绳数量。
func f21LeashLeadItems(instance *Server) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	count := 0
	for _, entity := range instance.items {
		if name, ok := registry.ItemName(entity.Stack.ItemID); ok && name == "minecraft:lead" {
			count++
		}
	}
	return count
}

// TestF21LeashFenceKnotAttachesMobs 验证拴绳右键栅栏生成 minecraft:leash_knot
// 绳结，并把 7 格内已拴到玩家身上的多只生物改系到绳结（原版
// LeashFenceKnotEntity / LeadItem.bindPlayerMobs 的基础路径）。
func TestF21LeashFenceKnotAttachesMobs(t *testing.T) {
	fixture := f21LeashSetup(t, "F21LeashAttach", 2)
	f21LeashUseFence(fixture)

	knot := f21LeashKnotAt(fixture.server, world.DimensionOverworld, fixture.x, fixture.y, fixture.z)
	if knot == nil {
		t.Fatal("右键栅栏没有生成绳结")
	}
	if knot.Dim != world.DimensionOverworld || knot.Pos != [3]int{fixture.x, fixture.y, fixture.z} {
		t.Fatalf("绳结状态 = dim %v pos %v, want overworld %v", knot.Dim, knot.Pos, [3]int{fixture.x, fixture.y, fixture.z})
	}
	table := leashKnotTableIfExists(fixture.server)
	table.mu.Lock()
	leashed := len(knot.Leashed)
	table.mu.Unlock()
	if leashed != len(fixture.mobs) {
		t.Fatalf("绳结上的生物数 = %d, want %d", leashed, len(fixture.mobs))
	}
	for _, m := range fixture.mobs {
		holder, holderID := f21LeashMobHolder(fixture.server, m)
		if holder != knot.UUID || holderID != knot.ID {
			t.Fatalf("生物持有者 = (%x, %d), want 绳结 (%x, %d)", holder, holderID, knot.UUID, knot.ID)
		}
	}
	// 下一 Tick 后绳结仍存在，链接不被错误清理。
	fixture.server.tick()
	if got := f21LeashKnotAt(fixture.server, world.DimensionOverworld, fixture.x, fixture.y, fixture.z); got != knot {
		t.Fatal("有效栅栏绳结在 Tick 后被移除")
	}
}

// TestF21LeashKnotRemovedWhenFenceBroken 验证破坏栅栏后绳结清理、生物解除
// 牵引并返还每条拴绳。
func TestF21LeashKnotRemovedWhenFenceBroken(t *testing.T) {
	fixture := f21LeashSetup(t, "F21LeashBreak", 1)
	f21LeashUseFence(fixture)
	fixture.server.tick()
	if knot := f21LeashKnotAt(fixture.server, world.DimensionOverworld, fixture.x, fixture.y, fixture.z); knot == nil {
		t.Fatal("破坏前绳结不存在")
	}
	m := fixture.mobs[0]
	if !fixture.world.SetBlock(fixture.x, fixture.y, fixture.z, world.AirBlock) {
		t.Fatal("破坏栅栏失败")
	}
	fixture.server.broadcastBlockUpdate(world.DimensionOverworld, fixture.x, fixture.y, fixture.z, int32(world.AirBlock))
	fixture.server.tick()

	if knot := f21LeashKnotAt(fixture.server, world.DimensionOverworld, fixture.x, fixture.y, fixture.z); knot != nil {
		t.Fatal("栅栏被破坏后绳结仍存在")
	}
	if holder, holderID := f21LeashMobHolder(fixture.server, m); holder != ([16]byte{}) || holderID != 0 {
		t.Fatalf("栅栏破坏后生物持有者 = (%x, %d), want 空", holder, holderID)
	}
	if got := f21LeashLeadItems(fixture.server); got < 1 {
		t.Fatalf("栅栏破坏后掉落拴绳数 = %d, want >= 1", got)
	}
}

// TestF21LeashKnotRemovedWhenMobsDetach 验证解绳（生物不再以绳结为持有者）
// 后，空绳结在下一 Tick 自毁。
func TestF21LeashKnotRemovedWhenMobsDetach(t *testing.T) {
	fixture := f21LeashSetup(t, "F21LeashDetach", 1)
	f21LeashUseFence(fixture)
	fixture.server.tick()
	if knot := f21LeashKnotAt(fixture.server, world.DimensionOverworld, fixture.x, fixture.y, fixture.z); knot == nil {
		t.Fatal("解绳前绳结不存在")
	}
	fixture.server.entityMu.Lock()
	fixture.mobs[0].LeashHolder = [16]byte{}
	fixture.mobs[0].LeashHolderID = 0
	fixture.server.entityMu.Unlock()
	fixture.server.tick()
	if knot := f21LeashKnotAt(fixture.server, world.DimensionOverworld, fixture.x, fixture.y, fixture.z); knot != nil {
		t.Fatal("所有生物解绳后空绳结仍存在")
	}
}

// TestF21LeashFenceWithoutLeashedMobCreatesNoKnot 验证没有已拴生物时右键
// 栅栏只消费交互，不生成空绳结（原版 bindPlayerMobs 的循环没有命中）。
func TestF21LeashFenceWithoutLeashedMobCreatesNoKnot(t *testing.T) {
	fixture := f21LeashSetup(t, "F21LeashEmpty", 0)
	f21LeashUseFence(fixture)
	if knot := f21LeashKnotAt(fixture.server, world.DimensionOverworld, fixture.x, fixture.y, fixture.z); knot != nil {
		t.Fatal("没有已拴生物时不应生成绳结")
	}
}

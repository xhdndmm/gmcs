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

// snifferTestFeetY 是测试地形上的脚底高度：testGenerator 在 y=64 生成
// 草方块，生物站在其顶面。草方块属于 minecraft:sniffer_diggable_block 标签。
const snifferTestFeetY = 65

// snifferTestTicks 是一次“嗅探 → 挖掘”循环的 tick 上限（含余量）。
const snifferTestTicks = snifferSniffTicks + snifferDigTicks + 40

// newSnifferTestServer 创建没有玩家的测试服务端。没有玩家时 tickMobs 不做
// 反弃用与索敌，嗅探兽的挖掘循环完全由 tick 推进，便于确定性断言。
func newSnifferTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(func() { instance.closeWorlds() })
	return instance
}

// addSnifferForTest 在测试地形（8.5, snifferTestFeetY, 8.5）放一只嗅探兽。
func addSnifferForTest(t *testing.T, instance *Server) *mob {
	t.Helper()
	m := instance.addMob(world.DimensionOverworld, mobSniffer, 8.5, snifferTestFeetY, 8.5)
	if m == nil {
		t.Fatal("addMob(mobSniffer) 失败")
	}
	return m
}

// snifferSeedDropCount 返回世界中 torchflower_seeds 与 pitcher_pod 掉落物
// 的总数量（嗅探兽挖掘只会产出这两种物品）。
func snifferSeedDropCount(instance *Server) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var total int32
	for _, entity := range instance.items {
		name, ok := registry.ItemName(entity.Stack.ItemID)
		if !ok {
			continue
		}
		if name == "minecraft:torchflower_seeds" || name == "minecraft:pitcher_pod" {
			total += entity.Stack.Count
		}
	}
	return total
}

// snifferStateOf 在 entityMu 下读取嗅探兽当前状态。
func snifferStateOf(instance *Server, m *mob) snifferState {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.snifferState().State
}

// tickSnifferUntilDig 推进 tick 直到出现第一份挖掘掉落，返回掉落发生的
// tick 序号（1 起算）；没有掉落时返回 0。
func tickSnifferUntilDig(instance *Server) int {
	for tick := 1; tick <= snifferTestTicks; tick++ {
		instance.tickMobs(nil)
		if snifferSeedDropCount(instance) > 0 {
			return tick
		}
	}
	return 0
}

// TestSnifferDigsSeedsOrPod 验证嗅探兽在可挖掘方块上完成“嗅探 → 挖掘”后
// 掉落一份原版挖掘战利品（torchflower_seeds 或 pitcher_pod），随后进入
// 挖掘冷却并回到空闲状态。
func TestSnifferDigsSeedsOrPod(t *testing.T) {
	instance := newSnifferTestServer(t)
	m := addSnifferForTest(t, instance)

	droppedAt := tickSnifferUntilDig(instance)
	if droppedAt == 0 {
		t.Fatalf("%d tick 内没有挖出种子", snifferTestTicks)
	}
	if total := snifferSeedDropCount(instance); total != 1 {
		t.Fatalf("挖掘掉落数量 = %d, want 1", total)
	}
	// 掉落必须发生在挖掘动画之后（嗅探动画 + 挖掘动画）。
	if droppedAt <= snifferDigTicks {
		t.Fatalf("第 %d tick 就掉落，早于挖掘动画 %d tick", droppedAt, snifferDigTicks)
	}
	instance.entityMu.Lock()
	state, cooldown := m.snifferState().State, m.snifferState().Cooldown
	instance.entityMu.Unlock()
	if state != snifferIdling {
		t.Fatalf("挖掘结束后状态 = %d, want snifferIdling", state)
	}
	if cooldown != snifferDigCooldownTicks {
		t.Fatalf("挖掘后冷却 = %d, want %d", cooldown, snifferDigCooldownTicks)
	}
}

// TestSnifferDigCooldownBlocksFurtherDigs 验证挖掘冷却：第一次挖掘后冷却
// 按 tick 递减，期间不再产出第二份掉落。
func TestSnifferDigCooldownBlocksFurtherDigs(t *testing.T) {
	instance := newSnifferTestServer(t)
	m := addSnifferForTest(t, instance)

	if droppedAt := tickSnifferUntilDig(instance); droppedAt == 0 {
		t.Fatalf("%d tick 内没有挖出种子", snifferTestTicks)
	}
	const cooldownTicks = 600
	for tick := 0; tick < cooldownTicks; tick++ {
		instance.tickMobs(nil)
		if total := snifferSeedDropCount(instance); total != 1 {
			t.Fatalf("冷却期间掉落数量 = %d, want 1", total)
		}
	}
	instance.entityMu.Lock()
	state, cooldown := m.snifferState().State, m.snifferState().Cooldown
	instance.entityMu.Unlock()
	if state != snifferIdling {
		t.Fatalf("冷却期间状态 = %d, want snifferIdling", state)
	}
	if want := snifferDigCooldownTicks - cooldownTicks; cooldown != want {
		t.Fatalf("冷却 = %d, want %d", cooldown, want)
	}
}

// TestSnifferRequiresDiggableBlock 验证挖掘的方块条件：脚下是石头（不属于
// sniffer_diggable_block 标签）时不进入嗅探；换回草方块后立即开始嗅探，
// 证明判定读取的是脚下方块。
func TestSnifferRequiresDiggableBlock(t *testing.T) {
	instance := newSnifferTestServer(t)
	m := addSnifferForTest(t, instance)
	w := instance.testWorld()
	bx, bz := 8, 8
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if !w.SetBlock(bx+dx, snifferTestFeetY-1, bz+dz, world.StoneBlock) {
				t.Fatalf("无法在 (%d,%d) 设置石头", bx+dx, bz+dz)
			}
		}
	}
	for tick := 0; tick < 5; tick++ {
		instance.tickMobs(nil)
	}
	if state := snifferStateOf(instance, m); state != snifferIdling {
		t.Fatalf("石质地面上的状态 = %d, want snifferIdling", state)
	}
	if total := snifferSeedDropCount(instance); total != 0 {
		t.Fatalf("石质地面上挖出了 %d 个掉落, want 0", total)
	}
	if !w.SetBlock(bx, snifferTestFeetY-1, bz, world.GrassBlock) {
		t.Fatal("无法恢复草方块")
	}
	instance.tickMobs(nil)
	if state := snifferStateOf(instance, m); state != snifferSniffing {
		t.Fatalf("草方块上的状态 = %d, want snifferSniffing", state)
	}
}

// TestNonSnifferMobDoesNotDig 验证反向对照：同样站在草方块上的牛不会
// 触发挖掘掉落，也不会被写入嗅探兽状态。
func TestNonSnifferMobDoesNotDig(t *testing.T) {
	instance := newSnifferTestServer(t)
	cow := instance.addMob(world.DimensionOverworld, mobCow, 8.5, snifferTestFeetY, 8.5)
	if cow == nil {
		t.Fatal("addMob(mobCow) 失败")
	}
	for tick := 0; tick < snifferTestTicks; tick++ {
		instance.tickMobs(nil)
	}
	if total := snifferSeedDropCount(instance); total != 0 {
		t.Fatalf("牛产出了 %d 个挖掘掉落, want 0", total)
	}
	instance.entityMu.Lock()
	state, cooldown := cow.snifferState().State, cow.snifferState().Cooldown
	instance.entityMu.Unlock()
	if state != snifferIdling || cooldown != 0 {
		t.Fatalf("牛的状态 = (%d,%d), want (snifferIdling,0)", state, cooldown)
	}
}

// TestSnifferDigLootItemsRegistered 验证挖掘战利品在物品注册表中存在，
// 且战利品抽样只会返回权重 1:1 的 torchflower_seeds / pitcher_pod。
func TestSnifferDigLootItemsRegistered(t *testing.T) {
	for _, name := range []string{"minecraft:torchflower_seeds", "minecraft:pitcher_pod"} {
		if _, err := item.FromName(name, 1); err != nil {
			t.Fatalf("物品 %s 缺少注册表条目：%v", name, err)
		}
	}
	instance := newSnifferTestServer(t)
	seen := make(map[string]bool, 2)
	for draw := 0; draw < 64; draw++ {
		name := instance.snifferDigLootItem()
		if name != "minecraft:torchflower_seeds" && name != "minecraft:pitcher_pod" {
			t.Fatalf("战利品条目 = %s，只允许 torchflower_seeds/pitcher_pod", name)
		}
		seen[name] = true
	}
	if len(seen) != 2 {
		t.Fatalf("64 次抽样只出现 %v，权重 1:1 的两条条目都应当出现", seen)
	}
}

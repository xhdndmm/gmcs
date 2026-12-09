//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 磁石指南针（minecraft:lodestone_tracker）。
//
// 对照 1.21.11 反编译的 CompassItem.useOn 与 LodestoneTracker.tick：
//   - 对磁石使用指南针时播放 item.lodestone_compass.lock，并写入
//     LodestoneTracker(target=Optional.of(GlobalPos.of(dimension, pos)), tracked=true)；
//   - tracked 为 true 且目标存在时，目标维度与物品所在维度一致、但目标位置不再是
//     磁石 → 组件变成 LodestoneTracker(Optional.empty(), true)（指南针随机旋转）；
//   - 目标维度与物品所在维度不同时保留目标（客户端按维度不一致显示为随机旋转）。
//
// 客户端指针渲染未验证：这里只断言服务器写入/清空的组件负载与物品状态。

// lodestoneState 返回磁石方块的默认状态 ID。
func lodestoneState(t *testing.T) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[lodestoneBlockName]
	if !ok {
		t.Fatalf("缺少 %s 的默认状态", lodestoneBlockName)
	}
	return state
}

// lodestoneTrackerPayload 按原版 StreamCodec 构造期望负载：
// optional present 布尔 + 维度 Identifier + 打包 BlockPos long + tracked 布尔。
func lodestoneTrackerPayload(dimension string, x, y, z int, tracked bool) []byte {
	payload := []byte{1}
	payload = protocol.AppendString(payload, dimension)
	payload = protocol.AppendInt64(payload, protocol.PackPosition(x, y, z))
	if tracked {
		return append(payload, 1)
	}
	return append(payload, 0)
}

// lockedCompass 返回带磁石目标的指南针堆栈。
func lockedCompass(t *testing.T, dimension string, x, y, z int) item.Stack {
	t.Helper()
	stack, err := item.FromName(lodestoneCompassItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	return stack.WithLodestoneTracker(item.LodestoneTracker{
		Target:    item.LodestoneTarget{Dimension: dimension, X: int32(x), Y: int32(y), Z: int32(z)},
		HasTarget: true,
		Tracked:   true,
	})
}

// requireLodestoneTarget 断言堆栈携带指向指定坐标的磁石目标：原始负载与协议层
// 解析结果都必须与 CompassItem.addLodestoneTags 写出的形状一致。
func requireLodestoneTarget(t *testing.T, stack item.Stack, dimension string, x, y, z int) {
	t.Helper()
	payload, present := stack.Component(item.ComponentLodestoneTracker)
	if !present {
		t.Fatal("指南针缺少 minecraft:lodestone_tracker 组件")
	}
	if want := lodestoneTrackerPayload(dimension, x, y, z, true); !bytes.Equal(payload, want) {
		t.Fatalf("lodestone_tracker 负载 = %x, want %x", payload, want)
	}
	// 协议层必须按同一份规则跳过该组件（否则带目标的指南针无法通过槽位解析）。
	end, err := protocol.DecodeComponentPayload(payload, 0, item.ComponentLodestoneTracker)
	if err != nil || end != len(payload) {
		t.Fatalf("协议层解析 lodestone_tracker 失败：end=%d err=%v", end, err)
	}
	tracker, ok := stack.LodestoneTracker()
	if !ok || !tracker.HasTarget {
		t.Fatalf("解析磁石目标失败：%+v ok=%v", tracker, ok)
	}
	target := tracker.Target
	if target.Dimension != dimension || target.X != int32(x) || target.Y != int32(y) || target.Z != int32(z) || !tracker.Tracked {
		t.Fatalf("磁石目标 = %+v tracked=%v, want %s (%d,%d,%d)",
			target, tracker.Tracked, dimension, x, y, z)
	}
}

// lodestoneTestServer 启动服务端并返回一个不接入网络的会话（可直接调用方块交互）。
func lodestoneTestServer(t *testing.T) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { instance.closeWorlds() })
	return instance, &session{server: instance, name: "Tracker", writer: io.Discard}
}

// TestLodestoneCompassLocksTarget 覆盖网络链路：生存模式手持指南针右键磁石后，
// 手中指南针写入目标维度与方块坐标（数量为 1 时原地改写，不消耗物品）。
func TestLodestoneCompassLocksTarget(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:compass*1"}
	instance, conn := joinServer(t, cfg, "Tracker")
	player := findSession(t, instance, "Tracker")

	x, y, z := findDigTarget(t, instance)
	if state := instance.testWorld().BlockAt(x, y, z); state == lodestoneState(t) {
		t.Fatal("测试位置的方块已经是磁石")
	}
	if !instance.testWorld().SetBlock(x, y, z, lodestoneState(t)) {
		t.Fatal("放置磁石失败")
	}
	sendUseItemOn(t, conn, x, y, z, 1)
	// /list 往返作为处理屏障：Use Item On 在读循环中已处理完毕。
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	held := player.inventory.Get(player.selectedHotbarSlot())
	requireLodestoneTarget(t, held, world.DimensionOverworld.Name(), x, y, z)
	if held.Count != 1 {
		t.Fatalf("锁定后数量 = %d, want 1（单个指南针原地改写，不消耗）", held.Count)
	}
}

// TestLodestoneTrackerClearedWhenLodestoneBroken 覆盖破坏失效：目标磁石被破坏后
// 组件变成 Optional.empty（tracked 保持 true）；指向其他维度的目标不受影响。
func TestLodestoneTrackerClearedWhenLodestoneBroken(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	cfg.StartingItems = nil
	instance, conn := joinServer(t, cfg, "Breaker")
	player := findSession(t, instance, "Breaker")

	x, y, z := findDigTarget(t, instance)
	if !instance.testWorld().SetBlock(x, y, z, lodestoneState(t)) {
		t.Fatal("放置磁石失败")
	}
	// 快捷栏 0：指向将被破坏的磁石；快捷栏 1：同坐标但另一个维度的目标。
	player.inventory.Set(item.SlotHotbarStart, lockedCompass(t, world.DimensionOverworld.Name(), x, y, z))
	player.inventory.Set(item.SlotHotbarStart+1, lockedCompass(t, world.DimensionNether.Name(), x, y, z))

	sendPlayerAction(t, conn, 0, x, y, z, 1) // 创造模式 START_DESTROY_BLOCK 立即破坏
	waitFor(t, func() bool {
		return instance.testWorld().BlockAt(x, y, z) == world.AirBlock
	}, "磁石未被破坏")
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	cleared := player.inventory.Get(item.SlotHotbarStart)
	payload, present := cleared.Component(item.ComponentLodestoneTracker)
	if !present {
		t.Fatal("破坏磁石后应保留 minecraft:lodestone_tracker 组件（只清空目标）")
	}
	if want := []byte{0, 1}; !bytes.Equal(payload, want) {
		t.Fatalf("清空后的 lodestone_tracker 负载 = %x, want %x", payload, want)
	}
	tracker, ok := cleared.LodestoneTracker()
	if !ok || tracker.HasTarget || !tracker.Tracked {
		t.Fatalf("清空后的目标 = %+v ok=%v, want 无目标且 tracked=true", tracker, ok)
	}
	if end, err := protocol.DecodeComponentPayload(payload, 0, item.ComponentLodestoneTracker); err != nil || end != len(payload) {
		t.Fatalf("协议层解析清空后的组件失败：end=%d err=%v", end, err)
	}
	// 跨维度的目标保留（原版 LodestoneTracker.tick 先比较维度）。
	requireLodestoneTarget(t, player.inventory.Get(item.SlotHotbarStart+1), world.DimensionNether.Name(), x, y, z)
}

// TestLodestoneCompassIgnoresOtherTargets 覆盖对照：目标不是磁石时指南针不写入
// 组件；磁石对非指南针物品也不写入组件；未锁定过的指南针没有目标。
func TestLodestoneCompassIgnoresOtherTargets(t *testing.T) {
	instance, player := lodestoneTestServer(t)
	w := instance.testWorld()
	x, y, z := findDigTarget(t, instance)
	notLodestone := w.BlockAt(x, y, z)
	if notLodestone == lodestoneState(t) {
		t.Fatal("测试位置的方块是磁石")
	}

	compass, err := item.FromName(lodestoneCompassItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, compass)
	if instance.tryUseLodestoneCompass(player, world.DimensionOverworld, x, y, z, notLodestone) {
		t.Fatal("非磁石方块不应处理手持指南针")
	}
	held := player.inventory.Get(slot)
	if _, present := held.Component(item.ComponentLodestoneTracker); present {
		t.Fatal("非磁石方块不应写入 lodestone_tracker")
	}
	tracker, _ := held.LodestoneTracker()
	if tracker.HasTarget || tracker.Tracked {
		t.Fatalf("未锁定的指南针应没有目标：%+v", tracker)
	}

	paper, err := item.FromName("minecraft:paper", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, paper)
	if instance.tryUseLodestoneCompass(player, world.DimensionOverworld, x, y, z, lodestoneState(t)) {
		t.Fatal("非指南针物品不应被磁石处理")
	}
	if _, present := player.inventory.Get(slot).Component(item.ComponentLodestoneTracker); present {
		t.Fatal("非指南针物品不应被写入 lodestone_tracker")
	}
}

// TestLodestoneTrackerComponentEncoding 验证组件负载与原版 StreamCodec 一致
// （含负坐标与 Optional.empty），并覆盖损坏负载的拒绝。
func TestLodestoneTrackerComponentEncoding(t *testing.T) {
	stack, err := item.FromName(lodestoneCompassItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	nether := world.DimensionNether.Name()
	locked := stack.WithLodestoneTracker(item.LodestoneTracker{
		Target:    item.LodestoneTarget{Dimension: nether, X: -100, Y: 64, Z: 1000},
		HasTarget: true,
		Tracked:   true,
	})
	requireLodestoneTarget(t, locked, nether, -100, 64, 1000)

	// 空目标：present=false + tracked=true（LodestoneTracker.tick 清空后的形状）。
	cleared := locked.WithLodestoneTracker(item.LodestoneTracker{Tracked: true})
	payload, present := cleared.Component(item.ComponentLodestoneTracker)
	if !present {
		t.Fatal("清空目标后应保留组件")
	}
	if want := []byte{0, 1}; !bytes.Equal(payload, want) {
		t.Fatalf("空目标负载 = %x, want %x", payload, want)
	}
	if tracker, ok := cleared.LodestoneTracker(); !ok || tracker.HasTarget || !tracker.Tracked {
		t.Fatalf("空目标解析结果 = %+v ok=%v", tracker, ok)
	}

	// 损坏负载（present=true 但维度字符串被截断）：不能当成空目标。
	broken := stack.WithComponent(item.ComponentLodestoneTracker, []byte{1, 0x05, 'a'})
	if _, ok := broken.LodestoneTracker(); ok {
		t.Fatal("截断的 lodestone_tracker 应按解析失败处理")
	}
	if _, err := protocol.DecodeComponentPayload([]byte{1, 0x05, 'a'}, 0, item.ComponentLodestoneTracker); err == nil {
		t.Fatal("协议层应拒绝截断的 lodestone_tracker")
	}
}

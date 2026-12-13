//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// 收纳袋（minecraft:bundle）右键交互测试。
//
// 覆盖：副手物品存入 bundle_contents 组件、取出最后存入的一件（列表首项）、
// 容量（64 个石头装满 / 第 65 件被拒 / 不可堆叠物品只能放 1 件）、拒绝嵌套
// 收纳袋、组件负载往返（写入 → item 解析 → protocol 组件解码）。
//
// 未验证：真实客户端对 bundle_contents 组件的显示与收纳袋界面（没有客户端
// 环境）；原版“按住右键每 2 tick 丢出一件”的行为由 F30 测试覆盖长按部分
// （见 f30_bundle_test.go），首件仍是右键立即取出，见 Server.useBundle 的注释。

// bundleTestItemName 是测试使用的收纳袋物品名。
const bundleTestItemName = "minecraft:bundle"

// bundleTestHand 把收纳袋放到主手、offhand 放到副手，返回主手（快捷栏）槽位。
func bundleTestHand(t *testing.T, player *session, offhand item.Stack) int {
	t.Helper()
	bundle, err := item.FromName(bundleTestItemName, 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, bundle)
	player.inventory.Set(item.SlotOffhand, offhand)
	return slot
}

// bundleTestContents 返回主手收纳袋的内容条目；组件负载损坏时失败。
func bundleTestContents(t *testing.T, player *session, slot int) []item.Stack {
	t.Helper()
	bundle := player.inventory.Get(slot)
	items, ok := bundle.BundleContents()
	if !ok {
		t.Fatalf("收纳袋 bundle_contents 组件无法解析：%+v", bundle.Components)
	}
	return items
}

// bundleTestInventoryCount 返回物品栏中指定物品的总数量（不含 exclude 槽位）。
func bundleTestInventoryCount(player *session, itemID int32, exclude int) int32 {
	var total int32
	for slot, stack := range player.inventory.Slots() {
		if slot == exclude || stack.ItemID != itemID {
			continue
		}
		total += stack.Count
	}
	return total
}

// bundleTestStack 返回指定注册名的堆栈。
func bundleTestStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatal(err)
	}
	return stack
}

// TestGameplayBundleStoresOffhandAndTakesBack 验证：主手收纳袋 + 副手物品 →
// 右键把副手物品存入 bundle_contents 组件；副手空 → 右键取出最后存入的一件并
// 放回背包（背包有空位时不掉落到世界）。
func TestGameplayBundleStoresOffhandAndTakesBack(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BundlerStore")
	player := findSession(t, instance, "BundlerStore")

	stone := bundleTestStack(t, "minecraft:stone", 5)
	slot := bundleTestHand(t, player, item.Empty())

	// 收纳袋与副手都空：右键不改变任何状态。
	instance.handleUseItem(player, 0)
	if _, present := player.inventory.Get(slot).Component(item.ComponentBundleContents); present {
		t.Fatal("空收纳袋 + 空副手不应写入 bundle_contents 组件")
	}
	player.inventory.Set(item.SlotOffhand, stone)

	instance.handleUseItem(player, 0)

	if offhand := player.inventory.Get(item.SlotOffhand); !offhand.IsEmpty() {
		t.Fatalf("存入后副手 = %+v，期望空", offhand)
	}
	items := bundleTestContents(t, player, slot)
	if len(items) != 1 || items[0].ItemID != stone.ItemID || items[0].Count != 5 {
		t.Fatalf("收纳袋内容 = %+v，期望 1 条 5 个石头", items)
	}

	// 副手空 → 取出最后存入的一件（记入背包）。
	instance.handleUseItem(player, 0)
	if offhand := player.inventory.Get(item.SlotOffhand); !offhand.IsEmpty() {
		t.Fatalf("取出后副手 = %+v，期望空", offhand)
	}
	items = bundleTestContents(t, player, slot)
	if len(items) != 1 || items[0].ItemID != stone.ItemID || items[0].Count != 4 {
		t.Fatalf("取出 1 件后内容 = %+v，期望 1 条 4 个石头", items)
	}
	if got := bundleTestInventoryCount(player, stone.ItemID, slot); got != 1 {
		t.Fatalf("背包中的石头 = %d，期望 1", got)
	}
}

// TestGameplayBundleTakesLastStoredFirst 验证取出顺序是“最后存入的条目优先”
// （新条目插在内容列表首项），并且同一物品的多次存入会合并为一条。
func TestGameplayBundleTakesLastStoredFirst(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BundlerOrder")
	player := findSession(t, instance, "BundlerOrder")

	dirt := bundleTestStack(t, "minecraft:dirt", 2)
	stone := bundleTestStack(t, "minecraft:stone", 1)
	slot := bundleTestHand(t, player, dirt)

	instance.handleUseItem(player, 0) // 存入泥土
	player.inventory.Set(item.SlotOffhand, stone)
	instance.handleUseItem(player, 0) // 存入石头

	items := bundleTestContents(t, player, slot)
	if len(items) != 2 || items[0].ItemID != stone.ItemID || items[1].ItemID != dirt.ItemID {
		t.Fatalf("内容顺序 = %+v，期望 [石头, 泥土]", items)
	}

	instance.handleUseItem(player, 0) // 取出石头（最后存入）
	if got := bundleTestInventoryCount(player, stone.ItemID, slot); got != 1 {
		t.Fatalf("取出的石头 = %d，期望 1", got)
	}
	items = bundleTestContents(t, player, slot)
	if len(items) != 1 || items[0].ItemID != dirt.ItemID || items[0].Count != 2 {
		t.Fatalf("取出石头后内容 = %+v，期望只剩 2 个泥土", items)
	}

	instance.handleUseItem(player, 0) // 取出泥土
	items = bundleTestContents(t, player, slot)
	if len(items) != 1 || items[0].ItemID != dirt.ItemID || items[0].Count != 1 {
		t.Fatalf("取出泥土后内容 = %+v，期望 1 个泥土", items)
	}

	// 同一物品的第二次存入合并到内容列表首项（而不是新增条目）。
	player.inventory.Set(item.SlotOffhand, bundleTestStack(t, "minecraft:dirt", 3))
	instance.handleUseItem(player, 0)
	items = bundleTestContents(t, player, slot)
	if len(items) != 1 || items[0].Count != 4 {
		t.Fatalf("合并后内容 = %+v，期望 1 条 4 个泥土", items)
	}
}

// TestGameplayBundleCapacityIsWeightLimit 验证容量按“权重和 ≤ 1”计：
// 64 个可堆叠 64 的物品刚好装满、第 65 件放不下（副手保持不变）、不可堆叠物品
// 只能放 1 件。
func TestGameplayBundleCapacityIsWeightLimit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BundlerCapacity")
	player := findSession(t, instance, "BundlerCapacity")

	stone := bundleTestStack(t, "minecraft:stone", 64)
	slot := bundleTestHand(t, player, stone)

	instance.handleUseItem(player, 0)
	items := bundleTestContents(t, player, slot)
	if len(items) != 1 || items[0].ItemID != stone.ItemID || items[0].Count != 64 {
		t.Fatalf("装满后内容 = %+v，期望 64 个石头", items)
	}

	// 再放 64 个石头：容量已满，副手物品必须原样保留。
	player.inventory.Set(item.SlotOffhand, stone)
	instance.handleUseItem(player, 0)
	if offhand := player.inventory.Get(item.SlotOffhand); offhand.ItemID != stone.ItemID || offhand.Count != 64 {
		t.Fatalf("容量已满时副手 = %+v，期望 64 个石头不变", offhand)
	}
	if items = bundleTestContents(t, player, slot); len(items) != 1 || items[0].Count != 64 {
		t.Fatalf("容量已满时内容 = %+v，期望 64 个石头不变", items)
	}

	// 不可堆叠物品（权重 1/1）只能放 1 件。
	sword := bundleTestStack(t, "minecraft:diamond_sword", 1)
	slot = bundleTestHand(t, player, sword)
	instance.handleUseItem(player, 0)
	items = bundleTestContents(t, player, slot)
	if len(items) != 1 || items[0].ItemID != sword.ItemID || items[0].Count != 1 {
		t.Fatalf("收纳袋中的剑 = %+v，期望 1 把", items)
	}
	player.inventory.Set(item.SlotOffhand, bundleTestStack(t, "minecraft:diamond_sword", 1))
	instance.handleUseItem(player, 0)
	if offhand := player.inventory.Get(item.SlotOffhand); offhand.ItemID != sword.ItemID || offhand.Count != 1 {
		t.Fatalf("第二把剑时副手 = %+v，期望原样保留", offhand)
	}
	if items = bundleTestContents(t, player, slot); len(items) != 1 || items[0].Count != 1 {
		t.Fatalf("第二把剑被拒后内容 = %+v，期望仍是 1 把", items)
	}
}

// TestGameplayBundleRejectsNestedBundle 验证收纳袋不能放进收纳袋
// （与原版 1.21.11 不同，见 Server.useBundle 的注释）。
func TestGameplayBundleRejectsNestedBundle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BundlerNesting")
	player := findSession(t, instance, "BundlerNesting")

	nested := bundleTestStack(t, "minecraft:white_bundle", 1)
	slot := bundleTestHand(t, player, nested)

	instance.handleUseItem(player, 0)

	if _, present := player.inventory.Get(slot).Component(item.ComponentBundleContents); present {
		t.Fatal("收纳袋不应被存入另一个收纳袋")
	}
	if offhand := player.inventory.Get(item.SlotOffhand); offhand.ItemID != nested.ItemID || offhand.Count != 1 {
		t.Fatalf("副手收纳袋 = %+v，期望原样保留", offhand)
	}
}

// TestGameplayBundleContentsComponentRoundTrip 验证 bundle_contents 组件的
// 往返：写入 → item 层解析 → 协议层按组件 ID 48 完整解码（客户端收到的负载
// 形状），并覆盖空内容移除组件与带组件的嵌套物品。
func TestGameplayBundleContentsComponentRoundTrip(t *testing.T) {
	bundle := bundleTestStack(t, bundleTestItemName, 1)
	stone := bundleTestStack(t, "minecraft:stone", 64)

	sword := bundleTestStack(t, "minecraft:diamond_sword", 1)
	sword.Damage = 7
	sword.CustomName = "Keeper"

	banner := bundleTestStack(t, "minecraft:white_banner", 1)
	banner = banner.WithComponent(item.ComponentBaseColor, protocol.AppendVarInt(nil, 3))

	want := []item.Stack{stone, sword, banner}
	withContents := bundle.WithBundleContents(want)

	got, ok := withContents.BundleContents()
	if !ok {
		t.Fatalf("写入的内容无法解析：%+v", withContents.Components)
	}
	if len(got) != len(want) {
		t.Fatalf("条目数 = %d，期望 %d", len(got), len(want))
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Fatalf("第 %d 条 = %+v，期望 %+v", i, got[i], want[i])
		}
	}

	payload, present := withContents.Component(item.ComponentBundleContents)
	if !present {
		t.Fatal("缺少 bundle_contents 组件")
	}
	end, err := protocol.DecodeComponentPayload(payload, 0, item.ComponentBundleContents)
	if err != nil {
		t.Fatalf("协议层无法解码 bundle_contents 负载：%v", err)
	}
	if end != len(payload) {
		t.Fatalf("协议层解码结束偏移 = %d，期望 %d", end, len(payload))
	}

	// 空内容不写组件（空收纳袋保持无组件状态）。
	cleared := withContents.WithBundleContents(nil)
	if _, present := cleared.Component(item.ComponentBundleContents); present {
		t.Fatal("空内容应移除 bundle_contents 组件")
	}
}

// TestGameplayBundleTakeKeepsBundleInSlot 验证取出时不替换收纳袋本身：
// 与 shulker 盒不同，收纳袋不会因为取出物品而改变物品 ID 或数量。
func TestGameplayBundleTakeKeepsBundleInSlot(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BundlerSlot")
	player := findSession(t, instance, "BundlerSlot")

	bundleID := registryItemID(t, bundleTestItemName)
	slot := bundleTestHand(t, player, item.Empty())
	filled, _, _, ok := player.inventory.Get(slot).BundleInsert(bundleTestStack(t, "minecraft:stone", 2))
	if !ok {
		t.Fatal("测试准备：存入失败")
	}
	player.inventory.Set(slot, filled)

	instance.handleUseItem(player, 0)

	kept := player.inventory.Get(slot)
	if kept.ItemID != bundleID || kept.Count != 1 {
		t.Fatalf("取出后主手 = %+v，期望仍是 1 个收纳袋", kept)
	}
	if items := bundleTestContents(t, player, slot); len(items) != 1 || items[0].Count != 1 {
		t.Fatalf("取出后内容 = %+v，期望剩 1 个石头", items)
	}
	if got := bundleTestInventoryCount(player, registryItemID(t, "minecraft:stone"), slot); got != 1 {
		t.Fatalf("背包中的石头 = %d，期望 1", got)
	}
}

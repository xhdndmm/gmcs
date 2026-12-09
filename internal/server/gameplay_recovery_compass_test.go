//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// recoveryCompassForTest 返回玩家物品栏中的回溯指南针与其槽位；
// 没有时 ok=false。
func recoveryCompassForTest(player *session) (stack item.Stack, slot int, ok bool) {
	for slot = 0; slot < item.InventorySlots; slot++ {
		stack = player.inventory.Get(slot)
		if !stack.IsEmpty() && isItem(stack, recoveryCompassItemName) {
			return stack, slot, true
		}
	}
	return item.Empty(), -1, false
}

// recoveryTrackerTarget 返回指南针的 lodestone_tracker 目标（测试用断言辅助）。
func recoveryTrackerTarget(t *testing.T, stack item.Stack) item.LodestoneTracker {
	t.Helper()
	tracker, ok := stack.LodestoneTracker()
	if !ok {
		t.Fatalf("回溯指南针缺少可解析的 lodestone_tracker 组件：%+v", stack.Components)
	}
	if !tracker.HasTarget {
		t.Fatal("回溯指南针的 lodestone_tracker 没有目标")
	}
	if !tracker.Tracked {
		t.Fatal("回溯指南针的 lodestone_tracker 应为 tracked=true")
	}
	return tracker
}

// TestRecoveryCompassBoundOnDeath 验证玩家死亡后获得指向死亡点的回溯指南针
// （原版死亡点记录 + lodestone_tracker 目标），且同一次死亡反复 Tick 不会
// 重复生成或改写组件。
func TestRecoveryCompassBoundOnDeath(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Recover")
	player := findSession(t, instance, "Recover")
	player.setPlayerPosition(12.7, 70, -3.2, 0, 0)

	if _, _, ok := recoveryCompassForTest(player); ok {
		t.Fatal("玩家未死亡时不应有回溯指南针")
	}
	if !instance.damagePlayer(player, maxPlayerHealth, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("致命伤害未生效")
	}
	if !player.isDead() {
		t.Fatal("玩家未进入死亡状态")
	}
	instance.tick()

	stack, _, ok := recoveryCompassForTest(player)
	if !ok {
		t.Fatal("死亡后应生成回溯指南针")
	}
	if stack.Count != 1 {
		t.Fatalf("回溯指南针数量 = %d, want 1", stack.Count)
	}
	tracker := recoveryTrackerTarget(t, stack)
	want := item.LodestoneTarget{Dimension: "minecraft:overworld", X: 12, Y: 70, Z: -4}
	if tracker.Target != want {
		t.Fatalf("指南针目标 = %+v, want %+v", tracker.Target, want)
	}

	// 死亡状态在重生前会持续多个 Tick：指南针数量与目标必须保持不变，
	// 组件负载也不能被反复重写（同一位置写入的负载应完全相同）。
	payload, present := stack.Component(item.ComponentLodestoneTracker)
	if !present {
		t.Fatal("lodestone_tracker 组件未写入原始负载")
	}
	instance.tick()
	instance.tick()
	again, _, ok := recoveryCompassForTest(player)
	if !ok {
		t.Fatal("重复 Tick 后回溯指南针消失")
	}
	againPayload, present := again.Component(item.ComponentLodestoneTracker)
	if !present || string(againPayload) != string(payload) {
		t.Fatalf("重复 Tick 后 lodestone_tracker 负载变化：%v -> %v", payload, againPayload)
	}
	if again.Count != 1 {
		t.Fatalf("重复 Tick 后指南针数量 = %d, want 1", again.Count)
	}
}

// TestRecoveryCompassRetargetsOnNewDeath 验证新死亡会把已有回溯指南针的
// 目标更新为新的死亡点（原版“最近一次死亡”语义），且玩家只持有一件指南针。
func TestRecoveryCompassRetargetsOnNewDeath(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Repeat")
	player := findSession(t, instance, "Repeat")
	// keepInventory 让第一次死亡生成的指南针留在物品栏里，第二次死亡
	// 位走“更新已有指南针目标”路径（而不是重新生成）。
	instance.rules.keepInventory.Store(true)
	player.setPlayerPosition(4.5, 70, 4.5, 0, 0)

	if !instance.damagePlayer(player, maxPlayerHealth, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("第一次致命伤害未生效")
	}
	instance.tick()
	first, firstSlot, ok := recoveryCompassForTest(player)
	if !ok {
		t.Fatal("第一次死亡后应生成回溯指南针")
	}
	firstTarget := recoveryTrackerTarget(t, first).Target
	if want := (item.LodestoneTarget{Dimension: "minecraft:overworld", X: 4, Y: 70, Z: 4}); firstTarget != want {
		t.Fatalf("第一次死亡目标 = %+v, want %+v", firstTarget, want)
	}

	// 模拟重生（重置生命、死亡标记与受伤无敌帧）后在下界另一次死亡：
	// 目标应更新。
	player.stateMu.Lock()
	player.health = maxPlayerHealth
	player.dead.Store(false)
	player.lastHurt = time.Time{}
	player.stateMu.Unlock()
	player.setDimension(world.DimensionNether)
	player.setPlayerPosition(-30.5, 40, 100.5, 0, 0)

	if !instance.damagePlayer(player, maxPlayerHealth, "Piglin", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("第二次致命伤害未生效")
	}
	if !player.isDead() {
		t.Fatal("玩家未进入死亡状态")
	}
	instance.tick()

	second, secondSlot, ok := recoveryCompassForTest(player)
	if !ok {
		t.Fatal("第二次死亡后回溯指南针消失")
	}
	if secondSlot != firstSlot {
		t.Fatalf("指南针槽位 = %d, want %d（应更新已有指南针而不是另生成）", secondSlot, firstSlot)
	}
	compasses := 0
	for slot := 0; slot < item.InventorySlots; slot++ {
		if stack := player.inventory.Get(slot); !stack.IsEmpty() && isItem(stack, recoveryCompassItemName) {
			compasses++
		}
	}
	if compasses != 1 {
		t.Fatalf("回溯指南针数量 = %d, want 1（新死亡应更新目标而不是另生成）", compasses)
	}
	want := item.LodestoneTarget{Dimension: "minecraft:the_nether", X: -31, Y: 40, Z: 100}
	if got := recoveryTrackerTarget(t, second).Target; got != want {
		t.Fatalf("第二次死亡目标 = %+v, want %+v", got, want)
	}
	// 新死亡只更新目标，不改变物品数量与种类。
	if second.Count != 1 || second.ItemID != first.ItemID {
		t.Fatalf("第二次死亡后的指南针 = %+v, want 1×%d", second, first.ItemID)
	}
}

// TestRecoveryCompassAbsentWithoutDeath 是无死亡对照组：活着的玩家既不会
// 获得回溯指南针，也不会凭空写入 lodestone_tracker 组件。
func TestRecoveryCompassAbsentWithoutDeath(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Healthy")
	player := findSession(t, instance, "Healthy")

	// 只受非致命伤害：保持存活，多次 Tick 都不应生成指南针。
	if !instance.damagePlayer(player, 1, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("非致命伤害未生效")
	}
	if player.isDead() {
		t.Fatal("非致命伤害不应致死")
	}
	instance.tick()
	instance.tick()
	if _, _, ok := recoveryCompassForTest(player); ok {
		t.Fatal("未死亡时不应生成回溯指南针")
	}

	// 对照：同样的 Tick 不会给物品栏里的普通指南针写目标组件。
	compassID, err := registry.ItemID("minecraft:compass")
	if err != nil {
		t.Fatal(err)
	}
	searching := item.Stack{ItemID: compassID, Count: 1}
	player.inventory.Set(item.SlotHotbarStart, searching)
	instance.tick()
	stack := player.inventory.Get(item.SlotHotbarStart)
	if _, present := stack.Component(item.ComponentLodestoneTracker); present {
		t.Fatal("未死亡的玩家不应获得指向任何位置的指南针组件")
	}
	if _, ok := stack.LodestoneTracker(); ok {
		t.Fatal("普通指南针不应带可解析的 lodestone_tracker 组件")
	}
}

// TestLodestoneTrackerComponentRoundTrip 验证 lodestone_tracker 组件的读写
// 往返：维度标识、打包方块坐标（含负坐标）与 tracked 标记都要保持一致，
// 并且负载能通过协议层的组件解析（创造模式物品栏回传路径）。
func TestLodestoneTrackerComponentRoundTrip(t *testing.T) {
	compassID, err := registry.ItemID(recoveryCompassItemName)
	if err != nil {
		t.Fatal(err)
	}
	cases := []item.LodestoneTracker{
		{
			HasTarget: true,
			Tracked:   true,
			Target:    item.LodestoneTarget{Dimension: "minecraft:overworld", X: 12, Y: 70, Z: -4},
		},
		{
			HasTarget: true,
			Tracked:   true,
			Target:    item.LodestoneTarget{Dimension: "minecraft:the_nether", X: -30000000, Y: -64, Z: 29999999},
		},
		{
			HasTarget: true,
			Tracked:   false,
			Target:    item.LodestoneTarget{Dimension: "minecraft:the_end", X: 0, Y: 0, Z: 0},
		},
		{Tracked: true},
	}
	for _, want := range cases {
		stack := item.Stack{ItemID: compassID, Count: 1}.WithLodestoneTracker(want)
		payload, present := stack.Component(item.ComponentLodestoneTracker)
		if !present {
			t.Fatalf("写入 %+v 后缺少 lodestone_tracker 组件", want)
		}
		got, ok := stack.LodestoneTracker()
		if !ok {
			t.Fatalf("解析 %+v 的组件失败：%v", want, payload)
		}
		if got != want {
			t.Fatalf("组件往返 = %+v, want %+v", got, want)
		}

		// 协议层：按 ItemStack 组件负载长度规则解析同一份负载，必须回归
		// 到同样的结束偏移（否则客户端回传的组件会被整包拒绝）。
		slot := stack.AppendSlot(nil)
		end, err := protocol.DecodeComponentPayload(payload, 0, item.ComponentLodestoneTracker)
		if err != nil {
			t.Fatalf("协议层解析 lodestone_tracker 负载失败：%v（payload=%v）", err, payload)
		}
		if end != len(payload) {
			t.Fatalf("协议层解析结束偏移 = %d, want %d（payload=%v）", end, len(payload), payload)
		}
		if len(slot) == 0 {
			t.Fatal("AppendSlot 输出为空")
		}
	}

	// 损坏负载不得被当成有效组件（缺 tracked 标记 / 目标维度字符串截断）。
	for name, corrupt := range map[string][]byte{
		"missing tracked flag": protocol.AppendBool(nil, true),
		"truncated dimension": func() []byte {
			data := protocol.AppendBool(nil, true)
			data = protocol.AppendVarInt(data, 16)
			return data
		}(),
	} {
		stack := item.Stack{ItemID: compassID, Count: 1}.WithComponent(item.ComponentLodestoneTracker, corrupt)
		if _, ok := stack.LodestoneTracker(); ok {
			t.Fatalf("%s 的负载不应解析成功：%v", name, corrupt)
		}
	}
}

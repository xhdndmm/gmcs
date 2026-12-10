//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 信标效果选择测试（Set Beacon Effect 0x33，实现范围与近似见 blocks.go 的
// 信标段首说明）：
//   - 效果组合：主效果为速度/急迫/抗性/跳跃提升/力量之一，副效果为主效果之一
//     或再生；测试辅助函数把 0..10 的“按钮编号”翻译成包里的效果组合；
//   - 等级限制：主效果按基座层数解锁（速度/急迫 1 层、抗性/跳跃 2 层、力量 3 层），
//     副效果需要 4 层且必须先有主效果；
//   - 扣支付物品：合法组合扣 1 个支付物品，无效/等级不足时不扣；
//   - 只施加所选效果：80 tick 周期只施加选择的效果，主/副相同时提升主效果等级；
//   - 拒绝路径：无窗口、非信标窗口、无效效果、信标方块已消失都不产生副作用。
//
// 客户端 GUI 渲染不在验证范围；协议字段按 1.21.11 的两个 Prefixed Optional
// VarInt 编码（见 protocol.ParseSetBeaconEffect）。

// beaconKeyAt 返回主世界中某坐标在信标激活状态表里的键。
func beaconKeyAt(x, y, z int) containerKey {
	return containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
}

// beaconSelectionOf 返回服务器为 (x, y, z) 处信标保存的效果选择；第二个返回值
// 报告该信标是否已激活。
func beaconSelectionOf(spec beaconTestSpec, x, y, z int) (beaconSelection, bool) {
	return spec.server.beaconSelectionAt(beaconKeyAt(x, y, z))
}

// beaconPaymentStack 返回信标支付槽的当前内容。
func beaconPaymentStack(container *containerState) item.Stack {
	container.mu.Lock()
	defer container.mu.Unlock()
	return container.slots[beaconPaymentSlot]
}

// setBeaconPayment 直接写入支付槽。玩家点击放入的支付物品会被
// activateBeaconFromSlot 立即扣除，槽内不会留下支付物品；这里模拟其他路径
// （例如漏斗）放入的支付物品。
func setBeaconPayment(t *testing.T, container *containerState, name string, count int32) {
	t.Helper()
	stack := testStack(t, name, count)
	container.mu.Lock()
	container.slots[beaconPaymentSlot] = stack
	container.mu.Unlock()
}

// openBeaconWithLevel 在出生点附近建造 layers 层铁块基座、放置信标、把玩家移到
// 信标上方（在交互距离与效果范围内）并打开信标窗口。
func openBeaconWithLevel(t *testing.T, layers int) (beaconTestSpec, int, int, int, *containerState) {
	t.Helper()
	spec := newBeaconTestSpec(t)
	x, y, z := beaconSpot(t, spec.server)
	placeBeaconPyramid(t, spec.server, x, y, z, layers, "minecraft:iron_block")
	spec.player.setPlayerPosition(float64(x)+0.5, float64(y)+1, float64(z)+0.5, 0, 0)
	container := openBeaconWindowFor(t, spec, x, y, z)
	return spec, x, y, z, container
}

// pressBeaconButtonOnIdleBeacon 清空该信标的激活状态、放入 1 个绿宝石后按一次
// 按钮，返回写入的选择与是否被接受（以服务器是否登记激活状态为准）。清空激活
// 状态让每次调用都从“未激活 + 有支付物品”开始，因此也能验证未激活时的支付规则。
func pressBeaconButtonOnIdleBeacon(t *testing.T, spec beaconTestSpec, container *containerState, x, y, z int, button int32) (beaconSelection, bool) {
	t.Helper()
	spec.server.unregisterBeacon(beaconKeyAt(x, y, z))
	setBeaconPayment(t, container, "minecraft:emerald", 1)
	pressBeaconTestButton(t, spec, button)
	return beaconSelectionOf(spec, x, y, z)
}

// pressBeaconTestButton 把测试里的“按钮编号”转换为 Set Beacon Effect 包字段：
// 0..4 选择主效果，5..10 在保留当前主效果的前提下选择副效果；越界编号用
// 无效效果 ID 模拟非法包。这样测试仍然按按钮语义组织，但走真实的 0x33 处理路径。
func pressBeaconTestButton(t *testing.T, spec beaconTestSpec, button int32) {
	t.Helper()
	container := spec.player.connContainer()
	if container == nil {
		spec.server.handleSetBeaconEffect(spec.player, -1, true, -1, true)
		return
	}
	current, _ := spec.server.beaconSelectionAt(containerKey{dim: container.dim, x: container.pos[0], y: container.pos[1], z: container.pos[2]})
	primary, hasPrimary := current.primary, current.hasPrimary
	secondary, hasSecondary := current.secondary, current.hasSecondary
	switch {
	case button >= 0 && int(button) < len(beaconPrimaryOptions):
		primary, hasPrimary = beaconPrimaryOptions[button].effect, true
	case button >= int32(len(beaconPrimaryOptions)) && int(button) < len(beaconPrimaryOptions)+len(beaconSecondaryOptions):
		secondary = beaconSecondaryOptions[int(button)-len(beaconPrimaryOptions)].effect
		hasSecondary = true
	default:
		primary, hasPrimary = -1, true
	}
	spec.server.handleSetBeaconEffect(spec.player, primary, hasPrimary, secondary, hasSecondary)
}

// TestBeaconButtonMappingSelectsEffects 验证按钮映射：主效果按钮 0..4 与副效果
// 按钮 5..10 分别写入对应效果，且每次按下都扣除支付槽里的 1 个支付物品。
func TestBeaconButtonMappingSelectsEffects(t *testing.T) {
	spec, x, y, z, container := openBeaconWithLevel(t, beaconMaxLevel)

	// 主效果：按钮 ID 0..4，基座满级时全部可选。
	for index, option := range beaconPrimaryOptions {
		button := int32(index)
		setBeaconPayment(t, container, "minecraft:iron_ingot", 1)
		pressBeaconTestButton(t, spec, button)
		selection, ok := beaconSelectionOf(spec, x, y, z)
		if !ok || !selection.hasPrimary || selection.primary != option.effect || selection.hasSecondary {
			t.Fatalf("按钮 %d 的选择 = (%+v, %v)，want 主效果 %d 且无副效果",
				button, selection, ok, option.effect)
		}
		if stack := beaconPaymentStack(container); !stack.IsEmpty() {
			t.Fatalf("按钮 %d 后支付槽 = %+v，want 空（已扣 1 个）", button, stack)
		}
	}

	// 副效果：先选主效果（速度），5..10 依次对应 5 个主效果与再生。
	setBeaconPayment(t, container, "minecraft:iron_ingot", 1)
	pressBeaconTestButton(t, spec, 0)
	for index, want := range []int32{
		registry.MobEffectSpeed,
		registry.MobEffectHaste,
		registry.MobEffectResistance,
		registry.MobEffectJumpBoost,
		registry.MobEffectStrength,
		registry.MobEffectRegeneration,
	} {
		button := int32(len(beaconPrimaryOptions) + index)
		setBeaconPayment(t, container, "minecraft:emerald", 1)
		pressBeaconTestButton(t, spec, button)
		selection, ok := beaconSelectionOf(spec, x, y, z)
		if !ok || selection.primary != registry.MobEffectSpeed || !selection.hasSecondary || selection.secondary != want {
			t.Fatalf("按钮 %d 的选择 = (%+v, %v)，want 主效果速度 + 副效果 %d", button, selection, ok, want)
		}
		if stack := beaconPaymentStack(container); !stack.IsEmpty() {
			t.Fatalf("按钮 %d 后支付槽 = %+v，want 空（已扣 1 个）", button, stack)
		}
	}
}

// TestBeaconButtonRespectsBaseLevel 验证等级限制：主效果按基座层数解锁，副效果
// 只在 4 层可用且必须先选主效果；被拒绝的按钮不扣支付物品、不登记信标。
func TestBeaconButtonRespectsBaseLevel(t *testing.T) {
	for _, tc := range []struct {
		levels   int
		accepted []int32
		rejected []int32
	}{
		{levels: 1, accepted: []int32{0, 1}, rejected: []int32{2, 3, 4, 5, 10}},
		{levels: 2, accepted: []int32{0, 1, 2, 3}, rejected: []int32{4, 5, 10}},
		{levels: 3, accepted: []int32{0, 1, 2, 3, 4}, rejected: []int32{5, 10}},
		{levels: 4, accepted: []int32{0, 1, 2, 3, 4}, rejected: nil},
	} {
		spec, x, y, z, container := openBeaconWithLevel(t, tc.levels)
		for _, button := range tc.accepted {
			selection, ok := pressBeaconButtonOnIdleBeacon(t, spec, container, x, y, z, button)
			want := beaconPrimaryOptions[button].effect
			if !ok || !selection.hasPrimary || selection.primary != want {
				t.Fatalf("%d 层基座：按钮 %d 的选择 = (%+v, %v)，want 主效果 %d",
					tc.levels, button, selection, ok, want)
			}
		}
		for _, button := range tc.rejected {
			selection, ok := pressBeaconButtonOnIdleBeacon(t, spec, container, x, y, z, button)
			if ok {
				t.Fatalf("%d 层基座：按钮 %d 应被拒绝，实际写入选择 %+v", tc.levels, button, selection)
			}
			if selection.hasPrimary || selection.hasSecondary {
				t.Fatalf("%d 层基座：被拒绝的按钮 %d 改动了选择（%+v）", tc.levels, button, selection)
			}
			if stack := beaconPaymentStack(container); stack.IsEmpty() {
				t.Fatalf("%d 层基座：被拒绝的按钮 %d 扣除了支付物品", tc.levels, button)
			}
		}
	}

	// 4 层基座：先选主效果后可选副效果；未选主效果时副效果按钮被拒绝。
	spec, x, y, z, container := openBeaconWithLevel(t, beaconMaxLevel)
	if _, ok := pressBeaconButtonOnIdleBeacon(t, spec, container, x, y, z, 10); ok {
		t.Fatal("未选主效果时副效果按钮应被拒绝")
	}
	if _, ok := pressBeaconButtonOnIdleBeacon(t, spec, container, x, y, z, 0); !ok {
		t.Fatal("4 层基座应接受主效果按钮")
	}
	setBeaconPayment(t, container, "minecraft:emerald", 1)
	pressBeaconTestButton(t, spec, 10)
	selection, ok := beaconSelectionOf(spec, x, y, z)
	if !ok || selection.primary != registry.MobEffectSpeed || !selection.hasSecondary ||
		selection.secondary != registry.MobEffectRegeneration {
		t.Fatalf("主效果速度 + 副效果再生的选择 = (%+v, %v)", selection, ok)
	}
}

// TestBeaconButtonConsumesPaymentItem 验证支付物品规则：合法按钮扣 1 个（剩余
// 数量保留），支付槽为空且信标未激活时拒绝，信标已激活时改选不再要求支付物品
// （支付物品在放入槽位时已被 activateBeaconFromSlot 扣除）。
func TestBeaconButtonConsumesPaymentItem(t *testing.T) {
	spec, x, y, z, container := openBeaconWithLevel(t, beaconMaxLevel)

	// 支付槽为空且未激活：拒绝，不登记信标。
	pressBeaconTestButton(t, spec, 0)
	if _, ok := beaconSelectionOf(spec, x, y, z); ok {
		t.Fatal("没有支付物品且未激活时不应登记信标")
	}

	// 支付槽有 2 个绿宝石：按下合法按钮后扣 1 个。
	setBeaconPayment(t, container, "minecraft:emerald", 2)
	pressBeaconTestButton(t, spec, 2)
	selection, ok := beaconSelectionOf(spec, x, y, z)
	if !ok || !selection.hasPrimary || selection.primary != registry.MobEffectResistance {
		t.Fatalf("按下抗性按钮后的选择 = (%+v, %v)", selection, ok)
	}
	stack := beaconPaymentStack(container)
	if name, named := registry.ItemName(stack.ItemID); !named || name != "minecraft:emerald" || stack.Count != 1 {
		t.Fatalf("支付槽 = %+v，want 1 个绿宝石（扣 1 个）", stack)
	}

	// 已激活且支付槽为空：仍可改选（支付物品已在放入槽位时扣除）。
	pressBeaconTestButton(t, spec, 3)
	selection, ok = beaconSelectionOf(spec, x, y, z)
	if !ok || !selection.hasPrimary || selection.primary != registry.MobEffectJumpBoost {
		t.Fatalf("已激活信标改选后的选择 = (%+v, %v)", selection, ok)
	}
}

// TestBeaconButtonRejectsInvalidButton 验证无效按钮（负数/越界）被拒绝：不登记
// 信标、不扣支付物品、不改动已激活信标的选择。
func TestBeaconButtonRejectsInvalidButton(t *testing.T) {
	spec, x, y, z, container := openBeaconWithLevel(t, beaconMaxLevel)

	for _, button := range []int32{-1, int32(len(beaconPrimaryOptions) + len(beaconSecondaryOptions)), 64} {
		if selection, ok := pressBeaconButtonOnIdleBeacon(t, spec, container, x, y, z, button); ok {
			t.Fatalf("无效按钮 %d 不应被接受（选择 %+v）", button, selection)
		}
		if stack := beaconPaymentStack(container); stack.IsEmpty() {
			t.Fatalf("无效按钮 %d 扣除了支付物品", button)
		}
	}

	// 已激活后再按无效按钮：选择不变。
	setBeaconPayment(t, container, "minecraft:emerald", 1)
	pressBeaconTestButton(t, spec, 0)
	setBeaconPayment(t, container, "minecraft:emerald", 1)
	pressBeaconTestButton(t, spec, 64)
	selection, ok := beaconSelectionOf(spec, x, y, z)
	if !ok || selection.primary != registry.MobEffectSpeed || selection.hasSecondary {
		t.Fatalf("无效按钮改动已激活信标的选择：(%+v, %v)", selection, ok)
	}
	if stack := beaconPaymentStack(container); stack.IsEmpty() {
		t.Fatal("无效按钮扣除了支付物品")
	}
}

// TestBeaconButtonAppliesOnlySelectedEffects 验证选择后 80 tick 周期只施加所选
// 效果（不再施加默认集合）；主/副效果相同时主效果等级为 II。
func TestBeaconButtonAppliesOnlySelectedEffects(t *testing.T) {
	spec, x, y, z, container := openBeaconWithLevel(t, beaconMaxLevel)
	player := spec.player

	// 主效果抗性 + 副效果再生。
	if _, ok := pressBeaconButtonOnIdleBeacon(t, spec, container, x, y, z, 2); !ok {
		t.Fatal("4 层基座应接受抗性按钮")
	}
	setBeaconPayment(t, container, "minecraft:emerald", 1)
	pressBeaconTestButton(t, spec, 10)

	spec.server.gameTicks.Store(beaconEffectInterval)
	spec.server.tickBeacons([]*session{player})
	for _, effect := range []int32{registry.MobEffectResistance, registry.MobEffectRegeneration} {
		if !player.hasEffect(effect) {
			t.Fatalf("缺少所选效果 %d", effect)
		}
		if level := player.effectLevel(effect); level != 1 {
			t.Fatalf("效果 %d 的等级 = %d，want 1", effect, level)
		}
	}
	for _, effect := range []int32{
		registry.MobEffectSpeed, registry.MobEffectHaste,
		registry.MobEffectJumpBoost, registry.MobEffectStrength,
	} {
		if player.hasEffect(effect) {
			t.Fatalf("未选择的效果 %d 被施加", effect)
		}
	}
	if got := effectDurationOf(player, registry.MobEffectResistance); got != beaconEffectDuration(beaconMaxLevel) {
		t.Fatalf("效果时长 = %d，want %d", got, beaconEffectDuration(beaconMaxLevel))
	}

	// 主效果与副效果同为跳跃提升：只施加一个 II 级跳跃提升。
	player.clearEffects()
	setBeaconPayment(t, container, "minecraft:emerald", 1)
	pressBeaconTestButton(t, spec, 3)
	setBeaconPayment(t, container, "minecraft:emerald", 1)
	pressBeaconTestButton(t, spec, 8)

	spec.server.gameTicks.Store(2 * beaconEffectInterval)
	spec.server.tickBeacons([]*session{player})
	if level := player.effectLevel(registry.MobEffectJumpBoost); level != 2 {
		t.Fatalf("跳跃提升等级 = %d，want 2（主副效果相同）", level)
	}
	for _, effect := range []int32{registry.MobEffectSpeed, registry.MobEffectRegeneration} {
		if player.hasEffect(effect) {
			t.Fatalf("未选择的效果 %d 被施加", effect)
		}
	}
}

// TestBeaconButtonRequiresBeaconWindow 验证窗口校验：没有窗口、窗口不是信标、
// 信标方块已被替换时按钮都不产生副作用。
func TestBeaconButtonRequiresBeaconWindow(t *testing.T) {
	spec := newBeaconTestSpec(t)
	x, y, z := beaconSpot(t, spec.server)
	placeBeaconPyramid(t, spec.server, x, y, z, beaconMaxLevel, "minecraft:iron_block")
	spec.player.setPlayerPosition(float64(x)+0.5, float64(y)+1, float64(z)+0.5, 0, 0)

	// 没有打开任何窗口。
	pressBeaconTestButton(t, spec, 0)
	if _, ok := beaconSelectionOf(spec, x, y, z); ok {
		t.Fatal("没有窗口时不应登记信标")
	}

	// 打开的是箱子窗口（同一坐标的箱子容器定义）。
	chestDef := spec.server.containerDefs["minecraft:chest"]
	chest := spec.server.registerViewer(world.DimensionOverworld, x, y, z, chestDef, make([]item.Stack, chestDef.Slots), spec.player)
	spec.player.setConnContainer(chest)
	spec.player.windowID = 1
	pressBeaconTestButton(t, spec, 0)
	if _, ok := beaconSelectionOf(spec, x, y, z); ok {
		t.Fatal("非信标窗口的按钮不应登记信标")
	}

	// 信标窗口里的方块已被替换：窗口失效。
	replaced := newBeaconTestSpec(t)
	rx, ry, rz := beaconSpot(t, replaced.server)
	placeBeaconPyramid(t, replaced.server, rx, ry, rz, beaconMaxLevel, "minecraft:iron_block")
	replaced.player.setPlayerPosition(float64(rx)+0.5, float64(ry)+1, float64(rz)+0.5, 0, 0)
	openBeaconWindowFor(t, replaced, rx, ry, rz)
	placeBlockAt(t, replaced.server, rx, ry, rz, "minecraft:stone")
	pressBeaconTestButton(t, replaced, 0)
	if _, ok := beaconSelectionOf(replaced, rx, ry, rz); ok {
		t.Fatal("信标方块被替换后不应处理按钮")
	}
}

// TestBeaconButtonClickPacketSelectsEffect 验证 Set Beacon Effect（0x33）在会话
// 读循环中分发到信标窗口：放入支付物品激活后，包写入选择，无效效果与未解锁
// 副效果被忽略，80 tick 周期只施加所选效果。
func TestBeaconButtonClickPacketSelectsEffect(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "BeaconButton")

	x, y, z := beaconSpot(t, instance)
	placeBeaconPyramid(t, instance, x, y, z, beaconMaxLevel, "minecraft:iron_block")
	player := activeSession(t, instance, "BeaconButton")
	player.setPlayerPosition(float64(x)+0.5, float64(y)+1, float64(z)+0.5, 0, 0)

	ironID, err := registry.ItemID("minecraft:iron_ingot")
	if err != nil {
		t.Fatal(err)
	}
	sendSetCreativeSlot(t, conn, 0, ironID, 3)
	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, menuType := openScreen(t, conn)
	wantMenu, ok := registry.StaticEntryID("minecraft:menu", "minecraft:beacon")
	if !ok {
		t.Fatal("缺少 minecraft:beacon 菜单类型")
	}
	if menuType != wantMenu {
		t.Fatalf("菜单类型 = %d，want %d", menuType, wantMenu)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	// 信标窗口：0 是支付槽，28 是快捷栏第 1 格（窗口前 1 个容器槽 + 27 个背包槽）。
	sendContainerClick(t, conn, windowID, 0, 28, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, beaconPaymentSlot, 0, protocol.ClickModePickup)
	processBarrier(t, conn)
	if cursor := player.getCursor(); cursor.Count != 2 {
		t.Fatalf("光标 = %+v，want 2 个铁锭（放入支付槽时扣 1 个）", cursor)
	}
	selection, activated := instance.beaconSelectionAt(beaconKeyAt(x, y, z))
	if !activated || selection.hasPrimary {
		t.Fatalf("放入支付物品后的激活状态 = (%+v, %v)，want 已激活且未选择效果", selection, activated)
	}

	// 选择主效果：速度。
	sendSetBeaconEffect(t, conn, int32(registry.MobEffectSpeed), true, 0, false)
	processBarrier(t, conn)
	selection, activated = instance.beaconSelectionAt(beaconKeyAt(x, y, z))
	if !activated || selection.primary != registry.MobEffectSpeed || !selection.hasPrimary || selection.hasSecondary {
		t.Fatalf("Set Beacon 包后的选择 = (%+v, %v)，want 主效果速度", selection, activated)
	}

	// 未解锁的副效果与无效主效果都不改变选择。
	sendSetBeaconEffect(t, conn, int32(registry.MobEffectSpeed), true, 9999, true)
	sendSetBeaconEffect(t, conn, 9999, true, 0, false)
	processBarrier(t, conn)
	selection, activated = instance.beaconSelectionAt(beaconKeyAt(x, y, z))
	if !activated || selection.primary != registry.MobEffectSpeed || selection.hasSecondary {
		t.Fatalf("无效效果改动了选择：(%+v, %v)", selection, activated)
	}

	// 80 tick 周期只施加所选的速度，不再施加急迫。
	instance.gameTicks.Store(beaconEffectInterval)
	instance.tickBeacons([]*session{player})
	if !player.hasEffect(registry.MobEffectSpeed) {
		t.Fatal("未施加所选的速度效果")
	}
	if player.hasEffect(registry.MobEffectHaste) {
		t.Fatal("未选择的急迫被施加")
	}
}

// sendSetBeaconEffect 发送 Set Beacon Effect 包：两个 Prefixed Optional VarInt。
func sendSetBeaconEffect(t *testing.T, conn net.Conn, primary int32, hasPrimary bool, secondary int32, hasSecondary bool) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetBeacon)
	packet = protocol.AppendBool(packet, hasPrimary)
	if hasPrimary {
		packet = protocol.AppendVarInt(packet, primary)
	}
	packet = protocol.AppendBool(packet, hasSecondary)
	if hasSecondary {
		packet = protocol.AppendVarInt(packet, secondary)
	}
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

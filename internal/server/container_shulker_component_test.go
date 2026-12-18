//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 潜影盒内容 ↔ 物品 minecraft:container 组件的往返测试。
//
// 覆盖：破坏有内容的潜影盒把 27 槽写进掉落物品的 container 组件、空盒不写组件、
// 放置时恢复内容、破坏/放置不复制、/fill ... destroy 与活塞破坏（block_drops.go
// 的 dropBlockItem 是这两条路径的公共入口）的内容转移。
//
// 未验证：真实客户端是否接受该组件（没有客户端环境），见交付报告。

// shulkerBoxTestBlockName 是测试使用的潜影盒方块/物品名。
const shulkerBoxTestBlockName = "minecraft:white_shulker_box"

// shulkerBoxTestState 返回潜影盒方块状态 ID。
func shulkerBoxTestState(t *testing.T) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[shulkerBoxTestBlockName]
	if !ok {
		t.Fatalf("缺少方块状态 %s", shulkerBoxTestBlockName)
	}
	return state
}

// shulkerBoxTestBlockEntityType 返回潜影盒方块实体类型 ID。
func shulkerBoxTestBlockEntityType(t *testing.T) int32 {
	t.Helper()
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:shulker_box")
	if !ok {
		t.Fatal("缺少潜影盒方块实体类型")
	}
	return typeID
}

// registryItemID 返回物品注册表 ID。
func registryItemID(t *testing.T, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("缺少物品 %s: %v", name, err)
	}
	return id
}

// shulkerBoxTestContents 返回潜影盒 27 槽的测试内容：空槽 + 普通堆叠 +
// 带组件物品（耐久/名称/附魔/药水/原始组件）。
func shulkerBoxTestContents(t *testing.T) []world.ContainerItem {
	t.Helper()
	items := make([]world.ContainerItem, shulkerBoxSlots)
	items[0] = world.ContainerItem{ItemID: registryItemID(t, "minecraft:stone"), Count: 64}
	items[5] = world.ContainerItem{ItemID: registryItemID(t, "minecraft:potion"), Count: 1, PotionID: 3}
	items[13] = world.ContainerItem{
		ItemID:       registryItemID(t, "minecraft:diamond_sword"),
		Count:        1,
		Damage:       7,
		CustomName:   "Keeper",
		Enchantments: []world.EnchantedItem{{ID: 33, Level: 5}},
	}
	items[26] = world.ContainerItem{
		ItemID: registryItemID(t, "minecraft:white_banner"),
		Count:  1,
		// 非专用字段组件：以原始网络负载保存（与客户端发来的形式一致）。
		Components: []world.StoredComponent{{ID: item.ComponentBaseColor, Data: protocol.AppendVarInt(nil, 3)}},
	}
	return items
}

// containerItemsEqual 逐槽比较两组方块实体内容（用 stackFromContainer 转换后
// 比对全部字段与组件负载，即客户端实际收到的内容）。
func containerItemsEqual(a, b []world.ContainerItem) bool {
	for i := 0; i < len(a) || i < len(b); i++ {
		var left, right item.Stack
		if i < len(a) {
			left = stackFromContainer(a[i])
		}
		if i < len(b) {
			right = stackFromContainer(b[i])
		}
		if !left.Equal(right) {
			return false
		}
	}
	return true
}

// shulkerBoxStacksInWorld 返回世界中所有潜影盒掉落物堆栈（按实体顺序）。
func shulkerBoxStacksInWorld(t *testing.T, instance *Server) []item.Stack {
	t.Helper()
	boxID := registryItemID(t, shulkerBoxTestBlockName)
	var stacks []item.Stack
	instance.entityMu.Lock()
	for _, entity := range instance.items {
		if entity.Stack.ItemID == boxID {
			stacks = append(stacks, entity.Stack)
		}
	}
	instance.entityMu.Unlock()
	return stacks
}

// countContainerComponentItems 返回物品堆栈 container 组件中的非空槽数量。
func countContainerComponentItems(t *testing.T, stack item.Stack) int {
	t.Helper()
	slots, ok := stack.ContainerContents()
	if !ok {
		t.Fatalf("container 组件无法解析：%+v", stack.Components)
	}
	count := 0
	for _, slot := range slots {
		if !slot.IsEmpty() {
			count++
		}
	}
	return count
}

// waitForShulkerBoxPlacement 等待放置完成：目标方块变成潜影盒，且（带内容时）
// 方块实体写入完毕。只等方块会读到与放置并行的中间状态。
func waitForShulkerBoxPlacement(t *testing.T, instance *Server, x, y, z int) world.BlockEntity {
	t.Helper()
	w := instance.testWorld()
	var entity world.BlockEntity
	waitFor(t, func() bool {
		name, ok := registry.BlockNameByState(w.BlockAt(x, y, z))
		if !ok || name != shulkerBoxTestBlockName {
			return false
		}
		got, err := w.BlockEntityAt(x, y, z)
		if err != nil || len(got.Items) != shulkerBoxSlots {
			return false
		}
		entity = got
		return true
	}, "潜影盒方块或方块实体没有就绪")
	return entity
}

// placeShulkerBoxBlock 在指定位置放置潜影盒方块并预置方块实体内容。
func placeShulkerBoxBlock(t *testing.T, instance *Server, x, y, z int, items []world.ContainerItem) {
	t.Helper()
	w := instance.testWorld()
	if !w.SetBlock(x, y, z, shulkerBoxTestState(t)) {
		t.Fatal("无法放置潜影盒方块")
	}
	if items == nil {
		return
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: shulkerBoxTestBlockEntityType(t),
		Items:  items,
	}); err != nil {
		t.Fatal(err)
	}
}

// TestShulkerComponentBreakStoresContentsInDrop 验证破坏有内容的潜影盒时把 27 槽
// 写进掉落物品的 container 组件（空槽保留位置，带组件物品的字段不丢失），
// 且方块实体随破坏清除（内容不残留在世界里）。
func TestShulkerComponentBreakStoresContentsInDrop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "survival"
	instance, conn := joinServer(t, cfg, "ShulkerBreaker")
	player := findSession(t, instance, "ShulkerBreaker")

	x, y, z := buildSpotNearSpawn(t, instance)
	contents := shulkerBoxTestContents(t)
	placeShulkerBoxBlock(t, instance, x, y, z, contents)

	// 潜影盒硬度 2、无需正确工具：400 tick 足够完成挖掘。
	breakBlockSurvivalTicks(t, conn, instance, player, x, y, z, 400)
	// 网络往返作为读循环屏障：破坏结算（含掉落生成）已在发送 /list 之前完成。
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	if got := instance.testWorld().BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("潜影盒未被破坏（state=%d）", got)
	}
	drops := shulkerBoxStacksInWorld(t, instance)
	if len(drops) != 1 {
		t.Fatalf("潜影盒掉落数量 = %d, want 1", len(drops))
	}
	dropped := drops[0]
	if dropped.Count != 1 {
		t.Fatalf("掉落物数量 = %d, want 1", dropped.Count)
	}
	slots, ok := dropped.ContainerContents()
	if !ok {
		t.Fatal("掉落物品缺少可解析的 container 组件")
	}
	if len(slots) != shulkerBoxSlots {
		t.Fatalf("container 组件槽位 = %d, want %d", len(slots), shulkerBoxSlots)
	}
	if countContainerComponentItems(t, dropped) != 4 {
		t.Fatalf("container 组件非空槽 = %d, want 4", countContainerComponentItems(t, dropped))
	}
	want := make([]item.Stack, shulkerBoxSlots)
	for i, slot := range contents {
		want[i] = stackFromContainer(slot)
	}
	for i := range want {
		if !want[i].Equal(slots[i]) {
			t.Fatalf("槽位 %d 内容 = %+v, want %+v", i, slots[i], want[i])
		}
	}
	// 内容已随掉落物离开：方块实体不得残留（否则同坐标重新放置会复制内容）。
	if count := countBlockEntities(t, instance, x, y, z); count != 0 {
		t.Fatalf("破坏后残留方块实体数量 = %d, want 0", count)
	}
	// 内容不散落成独立掉落物：世界里只有潜影盒本体这一个掉落物。
	instance.entityMu.Lock()
	dropCount := len(instance.items)
	instance.entityMu.Unlock()
	if dropCount != 1 {
		t.Fatalf("掉落物实体数量 = %d, want 1", dropCount)
	}
}

// TestShulkerComponentEmptyBoxDropHasNoComponent 验证空潜影盒破坏后不写 container
// 组件（组件缺失，而不是空列表）。
func TestShulkerComponentEmptyBoxDropHasNoComponent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "survival"
	instance, conn := joinServer(t, cfg, "ShulkerEmptyBox")
	player := findSession(t, instance, "ShulkerEmptyBox")

	x, y, z := buildSpotNearSpawn(t, instance)
	placeShulkerBoxBlock(t, instance, x, y, z, nil)

	breakBlockSurvivalTicks(t, conn, instance, player, x, y, z, 400)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	drops := shulkerBoxStacksInWorld(t, instance)
	if len(drops) != 1 {
		t.Fatalf("潜影盒掉落数量 = %d, want 1", len(drops))
	}
	if payload, present := drops[0].Component(item.ComponentContainer); present {
		t.Fatalf("空盒不应携带 container 组件（payload=%x）", payload)
	}
	if count := countBlockEntities(t, instance, x, y, z); count != 0 {
		t.Fatalf("破坏后残留方块实体数量 = %d, want 0", count)
	}
}

// TestShulkerComponentPlaceRestoresContents 验证放置携带 container 组件的潜影盒时
// 内容恢复为方块实体内容，且手持物品被消耗（不复制）。
func TestShulkerComponentPlaceRestoresContents(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "survival"
	instance, conn := joinServer(t, cfg, "ShulkerPlacer")
	player := findSession(t, instance, "ShulkerPlacer")

	x, y, z := buildSpotNearSpawn(t, instance)
	w := instance.testWorld()
	// 点击 (x, y-1, z) 的顶面放置到 (x, y, z)：先保证目标位置可替换、
	// 且点击面是玩家自建的实心方块。
	if !w.SetBlock(x, y-1, z, world.StoneBlock) || !w.SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("无法准备放置位置")
	}
	contents := shulkerBoxTestContents(t)
	slots := make([]item.Stack, shulkerBoxSlots)
	for i, slot := range contents {
		slots[i] = stackFromContainer(slot)
	}
	box, err := item.FromName(shulkerBoxTestBlockName, 1)
	if err != nil {
		t.Fatal(err)
	}
	box = box.WithContainerContents(slots)
	hotbarSlot := player.selectedHotbarSlot()
	player.inventory.Set(hotbarSlot, box)

	sendUseItemOn(t, conn, x, y-1, z, 1)
	entity := waitForShulkerBoxPlacement(t, instance, x, y, z)
	if !containerItemsEqual(entity.Items, contents) {
		t.Fatalf("放置恢复的内容不匹配: got %+v, want %+v", entity.Items, contents)
	}
	// 手持物品已被消耗（内容进入方块，不复制）。
	if got := player.inventory.Get(hotbarSlot); !got.IsEmpty() {
		t.Fatalf("放置后手持槽位 = %+v, want 空", got)
	}
	if drops := shulkerBoxStacksInWorld(t, instance); len(drops) != 0 {
		t.Fatalf("放置后不应产生掉落物，得到 %d", len(drops))
	}
}

// TestShulkerComponentBreakThenPlaceRoundTrip 验证 破坏（写组件）→ 放置（读组件）
// 的完整往返：内容逐槽一致，且源位置不留方块实体、掉落物只有潜影盒本体。
func TestShulkerComponentBreakThenPlaceRoundTrip(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "survival"
	instance, conn := joinServer(t, cfg, "ShulkerRoundTrip")
	player := findSession(t, instance, "ShulkerRoundTrip")

	x, y, z := buildSpotNearSpawn(t, instance)
	contents := shulkerBoxTestContents(t)
	placeShulkerBoxBlock(t, instance, x, y, z, contents)

	breakBlockSurvivalTicks(t, conn, instance, player, x, y, z, 400)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")

	drops := shulkerBoxStacksInWorld(t, instance)
	if len(drops) != 1 {
		t.Fatalf("潜影盒掉落数量 = %d, want 1", len(drops))
	}
	// 模拟拾取：直接把掉落物堆栈放回手持槽位（拾取本身由物品栏路径覆盖）。
	hotbarSlot := player.selectedHotbarSlot()
	player.inventory.Set(hotbarSlot, drops[0])
	// 掉落物已“被拾取”：移出世界，避免与放置结果重复计数。
	instance.entityMu.Lock()
	instance.items = nil
	instance.entityMu.Unlock()

	w := instance.testWorld()
	if !w.SetBlock(x, y-1, z, world.StoneBlock) {
		t.Fatal("无法准备放置位置")
	}
	sendUseItemOn(t, conn, x, y-1, z, 1)
	entity := waitForShulkerBoxPlacement(t, instance, x, y, z)
	if !containerItemsEqual(entity.Items, contents) {
		t.Fatalf("往返后内容不匹配: got %+v, want %+v", entity.Items, contents)
	}
	// 不复制：世界里没有多出来的潜影盒掉落物，手持槽位已消耗。
	if drops := shulkerBoxStacksInWorld(t, instance); len(drops) != 0 {
		t.Fatalf("往返后多出 %d 个潜影盒掉落物", len(drops))
	}
	if got := player.inventory.Get(hotbarSlot); !got.IsEmpty() {
		t.Fatalf("放置后手持槽位 = %+v, want 空", got)
	}
}

// TestShulkerComponentDropBlockItemUsedByPistonBreak 验证 dropBlockItem 这个
// 公共入口（玩家破坏与 piston.go 的 DESTROY 反应方块都调用它）会读走方块实体
// 内容并写进掉落物品组件，随后清空方块实体。
func TestShulkerComponentDropBlockItemUsedByPistonBreak(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()

	const px, py, pz = 5, 100, 5
	contents := shulkerBoxTestContents(t)
	placeShulkerBoxBlock(t, instance, px, py, pz, contents)
	// 活塞破坏路径：先 dropBlockItem（读内容），再 RemoveBlockEntity。
	instance.dropBlockItem(world.DimensionOverworld, shulkerBoxTestState(t), px, py, pz, item.Empty())
	if err := instance.testWorld().RemoveBlockEntity(px, py, pz); err != nil {
		t.Fatal(err)
	}

	drops := shulkerBoxStacksInWorld(t, instance)
	if len(drops) != 1 {
		t.Fatalf("潜影盒掉落数量 = %d, want 1", len(drops))
	}
	slots, ok := drops[0].ContainerContents()
	if !ok || len(slots) != shulkerBoxSlots {
		t.Fatalf("container 组件解析失败（ok=%v, 槽位=%d）", ok, len(slots))
	}
	want := make([]item.Stack, shulkerBoxSlots)
	for i, slot := range contents {
		want[i] = stackFromContainer(slot)
	}
	for i := range want {
		if !want[i].Equal(slots[i]) {
			t.Fatalf("槽位 %d 内容 = %+v, want %+v", i, slots[i], want[i])
		}
	}
	if entity, err := instance.testWorld().BlockEntityAt(px, py, pz); err != nil || !entity.Empty() {
		t.Fatalf("dropBlockItem 后不应残留方块实体: %+v (err=%v)", entity, err)
	}
}

// TestShulkerComponentFillDestroyCarriesContents 验证 /fill ... destroy 覆盖潜影盒
// 时内容写进掉落物品组件（与玩家破坏一致），而不是散落或丢失。
func TestShulkerComponentFillDestroyCarriesContents(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}

	const px, py, pz = 5, 100, 5
	contents := shulkerBoxTestContents(t)
	placeShulkerBoxBlock(t, instance, px, py, pz, contents)

	instance.handleCommand(player, "/fill 5 100 5 5 100 5 minecraft:stone destroy")

	if name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(px, py, pz)); !ok || name != "minecraft:stone" {
		t.Fatalf("/fill destroy 后方块 = %s (ok=%v), want minecraft:stone", name, ok)
	}
	drops := shulkerBoxStacksInWorld(t, instance)
	if len(drops) != 1 {
		t.Fatalf("潜影盒掉落数量 = %d, want 1", len(drops))
	}
	slots, ok := drops[0].ContainerContents()
	if !ok || len(slots) != shulkerBoxSlots {
		t.Fatalf("container 组件解析失败（ok=%v, 槽位=%d）", ok, len(slots))
	}
	want := make([]item.Stack, shulkerBoxSlots)
	for i, slot := range contents {
		want[i] = stackFromContainer(slot)
	}
	for i := range want {
		if !want[i].Equal(slots[i]) {
			t.Fatalf("槽位 %d 内容 = %+v, want %+v", i, slots[i], want[i])
		}
	}
	instance.entityMu.Lock()
	dropCount := len(instance.items)
	instance.entityMu.Unlock()
	if dropCount != 1 {
		t.Fatalf("掉落物实体数量 = %d, want 1（内容不得散落且不得重复）", dropCount)
	}
}

// TestShulkerComponentPayloadMatchesProtocol 锁定 container 组件负载与 protocol 的
// 约定一致：protocol 的组件解码器能完整解析我们写出的负载、客户端形态的
// Set Creative Mode Slot 解析接受同一份负载，且 item 侧往返可逆。
func TestShulkerComponentPayloadMatchesProtocol(t *testing.T) {
	boxID := registryItemID(t, shulkerBoxTestBlockName)
	box, err := item.FromName(shulkerBoxTestBlockName, 1)
	if err != nil {
		t.Fatal(err)
	}
	slots := make([]item.Stack, shulkerBoxSlots)
	slots[1] = item.Stack{ItemID: registryItemID(t, "minecraft:stone"), Count: 3}
	slots[9] = item.Stack{ItemID: registryItemID(t, "minecraft:diamond_sword"), Count: 1, Damage: 4, CustomName: "Keeper"}
	slots[17] = item.Stack{ItemID: registryItemID(t, "minecraft:leather_helmet"), Count: 1}.
		WithComponent(item.ComponentDyedColor, []byte{0x11, 0x22, 0x33, 0x00})
	withContents := box.WithContainerContents(slots)
	payload, present := withContents.Component(item.ComponentContainer)
	if !present {
		t.Fatal("写出后缺少 container 组件")
	}

	// 1) protocol 的组件解码器必须完整吃掉我们写出的负载（同一份长度规则）。
	end, err := protocol.DecodeComponentPayload(payload, 0, item.ComponentContainer)
	if err != nil {
		t.Fatalf("protocol 无法解析 container 负载: %v", err)
	}
	if end != len(payload) {
		t.Fatalf("protocol 解析到 %d 字节，负载共 %d 字节", end, len(payload))
	}

	// 2) 客户端形态（Set Creative Mode Slot）的解析接受同一份负载并保留原始数据。
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetCreativeSlot)
	packet = append(packet, 0, 36) // 槽位（int16 大端）
	packet = protocol.AppendVarInt(packet, 1)
	packet = protocol.AppendVarInt(packet, boxID)
	packet = protocol.AppendVarInt(packet, 1) // 一个组件
	packet = protocol.AppendVarInt(packet, 0) // 移除的组件数
	packet = protocol.AppendVarInt(packet, item.ComponentContainer)
	packet = append(packet, payload...)
	creativeSlot, err := protocol.ParseSetCreativeSlot(packet)
	if err != nil {
		t.Fatalf("ParseSetCreativeSlot 拒绝 container 负载: %v", err)
	}
	if len(creativeSlot.Components) != 1 || creativeSlot.Components[0].ID != item.ComponentContainer {
		t.Fatalf("解析出的组件 = %+v", creativeSlot.Components)
	}
	if !bytes.Equal(creativeSlot.Components[0].Data, payload) {
		t.Fatal("ParseSetCreativeSlot 保留的 container 负载与写出内容不一致")
	}

	// 3) item 侧往返：解析结果与写出的槽位一致（原始负载组件按字节保留）。
	back, ok := withContents.ContainerContents()
	if !ok {
		t.Fatal("ContainerContents 无法解析自己写出的负载")
	}
	if len(back) != shulkerBoxSlots {
		t.Fatalf("往返槽位 = %d, want %d", len(back), shulkerBoxSlots)
	}
	for i := range slots {
		if !slots[i].Equal(back[i]) {
			t.Fatalf("往返槽位 %d = %+v, want %+v", i, back[i], slots[i])
		}
	}

	// 4) 空盒不写组件。
	if _, present := box.WithContainerContents(make([]item.Stack, shulkerBoxSlots)).Component(item.ComponentContainer); present {
		t.Fatal("空内容不应写出 container 组件")
	}
}

// TestShulkerComponentPayloadBoundaries 验证 container 负载的边界：截断负载、
// 移除组件列表非空、嵌套深度超限都返回 ok=false（不 panic、不无界递归）。
func TestShulkerComponentPayloadBoundaries(t *testing.T) {
	box, err := item.FromName(shulkerBoxTestBlockName, 1)
	if err != nil {
		t.Fatal(err)
	}
	slots := make([]item.Stack, shulkerBoxSlots)
	slots[0] = item.Stack{ItemID: registryItemID(t, "minecraft:stone"), Count: 1}
	valid, present := box.WithContainerContents(slots).Component(item.ComponentContainer)
	if !present {
		t.Fatal("缺少 container 组件")
	}

	truncated := item.Empty().WithComponent(item.ComponentContainer, valid[:len(valid)-1])
	if _, ok := truncated.ContainerContents(); ok {
		t.Fatal("截断的 container 负载应解析失败")
	}

	// 移除组件列表非空：本服务器从不写出，出现时拒绝而不是忽略。
	corrupt := protocol.AppendVarInt(nil, 1)    // 一个槽位
	corrupt = protocol.AppendVarInt(corrupt, 1) // 数量
	corrupt = protocol.AppendVarInt(corrupt, registryItemID(t, "minecraft:stone"))
	corrupt = protocol.AppendVarInt(corrupt, 0) // 添加的组件数
	corrupt = protocol.AppendVarInt(corrupt, 1) // 移除的组件数
	corrupt = protocol.AppendVarInt(corrupt, 3)
	if _, ok := item.Empty().WithComponent(item.ComponentContainer, corrupt).ContainerContents(); ok {
		t.Fatal("非空移除组件列表应解析失败")
	}

	// 嵌套深度：两层可解析，超过上限应失败（不 panic）。
	nested := box.WithContainerContents(slots)
	for i := 0; i < 1; i++ {
		nested = box.WithContainerContents([]item.Stack{nested})
	}
	if _, ok := nested.ContainerContents(); !ok {
		t.Fatal("两层嵌套 container 应可解析")
	}
	deep := box.WithContainerContents(slots)
	for i := 0; i < 12; i++ {
		deep = box.WithContainerContents([]item.Stack{deep})
	}
	if _, ok := deep.ContainerContents(); ok {
		t.Fatal("超过深度上限的嵌套 container 应解析失败")
	}
}

// TestShulkerComponentPersistsThroughPlayerRecord 验证带 container 组件的
// 潜影盒在 players.json 记录序列化/恢复路径中逐字节保留，嵌套物品的组件
// 不丢失（与玩家物品栏持久化共用 playerRecordFromSession/applyPlayerRecord）。
func TestShulkerComponentPersistsThroughPlayerRecord(t *testing.T) {
	slots := make([]item.Stack, shulkerBoxSlots)
	potion := testStack(t, "minecraft:potion", 1)
	potion.PotionID = 3
	bundle := testStack(t, "minecraft:bundle", 1).WithBundleContents([]item.Stack{
		testStack(t, "minecraft:stone", 2),
		potion,
	})
	slots[0] = bundle
	sword := testStack(t, "minecraft:diamond_sword", 1)
	sword.Damage = 7
	slots[7] = sword
	box := testStack(t, shulkerBoxTestBlockName, 1).WithContainerContents(slots)

	player := &session{name: "ContainerRecord"}
	player.inventory.Set(0, box)
	record := playerRecordFromSession(player)
	restored := &session{}
	restored.applyPlayerRecord(record)

	got := restored.inventory.Get(0)
	if got.ItemID != box.ItemID || got.Count != 1 {
		t.Fatalf("恢复物品 = %+v, want 潜影盒", got)
	}
	gotSlots, ok := got.ContainerContents()
	if !ok || len(gotSlots) != shulkerBoxSlots {
		t.Fatalf("恢复 container 组件失败: ok=%v slots=%d", ok, len(gotSlots))
	}
	for i := range slots {
		if !slots[i].Equal(gotSlots[i]) {
			t.Fatalf("槽位 %d 恢复 = %+v, want %+v", i, gotSlots[i], slots[i])
		}
	}
}

// TestShulkerComponentPersistsThroughItemEntity 验证带 container 组件的潜影盒
// 掉落物随 entities.json 保存并在重启后恢复，嵌套组件保持一致。
func TestShulkerComponentPersistsThroughItemEntity(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	slots := make([]item.Stack, shulkerBoxSlots)
	slots[3] = testStack(t, "minecraft:stone", 12)
	slots[9] = testStack(t, "minecraft:bundle", 1).WithBundleContents([]item.Stack{
		testStack(t, "minecraft:dirt", 4),
	})
	box := testStack(t, shulkerBoxTestBlockName, 1).WithContainerContents(slots)
	spawnX, spawnY, spawnZ := first.spawnPositionFor(world.DimensionOverworld)
	if first.spawnItem(world.DimensionOverworld, box, spawnX+1, spawnY, spawnZ+1, 0, 0, 0, 0) == nil {
		t.Fatal("spawnItem 失败")
	}
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	var restored *itemEntity
	for _, e := range second.items {
		restored = e
		break
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatal("掉落物未从 entities.json 恢复")
	}
	gotSlots, ok := restored.Stack.ContainerContents()
	if !ok || len(gotSlots) != shulkerBoxSlots {
		t.Fatalf("恢复 container 组件失败: ok=%v slots=%d", ok, len(gotSlots))
	}
	for i := range slots {
		if !slots[i].Equal(gotSlots[i]) {
			t.Fatalf("槽位 %d 恢复 = %+v, want %+v", i, gotSlots[i], slots[i])
		}
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// Allay 复制测试：跳舞（附近唱片机播放）时给紫水晶碎片复制一只 Allay，
// 消耗碎片并设置冷却。

// TestAllayDuplicatesWithAmethyst 验证复制成功与冷却。
func TestAllayDuplicatesWithAmethyst(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	w := instance.testWorld()
	jukebox, ok := jukeboxState(true)
	if !ok || !w.SetBlock(8, groundY+1, 8, jukebox) {
		t.Fatal("无法放置播放中的唱片机")
	}
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 9.0, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	player := trialChamberTestPlayer(t, instance, 9.0, float64(groundY+1), 9.5)
	shard, err := item.FromName("minecraft:amethyst_shard", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), shard)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: allay.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if count := countMobsOfKind(instance, mobAllay); count != 2 {
		t.Fatalf("复制后 Allay 数量 = %d, want 2", count)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); !got.IsEmpty() {
		t.Fatalf("复制后紫水晶碎片未消耗：%+v", got)
	}
	instance.entityMu.Lock()
	cooldown := allay.DuplicationCooldown
	instance.entityMu.Unlock()
	if cooldown != allayDuplicationCooldownTicks {
		t.Fatalf("Allay 复制冷却 = %d, want %d", cooldown, allayDuplicationCooldownTicks)
	}
	// 唱片机方块确认仍在（避免辅助函数误用）。
	if name, _ := registry.BlockNameByState(w.BlockAt(8, groundY+1, 8)); name != "minecraft:jukebox" {
		t.Fatalf("唱片机 = %s, want jukebox", name)
	}
}

// TestAllayCarriesAndDropsItem 验证给予物品后 40 tick 投递。
func TestAllayCarriesAndDropsItem(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)
	stick, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), stick)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: allay.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	instance.entityMu.Lock()
	held := !allay.AllayHeld.IsEmpty()
	instance.entityMu.Unlock()
	if !held {
		t.Fatal("Allay 没有接过物品")
	}
	// 玩家移开，避免投递后被立刻捡起。
	player.setPlayerPosition(40.5, float64(groundY+1), 40.5, 0, 0)
	for i := 0; i < 45; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	dropped := int32(0)
	for _, entity := range instance.items {
		if name, _ := registry.ItemName(entity.Stack.ItemID); name == "minecraft:stick" {
			dropped += entity.Stack.Count
		}
	}
	instance.entityMu.Unlock()
	if dropped == 0 {
		t.Fatal("Allay 投递后没有生成掉落物")
	}
}

// allayTestGroundCount 返回地面上指定物品的总数量（累加所有掉落物的堆叠数）。
func allayTestGroundCount(instance *Server, name string) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	total := int32(0)
	for _, entity := range instance.items {
		if itemName, _ := registry.ItemName(entity.Stack.ItemID); itemName == name {
			total += entity.Stack.Count
		}
	}
	return total
}

// allayTestHeld 返回 Allay 当前携带物品的副本。
func allayTestHeld(instance *Server, allay *mob) item.Stack {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return allay.AllayHeld
}

// allayTestTargetID 返回 Allay 当前拾取目标（掉落物实体 ID，0 表示没有目标）。
func allayTestTargetID(instance *Server, allay *mob) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return allay.AllayTargetID
}

// allayTestMove 返回 Allay 当前位置/朝向的副本。
func allayTestMove(instance *Server, allay *mob) pendingMove {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return pendingMove{
		id: allay.ID, dim: allay.Dim,
		x: allay.X, y: allay.Y, z: allay.Z, yaw: allay.Yaw, pitch: allay.Pitch,
	}
}

// allayTestTickUntilHeld 推进 tick 直到 Allay 携带物品（最多 maxTicks tick），
// 返回实际用掉的 tick 数；超时视为测试失败。
func allayTestTickUntilHeld(t *testing.T, instance *Server, allay *mob, maxTicks int) int {
	t.Helper()
	for ticks := 1; ticks <= maxTicks; ticks++ {
		instance.tick()
		if held := allayTestHeld(instance, allay); !held.IsEmpty() {
			return ticks
		}
	}
	t.Fatalf("Allay 在 %d tick 内没有拾取掉落物", maxTicks)
	return 0
}

// allayTestBroadcastMove 报告测试会话的写缓冲里是否收到了 Allay 当前位置的
// Entity Position Sync：用于验证飞行位置确实经 tickMobs 的移动广播路径同步给
// 客户端，而不是只改服务端坐标。
func allayTestBroadcastMove(t *testing.T, player *session, allay *mob) bool {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	move := allayTestMove(player.server, allay)
	packet := protocol.EncodeEntityPositionSync(move.id, move.x, move.y, move.z, 0, 0, 0, move.yaw, move.pitch, true)
	return bytes.Contains(buffer.Bytes(), packet)
}

// TestAllayPicksUpNearbyItem 验证空手 Allay 主动拾取范围内最近的掉落物：
// 掉落物从 s.items 移除（不复制物品），整堆转入携带字段。
func TestAllayPicksUpNearbyItem(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 3)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, stick, 10.5, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成掉落物失败")
	}
	// 掉落物在 2 格外：Allay 先飞过去，靠近到拾取距离后才收起物品。
	if ticks := allayTestTickUntilHeld(t, instance, allay, 40); ticks < 2 {
		t.Fatalf("2 格外的物品只用了 %d tick 就拾取，缺少飞行接近过程", ticks)
	}
	held := allayTestHeld(instance, allay)
	if name, _ := registry.ItemName(held.ItemID); held.IsEmpty() || name != "minecraft:stick" {
		t.Fatalf("Allay 没有拾取木棍：%+v", held)
	}
	if held.Count != 3 {
		t.Fatalf("携带数量 = %d, want 3", held.Count)
	}
	if ground := allayTestGroundCount(instance, "minecraft:stick"); ground != 0 {
		t.Fatalf("地面木棍 = %d, want 0（拾取后必须删除掉落物实体）", ground)
	}
}

// TestAllayFliesTowardItemBeforePickup 验证可见的飞行接近：目标在 5 格外时
// 第一 tick 不拾取、位置向目标靠近，且移动经 tickMobs 的位置同步广播给客户端；
// 继续飞行十几 tick 后才在拾取距离内收起整堆物品。
func TestAllayFliesTowardItemBeforePickup(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 3)
	if err != nil {
		t.Fatal(err)
	}
	// 目标在 +X 方向 5 格处（8.5 → 13.5）。
	target := instance.spawnItem(world.DimensionOverworld, stick, 13.5, float64(groundY+1), 8.5, 0, 0, 0, 0)
	if target == nil {
		t.Fatal("生成掉落物失败")
	}
	// 直接推进 tickMobs：掉落物不参与本调用，位置固定，便于核对每 tick 的步长。
	// 一名玩家在旁接收位置同步广播。
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)
	instance.tickMobs([]*session{player})
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("5 格外的物品在第一 tick 就被拾取：%+v", held)
	}
	if ground := allayTestGroundCount(instance, "minecraft:stick"); ground != 3 {
		t.Fatalf("地面木棍 = %d, want 3（拾取前不得删除掉落物）", ground)
	}
	if got := allayTestTargetID(instance, allay); got != target.ID {
		t.Fatalf("目标 = %d, want %d（最近且已过拾取延迟的掉落物）", got, target.ID)
	}
	first := allayTestMove(instance, allay)
	if step := first.x - 8.5; math.Abs(step-allayFlySpeed) > 1e-6 {
		t.Fatalf("第一 tick 的飞行步长 = %v, want %v", step, allayFlySpeed)
	}
	if math.Abs(first.z-8.5) > 1e-6 || math.Abs(first.y-float64(groundY+1)) > 1e-6 {
		t.Fatalf("飞行方向偏离目标：位置 = (%v, %v, %v)", first.x, first.y, first.z)
	}
	if !allayTestBroadcastMove(t, player, allay) {
		t.Fatal("飞行位置没有经 tickMobs 的移动广播同步给客户端")
	}
	ticks := 0
	for ; ticks < 40 && allayTestHeld(instance, allay).IsEmpty(); ticks++ {
		instance.tickMobs([]*session{player})
	}
	held := allayTestHeld(instance, allay)
	if name, _ := registry.ItemName(held.ItemID); held.IsEmpty() || name != "minecraft:stick" || held.Count != 3 {
		t.Fatalf("接近后没有拾取整堆木棍：%+v", held)
	}
	if ticks < 10 {
		t.Fatalf("5 格目标只飞了 %d tick 就拾取，接近过程过短", ticks)
	}
	if ground := allayTestGroundCount(instance, "minecraft:stick"); ground != 0 {
		t.Fatalf("地面木棍 = %d, want 0（拾取后必须删除掉落物实体）", ground)
	}
	if got := allayTestTargetID(instance, allay); got != 0 {
		t.Fatalf("拾取后目标 = %d, want 0", got)
	}
}

// TestAllayClearsVanishedTarget 验证目标掉落物先消失（被其他拾取方拿走/过期）
// 时清除旧目标、不删除其他掉落物，并重新选择范围内最近的剩余掉落物。
func TestAllayClearsVanishedTarget(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 3)
	if err != nil {
		t.Fatal(err)
	}
	dirt, err := item.FromName("minecraft:dirt", 2)
	if err != nil {
		t.Fatal(err)
	}
	near := instance.spawnItem(world.DimensionOverworld, stick, 12.5, float64(groundY+1), 8.5, 0, 0, 0, 0)
	if near == nil {
		t.Fatal("生成掉落物失败")
	}
	far := instance.spawnItem(world.DimensionOverworld, dirt, 13.5, float64(groundY+1), 8.5, 0, 0, 0, 0)
	if far == nil {
		t.Fatal("生成掉落物失败")
	}
	instance.tickMobs(nil)
	if got := allayTestTargetID(instance, allay); got != near.ID {
		t.Fatalf("目标 = %d, want 最近的木棍 %d", got, near.ID)
	}
	// 模拟目标在飞行途中消失（被其他拾取方拿走/过期）。
	instance.entityMu.Lock()
	delete(instance.items, near.ID)
	instance.entityMu.Unlock()
	instance.tickMobs(nil)
	if got := allayTestTargetID(instance, allay); got == near.ID {
		t.Fatalf("目标消失后仍保留旧目标 %d", near.ID)
	} else if got != far.ID {
		t.Fatalf("清除旧目标后的新目标 = %d, want 泥土 %d", got, far.ID)
	}
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("目标消失却拾取了物品：%+v", held)
	}
	if ground := allayTestGroundCount(instance, "minecraft:dirt"); ground != 2 {
		t.Fatalf("地面泥土 = %d, want 2（不得删除其他掉落物）", ground)
	}
}

// TestAllayClearsTargetOutOfRadius 验证目标超出 allayPickupRadius 后清除目标，
// 既不再追也不删除掉落物。
func TestAllayClearsTargetOutOfRadius(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 3)
	if err != nil {
		t.Fatal(err)
	}
	target := instance.spawnItem(world.DimensionOverworld, stick, 12.5, float64(groundY+1), 8.5, 0, 0, 0, 0)
	if target == nil {
		t.Fatal("生成掉落物失败")
	}
	instance.tickMobs(nil)
	if got := allayTestTargetID(instance, allay); got != target.ID {
		t.Fatalf("目标 = %d, want %d", got, target.ID)
	}
	// 目标被水流/爆炸冲远到 10 格外。
	instance.entityMu.Lock()
	target.X = allay.X + 10
	instance.entityMu.Unlock()
	before := allayTestMove(instance, allay)
	instance.tickMobs(nil)
	if got := allayTestTargetID(instance, allay); got != 0 {
		t.Fatalf("目标超出半径后仍保留目标 %d", got)
	}
	after := allayTestMove(instance, allay)
	if after.x != before.x || after.y != before.y || after.z != before.z {
		t.Fatalf("目标超出半径后仍在移动：%+v → %+v", before, after)
	}
	if ground := allayTestGroundCount(instance, "minecraft:stick"); ground != 3 {
		t.Fatalf("地面木棍 = %d, want 3", ground)
	}
}

// TestAllayDeliversPickedUpItem 验证拾取的物品走同一 40 tick 投递路径：
// 投递后地面恢复原数量，且量不变（不复制、不丢失）。
func TestAllayDeliversPickedUpItem(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 3)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, stick, 10.5, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成掉落物失败")
	}
	allayTestTickUntilHeld(t, instance, allay, 40)
	if held := allayTestHeld(instance, allay); held.Count != 3 {
		t.Fatalf("携带数量 = %d, want 3", held.Count)
	}
	// 拾取后 40 tick 投递。
	for i := 0; i < 40; i++ {
		instance.tick()
	}
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("投递后仍在携带：%+v", held)
	}
	if ground := allayTestGroundCount(instance, "minecraft:stick"); ground != 3 {
		t.Fatalf("投递后地面木棍 = %d, want 3", ground)
	}
}

// TestAllayKeepsSingleHeldStack 验证携带期间不再拾取第二份掉落物。
func TestAllayKeepsSingleHeldStack(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	near, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	far, err := item.FromName("minecraft:dirt", 2)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, near, 9.5, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成近处掉落物失败")
	}
	if instance.spawnItem(world.DimensionOverworld, far, 10.5, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成远处掉落物失败")
	}
	allayTestTickUntilHeld(t, instance, allay, 40)
	held := allayTestHeld(instance, allay)
	if name, _ := registry.ItemName(held.ItemID); name != "minecraft:stick" || held.Count != 1 {
		t.Fatalf("携带 = %+v, want 1 个木棍（最近的掉落物）", held)
	}
	if target := allayTestTargetID(instance, allay); target != 0 {
		t.Fatalf("携带物品时仍有拾取目标 %d, want 0", target)
	}
	// 再推进若干 tick：携带中的 Allay 不得拾取泥土。
	for i := 0; i < 5; i++ {
		instance.tick()
	}
	if held := allayTestHeld(instance, allay); held.Count != 1 {
		t.Fatalf("携带数量 = %d, want 1（携带期间不得再拾取）", held.Count)
	}
	if ground := allayTestGroundCount(instance, "minecraft:dirt"); ground != 2 {
		t.Fatalf("地面泥土 = %d, want 2", ground)
	}
}

// TestAllayDoesNotRepickDeliveredItem 验证投递后的拾取冷却：Allay 不会立刻
// 把自己刚投递的物品又捡起来。
func TestAllayDoesNotRepickDeliveredItem(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, stick, 10.5, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成掉落物失败")
	}
	allayTestTickUntilHeld(t, instance, allay, 40)
	if held := allayTestHeld(instance, allay); held.IsEmpty() {
		t.Fatal("Allay 没有拾取掉落物")
	}
	// 拾取后 40 tick 投递。
	for i := 0; i < 40; i++ {
		instance.tick()
	}
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("投递后仍在携带：%+v", held)
	}
	// 投递后 20 tick（冷却期内）：不得重新拾取。
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("投递后立刻重新拾取：%+v", held)
	}
	if ground := allayTestGroundCount(instance, "minecraft:stick"); ground != 1 {
		t.Fatalf("地面木棍 = %d, want 1", ground)
	}
	// 冷却本身确实生效（不只是掉落物的拾取延迟在挡）。
	instance.entityMu.Lock()
	cooldown := allay.AllayPickupCooldown
	instance.entityMu.Unlock()
	if cooldown <= 0 {
		t.Fatalf("投递后拾取冷却 = %d, want > 0", cooldown)
	}
}

// TestAllayDropsHeldItemOnDeath 验证携带中的 Allay 死亡时物品掉回地面。
func TestAllayDropsHeldItemOnDeath(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 2)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, stick, 10.5, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成掉落物失败")
	}
	allayTestTickUntilHeld(t, instance, allay, 40)
	if held := allayTestHeld(instance, allay); held.Count != 2 {
		t.Fatalf("携带数量 = %d, want 2", held.Count)
	}
	instance.entityMu.Lock()
	allay.Dead = true
	instance.entityMu.Unlock()
	instance.tick()
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("死亡后仍携带：%+v", held)
	}
	if ground := allayTestGroundCount(instance, "minecraft:stick"); ground != 2 {
		t.Fatalf("死亡掉落后地面木棍 = %d, want 2", ground)
	}
}

// TestAllayIgnoresOtherDimensionItem 验证 Allay 不会把另一个维度的掉落物
// 选作目标（实体坐标相同也不行）。
func TestAllayIgnoresOtherDimensionItem(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	stick, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionNether, stick, 9.5, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成掉落物失败")
	}
	instance.tickMobs(nil)
	if got := allayTestTargetID(instance, allay); got != 0 {
		t.Fatalf("Allay 选中了另一个维度的掉落物：target=%d", got)
	}
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("Allay 拾取了另一个维度的掉落物：%+v", held)
	}
}

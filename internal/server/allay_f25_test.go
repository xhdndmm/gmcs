//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件覆盖 Allay 的 5 项独立行为（1.21.11 Allay/AllayAi 反编译依据）：
//  1. LIKED_PLAYER 记忆：玩家给物品时记录 UUID，liked_player 近战免伤；
//  2. 投递优先交给 liked_player；
//  3. 复制冷却 6000 tick、3 个爱心粒子、冷却随 entities.json 持久化；
//  4. 携带物品同步到主手装备槽（生成/跟踪元数据与状态变化广播）；
//  5. 携带时只合并同类堆叠（原版 wantsToPickUp）、投递后 60 tick 拾取冷却。
// 测试名与辅助函数统一使用 f25Allay 前缀，便于本批回归筛选。

// f25AllayTestPlayer 创建带指定非零 UUID 的测试会话并加入在线列表。
// 两个玩家同时参与投递测试时必须使用不同 UUID，否则 players 映射会互相覆盖。
func f25AllayTestPlayer(t *testing.T, instance *Server, uuidByte byte, x, y, z float64) *session {
	t.Helper()
	player := trialChamberTestPlayer(t, instance, x, y, z)
	player.uuid = [16]byte{uuidByte}
	f20AllayTestRegisterPlayer(t, instance, player)
	return player
}

// f25AllayTestGive 把 1 个指定物品放进玩家快捷栏并右键 Allay。
func f25AllayTestGive(t *testing.T, instance *Server, player *session, allay *mob, name string) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: allay.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	return stack
}

// f25AllayTestSetHeld 覆盖 Allay 的携带物品（测试辅助）。
func f25AllayTestSetHeld(instance *Server, allay *mob, stack item.Stack, ticks int) {
	instance.entityMu.Lock()
	allay.AllayHeld = stack
	allay.AllayHeldTicks = ticks
	instance.entityMu.Unlock()
}

// f25AllayTestSetHeldTicks 覆盖 Allay 的剩余投递 tick（测试辅助）。
func f25AllayTestSetHeldTicks(instance *Server, allay *mob, ticks int) {
	instance.entityMu.Lock()
	allay.AllayHeldTicks = ticks
	instance.entityMu.Unlock()
}

// f25AllayTestEquipmentPacket 返回 Allay 当前携带物品对应的主手装备包。
func f25AllayTestEquipmentPacket(instance *Server, allay *mob) []byte {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return allayHeldEquipmentMetadata(allay)
}

// f25AllayTestBufferContains 报告测试会话写缓冲是否包含指定包。
func f25AllayTestBufferContains(t *testing.T, player *session, packet []byte) bool {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	return bytes.Contains(buffer.Bytes(), packet)
}

// f25AllayTestInventoryCount 返回玩家物品栏中指定物品的总数量。
func f25AllayTestInventoryCount(player *session, name string) int32 {
	total := int32(0)
	for slot := item.SlotHotbarStart; slot <= item.SlotMainEnd; slot++ {
		stack := player.inventory.Get(slot)
		if itemName, _ := registry.ItemName(stack.ItemID); !stack.IsEmpty() && itemName == name {
			total += stack.Count
		}
	}
	return total
}

// f25AllayTestMobs 返回当前所有 Allay 的快照（含冷却）。
func f25AllayTestMobs(instance *Server) []*mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var allays []*mob
	for _, candidate := range instance.mobs {
		if candidate.Kind == mobAllay {
			allays = append(allays, candidate)
		}
	}
	return allays
}

// TestF25AllayLikedPlayerRecordedOnGive 验证玩家给物品时写入 LIKED_PLAYER
// 记忆（UUID），并立即把主手装备同步给客户端。
func TestF25AllayLikedPlayerRecordedOnGive(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	player := f25AllayTestPlayer(t, instance, 1, 9.5, float64(groundY+1), 8.5)
	f25AllayTestGive(t, instance, player, allay, "minecraft:stick")

	instance.entityMu.Lock()
	liked, likedSet := allay.AllayLikedPlayer, allay.AllayLikedPlayerSet
	held := allay.AllayHeld
	instance.entityMu.Unlock()
	if !likedSet || liked != player.uuid {
		t.Fatalf("LIKED_PLAYER = %x (set=%v), want %x", liked, likedSet, player.uuid)
	}
	if held.IsEmpty() || held.Count != 1 {
		t.Fatalf("Allay 没有接过物品：%+v", held)
	}
	want := f25AllayTestEquipmentPacket(instance, allay)
	if !f25AllayTestBufferContains(t, player, want) {
		t.Fatal("玩家给予物品后没有广播主手装备包")
	}
}

// TestF25AllayLikedPlayerNotSetByGroundPickup 验证从地面拾取物品不会写入
// LIKED_PLAYER（只有玩家交互分支才设置）。
func TestF25AllayLikedPlayerNotSetByGroundPickup(t *testing.T) {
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
	if instance.spawnItem(world.DimensionOverworld, stick, 10.0, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成掉落物失败")
	}
	allayTestTickUntilHeld(t, instance, allay, 40)
	instance.entityMu.Lock()
	likedSet := allay.AllayLikedPlayerSet
	instance.entityMu.Unlock()
	if likedSet {
		t.Fatal("地面拾取写入了 LIKED_PLAYER，只有玩家交互才应设置")
	}
}

// TestF25AllayDeliversToLikedPlayer 验证投递优先交给 liked_player：更近的
// 非 liked 玩家不会抢走物品。
func TestF25AllayDeliversToLikedPlayer(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	// liked 玩家在 2 格外，非 liked 玩家在 0.5 格外：若没有偏好，近的会先收到。
	liked := f25AllayTestPlayer(t, instance, 1, 10.5, float64(groundY+1), 8.5)
	closer := f25AllayTestPlayer(t, instance, 2, 9.0, float64(groundY+1), 8.5)
	f25AllayTestGive(t, instance, liked, allay, "minecraft:stick")
	f25AllayTestSetHeldTicks(instance, allay, 1)

	instance.tick()

	if got := f25AllayTestInventoryCount(liked, "minecraft:stick"); got != 1 {
		t.Fatalf("liked_player 收到木棍 = %d, want 1", got)
	}
	if got := f25AllayTestInventoryCount(closer, "minecraft:stick"); got != 0 {
		t.Fatalf("更近的非 liked 玩家收到木棍 = %d, want 0", got)
	}
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("投递后 Allay 仍携带 %+v", held)
	}
}

// TestF25AllayLikedPlayerMeleeImmunity 验证 liked_player 的近战伤害被拒绝：
// 生命值不变且不进入受击无敌帧；其他玩家仍能正常造成伤害。
func TestF25AllayLikedPlayerMeleeImmunity(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	liked := f25AllayTestPlayer(t, instance, 1, 9.5, float64(groundY+1), 8.5)
	other := f25AllayTestPlayer(t, instance, 2, 9.0, float64(groundY+1), 8.5)
	f25AllayTestGive(t, instance, liked, allay, "minecraft:stick")

	instance.entityMu.Lock()
	before := allay.Health
	instance.entityMu.Unlock()
	instance.handleAttack(liked, allay.ID)
	instance.entityMu.Lock()
	afterLiked, cooldown := allay.Health, allay.HurtCooldown
	instance.entityMu.Unlock()
	if afterLiked != before {
		t.Fatalf("liked_player 攻击后生命 = %v, want %v", afterLiked, before)
	}
	if cooldown != 0 {
		t.Fatalf("liked_player 攻击后受击冷却 = %d, want 0", cooldown)
	}

	instance.handleAttack(other, allay.ID)
	instance.entityMu.Lock()
	afterOther := allay.Health
	instance.entityMu.Unlock()
	if afterOther >= before {
		t.Fatalf("非 liked 玩家攻击后生命 = %v, want < %v（伤害未被处理）", afterOther, before)
	}
}

// TestF25AllayDuplicationVanillaCooldownAndHearts 验证复制使用原版常量：
// DuplicationCooldown=6000、爱心粒子=3，且冷却期间不会再次复制。
func TestF25AllayDuplicationVanillaCooldownAndHearts(t *testing.T) {
	if allayDuplicationCooldownTicks != 6000 {
		t.Fatalf("DUPLICATION_COOLDOWN_TICKS = %d, want 6000（1.21.11 Allay.cz）",
			allayDuplicationCooldownTicks)
	}
	if allayDuplicationHeartParticles != 3 {
		t.Fatalf("NUM_OF_DUPLICATION_HEARTS = %d, want 3（1.21.11 Allay.cA）",
			allayDuplicationHeartParticles)
	}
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
	player := f25AllayTestPlayer(t, instance, 1, 9.5, float64(groundY+1), 9.5)
	shard, err := item.FromName("minecraft:amethyst_shard", 2)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), shard)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: allay.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})

	allays := f25AllayTestMobs(instance)
	if len(allays) != 2 {
		t.Fatalf("复制后 Allay 数量 = %d, want 2", len(allays))
	}
	instance.entityMu.Lock()
	for _, candidate := range allays {
		if candidate.DuplicationCooldown != allayDuplicationCooldownTicks {
			instance.entityMu.Unlock()
			t.Fatalf("复制冷却 = %d, want %d", candidate.DuplicationCooldown,
				allayDuplicationCooldownTicks)
		}
	}
	instance.entityMu.Unlock()

	// 爱心粒子：原版 handleEntityEvent(18) 播放 NUM_OF_DUPLICATION_HEARTS 次。
	particleID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:heart")
	if !ok {
		t.Fatal("注册表缺少 minecraft:heart 粒子")
	}
	heart := protocol.EncodeLevelParticles(9.0, float64(groundY+2), 8.5,
		0.5, 0.5, 0.5, 0, allayDuplicationHeartParticles, particleID, false)
	if !f25AllayTestBufferContains(t, player, heart) {
		t.Fatal("复制没有广播 3 个爱心粒子")
	}

	// 冷却中再次给紫水晶碎片：只作为携带物品接过来，不再生成第三只。
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: allay.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := len(f25AllayTestMobs(instance)); got != 2 {
		t.Fatalf("冷却中再次交互后 Allay 数量 = %d, want 2", got)
	}
	instance.entityMu.Lock()
	held := allay.AllayHeld
	instance.entityMu.Unlock()
	if held.IsEmpty() || held.Count != 1 {
		t.Fatalf("冷却中交互没有接过 1 个紫水晶碎片：%+v", held)
	}
}

// TestF25AllayDuplicationCooldownPersistence 验证复制冷却随 entities.json
// 恢复，并把越界值限制在 [0, 6000]。
func TestF25AllayDuplicationCooldownPersistence(t *testing.T) {
	cases := []struct {
		name  string
		saved int
		want  int
	}{
		{name: "f25AllayRunning", saved: 1234, want: 1234},
		{name: "f25AllayClamped", saved: 9000, want: allayDuplicationCooldownTicks},
		{name: "f25AllayReady", saved: 0, want: 0},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			first, cfg := f20AllayTestPersistenceServer(t)
			spawnX, spawnY, spawnZ := first.spawnPositionFor(world.DimensionOverworld)
			allay := first.addMob(world.DimensionOverworld, mobAllay, spawnX+1, spawnY, spawnZ+1)
			if allay == nil {
				t.Fatal("生成 Allay 失败")
			}
			first.entityMu.Lock()
			allay.DuplicationCooldown = testCase.saved
			first.entityMu.Unlock()

			second := f20AllayTestRestart(t, first, cfg)
			restored := f20AllayTestMobByKind(t, second, mobAllay)
			second.entityMu.Lock()
			got := restored.DuplicationCooldown
			second.entityMu.Unlock()
			if got != testCase.want {
				t.Fatalf("恢复的复制冷却 = %d, want %d", got, testCase.want)
			}
		})
	}
}

// TestF25AllayHeldItemEquipmentSync 验证携带物品在主手装备槽同步：玩家给予
// 时立即广播、迟到跟踪/生成元数据包含、投递后广播空手清除。
func TestF25AllayHeldItemEquipmentSync(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	player := f25AllayTestPlayer(t, instance, 1, 9.5, float64(groundY+1), 8.5)
	f25AllayTestGive(t, instance, player, allay, "minecraft:stick")

	heldPacket := f25AllayTestEquipmentPacket(instance, allay)
	if !f25AllayTestBufferContains(t, player, heldPacket) {
		t.Fatal("玩家给予物品后没有广播主手装备")
	}
	// 生成/迟到跟踪元数据直接带上当前主手物品。
	instance.entityMu.Lock()
	metadata := mobMetadataPackets(allay)
	instance.entityMu.Unlock()
	found := false
	for _, packet := range metadata {
		if bytes.Equal(packet, heldPacket) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("生成/跟踪元数据缺少 Allay 主手携带物品")
	}

	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	buffer.Reset()
	f25AllayTestSetHeldTicks(instance, allay, 1)
	instance.tick()
	clearPacket := f25AllayTestEquipmentPacket(instance, allay)
	if !f25AllayTestBufferContains(t, player, clearPacket) {
		t.Fatal("投递后没有广播空手装备包")
	}
	if held := allayTestHeld(instance, allay); !held.IsEmpty() {
		t.Fatalf("投递后仍携带 %+v", held)
	}
}

// TestF25AllayMergesMatchingItemIntoHeldStack 验证携带物品时只把同类堆叠当
// 目标并合并到 64；不同物品不拾取；放不下的剩余数量留在掉落物实体上。
func TestF25AllayMergesMatchingItemIntoHeldStack(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	player := f25AllayTestPlayer(t, instance, 1, 9.5, float64(groundY+1), 8.5)
	f25AllayTestGive(t, instance, player, allay, "minecraft:stick")
	// 避免 40 tick 投递在合并测试中途触发。
	f25AllayTestSetHeldTicks(instance, allay, 1000)

	sticks, err := item.FromName("minecraft:stick", 3)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, sticks, 10.0, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成同类掉落物失败")
	}
	dirt, err := item.FromName("minecraft:dirt", 2)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, dirt, 10.5, float64(groundY+1), 7.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成异类掉落物失败")
	}
	for tick := 0; tick < 40; tick++ {
		instance.tick()
		if held := allayTestHeld(instance, allay); held.Count == 4 {
			break
		}
	}
	held := allayTestHeld(instance, allay)
	if held.Count != 4 {
		t.Fatalf("合并后携带数量 = %d, want 4", held.Count)
	}
	if got := f20AllayTestGroundCount(instance, "minecraft:stick"); got != 0 {
		t.Fatalf("整堆合并后地面木棍 = %d, want 0", got)
	}
	if got := allayTestTargetID(instance, allay); got != 0 {
		t.Fatalf("合并完成后目标 = %d, want 0（泥土不应被选作同类目标）", got)
	}
	if got := f20AllayTestGroundCount(instance, "minecraft:dirt"); got != 2 {
		t.Fatalf("地面泥土 = %d, want 2（不同物品不得拾取）", got)
	}

	// 63 + 5：只吸取 1 个到 64，剩余 4 个留在掉落物实体上。
	instance.entityMu.Lock()
	allay.AllayHeld.Count = 63
	allay.AllayHeldTicks = 1000
	instance.entityMu.Unlock()
	more, err := item.FromName("minecraft:stick", 5)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, more, 10.0, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成剩余测试掉落物失败")
	}
	for tick := 0; tick < 40; tick++ {
		instance.tick()
		if held := allayTestHeld(instance, allay); held.Count == 64 && f20AllayTestGroundCount(instance, "minecraft:stick") == 4 {
			break
		}
	}
	if got := allayTestHeld(instance, allay); got.Count != 64 {
		t.Fatalf("堆叠上限后的携带数量 = %d, want 64", got.Count)
	}
	if got := f20AllayTestGroundCount(instance, "minecraft:stick"); got != 4 {
		t.Fatalf("部分拾取后地面木棍 = %d, want 4", got)
	}
}

// TestF25AllayMatchingPickupHonoursMobGriefing 验证携带物品的同类合并遵守
// mobGriefing（原版 Allay.wantsToPickUp 的 game rule 条件）：关闭时不拾取，
// 开启后恢复。
func TestF25AllayMatchingPickupHonoursMobGriefing(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	held, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	f25AllayTestSetHeld(instance, allay, held, 1000)
	matching, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, matching, 10.0, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成同类掉落物失败")
	}

	instance.rules.mobGriefing.Store(false)
	for tick := 0; tick < 20; tick++ {
		instance.tick()
	}
	if got := allayTestHeld(instance, allay); got.Count != 1 {
		t.Fatalf("mobGriefing=false 时携带数量 = %d, want 1", got.Count)
	}
	if got := f20AllayTestGroundCount(instance, "minecraft:stick"); got != 1 {
		t.Fatalf("mobGriefing=false 时地面木棍 = %d, want 1", got)
	}

	instance.rules.mobGriefing.Store(true)
	for tick := 0; tick < 40; tick++ {
		instance.tick()
		if held := allayTestHeld(instance, allay); held.Count == 2 {
			break
		}
	}
	if got := allayTestHeld(instance, allay); got.Count != 2 {
		t.Fatalf("mobGriefing=true 后携带数量 = %d, want 2", got.Count)
	}
	if got := f20AllayTestGroundCount(instance, "minecraft:stick"); got != 0 {
		t.Fatalf("mobGriefing=true 后地面木棍 = %d, want 0", got)
	}
}

// TestF25AllayDeliverySetsPickupCooldown 验证投出物品后把
// ITEM_PICKUP_COOLDOWN_TICKS 设为原版 60，并在冷却期间拒绝重新拾取。
func TestF25AllayDeliverySetsPickupCooldown(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	held, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	f25AllayTestSetHeld(instance, allay, held, 1)

	instance.entityMu.Lock()
	var gives []pendingAllayGive
	var equipment []pendingPacket
	instance.tickAllayDelivery(allay, nil, &gives, &equipment)
	cooldown := allay.AllayPickupCooldown
	empty := allay.AllayHeld.IsEmpty()
	instance.entityMu.Unlock()
	if !empty {
		t.Fatal("投递后没有清空携带物品")
	}
	if cooldown != allayPickupCooldownTicks {
		t.Fatalf("投递后拾取冷却 = %d, want %d", cooldown, allayPickupCooldownTicks)
	}
	if len(gives) != 1 {
		t.Fatalf("投递排队数量 = %d, want 1", len(gives))
	}
	if len(equipment) != 1 {
		t.Fatalf("主手装备清除包数量 = %d, want 1", len(equipment))
	}

	// 冷却期内的同类掉落物不会被选作目标。
	matching, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	if instance.spawnItem(world.DimensionOverworld, matching, 9.5, float64(groundY+1), 8.5, 0, 0, 0, 0) == nil {
		t.Fatal("生成掉落物失败")
	}
	instance.entityMu.Lock()
	instance.tickAllayTarget(allay)
	target := allay.AllayTargetID
	reduced := allay.AllayPickupCooldown
	instance.entityMu.Unlock()
	if target != 0 {
		t.Fatalf("拾取冷却中仍选中目标 %d", target)
	}
	if reduced >= cooldown {
		t.Fatalf("拾取冷却没有递减：%d → %d", cooldown, reduced)
	}
}

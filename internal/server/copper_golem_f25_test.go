//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f25GolemPlaceCopperChest 放置一个铜箱子并写入给定槽位物品；返回容器定义。
func f25GolemPlaceCopperChest(t *testing.T, instance *Server, x, y, z int,
	stacks []item.Stack) *containerDef {
	t.Helper()
	def, ok := instance.copperGolemContainerDef("minecraft:copper_chest")
	if !ok {
		t.Skip("注册表缺少铜箱子容器数据")
	}
	state, ok := registry.BlockStateIDs["minecraft:copper_chest"]
	if !ok {
		t.Skip("注册表缺少 minecraft:copper_chest")
	}
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("放置铜箱子失败 (%d,%d,%d)", x, y, z)
	}
	items := make([]world.ContainerItem, def.Slots)
	for index, stack := range stacks {
		if index >= len(items) || stack.IsEmpty() {
			continue
		}
		items[index] = containerItemFromStack(stack)
	}
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: def.BlockEntityTypeID,
		Items:  items,
	}); err != nil {
		t.Fatalf("写入铜箱子方块实体失败: %v", err)
	}
	return def
}

// f25GolemTickTransport 在实体锁内推进一次铜傀儡取物/投递状态机，
// 返回锁内排队的取物与投递事务。
func f25GolemTickTransport(t *testing.T, instance *Server, golem *mob) (
	sources []pendingCopperSource, deliveries []pendingCopperDelivery, handled bool) {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var pickups []pendingCopperPickup
	var envs []mobEnvironment
	handled, _ = instance.tickCopperGolem(instance.testWorld(), golem,
		&pickups, &sources, &deliveries, &envs)
	return sources, deliveries, handled
}

// TestF25GolemTakesUpTo16ItemsFromCopperChest 验证铜傀儡从最近的铜箱子
// 首个非空槽取出 min(16, 堆叠数量)，剩余物品留在箱子里。
func TestF25GolemTakesUpTo16ItemsFromCopperChest(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	golem := instance.addMob(world.DimensionOverworld, mobCopperGolem,
		8.5, float64(groundY+1), 8.5)
	if golem == nil {
		t.Fatal("生成铜傀儡失败")
	}
	stack := behaviorTestStack(t, "minecraft:diamond")
	stack.Count = 20
	chestPos := [3]int{9, groundY + 1, 8}
	def := f25GolemPlaceCopperChest(t, instance, chestPos[0], chestPos[1], chestPos[2],
		[]item.Stack{stack})

	sources, deliveries, handled := f25GolemTickTransport(t, instance, golem)
	if !handled {
		t.Fatal("铜傀儡没有接管铜箱子取物任务")
	}
	if len(sources) != 1 || len(deliveries) != 0 {
		t.Fatalf("取物/投递事务数 = %d/%d, want 1/0", len(sources), len(deliveries))
	}
	instance.entityMu.Lock()
	hasTarget, targetPos, heldBefore := golem.HasCopperContainer,
		golem.CopperContainer, golem.CopperHeld
	instance.entityMu.Unlock()
	if !hasTarget || targetPos != chestPos {
		t.Fatalf("铜箱子目标 = %v (has=%v), want %v", targetPos, hasTarget, chestPos)
	}
	if !heldBefore.IsEmpty() {
		t.Fatalf("取物事务结算前不应携带物品，当前 = %+v", heldBefore)
	}

	instance.takeCopperFromChest(sources[0])
	entity, err := instance.testWorld().BlockEntityAt(chestPos[0], chestPos[1], chestPos[2])
	if err != nil {
		t.Fatalf("读取铜箱子方块实体失败: %v", err)
	}
	if len(entity.Items) != def.Slots {
		t.Fatalf("铜箱子槽位数 = %d, want %d", len(entity.Items), def.Slots)
	}
	remaining := stackFromContainer(entity.Items[0])
	if remaining.Count != 4 || remaining.ItemID != stack.ItemID {
		t.Fatalf("铜箱子剩余 = %+v, want 4 个原物品", remaining)
	}
	instance.entityMu.Lock()
	heldAfter, queued := golem.CopperHeld, golem.CopperDeliveryQueued
	instance.entityMu.Unlock()
	if heldAfter.ItemID != stack.ItemID || heldAfter.Count != 16 {
		t.Fatalf("铜傀儡携带 = %+v, want 16 个原物品", heldAfter)
	}
	if queued {
		t.Fatal("取物事务结算后 CopperDeliveryQueued 应清零")
	}
}

// TestF25GolemDeliversToChestNotCopperChest 验证携带物品的铜傀儡只把
// 箱子/陷阱箱当作投递目标，不会把物品送回铜箱子（原版 destination
// predicate 为 ChestBlock 或 TrappedChestBlock）。
func TestF25GolemDeliversToChestNotCopperChest(t *testing.T) {
	if copperGolemDeliveryContainerBlock("minecraft:copper_chest") {
		t.Fatal("铜箱子不应进入铜傀儡投递目标谓词")
	}
	if !copperGolemContainerBlock("minecraft:copper_chest") {
		t.Fatal("铜箱子仍应属于底层可访问容器家族")
	}
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	golem := instance.addMob(world.DimensionOverworld, mobCopperGolem,
		8.5, float64(groundY+1), 8.5)
	if golem == nil {
		t.Fatal("生成铜傀儡失败")
	}
	copperPos := [3]int{8, groundY + 1, 8}
	chestPos := [3]int{10, groundY + 1, 8}
	f25GolemPlaceCopperChest(t, instance, copperPos[0], copperPos[1], copperPos[2], nil)
	placeChest(t, instance, chestPos[0], chestPos[1], chestPos[2])

	held := behaviorTestStack(t, "minecraft:diamond")
	instance.entityMu.Lock()
	golem.CopperHeld = held
	instance.entityMu.Unlock()

	sources, deliveries, handled := f25GolemTickTransport(t, instance, golem)
	if !handled {
		t.Fatal("携带物品的铜傀儡应由投递状态机接管")
	}
	if len(sources) != 0 || len(deliveries) != 1 {
		t.Fatalf("取物/投递事务数 = %d/%d, want 0/1", len(sources), len(deliveries))
	}
	instance.entityMu.Lock()
	targetPos := golem.CopperContainer
	instance.entityMu.Unlock()
	if targetPos != chestPos {
		t.Fatalf("投递目标 = %v, want 箱子 %v（不能是更近的铜箱子 %v）",
			targetPos, chestPos, copperPos)
	}

	instance.deliverCopperHeld(deliveries[0])
	entity, err := instance.testWorld().BlockEntityAt(chestPos[0], chestPos[1], chestPos[2])
	if err != nil {
		t.Fatalf("读取箱子方块实体失败: %v", err)
	}
	if len(entity.Items) == 0 || stackFromContainer(entity.Items[0]).ItemID != held.ItemID {
		t.Fatal("箱子没有收到铜傀儡投递的物品")
	}
	copperEntity, err := instance.testWorld().BlockEntityAt(copperPos[0], copperPos[1], copperPos[2])
	if err != nil {
		t.Fatalf("读取铜箱子方块实体失败: %v", err)
	}
	for index, slot := range copperEntity.Items {
		if !slot.IsEmpty() {
			t.Fatalf("铜箱子槽位 %d 被投递了物品: %+v", index, slot)
		}
	}
}

// TestF25GolemStatuePoseFacingAndWaterloggedState 验证雕像状态编码：
// 区间起点 + facing*8 + pose*2 + (waterlogged ? 0 : 1)，全部 32 个组合
// 都落在 oxidized_copper_golem_statue 的连续状态区间内。
func TestF25GolemStatuePoseFacingAndWaterloggedState(t *testing.T) {
	base, ok := registry.BlockStateIDs[copperGolemOxidizedStatueBlock]
	if !ok {
		t.Skip("注册表缺少 oxidized 铜傀儡雕像")
	}
	stateRange, ok := registry.BlockStateRangeOf(base)
	if !ok {
		t.Fatal("找不到雕像状态区间")
	}
	seen := make(map[uint16]struct{})
	for _, yaw := range []float32{0, 90, 180, 270} {
		facing := horizontalFacingIndex(yawToFacing(yaw))
		for pose := copperGolemStatuePose(0); pose < copperGolemStatuePoseCount; pose++ {
			for _, waterlogged := range []bool{false, true} {
				got, ok := copperGolemStatueState(yaw, pose, waterlogged)
				if !ok {
					t.Fatalf("状态编码失败: yaw=%v pose=%d waterlogged=%v",
						yaw, pose, waterlogged)
				}
				want := stateRange.Start + uint16(facing*8) + uint16(pose)*2
				if !waterlogged {
					want++
				}
				if got != want {
					t.Fatalf("状态 = %d, want %d (yaw=%v pose=%d waterlogged=%v)",
						got, want, yaw, pose, waterlogged)
				}
				if got < stateRange.Start || got > stateRange.End {
					t.Fatalf("状态 %d 超出区间 [%d,%d]",
						got, stateRange.Start, stateRange.End)
				}
				seen[got] = struct{}{}
			}
		}
	}
	if len(seen) != 32 {
		t.Fatalf("雕像状态组合数 = %d, want 32", len(seen))
	}
	defaultState, ok := copperGolemStatueState(180, copperGolemStatuePoseStanding, false)
	if !ok || defaultState != base {
		t.Fatalf("默认雕像状态 = %d (ok=%v), want BlockStateIDs 默认值 %d",
			defaultState, ok, base)
	}
}

// TestF25GolemStatueRequiresAirNotWater 验证 turnToStatue 的空气判定：
// 脚下是水时不会转化（自然转化的雕像 waterlogged 恒为 false）。
func TestF25GolemStatueRequiresAirNotWater(t *testing.T) {
	instance, gameWorld, golem := copperGolemWeatherSetup(t)
	x := int(math.Floor(golem.X))
	y := int(math.Floor(golem.Y))
	z := int(math.Floor(golem.Z))
	if !gameWorld.SetBlock(x, y, z, world.WaterBlock) {
		t.Fatal("放置水失败")
	}
	if copperGolemStatueCanPlaceAt(gameWorld, x, y, z) {
		t.Fatal("水中不应允许放置铜傀儡雕像")
	}
	var statues []pendingCopperGolemStatue
	instance.entityMu.Lock()
	converted := instance.tryCopperGolemStatue(gameWorld, golem, &statues)
	instance.entityMu.Unlock()
	if converted || len(statues) != 0 {
		t.Fatalf("水中转化 = %v statues=%d, want false/0", converted, len(statues))
	}
	if !gameWorld.SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("清除水失败")
	}
	if !copperGolemStatueCanPlaceAt(gameWorld, x, y, z) {
		t.Fatal("空气中应允许放置铜傀儡雕像")
	}
}

// f25GolemShearDamage 在铜傀儡脚下有/没有避雷针时用剪刀交互一次，
// 返回剪刀耐久损耗。
func f25GolemShearDamage(t *testing.T, placeRod bool, gameMode uint8) int32 {
	t.Helper()
	instance, player, golem, targetID := copperGolemInteractionSetup(t, "F25Shear")
	if placeRod {
		x := int(math.Floor(golem.X))
		y := int(math.Floor(golem.Y)) - 1
		z := int(math.Floor(golem.Z))
		placeBlockAt(t, instance, x, y, z, "minecraft:lightning_rod")
	}
	if gameMode != uint8(config.GameModeSurvival) {
		player.setGameMode(gameMode)
	}
	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, shears)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	return player.inventory.Get(slot).Damage
}

// TestF25GolemShearsAntennaOnlyOnLightningRod 验证剪刀交互要求铜傀儡站在
// #minecraft:lightning_rods 方块上；成功时损耗 1 点耐久，创造模式不损耗。
func TestF25GolemShearsAntennaOnlyOnLightningRod(t *testing.T) {
	if got := f25GolemShearDamage(t, true, uint8(config.GameModeSurvival)); got != 1 {
		t.Fatalf("避雷针上剪天线耐久损耗 = %d, want 1", got)
	}
	if got := f25GolemShearDamage(t, false, uint8(config.GameModeSurvival)); got != 0 {
		t.Fatalf("不在避雷针上时耐久损耗 = %d, want 0", got)
	}
	if got := f25GolemShearDamage(t, true, uint8(config.GameModeCreative)); got != 0 {
		t.Fatalf("创造模式剪天线耐久损耗 = %d, want 0", got)
	}
}

// TestF25GolemLightningResetsWeathering 验证雷击复刻 CopperGolem.thunderHit：
// 新闪电命中且 weather_state != unaffected 时清除打蜡、把 next_weather_age
// 重置为未排程并强制同步 weather_state；同一道闪电只处理一次。
func TestF25GolemLightningResetsWeathering(t *testing.T) {
	instance, gameWorld, golem := copperGolemWeatherSetup(t)
	instance.entityMu.Lock()
	if instance.lightningBolts == nil {
		instance.lightningBolts = make(map[int32]*lightningBolt)
	}
	golem.CopperWeatherState = copperGolemWeatherExposed
	golem.CopperWaxed = true
	golem.CopperWeatherAt = copperGolemWeatherAtWaxed
	instance.lightningBolts[901] = &lightningBolt{
		ID: 901, Dim: golem.Dim, X: golem.X, Y: golem.Y, Z: golem.Z, Ticks: 2,
	}
	var envs []mobEnvironment
	var statues []pendingCopperGolemStatue
	converted := instance.tickCopperGolemWeathering(gameWorld, golem, 1000, &envs, &statues)
	waxed, at, boltID := golem.CopperWaxed, golem.CopperWeatherAt, golem.CopperLightningBoltID
	instance.entityMu.Unlock()
	if converted {
		t.Fatal("exposed 铜傀儡被雷击时不应直接转化为雕像")
	}
	if waxed {
		t.Fatal("雷击后 CopperWaxed 应被清除（原版 next_weather_age=-2 被重置）")
	}
	if boltID != 901 {
		t.Fatalf("已处理闪电 ID = %d, want 901", boltID)
	}
	minAt := int64(1000) + copperGolemWeatheringMinTicks
	maxAt := minAt + copperGolemWeatheringSpanTicks
	if at < minAt || at >= maxAt {
		t.Fatalf("雷击后 next_weather_age = %d, want [%d,%d)", at, minAt, maxAt)
	}
	if len(envs) != 1 || len(envs[0].packets) != 1 {
		t.Fatalf("雷击元数据广播数 = %d, want 1", len(envs))
	}
	index, dataType, value := readEntityMetadataVarInt(t, envs[0].packets[0])
	if index != protocol.EntityMetadataCopperGolemWeatherStateIndex ||
		dataType != protocol.EntityMetadataWeatheringCopperStateType ||
		value != int32(copperGolemWeatherExposed) {
		t.Fatalf("雷击元数据 = index %d type %d value %d, want %d/%d/%d",
			index, dataType, value, protocol.EntityMetadataCopperGolemWeatherStateIndex,
			protocol.EntityMetadataWeatheringCopperStateType, copperGolemWeatherExposed)
	}

	// 同一道闪电的后续 tick 不应再次重置或广播。
	instance.entityMu.Lock()
	envs = nil
	converted = instance.tickCopperGolemWeathering(gameWorld, golem, 1001, &envs, &statues)
	atAfter := golem.CopperWeatherAt
	instance.entityMu.Unlock()
	if converted || len(envs) != 0 || atAfter != at {
		t.Fatalf("同一道闪电重复处理: converted=%v envs=%d at=%d (want false/0/%d)",
			converted, len(envs), atAfter, at)
	}

	// weather_state == unaffected 时原版 thunderHit 不重置 next_weather_age。
	instance.entityMu.Lock()
	golem.CopperWeatherState = copperGolemWeatherUnaffected
	golem.CopperWaxed = true
	golem.CopperWeatherAt = copperGolemWeatherAtWaxed
	delete(instance.lightningBolts, 901)
	instance.lightningBolts[902] = &lightningBolt{
		ID: 902, Dim: golem.Dim, X: golem.X, Y: golem.Y, Z: golem.Z, Ticks: 2,
	}
	envs = nil
	converted = instance.tickCopperGolemWeathering(gameWorld, golem, 2000, &envs, &statues)
	waxed = golem.CopperWaxed
	at = golem.CopperWeatherAt
	instance.entityMu.Unlock()
	if converted || !waxed || at != copperGolemWeatherAtWaxed || len(envs) != 0 {
		t.Fatalf("unaffected 雷击结果: converted=%v waxed=%v at=%d envs=%d, want false/true/%d/0",
			converted, waxed, at, len(envs), copperGolemWeatherAtWaxed)
	}
}

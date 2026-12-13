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
	"gmcs/internal/world"
)

// 铜傀儡生命周期回归测试：氧化阶段推进、打蜡停止氧化、斧头除蜡/刮削、
// 完全氧化后的雕像转化。计时与元数据语义见 copper_golem.go 的常量注释
// （对照 server-1.21.11.jar 的 CopperGolem 反编译）。

// copperGolemWeatherSetup 在测试垫上生成一只铜傀儡，并把氧化计时重置为
// “到期”以便手动推进；返回服务器、世界和实体。
func copperGolemWeatherSetup(t *testing.T) (*Server, *world.World, *mob) {
	t.Helper()
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	golem := instance.addMob(world.DimensionOverworld, mobCopperGolem, 8.5, float64(groundY+1), 8.5)
	if golem == nil {
		t.Fatal("生成铜傀儡失败")
	}
	instance.entityMu.Lock()
	golem.NoAI = true
	golem.CopperWeatherAt = 0
	instance.entityMu.Unlock()
	return instance, instance.testWorld(), golem
}

// forceCopperGolemWeatherTick 在实体锁内把 next_weather_age 设为到期并
// 执行一次氧化判定，方便测试跳过 504000–552000 tick 的原版间隔。
func forceCopperGolemWeatherTick(t *testing.T, instance *Server, golem *mob) (
	state uint8, envs []mobEnvironment, converted bool, statues []pendingCopperGolemStatue) {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	golem.CopperWeatherAt = 0
	converted = instance.tickCopperGolemWeathering(instance.testWorld(), golem, 0, &envs, &statues)
	state = golem.CopperWeatherState
	return state, envs, converted, statues
}

// readEntityMetadataVarInt 解析一个只含单个 VarInt 字段的 Set Entity Data
// 包，返回索引、序列化器类型和负载。
func readEntityMetadataVarInt(t *testing.T, packet []byte) (uint8, int32, int32) {
	t.Helper()
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
		t.Fatalf("元数据包 ID = %d, err=%v", packetID, err)
	}
	if _, n, err := protocol.DecodeVarInt(packet[offset:]); err != nil || n <= 0 {
		t.Fatalf("解析实体 ID 失败: %v", err)
	} else {
		offset += n
	}
	if offset >= len(packet) {
		t.Fatal("元数据包缺少索引")
	}
	index := packet[offset]
	offset++
	dataType, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析元数据类型失败: %v", err)
	}
	offset += n
	value, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析元数据负载失败: %v", err)
	}
	offset += n
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatal("元数据包缺少结束标记")
	}
	return index, dataType, value
}

// TestCopperGolemWeatheringAdvancesStages 验证 unaffected → exposed →
// weathered → oxidized 的三次推进，并且每次推进都同步索引 16 的
// weather_state 元数据。
func TestCopperGolemWeatheringAdvancesStages(t *testing.T) {
	instance, _, golem := copperGolemWeatherSetup(t)
	for want := uint8(1); want <= copperGolemWeatherOxidized; want++ {
		state, envs, converted, _ := forceCopperGolemWeatherTick(t, instance, golem)
		if converted {
			t.Fatalf("阶段 %d 尚未到达 oxidized，不应转化为雕像", want)
		}
		if state != want {
			t.Fatalf("氧化阶段 = %d, want %d", state, want)
		}
		if len(envs) != 1 || len(envs[0].packets) != 1 {
			t.Fatalf("阶段 %d 的元数据广播数 = %d, want 1", want, len(envs))
		}
		index, dataType, value := readEntityMetadataVarInt(t, envs[0].packets[0])
		if index != protocol.EntityMetadataCopperGolemWeatherStateIndex ||
			dataType != protocol.EntityMetadataWeatheringCopperStateType || value != int32(want) {
			t.Fatalf("weather_state 元数据 = index %d type %d value %d, want index %d type %d value %d",
				index, dataType, value, protocol.EntityMetadataCopperGolemWeatherStateIndex,
				protocol.EntityMetadataWeatheringCopperStateType, want)
		}
	}
	// 迟到跟踪的玩家由 mobMetadataPackets 补发当前阶段。
	late := mobMetadataPackets(golem)
	found := false
	for _, packet := range late {
		index, _, value := readEntityMetadataVarInt(t, packet)
		if index == protocol.EntityMetadataCopperGolemWeatherStateIndex {
			found = true
			if value != int32(copperGolemWeatherOxidized) {
				t.Fatalf("迟到跟踪 weather_state = %d, want oxidized", value)
			}
		}
	}
	if !found {
		t.Fatal("mobMetadataPackets 未包含铜傀儡 weather_state")
	}
}

// copperGolemInteractionSetup 生成一名玩家与一只可交互的铜傀儡；golem 与
// 玩家同高度、相距 2 格，避免交互距离判定影响结果。
func copperGolemInteractionSetup(t *testing.T, name string) (*Server, *session, *mob, int32) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	player := activeSession(t, instance, name)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	golem := instance.addMob(world.DimensionOverworld, mobCopperGolem, x+2, y, z)
	if golem == nil {
		t.Fatal("生成铜傀儡失败")
	}
	instance.entityMu.Lock()
	golem.NoAI = true
	golem.CopperWeatherAt = 0
	targetID := golem.ID
	instance.entityMu.Unlock()
	return instance, player, golem, targetID
}

// TestCopperGolemWaxStopsWeathering 验证蜜脾打蜡：标记 waxed、把
// next_weather_age 设为 -2、生存模式消耗 1 个蜜脾，并阻止后续氧化。
func TestCopperGolemWaxStopsWeathering(t *testing.T) {
	instance, player, golem, targetID := copperGolemInteractionSetup(t, "CopperWax")
	honeycomb, err := item.FromName("minecraft:honeycomb", 2)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, honeycomb)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	instance.entityMu.Lock()
	waxed, at := golem.CopperWaxed, golem.CopperWeatherAt
	instance.entityMu.Unlock()
	if !waxed || at != copperGolemWeatherAtWaxed {
		t.Fatalf("打蜡后 waxed=%v next_weather_age=%d, want true/%d",
			waxed, at, copperGolemWeatherAtWaxed)
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("打蜡后蜜脾数量 = %d, want 1", got)
	}
	// 已打蜡：即使计时到期也不应推进。
	instance.entityMu.Lock()
	golem.CopperWeatherAt = 0
	converted := instance.tickCopperGolemWeathering(instance.testWorld(), golem, 0, nil, nil)
	state := golem.CopperWeatherState
	instance.entityMu.Unlock()
	if converted || state != copperGolemWeatherUnaffected {
		t.Fatalf("打蜡后氧化 = state %d converted=%v, want unaffected/false", state, converted)
	}
}

// TestCopperGolemWaxCreativeDoesNotConsume 验证创造模式打蜡不消耗蜜脾。
func TestCopperGolemWaxCreativeDoesNotConsume(t *testing.T) {
	instance, player, _, targetID := copperGolemInteractionSetup(t, "CopperWaxCreat")
	player.setGameMode(uint8(config.GameModeCreative))
	honeycomb, err := item.FromName("minecraft:honeycomb", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, honeycomb)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("创造模式打蜡后蜜脾数量 = %d, want 1", got)
	}
}

// TestCopperGolemAxeScrapesWeathering 验证斧头刮削降低一级氧化阶段并损耗
// 1 点耐久；先除蜡时不改变氧化阶段。
func TestCopperGolemAxeScrapesWeathering(t *testing.T) {
	instance, player, golem, targetID := copperGolemInteractionSetup(t, "CopperScrape")
	axe, err := item.FromName("minecraft:iron_axe", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, axe)
	instance.entityMu.Lock()
	golem.CopperWeatherState = copperGolemWeatherWeathered
	golem.CopperWeatherAt = 0
	instance.entityMu.Unlock()
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	instance.entityMu.Lock()
	state := golem.CopperWeatherState
	instance.entityMu.Unlock()
	if state != copperGolemWeatherExposed {
		t.Fatalf("刮削后阶段 = %d, want exposed", state)
	}
	if got := player.inventory.Get(slot).Damage; got != 1 {
		t.Fatalf("刮削后斧头耐久损耗 = %d, want 1", got)
	}

	// 已打蜡的 oxidized 铜傀儡：第一斧只除蜡，不降低氧化阶段。
	instance.entityMu.Lock()
	golem.CopperWaxed = true
	golem.CopperWeatherAt = copperGolemWeatherAtWaxed
	golem.CopperWeatherState = copperGolemWeatherOxidized
	instance.entityMu.Unlock()
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	instance.entityMu.Lock()
	waxed, state := golem.CopperWaxed, golem.CopperWeatherState
	instance.entityMu.Unlock()
	if waxed || state != copperGolemWeatherOxidized {
		t.Fatalf("除蜡后 waxed=%v state=%d, want false/oxidized", waxed, state)
	}
	if got := player.inventory.Get(slot).Damage; got != 2 {
		t.Fatalf("除蜡后斧头耐久损耗 = %d, want 2", got)
	}
}

// TestCopperGolemAxeCreativeDoesNotDamage 验证创造模式刮削不损耗斧头。
func TestCopperGolemAxeCreativeDoesNotDamage(t *testing.T) {
	instance, player, golem, targetID := copperGolemInteractionSetup(t, "CopperScrapeCr")
	player.setGameMode(uint8(config.GameModeCreative))
	axe, err := item.FromName("minecraft:iron_axe", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, axe)
	instance.entityMu.Lock()
	golem.CopperWeatherState = copperGolemWeatherWeathered
	instance.entityMu.Unlock()
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	instance.entityMu.Lock()
	state := golem.CopperWeatherState
	instance.entityMu.Unlock()
	if state != copperGolemWeatherExposed {
		t.Fatalf("创造模式刮削后阶段 = %d, want exposed", state)
	}
	if got := player.inventory.Get(slot).Damage; got != 0 {
		t.Fatalf("创造模式斧头耐久损耗 = %d, want 0", got)
	}
}

// TestOxidizedCopperGolemTurnsToStatue 验证完全氧化后按原版 0.58%/tick
// 概率转化为 oxidized 铜傀儡雕像，并保留位置与朝向。
func TestOxidizedCopperGolemTurnsToStatue(t *testing.T) {
	instance, gameWorld, golem := copperGolemWeatherSetup(t)
	instance.entityMu.Lock()
	golem.CopperWeatherState = copperGolemWeatherOxidized
	golem.CopperWeatherAt = 0
	golem.Yaw = 90 // yawToFacing = west
	instance.entityMu.Unlock()

	var pending pendingCopperGolemStatue
	converted := false
	// 固定随机状态，确保首次雕像概率判定命中；不依赖 20k 次采样的统计运气。
	for seed := uint64(1); seed < 100000 && !converted; seed++ {
		instance.randState.Store(seed)
		instance.entityMu.Lock()
		golem.CopperWeatherAt = 0
		var statues []pendingCopperGolemStatue
		converted = instance.tickCopperGolemWeathering(instance.testWorld(), golem, 0, nil, &statues)
		instance.entityMu.Unlock()
		if converted {
			pending = statues[0]
		}
	}
	if !converted {
		t.Fatal("oxidized 铜傀儡未转化为雕像")
	}
	instance.applyCopperGolemStatue(pending)

	x, y, z := int(math.Floor(golem.X)), int(math.Floor(golem.Y)), int(math.Floor(golem.Z))
	name, ok := instance.blockNameOf(gameWorld.BlockAt(x, y, z))
	if !ok || name != copperGolemOxidizedStatueBlock {
		t.Fatalf("雕像方块 = %q (ok=%v), want %s", name, ok, copperGolemOxidizedStatueBlock)
	}
	wantState, ok := copperGolemStatueState(90, pending.pose, false)
	if !ok {
		t.Fatal("缺少 oxidized 铜傀儡雕像状态")
	}
	if got := gameWorld.BlockAt(x, y, z); got != wantState {
		t.Fatalf("雕像状态 = %d, want %d（应保留 west 朝向）", got, wantState)
	}
}

// TestCopperGolemWeatheringSchedulesInitialDelay 验证新生成/重载的铜傀儡
// 第一次 tick 只写入 504000–552000 tick 后的排程，不会立即氧化。
func TestCopperGolemWeatheringSchedulesInitialDelay(t *testing.T) {
	instance, _, golem := copperGolemWeatherSetup(t)
	instance.entityMu.Lock()
	golem.CopperWeatherAt = copperGolemWeatherAtUnset
	golem.CopperWeatherState = copperGolemWeatherUnaffected
	var envs []mobEnvironment
	var statues []pendingCopperGolemStatue
	converted := instance.tickCopperGolemWeathering(instance.testWorld(), golem, 1000, &envs, &statues)
	state, at := golem.CopperWeatherState, golem.CopperWeatherAt
	instance.entityMu.Unlock()
	if converted || state != copperGolemWeatherUnaffected || len(envs) != 0 || len(statues) != 0 {
		t.Fatalf("首次 tick 即推进：state=%d converted=%v envs=%d", state, converted, len(envs))
	}
	minAt := int64(1000) + copperGolemWeatheringMinTicks
	maxAt := minAt + copperGolemWeatheringSpanTicks
	if at < minAt || at >= maxAt {
		t.Fatalf("next_weather_age = %d, want [%d, %d)", at, minAt, maxAt)
	}
}

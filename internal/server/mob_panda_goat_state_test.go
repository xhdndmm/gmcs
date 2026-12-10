//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 熊猫进食状态机与山羊冲撞状态机测试。
//
// 数值/状态依据 1.21.11 服务端反编译：
//   - Panda（cww）：进食计数是 metadata 19（cA，INT，0 表示未进食），
//     aiStep → handleEating 在坐着且主手拿物品时每 tick 1/80 开始进食，
//     计数 > 80 后每 tick 1/20 结束，> 100 且主手物品属于
//     panda_eats_from_ground 标签时整叠吃掉并站起。
//   - Goat（cvy/cvz/ckt/cku）：冲撞蓄力 20 tick，蓄力后以 3.0 倍基础速度
//     冲刺、蓄力阶段 1.25 倍；低头动画是实体事件 58（开始）/ 59（结束）；
//     命中后冷却为 UniformInt(600, 6000)。

// pandaMetadataVarInt 从元数据包列表中读取指定索引的 VarInt 字段值。
// 元数据包结构是：包 ID、实体 ID、索引字节、类型 VarInt、值、0xFF 结束符，
// 因此解码值前要跳过类型 VarInt（类型 1 = varint）；索引不匹配的包直接跳过。
func pandaMetadataVarInt(t *testing.T, packets [][]byte, wantIndex uint8) (int32, bool) {
	t.Helper()
	for _, packet := range packets {
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatal(err)
		}
		_, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += size
		if offset >= len(packet) || packet[offset] != wantIndex {
			continue
		}
		typeID, typeSize, err := protocol.DecodeVarInt(packet[offset+1:])
		if err != nil {
			t.Fatal(err)
		}
		if typeID != 1 {
			t.Fatalf("索引 %d 的元数据类型 = %d, want 1（varint）", wantIndex, typeID)
		}
		value, _, err := protocol.DecodeVarInt(packet[offset+1+typeSize:])
		if err != nil {
			t.Fatal(err)
		}
		return value, true
	}
	return 0, false
}

// pandaMetadataPacketsWithIndex 返回待广播包中元数据索引等于 index 的包数量。
func pandaMetadataPacketsWithIndex(packets []pendingPacket, index uint8) int {
	count := 0
	for _, pending := range packets {
		payload := pending.packet
		_, offset, err := protocol.DecodeVarInt(payload)
		if err != nil {
			continue
		}
		_, size, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			continue
		}
		if offset += size; offset < len(payload) && payload[offset] == index {
			count++
		}
	}
	return count
}

// TestPandaEatCounterMetadataIndex 验证进食计数使用 metadata 19（Panda.cA，
// INT），且与喷嚏计时（18）、主/隐藏基因（20/21）、标志（22）互不冲突。
func TestPandaEatCounterMetadataIndex(t *testing.T) {
	if protocol.EntityMetadataPandaEatCounterIndex != 19 {
		t.Fatalf("进食计数元数据索引 = %d, want 19", protocol.EntityMetadataPandaEatCounterIndex)
	}
	indexes := map[uint8]string{
		protocol.EntityMetadataPandaEatCounterIndex: "eat counter",
		protocol.EntityMetadataPandaSneezeTimeIndex: "sneeze time",
		protocol.EntityMetadataPandaMainGeneIndex:   "main gene",
		protocol.EntityMetadataPandaHiddenGeneIndex: "hidden gene",
		protocol.EntityMetadataPandaFlagsIndex:      "flags",
	}
	if len(indexes) != 5 {
		t.Fatalf("熊猫元数据索引冲突：%v", indexes)
	}
}

// newPandaEatTestMob 返回一只坐着、主手拿着 name 物品（为空则空手）的成年
// 熊猫，用于直接驱动 tickPandaEating。
func newPandaEatTestMob(t *testing.T, name string) *mob {
	t.Helper()
	panda := &mob{Kind: mobPanda, ID: 100, Dim: world.DimensionOverworld, PandaVariant: pandaGeneNormal}
	panda.PandaFlags = pandaFlagSitting
	if name != "" {
		stack, err := item.FromName(name, 1)
		if err != nil {
			t.Fatal(err)
		}
		panda.Equipment[protocol.EquipmentMainHand] = stack
	}
	return panda
}

// TestPandaEatingStartsWhileSitting 验证坐着且主手拿着 bamboo 时按 1/80 概率
// 开始进食：起始 tick 计数置 1 后当 tick 递增到 2，并逐 tick 下发 metadata 19。
func TestPandaEatingStartsWhileSitting(t *testing.T) {
	instance := newHopperTestServer(t)
	panda := newPandaEatTestMob(t, "minecraft:bamboo")

	// 站着的熊猫（没有坐下标志）不会开始进食。
	standing := &mob{Kind: mobPanda, ID: 101, Dim: world.DimensionOverworld}
	var packets []pendingPacket
	instance.randState.Store(0)
	instance.tickPandaEating(standing, &packets)
	if standing.PandaEatTicks != 0 {
		t.Fatalf("站着的熊猫开始进食：eatTicks = %d", standing.PandaEatTicks)
	}

	// 坐着但空手：不进食。
	emptyHanded := &mob{Kind: mobPanda, ID: 102, Dim: world.DimensionOverworld, PandaFlags: pandaFlagSitting}
	packets = nil
	instance.tickPandaEating(emptyHanded, &packets)
	if emptyHanded.PandaEatTicks != 0 {
		t.Fatalf("空手的熊猫开始进食：eatTicks = %d", emptyHanded.PandaEatTicks)
	}

	// 种子让起始概率命中：计数 1 → 当 tick 递增到 2。
	instance.randState.Store(pandaSeedForModulus(t, instance, pandaEatStartChance))
	packets = nil
	instance.tickPandaEating(panda, &packets)
	if panda.PandaEatTicks != 2 {
		t.Fatalf("进食起始 tick 后 eatTicks = %d, want 2", panda.PandaEatTicks)
	}
	if value, ok := pandaMetadataVarInt(t, pendingPacketPayloads(packets), protocol.EntityMetadataPandaEatCounterIndex); !ok || value != 2 {
		t.Fatalf("metadata 19 = %d (present=%v), want 2", value, ok)
	}
	if panda.PandaFlags&pandaFlagSitting == 0 {
		t.Fatal("进食不应清除坐下标志")
	}

	// 下一 tick 计数未超过结束阈值（80）：不消耗随机数，直接递增。
	packets = nil
	instance.tickPandaEating(panda, &packets)
	if panda.PandaEatTicks != 3 {
		t.Fatalf("第二 tick 后 eatTicks = %d, want 3", panda.PandaEatTicks)
	}
}

// pendingPacketPayloads 抽出待广播包的原始负载，便于复用元数据解码辅助函数。
func pendingPacketPayloads(packets []pendingPacket) [][]byte {
	payloads := make([][]byte, 0, len(packets))
	for _, pending := range packets {
		payloads = append(payloads, pending.packet)
	}
	return payloads
}

// TestPandaEatCounterInSpawnMetadata 验证迟到跟踪的玩家能收到当前进食计数，
// 未进食时不下发该字段。
func TestPandaEatCounterInSpawnMetadata(t *testing.T) {
	panda := newPandaEatTestMob(t, "minecraft:bamboo")
	panda.PandaEatTicks = 12
	if value, ok := pandaMetadataVarInt(t, mobMetadataPackets(panda), protocol.EntityMetadataPandaEatCounterIndex); !ok || value != 12 {
		t.Fatalf("生成元数据的 metadata 19 = %d (present=%v), want 12", value, ok)
	}
	panda.PandaEatTicks = 0
	if _, ok := pandaMetadataVarInt(t, mobMetadataPackets(panda), protocol.EntityMetadataPandaEatCounterIndex); ok {
		t.Fatal("未进食时不应下发 metadata 19")
	}
}

// TestPandaEatingStopsWhenStandingUp 验证站起（清除坐下标志）后进食立即停止
// 并把计数归零。
func TestPandaEatingStopsWhenStandingUp(t *testing.T) {
	instance := newHopperTestServer(t)
	panda := newPandaEatTestMob(t, "minecraft:bamboo")
	panda.PandaEatTicks = 30

	panda.PandaFlags &^= pandaFlagSitting
	var packets []pendingPacket
	instance.tickPandaEating(panda, &packets)
	if panda.PandaEatTicks != 0 {
		t.Fatalf("站起后 eatTicks = %d, want 0", panda.PandaEatTicks)
	}
	if value, ok := pandaMetadataVarInt(t, pendingPacketPayloads(packets), protocol.EntityMetadataPandaEatCounterIndex); !ok || value != 0 {
		t.Fatalf("站起后 metadata 19 = %d (present=%v), want 0", value, ok)
	}
}

// TestPandaEatingConsumesBamboo 验证计数 > 100 且结束概率命中时主手 bamboo 被
// 整叠吃掉：清空主手、下发空主手装备包、清除坐下标志并把计数归零。
func TestPandaEatingConsumesBamboo(t *testing.T) {
	instance := newHopperTestServer(t)
	panda := newPandaEatTestMob(t, "minecraft:bamboo")
	bamboo, err := registry.ItemID("minecraft:bamboo")
	if err != nil {
		t.Fatal(err)
	}
	if !registry.ItemInTag(pandaEatsFromGroundTag, bamboo) {
		t.Fatalf("bamboo (%d) 不在 %s 标签内", bamboo, pandaEatsFromGroundTag)
	}
	// 计数取 101（> 100）：本 tick 不播进食音效（101%5 != 0），第一次随机数
	// 就是结束概率判定。
	panda.PandaEatTicks = pandaEatConsumeTicks + 1

	instance.randState.Store(pandaSeedForModulus(t, instance, pandaEatStopChance))
	var packets []pendingPacket
	instance.tickPandaEating(panda, &packets)

	if panda.PandaEatTicks != 0 {
		t.Fatalf("吃掉竹子后 eatTicks = %d, want 0", panda.PandaEatTicks)
	}
	if !panda.Equipment[protocol.EquipmentMainHand].IsEmpty() {
		t.Fatalf("吃掉后主手仍有物品：%+v", panda.Equipment[protocol.EquipmentMainHand])
	}
	if panda.PandaFlags&pandaFlagSitting != 0 {
		t.Fatal("吃掉竹子后应站起（清除坐下标志）")
	}
	if got := pandaMetadataPacketsWithIndex(packets, protocol.EntityMetadataPandaFlagsIndex); got != 1 {
		t.Fatalf("标志同步包数量 = %d, want 1", got)
	}
	if got := pandaMetadataPacketsWithIndex(packets, protocol.EntityMetadataPandaEatCounterIndex); got != 1 {
		t.Fatalf("进食计数同步包数量 = %d, want 1", got)
	}
}

// TestPandaEatingKeepsNonFoodItem 验证计数 > 100 但主手物品不在
// panda_eats_from_ground 标签内时只结束进食，不消耗物品。
func TestPandaEatingKeepsNonFoodItem(t *testing.T) {
	instance := newHopperTestServer(t)
	panda := newPandaEatTestMob(t, "minecraft:stone")
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	if registry.ItemInTag(pandaEatsFromGroundTag, stone) {
		t.Fatalf("stone (%d) 不应在 %s 标签内", stone, pandaEatsFromGroundTag)
	}
	panda.PandaEatTicks = pandaEatConsumeTicks + 1

	instance.randState.Store(pandaSeedForModulus(t, instance, pandaEatStopChance))
	var packets []pendingPacket
	instance.tickPandaEating(panda, &packets)

	if panda.PandaEatTicks != 0 {
		t.Fatalf("结束进食后 eatTicks = %d, want 0", panda.PandaEatTicks)
	}
	if panda.Equipment[protocol.EquipmentMainHand].IsEmpty() {
		t.Fatal("非 panda_eats_from_ground 物品不应被吃掉")
	}
	if panda.PandaFlags&pandaFlagSitting == 0 {
		t.Fatal("未吃掉物品时不应站起")
	}
}

// TestPandaCanActBlocksWhileEating 验证进食期间不能开始翻滚/仰卧/喷嚏等动作
// （原版 Panda.canPerformAction），进食结束后恢复。
func TestPandaCanActBlocksWhileEating(t *testing.T) {
	eating := &mob{Kind: mobPanda, PandaEatTicks: 1}
	if pandaCanAct(eating) {
		t.Fatal("进食中仍可执行其他动作")
	}
	idle := &mob{Kind: mobPanda}
	if !pandaCanAct(idle) {
		t.Fatal("空闲熊猫应可执行动作")
	}
}

// TestGoatRamStateTransitions 验证冲撞状态机迁移：3–8 格进入冲撞并累加蓄力
// （返回 started）、条件失效退出（返回 stopped）、贴身不启动新冲撞。
// 同时固定校验 1.21.11 的蓄力/速度常量。
func TestGoatRamStateTransitions(t *testing.T) {
	if goatRamPrepareTicks != 20 || goatRamSpeedMultiplier != 3.0 || goatRamPrepareSpeedMultiplier != 1.25 {
		t.Fatalf("冲撞常量 = 蓄力 %d 冲刺 %.2f 预备 %.2f, want 20/3.0/1.25",
			goatRamPrepareTicks, goatRamSpeedMultiplier, goatRamPrepareSpeedMultiplier)
	}
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, 10)
	goat := &mob{Kind: mobGoat, Dim: world.DimensionOverworld, X: px, Y: py, Z: pz}

	if transition := goatRamStep(w, goat, 5, py, true); !transition.started || transition.stopped {
		t.Fatalf("5 格处迁移 = %+v, want {started:true}", transition)
	}
	if !goat.Ramming || goat.RamChargeTicks != 1 {
		t.Fatalf("5 格处 ramp = (%v, %d), want (true, 1)", goat.Ramming, goat.RamChargeTicks)
	}
	// 已在冲撞中：不重复报告 started。
	if transition := goatRamStep(w, goat, 5, py, false); transition.started || !transition.stopped {
		t.Fatalf("视线受阻迁移 = %+v, want {stopped:true}", transition)
	}
	if goat.Ramming || goat.RamChargeTicks != 0 {
		t.Fatalf("视线受阻仍冲撞：ramp = (%v, %d)", goat.Ramming, goat.RamChargeTicks)
	}
	// 视线受阻但未冲撞：没有任何迁移。
	if transition := goatRamStep(w, goat, 5, py, false); transition.started || transition.stopped {
		t.Fatalf("未冲撞时视线受阻迁移 = %+v, want 无迁移", transition)
	}
	// 贴身不启动新冲撞。
	if transition := goatRamStep(w, goat, goatRamMinRange-0.5, py, true); transition.started {
		t.Fatalf("贴身迁移 = %+v, want 无迁移", transition)
	}
}

// TestGoatRamAnimationEntityEvents 验证低头动画用 1.21.11 的实体事件 58
// （开始）/ 59（结束）下发，且负载是实体 ID + 状态字节。
func TestGoatRamAnimationEntityEvents(t *testing.T) {
	if protocol.EntityEventGoatRamStart != 58 || protocol.EntityEventGoatRamEnd != 59 {
		t.Fatalf("山羊冲撞事件 = %d/%d, want 58/59",
			protocol.EntityEventGoatRamStart, protocol.EntityEventGoatRamEnd)
	}
	goat := &mob{Kind: mobGoat, ID: 0x56, Dim: world.DimensionOverworld, X: 1, Y: 2, Z: 3}
	for _, status := range []uint8{protocol.EntityEventGoatRamStart, protocol.EntityEventGoatRamEnd} {
		packet := goatRamEvent(goat, status)
		packetID, offset, err := protocol.DecodeVarInt(packet.packet)
		if err != nil {
			t.Fatal(err)
		}
		if packetID != int32(protocol.PlayPacketIDEntityEvent) {
			t.Fatalf("包 ID = %d, want Entity Event", packetID)
		}
		entityID := int32(packet.packet[offset])<<24 | int32(packet.packet[offset+1])<<16 |
			int32(packet.packet[offset+2])<<8 | int32(packet.packet[offset+3])
		if entityID != goat.ID {
			t.Fatalf("实体 ID = %d, want %d", entityID, goat.ID)
		}
		if got := packet.packet[offset+4]; got != status {
			t.Fatalf("事件状态 = %d, want %d", got, status)
		}
		if packet.dim != goat.Dim || packet.x != goat.X || packet.z != goat.Z {
			t.Fatalf("广播范围 = %v/(%v,%v), want %v/(%v,%v)",
				packet.dim, packet.x, packet.z, goat.Dim, goat.X, goat.Z)
		}
	}
}

// TestGoatRamCooldownRange 验证命中后的冷却取自原版 UniformInt(600, 6000)，
// 且不超过既有测试使用的上界 goatRamCooldownTicks。
func TestGoatRamCooldownRange(t *testing.T) {
	if goatRamCooldownMinTicks != 600 || goatRamCooldownTicks != 6000 {
		t.Fatalf("冲撞冷却区间 = [%d, %d], want [600, 6000]", goatRamCooldownMinTicks, goatRamCooldownTicks)
	}
	instance := newHopperTestServer(t)
	seenMin, seenMax := goatRamCooldownTicks, goatRamCooldownMinTicks
	for i := 0; i < 4096; i++ {
		cooldown := instance.goatRamCooldownTicks()
		if cooldown < goatRamCooldownMinTicks || cooldown > goatRamCooldownTicks {
			t.Fatalf("冷却 = %d, want [%d, %d]", cooldown, goatRamCooldownMinTicks, goatRamCooldownTicks)
		}
		seenMin = min(seenMin, cooldown)
		seenMax = max(seenMax, cooldown)
	}
	if seenMax <= seenMin {
		t.Fatalf("4096 次取样冷却区间过窄：[%d, %d]", seenMin, seenMax)
	}
}

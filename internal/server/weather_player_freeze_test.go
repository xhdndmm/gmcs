//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 玩家细雪冻结的测试（3D 生物冻结的玩家侧补齐）。
//
// 原版对照（官方 1.21.11 服务端反编译）：PowderSnowBlock 的
// InsideBlockEffectType.FREEZE 对每个重叠的细雪方块给可冻结实体 +1
// （上限 getTicksRequiredToFreeze = 140）；LivingEntity.tick 的 freezing 段
// 在离开细雪或不可冻结时每 tick -2，完全冻结后每 40 tick 结算 1 点
// damageSources().freeze()；BaseFireBlock / LavaFluid 的 CLEAR_FREEZE 清零；
// LivingEntity.canFreeze 用 freeze_immune_wearables（皮革护甲任一件）豁免。
// 冻结 tick 通过 Entity Data 索引 7（DATA_TICKS_FROZEN）同步给观察者。

// playerFreezeSetup 在石质平台上把玩家脚部与头部两格换成细雪，返回服务器、
// 连接、会话与该格坐标。两层细雪意味着每个 tick 累加 2 点冻结 tick。
func playerFreezeSetup(t *testing.T, name string) (*Server, net.Conn, *session, [3]int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	clearPlayerArea(instance, bx, by-1, bz, 1, 4)
	player.setPlayerPosition(float64(bx)+0.5, float64(by), float64(bz)+0.5, 0, 0)
	powder, err := registry.BlockStateID("minecraft:powder_snow")
	if err != nil {
		t.Fatal(err)
	}
	if !instance.testWorld().SetBlock(bx, by, bz, powder) ||
		!instance.testWorld().SetBlock(bx, by+1, bz, powder) {
		t.Fatal("放置细雪失败")
	}
	return instance, conn, player, [3]int{bx, by, bz}
}

// tickPlayerFreezeOnce 推进一次玩家环境结算（只关心冻结状态时使用，避免
// 无关系统干扰断言）。参数与服务器 Tick 中的调用一致。
func tickPlayerFreezeOnce(instance *Server, player *session) {
	instance.tickPlayerEnvironment([]*session{player})
}

// TestPlayerPowderSnowFreezeAccumulatesAndDamages 验证玩家在细雪中按重叠
// 方块数累计冻结 tick、达到 140 后每 40 tick 受到 1 点冻结伤害、离开细雪后
// 每 tick 衰减 2 且不再受伤。
func TestPlayerPowderSnowFreezeAccumulatesAndDamages(t *testing.T) {
	instance, _, player, pos := playerFreezeSetup(t, "PlayerFreeze")
	bx, by, bz := pos[0], pos[1], pos[2]
	clearHurtCooldown(player)

	// 两层细雪：每 tick +2，70 tick 达到 140（原版上限）。
	for i := 0; i < mobFreezeTicksRequired/mobFreezeDecayPerTick; i++ {
		tickPlayerFreezeOnce(instance, player)
	}
	if player.ticksFrozen.Load() != mobFreezeTicksRequired {
		t.Fatalf("细雪中冻结 tick = %d, want %d（两层细雪每 tick +2）",
			player.ticksFrozen.Load(), mobFreezeTicksRequired)
	}
	healthFrozen, _, _ := player.healthStatus()

	// 完全冻结后每 40 tick 受到 1 点冻结伤害：一个 40 tick 窗口内只结算一次。
	// 服务端的受伤无敌帧按真实时间计算（原版按 tick），测试的 tick 循环没有
	// 真实间隔，因此每次 tick 前清掉无敌帧，只验证冻结伤害的周期。
	for i := 0; i < mobFreezeHurtFrequency; i++ {
		clearHurtCooldown(player)
		tickPlayerFreezeOnce(instance, player)
	}
	healthAfterFreeze, _, _ := player.healthStatus()
	if want := healthFrozen - mobFreezeDamage; healthAfterFreeze != want {
		t.Fatalf("完全冻结 %d tick 后生命 = %v, want %v",
			mobFreezeHurtFrequency, healthAfterFreeze, want)
	}

	// 离开细雪：每 tick 衰减 2，且不再受到冻结伤害。
	instance.testWorld().SetBlock(bx, by, bz, world.AirBlock)
	instance.testWorld().SetBlock(bx, by+1, bz, world.AirBlock)
	tickPlayerFreezeOnce(instance, player)
	if want := int32(mobFreezeTicksRequired - mobFreezeDecayPerTick); player.ticksFrozen.Load() != want {
		t.Fatalf("离开细雪后冻结 tick = %d, want %d", player.ticksFrozen.Load(), want)
	}
	healthAfterLeave, _, _ := player.healthStatus()
	for i := 0; i < mobFreezeTicksRequired/mobFreezeDecayPerTick; i++ {
		tickPlayerFreezeOnce(instance, player)
	}
	if player.ticksFrozen.Load() != 0 {
		t.Fatalf("离开细雪后冻结 tick = %d, want 0", player.ticksFrozen.Load())
	}
	if health, _, _ := player.healthStatus(); health != healthAfterLeave {
		t.Fatalf("离开细雪后生命 %v 变化（离开时 %v）", health, healthAfterLeave)
	}
}

// TestPlayerPowderSnowFreezeClearedByFireAndLava 验证火方块与岩浆的
// CLEAR_FREEZE 把玩家冻结 tick 清零（原版 BaseFireBlock / LavaFluid）。
func TestPlayerPowderSnowFreezeClearedByFireAndLava(t *testing.T) {
	instance, _, player, pos := playerFreezeSetup(t, "FreezeClear")
	bx, by, bz := pos[0], pos[1], pos[2]
	// 清掉细雪，否则冻结累加与清零会在同一 tick 竞争（原版两者都是方块内
	// 效果，本测试只关心清零分支）。
	instance.testWorld().SetBlock(bx, by, bz, world.AirBlock)
	instance.testWorld().SetBlock(bx, by+1, bz, world.AirBlock)
	clearHurtCooldown(player)

	player.ticksFrozen.Store(100)
	if !instance.placeFireAt(instance.testWorld(), world.DimensionOverworld, bx, by, bz) {
		t.Fatal("placeFireAt = false, want true")
	}
	tickPlayerFreezeOnce(instance, player)
	if player.ticksFrozen.Load() != 0 {
		t.Fatalf("火中冻结 tick = %d, want 0", player.ticksFrozen.Load())
	}

	instance.testWorld().SetBlock(bx, by, bz, world.LavaBlock)
	player.ticksFrozen.Store(100)
	clearHurtCooldown(player)
	tickPlayerFreezeOnce(instance, player)
	if player.ticksFrozen.Load() != 0 {
		t.Fatalf("岩浆中冻结 tick = %d, want 0", player.ticksFrozen.Load())
	}
}

// TestPlayerPowderSnowFreezeImmuneWithLeatherArmor 验证穿戴
// freeze_immune_wearables（皮革头盔）的玩家不累计冻结 tick，脱下后恢复累计。
func TestPlayerPowderSnowFreezeImmuneWithLeatherArmor(t *testing.T) {
	instance, _, player, _ := playerFreezeSetup(t, "FreezeArmor")
	helmet, err := item.FromName("minecraft:leather_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !registry.ItemInTag("minecraft:freeze_immune_wearables", helmet.ItemID) {
		t.Fatalf("皮革头盔不在 freeze_immune_wearables 标签中（物品 ID %d）", helmet.ItemID)
	}
	player.inventory.Set(item.SlotHead, helmet)
	player.refreshEquipmentSnapshot()

	for i := 0; i < mobFreezeTicksRequired/mobFreezeDecayPerTick; i++ {
		tickPlayerFreezeOnce(instance, player)
	}
	if player.ticksFrozen.Load() != 0 {
		t.Fatalf("穿皮革头盔的冻结 tick = %d, want 0（freeze_immune_wearables）",
			player.ticksFrozen.Load())
	}

	// 脱下头盔后恢复累计（同一次 tick 结算从 0 开始累加）。
	player.inventory.Set(item.SlotHead, item.Empty())
	player.refreshEquipmentSnapshot()
	for i := 0; i < mobFreezeTicksRequired/mobFreezeDecayPerTick; i++ {
		tickPlayerFreezeOnce(instance, player)
	}
	if player.ticksFrozen.Load() != mobFreezeTicksRequired {
		t.Fatalf("脱下皮革头盔后冻结 tick = %d, want %d",
			player.ticksFrozen.Load(), mobFreezeTicksRequired)
	}
}

// decodeTicksFrozenMetadata 从 Set Entity Data 负载里取出冻结 tick 字段
// （索引 7，VarInt）；该包不含此字段时 ok = false。
func decodeTicksFrozenMetadata(payload []byte) (int32, bool) {
	_, offset, err := protocol.DecodeVarInt(payload) // 包 ID
	if err != nil {
		return 0, false
	}
	_, size, err := protocol.DecodeVarInt(payload[offset:]) // 实体 ID
	if err != nil {
		return 0, false
	}
	offset += size
	for offset < len(payload) && payload[offset] != 0xFF {
		index := payload[offset]
		offset++
		typeID, size, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			return 0, false
		}
		offset += size
		switch typeID {
		case 1: // VarInt
			value, size, err := protocol.DecodeVarInt(payload[offset:])
			if err != nil {
				return 0, false
			}
			offset += size
			if index == playerTicksFrozenMetadataIndex {
				return value, true
			}
		case 0: // Byte
			if offset >= len(payload) {
				return 0, false
			}
			offset++
		default:
			return 0, false
		}
	}
	return 0, false
}

// collectTicksFrozenUpdates 发送 /list 作为输出流标记，读到该命令的 System Chat
// 为止，返回期间收到的所有冻结 tick 元数据值（输出队列按顺序写出，因此标记
// 之前的元数据包都已读到）。
func collectTicksFrozenUpdates(t *testing.T, conn net.Conn) []int32 {
	t.Helper()
	sendChatCommand(t, conn, "/list")
	deadline := time.Now().Add(playPacketTimeout)
	if err := conn.SetReadDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.SetReadDeadline(time.Now().Add(playPacketTimeout)) }()
	var values []int32
	for {
		if time.Now().After(deadline) {
			t.Fatal("未收到 /list 的系统聊天回应")
		}
		packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
		if err != nil {
			t.Fatalf("读取冻结元数据标记包: %v", err)
		}
		id, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatal(err)
		}
		if id == 0x2B { // Keep Alive
			replyKeepAlive(t, conn, packet)
			continue
		}
		if id == protocol.PlayPacketIDEntityMetadata {
			if value, ok := decodeTicksFrozenMetadata(packet); ok {
				values = append(values, value)
				continue
			}
		}
		if id == 0x77 && bytes.Contains(packet, []byte("当前有")) {
			return values
		}
	}
}

// TestPlayerPowderSnowFreezeMetadataOnChange 验证 Entity Data 索引 7
// （DATA_TICKS_FROZEN）只在冻结 tick 变化时广播：进雪累加时每次变化一个包，
// 到达上限后不再发包，离开细雪衰减时再发包。
func TestPlayerPowderSnowFreezeMetadataOnChange(t *testing.T) {
	instance, conn, player, pos := playerFreezeSetup(t, "PlayerFreezeMeta")
	bx, by, bz := pos[0], pos[1], pos[2]

	tickPlayerFreezeOnce(instance, player)
	if got := collectTicksFrozenUpdates(t, conn); len(got) != 1 || got[0] != 2 {
		t.Fatalf("第一次进雪的冻结元数据 = %v, want [2]", got)
	}
	tickPlayerFreezeOnce(instance, player)
	if got := collectTicksFrozenUpdates(t, conn); len(got) != 1 || got[0] != 4 {
		t.Fatalf("第二次进雪的冻结元数据 = %v, want [4]", got)
	}

	// 累计到上限 140 后继续待在细雪里：值不再变化，因此不应再发包。
	for player.ticksFrozen.Load() < mobFreezeTicksRequired {
		tickPlayerFreezeOnce(instance, player)
	}
	if player.ticksFrozen.Load() != mobFreezeTicksRequired {
		t.Fatalf("冻结 tick = %d, want %d", player.ticksFrozen.Load(), mobFreezeTicksRequired)
	}
	accrual := collectTicksFrozenUpdates(t, conn)
	if want := (mobFreezeTicksRequired - 4) / mobFreezeDecayPerTick; len(accrual) != want {
		t.Fatalf("到达上限前的冻结元数据数量 = %d, want %d（每 tick +2）", len(accrual), want)
	}
	if last := accrual[len(accrual)-1]; last != mobFreezeTicksRequired {
		t.Fatalf("到达上限时最后一个冻结元数据 = %d, want %d", last, mobFreezeTicksRequired)
	}
	for i := 0; i < 5; i++ {
		tickPlayerFreezeOnce(instance, player)
	}
	if got := collectTicksFrozenUpdates(t, conn); len(got) != 0 {
		t.Fatalf("冻结 tick 未变化时仍广播了元数据 %v", got)
	}

	// 离开细雪：每 tick 衰减 2，值变化时继续发包。
	instance.testWorld().SetBlock(bx, by, bz, world.AirBlock)
	instance.testWorld().SetBlock(bx, by+1, bz, world.AirBlock)
	clearHurtCooldown(player)
	tickPlayerFreezeOnce(instance, player)
	if got := collectTicksFrozenUpdates(t, conn); len(got) != 1 ||
		got[0] != int32(mobFreezeTicksRequired-mobFreezeDecayPerTick) {
		t.Fatalf("离开细雪后的冻结元数据 = %v, want [%d]",
			got, mobFreezeTicksRequired-mobFreezeDecayPerTick)
	}
}

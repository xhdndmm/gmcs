//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 1.21.11 Villager.DATA_VILLAGER_DATA 的元数据索引与
// EntityDataSerializers.VILLAGER_DATA 的序列化器 ID。数值由官方
// server-1.21.11.jar 的 dcx.cC、父类访问器计数（Entity 0–7、LivingEntity
// 8–14、Mob 15、AgeableMob 16、AbstractVillager 17）与 aly.<clinit>
// 的注册顺序核对。
const (
	wantVillagerMetadataIndex uint8 = 18
	wantVillagerMetadataType        = 18
)

// TestVillagerMetadataOnSpawnAndJoin 验证生成广播与新玩家加入
// （sendExistingEntities 跟踪补发）都会带上 DATA_VILLAGER_DATA。
func TestVillagerMetadataOnSpawnAndJoin(t *testing.T) {
	if protocol.EntityMetadataVillagerDataIndex != wantVillagerMetadataIndex ||
		protocol.EntityMetadataVillagerDataType != wantVillagerMetadataType {
		t.Fatalf("protocol 村民数据常量 = index %d/type %d, want index %d/type %d",
			protocol.EntityMetadataVillagerDataIndex, protocol.EntityMetadataVillagerDataType,
			wantVillagerMetadataIndex, wantVillagerMetadataType)
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	// 第二个玩家走 joinAt 时需要与 joinServer 相同的视距。
	cfg.ViewDistance = 2
	instance, connA := joinServer(t, cfg, "VillagerMetaA")
	findSession(t, instance, "VillagerMetaA")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	villager := instance.addMob(world.DimensionOverworld, mobVillager, x, y, z)
	if villager == nil {
		t.Fatal("生成村民失败")
	}

	wantTypeID := villagerTypeRegistryID()
	wantProfessionID := villagerProfessionRegistryID(villagerProfessionUnemployed)
	wantLevel := villagerMetadataLevel(0)

	expectVillagerAddEntity(t, connA, villager.ID)
	assertVillagerMetadata(t, connA, villager.ID, wantTypeID, wantProfessionID, wantLevel)

	// 后加入的玩家通过 sendExistingEntities 补发同一只村民。
	connB := joinAt(t, cfg, connA.RemoteAddr().String(), "VillagerMetaB")
	expectVillagerAddEntity(t, connB, villager.ID)
	assertVillagerMetadata(t, connB, villager.ID, wantTypeID, wantProfessionID, wantLevel)
}

// TestVillagerMetadataBroadcastsChanges 验证职业与交易等级变化会在下一帧
// 广播一次 DATA_VILLAGER_DATA，状态不变时不重复发包。
func TestVillagerMetadataBroadcastsChanges(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	villager := instance.addMob(world.DimensionOverworld, mobVillager,
		8.5, float64(groundY+1), 8.5)
	if villager == nil {
		t.Fatal("生成村民失败")
	}
	instance.entityMu.Lock()
	villager.NoAI = true
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)
	buffer := villagerMetadataBuffer(t, player)

	// 生成快照已经包含无业/等级 1，首帧不应重复发包。
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerMetadataPackets(t, player, villager.ID,
		villagerProfessionRegistryID(villagerProfessionUnemployed), 1); got != 0 {
		t.Fatalf("状态未变化时村民元数据包数 = %d, want 0", got)
	}

	// 认领工作站后职业变为农民：下一帧广播一次。
	instance.entityMu.Lock()
	villager.Profession = villagerProfessionFarmer
	instance.entityMu.Unlock()
	buffer.Reset()
	instance.tickMobs([]*session{player})
	farmerID := villagerProfessionRegistryID(villagerProfessionFarmer)
	if got := countVillagerMetadataPackets(t, player, villager.ID, farmerID, 1); got != 1 {
		t.Fatalf("转职后村民元数据包数 = %d, want 1", got)
	}
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerMetadataPackets(t, player, villager.ID, farmerID, 1); got != 0 {
		t.Fatalf("职业未变化时重复发送村民元数据 %d 次", got)
	}

	// 交易升级：等级从 1 变为 2。
	instance.entityMu.Lock()
	villager.TradeLevel = 2
	instance.entityMu.Unlock()
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerMetadataPackets(t, player, villager.ID, farmerID, 2); got != 1 {
		t.Fatalf("升级后村民元数据包数 = %d, want 1", got)
	}

	// 未知职业编号回退到 minecraft:none（注册表 ID 0）。
	instance.entityMu.Lock()
	villager.Profession = 200
	instance.entityMu.Unlock()
	if got := villagerProfessionRegistryID(200); got != 0 {
		t.Fatalf("未知职业注册表 ID = %d, want 0", got)
	}
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerMetadataPackets(t, player, villager.ID, 0, 2); got != 1 {
		t.Fatalf("未知职业回退后村民元数据包数 = %d, want 1", got)
	}
}

// TestVillagerMetadataSkipsNonVillagers 验证非村民实体不会收到
// DATA_VILLAGER_DATA，避免把猪等实体误编码成村民。
func TestVillagerMetadataSkipsNonVillagers(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	pig := instance.addMob(world.DimensionOverworld, mobPig,
		8.5, float64(groundY+1), 8.5)
	if pig == nil {
		t.Fatal("生成猪失败")
	}
	instance.entityMu.Lock()
	pig.NoAI = true
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)
	buffer := villagerMetadataBuffer(t, player)

	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := countVillagerMetadataPackets(t, player, pig.ID, 0, 1); got != 0 {
		t.Fatalf("非村民实体收到村民元数据 %d 次", got)
	}
}

// expectVillagerAddEntity 读取 Add Entity 包直到出现指定实体 ID。
func expectVillagerAddEntity(t *testing.T, conn net.Conn, entityID int32) {
	t.Helper()
	for {
		packet := expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析 Add Entity 包 ID: %v", err)
		}
		got, _, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("解析 Add Entity 实体 ID: %v", err)
		}
		if got == entityID {
			return
		}
	}
}

// assertVillagerMetadata 读取目标村民的 Set Entity Data 包，校验
// DATA_VILLAGER_DATA 的索引、序列化器类型、Holder 线上值与完整负载。
func assertVillagerMetadata(t *testing.T, conn net.Conn, entityID, wantTypeID, wantProfessionID, wantLevel int32) {
	t.Helper()
	for {
		packet := expectPlayPacket(t, conn, protocol.PlayPacketIDEntityMetadata)
		typeWire, professionWire, level, ok := villagerMetadataEntry(t, packet, entityID)
		if !ok {
			continue
		}
		if typeWire != wantTypeID+1 {
			t.Fatalf("村民类型线上值 = %d, want 注册表 ID %d + 1", typeWire, wantTypeID)
		}
		if professionWire != wantProfessionID+1 {
			t.Fatalf("职业线上值 = %d, want 注册表 ID %d + 1", professionWire, wantProfessionID)
		}
		if level != wantLevel {
			t.Fatalf("村民等级 = %d, want %d", level, wantLevel)
		}
		want := protocol.AppendVarInt(nil, int32(protocol.PlayPacketIDEntityMetadata))
		want = protocol.AppendVarInt(want, entityID)
		want = append(want, protocol.EntityMetadataVillagerDataIndex)
		want = append(want, protocol.EntityMetadataVillagerDataType)
		want = protocol.AppendVarInt(want, wantTypeID+1)
		want = protocol.AppendVarInt(want, wantProfessionID+1)
		want = protocol.AppendVarInt(want, wantLevel)
		want = append(want, 0xFF)
		if !bytes.Equal(packet, want) {
			t.Fatalf("村民元数据包 = %x, want %x", packet, want)
		}
		return
	}
}

// villagerMetadataEntry 在目标实体的元数据包中查找 DATA_VILLAGER_DATA，
// 跳过 byte/varint/boolean 等基类字段。其他实体的包返回 ok=false。
func villagerMetadataEntry(t *testing.T, packet []byte, entityID int32) (int32, int32, int32, bool) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("解析 Set Entity Data 包 ID: %v", err)
	}
	gotEntityID, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析 Set Entity Data 实体 ID: %v", err)
	}
	offset += size
	if gotEntityID != entityID {
		return 0, 0, 0, false
	}
	for offset < len(packet) && packet[offset] != 0xFF {
		index := packet[offset]
		offset++
		metaType, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("解析元数据类型: %v", err)
		}
		offset += size
		switch metaType {
		case 0, 8: // byte / boolean
			if offset >= len(packet) {
				t.Fatal("元数据负载截断")
			}
			offset++
		case 1: // varint
			_, n, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatalf("解析 VarInt 元数据: %v", err)
			}
			offset += n
		case protocol.EntityMetadataVillagerDataType:
			typeWire, n, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatalf("解析村民类型: %v", err)
			}
			offset += n
			professionWire, n, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatalf("解析村民职业: %v", err)
			}
			offset += n
			level, n, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatalf("解析村民等级: %v", err)
			}
			offset += n
			return typeWire, professionWire, level, true
		default:
			t.Fatalf("未预期的村民元数据类型 %d（索引 %d）", metaType, index)
		}
	}
	return 0, 0, 0, false
}

// villagerMetadataBuffer 返回测试会话的内存写缓冲。
func villagerMetadataBuffer(t *testing.T, player *session) *bytes.Buffer {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	return buffer
}

// countVillagerMetadataPackets 返回写缓冲中指定职业/等级的村民元数据包数。
func countVillagerMetadataPackets(t *testing.T, player *session, entityID, professionID, level int32) int {
	t.Helper()
	packet := protocol.EncodeEntityMetadataVillagerData(entityID, protocol.EntityMetadataVillagerDataIndex,
		villagerTypeRegistryID(), professionID, level)
	return bytes.Count(villagerMetadataBuffer(t, player).Bytes(), packet)
}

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
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 1.21.11 Frog.DATA_VARIANT_ID 的元数据索引与
// EntityDataSerializers.FROG_VARIANT 的序列化器 ID。数值由官方
// server-1.21.11.jar 的 Frog.defineSynchedData、父类访问器计数与
// EntityDataSerializers.<clinit> 的注册顺序核对。
const (
	wantFrogVariantMetadataIndex uint8 = 17
	wantFrogVariantMetadataType        = 25
)

// TestFrogVariantMetadataOnSpawnAndJoin 验证三种青蛙变体在生成广播与
// 新玩家加入（sendExistingEntities 跟踪补发）两条路径都会收到
// DATA_VARIANT_ID 元数据。负载是 Holder<FrogVariant>，线上值为
// minecraft:frog_variant 同步注册表 ID + 1。
func TestFrogVariantMetadataOnSpawnAndJoin(t *testing.T) {
	if protocol.EntityMetadataFrogVariantIndex != wantFrogVariantMetadataIndex ||
		protocol.EntityMetadataFrogVariantType != wantFrogVariantMetadataType {
		t.Fatalf("protocol 青蛙变体常量 = index %d/type %d, want index %d/type %d",
			protocol.EntityMetadataFrogVariantIndex, protocol.EntityMetadataFrogVariantType,
			wantFrogVariantMetadataIndex, wantFrogVariantMetadataType)
	}

	cases := []struct {
		name       string
		suffix     string
		biome      string
		variant    uint8
		registryID int32
	}{
		// 注册表顺序由客户端内置数据包目录决定：cold=0、temperate=1、warm=2。
		{"temperate", "T", "minecraft:plains", frogVariantTemperate, 1},
		{"warm", "W", "minecraft:desert", frogVariantWarm, 2},
		{"cold", "C", "minecraft:snowy_plains", frogVariantCold, 0},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			registryID, ok := registry.SyncEntryID("minecraft:frog_variant", "minecraft:"+tc.name)
			if !ok || registryID != tc.registryID {
				t.Fatalf("frog_variant %s 的同步 ID = %d (ok=%v), want %d",
					tc.name, registryID, ok, tc.registryID)
			}

			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			// 第二个玩家走 joinAt 时需要与 joinServer 相同的视距。
			cfg.ViewDistance = 2
			instance, connA := joinServer(t, cfg, "FrogMetaA"+tc.suffix)
			// 生成广播只发给已完成加入的会话；joinAt 返回时服务端可能尚未
			// 执行 markJoined，先等待会话就绪，避免调度相关的偶发失败。
			findSession(t, instance, "FrogMetaA"+tc.suffix)
			frog := spawnFrogWithVariant(t, instance, tc.biome, tc.variant)

			// 生成时已跟踪的玩家收到 Add Entity 后的变体元数据。
			expectFrogAddEntity(t, connA, frog.ID)
			assertFrogVariantMetadata(t, connA, frog.ID, tc.registryID+1)

			// 后加入的玩家通过 sendExistingEntities 补发同一只青蛙。
			connB := joinAt(t, cfg, connA.RemoteAddr().String(), "FrogMetaB"+tc.suffix)
			expectFrogAddEntity(t, connB, frog.ID)
			assertFrogVariantMetadata(t, connB, frog.ID, tc.registryID+1)
		})
	}
}

// spawnFrogWithVariant 把出生点群系设为 biome 后生成一只青蛙，并确认
// 服务端记录了期望的变体。
func spawnFrogWithVariant(t *testing.T, instance *Server, biome string, wantVariant uint8) *mob {
	t.Helper()
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	setTestBiome(t, instance.testWorld(), int(x), int(z), uint16(frogBiomeID(t, biome)))
	frog := instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	if frog == nil {
		t.Fatal("生成青蛙失败")
	}
	if frog.FrogVariant != wantVariant {
		t.Fatalf("生成的青蛙变体 = %d, want %d", frog.FrogVariant, wantVariant)
	}
	return frog
}

// expectFrogAddEntity 读取 Add Entity 包直到出现指定实体 ID（跳过其他实体）。
func expectFrogAddEntity(t *testing.T, conn net.Conn, entityID int32) {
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

// assertFrogVariantMetadata 读取目标青蛙的 Set Entity Data 包，校验
// DATA_VARIANT_ID 的索引、序列化器类型、值和完整负载。
func assertFrogVariantMetadata(t *testing.T, conn net.Conn, entityID, wireValue int32) {
	t.Helper()
	for {
		packet := expectPlayPacket(t, conn, protocol.PlayPacketIDEntityMetadata)
		index, metaType, value, ok := frogVariantMetadataEntry(t, packet, entityID)
		if !ok {
			continue
		}
		if index != wantFrogVariantMetadataIndex {
			t.Fatalf("青蛙变体元数据索引 = %d, want %d", index, wantFrogVariantMetadataIndex)
		}
		if metaType != wantFrogVariantMetadataType {
			t.Fatalf("青蛙变体元数据序列化器 = %d, want %d", metaType, wantFrogVariantMetadataType)
		}
		if value != wireValue {
			t.Fatalf("青蛙变体元数据值 = %d, want %d", value, wireValue)
		}
		want := protocol.AppendVarInt(nil, int32(protocol.PlayPacketIDEntityMetadata))
		want = protocol.AppendVarInt(want, entityID)
		want = append(want, wantFrogVariantMetadataIndex)
		want = append(want, wantFrogVariantMetadataType)
		want = protocol.AppendVarInt(want, wireValue)
		want = append(want, 0xFF)
		if !bytes.Equal(packet, want) {
			t.Fatalf("青蛙变体元数据包 = %x, want %x", packet, want)
		}
		return
	}
}

// frogVariantMetadataEntry 在目标实体的元数据包中查找 DATA_VARIANT_ID。
// 青蛙的非变体元数据只有幼年布尔（类型 8）；其他实体的包直接跳过。
func frogVariantMetadataEntry(t *testing.T, packet []byte, entityID int32) (uint8, int32, int32, bool) {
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
		case 8: // boolean（幼年标志）
			if index == wantFrogVariantMetadataIndex {
				t.Fatalf("青蛙变体索引被编码为 boolean")
			}
			if offset >= len(packet) {
				t.Fatal("boolean 元数据截断")
			}
			offset++
		case wantFrogVariantMetadataType:
			value, size, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				t.Fatalf("解析青蛙变体值: %v", err)
			}
			offset += size
			return index, metaType, value, true
		default:
			t.Fatalf("未预期的青蛙元数据类型 %d（索引 %d）", metaType, index)
		}
	}
	return 0, 0, 0, false
}

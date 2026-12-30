//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 本文件是 clientbound 编码函数的静态审计表：列出 internal/protocol 中全部
// 导出 Encode* 函数，逐行记录官方包名、协议包 ID、所处阶段、示例包、
// 现有测试依据，以及是否已接入官方客户端 oracle。
//
// TestClientboundPacketAuditCoversAllEncoders 用 go/ast 扫描本包非测试文件，
// 保证“新增 Encode* 函数必须进表”，并校验每行的 verifiedBy 确实指向包内
// 真实存在的 Test*/Example* 函数、oracle 行确实被 oracle_test.go 引用。
// TestClientboundPacketAuditSampleEncoding 调用每行的 sample，确认首个
// VarInt 字段（包 ID）与表中 id 一致——编码函数改了 ID 会立即失败。
//
// 级别与测试名的完整清单见 docs/PACKET_ORACLE.md 的“验证级别与测试覆盖”。

import (
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// 协议阶段。
const (
	packetStageLogin         = "login"
	packetStageConfiguration = "configuration"
	packetStagePlay          = "play"
)

var packetAuditUUID = [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}

// clientboundPacketAudit 是审计表的一行。
type clientboundPacketAudit struct {
	// name 是 1.21.11 官方包名（例如 "minecraft:animate"）；login 阶段的包名
	// 不在 docs/PACKET_ORACLE.md 的官方表内，这里写成 "login:<描述>"，
	// 不引用未核实的官方注册名。
	name string
	// id 是官方 clientbound 包 ID（与 sample() 输出的首个 VarInt 必须一致）。
	id int32
	// stage 是 auth 之后的发送阶段：login / configuration / play。
	stage string
	// encode 是本包内编码函数名，必须能被 go/ast 在非测试文件里找到。
	encode string
	// sample 用固定输入编码一个包，用于校验包 ID 前缀。
	sample func() []byte
	// verifiedBy 是覆盖该编码函数的测试函数名（必须真实存在）。
	verifiedBy []string
	// oracle 表示 oracle_test.go 已用官方 StreamCodec 解码该编码函数。
	oracle bool
}

// clientboundPackets 按编码函数名字母序排列，覆盖本包全部导出 Encode* 函数。
var clientboundPackets = []clientboundPacketAudit{
	{
		name: "minecraft:add_entity", id: 0x01, stage: packetStagePlay, encode: "EncodeAddEntity",
		sample: func() []byte {
			return EncodeAddEntity(42, packetAuditUUID, 7, 1.5, 64, -3.25, 0.1, 0.2, 0.3, 90, -45)
		},
		verifiedBy: []string{"TestEncodeAddEntity", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:add_entity", id: 0x01, stage: packetStagePlay, encode: "EncodeAddEntityWithData",
		sample: func() []byte {
			return EncodeAddEntityWithData(42, packetAuditUUID, 7, 1.5, 64, -3.25, 0.1, 0.2, 0.3, 90, -45, 1234)
		},
		verifiedBy: []string{"TestEncodeAddEntityWithData"},
		oracle:     true,
	},
	{
		name: "minecraft:animate", id: 0x02, stage: packetStagePlay, encode: "EncodeAnimate",
		sample: func() []byte {
			return EncodeAnimate(300, 3)
		},
		verifiedBy: []string{"TestClientboundLayoutAnimate"},
		oracle:     true,
	},
	{
		name: "minecraft:award_stats", id: 0x03, stage: packetStagePlay, encode: "EncodeAwardStatistics",
		sample: func() []byte {
			return EncodeAwardStatistics([]StatisticEntry{{Category: StatTypeCustom, Stat: CustomStatWalkOneCm, Value: 1200}})
		},
		verifiedBy: []string{"TestF35StatsEncodeAwardStatistics"},
		oracle:     true,
	},
	{
		name: "minecraft:block_event", id: 0x07, stage: packetStagePlay, encode: "EncodeBlockAction",
		sample: func() []byte {
			return EncodeBlockAction(10, 64, -3, 1, 2, 54)
		},
		verifiedBy: []string{"TestClientboundLayoutBlockAction"},
		oracle:     true,
	},
	{
		name: "minecraft:block_changed_ack", id: 0x04, stage: packetStagePlay, encode: "EncodeBlockChangedAck",
		sample: func() []byte {
			return EncodeBlockChangedAck(300)
		},
		verifiedBy: []string{"TestClientboundLayoutBlockChangedAck"},
		oracle:     true,
	},
	{
		name: "minecraft:block_destruction", id: 0x05, stage: packetStagePlay, encode: "EncodeBlockDestruction",
		sample: func() []byte {
			return EncodeBlockDestruction(42, 10, 64, -3, -1)
		},
		verifiedBy: []string{"TestClientboundLayoutBlockDestruction"},
		oracle:     true,
	},
	{
		name: "minecraft:block_update", id: 0x08, stage: packetStagePlay, encode: "EncodeBlockUpdate",
		sample: func() []byte {
			return EncodeBlockUpdate(10, 64, -3, 12345)
		},
		verifiedBy: []string{"TestEncodeBlockUpdate", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:boss_event", id: 0x09, stage: packetStagePlay, encode: "EncodeBossBarAdd",
		sample: func() []byte {
			return EncodeBossBarAdd(packetAuditUUID, AppendNBTString(nil, "Boss"), 0.5, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagDarkenSky)
		},
		verifiedBy: []string{"TestEncodeBossBarAdd"},
		oracle:     true,
	},
	{
		name: "minecraft:boss_event", id: 0x09, stage: packetStagePlay, encode: "EncodeBossBarAddString",
		sample: func() []byte {
			return EncodeBossBarAddString(packetAuditUUID, "Boss", 0.5, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagDarkenSky)
		},
		verifiedBy: []string{"TestEncodeBossBarAdd"},
		oracle:     true,
	},
	{
		name: "minecraft:boss_event", id: 0x09, stage: packetStagePlay, encode: "EncodeBossBarAddTranslatable",
		sample: func() []byte {
			return EncodeBossBarAddTranslatable(packetAuditUUID, "entity.minecraft.wither", 0.5, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagDarkenSky)
		},
		verifiedBy: []string{"TestEncodeBossBarTitleNBT", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:boss_event", id: 0x09, stage: packetStagePlay, encode: "EncodeBossBarHealth",
		sample: func() []byte {
			return EncodeBossBarHealth(packetAuditUUID, 0.25)
		},
		verifiedBy: []string{"TestEncodeBossBarUpdates", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:boss_event", id: 0x09, stage: packetStagePlay, encode: "EncodeBossBarProperties",
		sample: func() []byte {
			return EncodeBossBarProperties(packetAuditUUID, BossBarFlagPlayBossMusic)
		},
		verifiedBy: []string{"TestEncodeBossBarUpdates", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:boss_event", id: 0x09, stage: packetStagePlay, encode: "EncodeBossBarRemove",
		sample: func() []byte {
			return EncodeBossBarRemove(packetAuditUUID)
		},
		verifiedBy: []string{"TestEncodeBossBarUpdates", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:boss_event", id: 0x09, stage: packetStagePlay, encode: "EncodeBossBarStyle",
		sample: func() []byte {
			return EncodeBossBarStyle(packetAuditUUID, BossBarColorRed, BossBarOverlayNotched10)
		},
		verifiedBy: []string{"TestEncodeBossBarUpdates", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:boss_event", id: 0x09, stage: packetStagePlay, encode: "EncodeBossBarTitle",
		sample: func() []byte {
			return EncodeBossBarTitle(packetAuditUUID, AppendNBTString(nil, "Boss"))
		},
		verifiedBy: []string{"TestEncodeBossBarUpdates"},
		oracle:     true,
	},
	{
		name: "minecraft:custom_payload", id: 0x01, stage: packetStageConfiguration, encode: "EncodeBrand",
		sample: func() []byte {
			return EncodeBrand("gmcs")
		},
		verifiedBy: []string{"TestEncodeBrand", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:change_difficulty", id: 0x0A, stage: packetStagePlay, encode: "EncodeChangeDifficulty",
		sample: func() []byte {
			return EncodeChangeDifficulty(2, true)
		},
		verifiedBy: []string{"TestEncodeChangeDifficulty", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:chunk_batch_finished", id: 0x0B, stage: packetStagePlay, encode: "EncodeChunkBatchFinished",
		sample: func() []byte {
			return EncodeChunkBatchFinished(300)
		},
		verifiedBy: []string{"TestClientboundLayoutChunkBatchFinished"},
		oracle:     true,
	},
	{
		name: "minecraft:chunk_batch_start", id: 0x0C, stage: packetStagePlay, encode: "EncodeChunkBatchStart",
		sample: func() []byte {
			return EncodeChunkBatchStart()
		},
		verifiedBy: []string{"TestClientboundLayoutChunkBatchStart"},
		oracle:     true,
	},
	{
		name: "minecraft:clear_titles", id: 0x0E, stage: packetStagePlay, encode: "EncodeClearTitles",
		sample: func() []byte {
			return EncodeClearTitles(false)
		},
		verifiedBy: []string{"TestEncodeTitlePackets", "TestClientboundLayoutClearTitles"},
		oracle:     true,
	},
	{
		name: "minecraft:take_item_entity", id: 0x7A, stage: packetStagePlay, encode: "EncodeCollect",
		sample: func() []byte {
			return EncodeCollect(7, 42, 3)
		},
		verifiedBy: []string{"TestEncodeCollect"},
		oracle:     true,
	},
	{
		name: "minecraft:cookie_request", id: 0x00, stage: packetStageConfiguration, encode: "EncodeConfigurationCookieRequest",
		sample: func() []byte {
			return EncodeConfigurationCookieRequest("gmcs:test")
		},
		verifiedBy: []string{"TestClientboundLayoutConfigurationCookieRequest"},
		oracle:     true,
	},
	{
		name: "minecraft:server_links", id: 0x10, stage: packetStageConfiguration, encode: "EncodeConfigurationServerLinks",
		sample: func() []byte {
			return EncodeConfigurationServerLinks([]ServerLink{{KnownType: ServerLinkStatus, URL: "https://status.example.com"}})
		},
		verifiedBy: []string{"TestClientboundLayoutConfigurationServerLinks"},
		oracle:     true,
	},
	{
		name: "minecraft:container_close", id: 0x11, stage: packetStagePlay, encode: "EncodeContainerClose",
		sample: func() []byte {
			return EncodeContainerClose(3)
		},
		verifiedBy: []string{"TestClientboundLayoutContainerClose"},
		oracle:     true,
	},
	{
		name: "minecraft:container_set_content", id: 0x12, stage: packetStagePlay, encode: "EncodeContainerSetContent",
		sample: func() []byte {
			return EncodeContainerSetContent(3, 7, [][]byte{{0x00}, {0x00}}, []byte{0x00})
		},
		verifiedBy: []string{"TestClientboundLayoutContainerSetContent"},
		oracle:     true,
	},
	{
		name: "minecraft:cookie_request", id: 0x15, stage: packetStagePlay, encode: "EncodeCookieRequest",
		sample: func() []byte {
			return EncodeCookieRequest("gmcs:test")
		},
		verifiedBy: []string{"TestClientboundLayoutCookieRequest"},
		oracle:     true,
	},
	{
		name: "minecraft:damage_event", id: 0x19, stage: packetStagePlay, encode: "EncodeDamageEvent",
		sample: func() []byte {
			return EncodeDamageEvent(5, 28, 3, 3, nil)
		},
		verifiedBy: []string{"TestEncodeDamageEvent"},
		oracle:     true,
	},
	{
		name: "minecraft:commands", id: 0x10, stage: packetStagePlay, encode: "EncodeDeclareCommands",
		sample: func() []byte {
			return EncodeDeclareCommands([]CommandDef{{Name: "help"}})
		},
		verifiedBy: []string{"TestEncodeDeclareCommands"},
		oracle:     true,
	},
	{
		name: "login:hello", id: 0x01, stage: packetStageLogin, encode: "EncodeEncryptionRequest",
		sample: func() []byte {
			return EncodeEncryptionRequest("", []byte{1, 2, 3}, []byte{4, 5}, true)
		},
		verifiedBy: []string{"TestEncodeEncryptionRequest"},
		oracle:     true,
	},
	{
		name: "minecraft:remove_entities", id: 0x4B, stage: packetStagePlay, encode: "EncodeEntityDestroy",
		sample: func() []byte {
			return EncodeEntityDestroy([]int32{7, 42})
		},
		verifiedBy: []string{"TestEncodeEntityDestroy"},
		oracle:     true,
	},
	{
		name: "minecraft:entity_event", id: 0x22, stage: packetStagePlay, encode: "EncodeEntityEvent",
		sample: func() []byte {
			return EncodeEntityEvent(42, 3)
		},
		verifiedBy: []string{"TestEncodeEntityEventAndHurtAnimation", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:rotate_head", id: 0x51, stage: packetStagePlay, encode: "EncodeEntityHeadRotation",
		sample: func() []byte {
			return EncodeEntityHeadRotation(42, 90)
		},
		verifiedBy: []string{"TestClientboundLayoutEntityHeadRotation"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataArmadilloState",
		sample: func() []byte {
			return EncodeEntityMetadataArmadilloState(42, 1)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataArmadilloState"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataBlockState",
		sample: func() []byte {
			return EncodeEntityMetadataBlockState(42, 9, 1234)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataBlockState", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataBool",
		sample: func() []byte {
			return EncodeEntityMetadataBool(42, 17, true)
		},
		verifiedBy: []string{"TestClientboundLayoutEntityMetadataBool"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataByte",
		sample: func() []byte {
			return EncodeEntityMetadataByte(42, 16, 0x7F)
		},
		verifiedBy: []string{"TestClientboundLayoutEntityMetadataByte"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataComponent",
		sample: func() []byte {
			return EncodeEntityMetadataComponent(42, 23, AppendNBTString(nil, "hello"))
		},
		verifiedBy: []string{"TestDisplayEntityMetadataIndices"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataDirection",
		sample: func() []byte {
			return EncodeEntityMetadataDirection(42, 8, 1)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataDirectionAndPaintingVariant"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataFloat",
		sample: func() []byte {
			return EncodeEntityMetadataFloat(42, 9, 1.5)
		},
		verifiedBy: []string{"TestClientboundLayoutEntityMetadataFloat"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataFrogVariant",
		sample: func() []byte {
			return EncodeEntityMetadataFrogVariant(42, EntityMetadataFrogVariantIndex, 2)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataFrogVariant"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataHumanoidArm",
		sample: func() []byte {
			return EncodeEntityMetadataHumanoidArm(42, 15, 1)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataHumanoidArm"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataItem",
		sample: func() []byte {
			return EncodeEntityMetadataItem(42, auditItemSlot(1, 1))
		},
		verifiedBy: []string{"TestEncodeEntityMetadataItem"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataItemAt",
		sample: func() []byte {
			return EncodeEntityMetadataItemAt(42, 23, auditItemSlot(1, 1))
		},
		verifiedBy: []string{"TestDisplayEntityMetadataIndices"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataOptionalBlockPos",
		sample: func() []byte {
			return EncodeEntityMetadataOptionalBlockPos(42, 8, &[3]int{10, 64, -3})
		},
		verifiedBy: []string{"TestEncodeEntityMetadataOptionalBlockPos"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataOptionalBlockState",
		sample: func() []byte {
			return EncodeEntityMetadataOptionalBlockState(42, 16, 1234)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataOptionalBlockState"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataOptionalInt",
		sample: func() []byte {
			value := int32(7)
			return EncodeEntityMetadataOptionalInt(42, 19, &value)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataOptionalInt"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataOptionalText",
		sample: func() []byte {
			return EncodeEntityMetadataOptionalText(42, 2, AppendNBTString(nil, "name"))
		},
		verifiedBy: []string{"TestEncodeEntityMetadataOptionalText"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataPaintingVariant",
		sample: func() []byte {
			return EncodeEntityMetadataPaintingVariant(42, 9, 3)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataDirectionAndPaintingVariant"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataPose",
		sample: func() []byte {
			return EncodeEntityMetadataPose(42, 6, 2)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataPose"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataRegistryHolder",
		sample: func() []byte {
			return EncodeEntityMetadataRegistryHolder(42, EntityMetadataCowVariantIndex, EntityMetadataCowVariantType, 1)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataRegistryHolder"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataProfile",
		sample: func() []byte {
			return EncodeEntityMetadataProfile(42, 17, auditProfilePayload())
		},
		verifiedBy: []string{"TestEncodeEntityMetadataProfile"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataSkinParts",
		sample: func() []byte {
			return EncodeEntityMetadataSkinParts(42, 0x7F)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataSkinParts"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataVarInt",
		sample: func() []byte {
			return EncodeEntityMetadataVarInt(42, 1, 300)
		},
		verifiedBy: []string{"TestClientboundLayoutEntityMetadataVarInt", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataWeatheringCopperState",
		sample: func() []byte {
			return EncodeEntityMetadataWeatheringCopperState(42, 3)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataWeatheringCopperState"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataVillagerData",
		sample: func() []byte {
			return EncodeEntityMetadataVillagerData(42, EntityMetadataVillagerDataIndex, 2, 5, 3)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataVillagerData"},
		oracle:     true,
	},
	{
		name: "minecraft:entity_position_sync", id: 0x23, stage: packetStagePlay, encode: "EncodeEntityPositionSync",
		sample: func() []byte {
			return EncodeEntityPositionSync(42, 1.5, 64, -3.25, 0.1, 0.2, 0.3, 90, -45, true)
		},
		verifiedBy: []string{"TestEncodeEntityPositionSync"},
		oracle:     true,
	},
	{
		name: "minecraft:sound_entity", id: 0x72, stage: packetStagePlay, encode: "EncodeEntitySoundEffect",
		sample: func() []byte {
			return EncodeEntitySoundEffect(1807, 2, 42, 1.5, 0.8, 42)
		},
		verifiedBy: []string{"TestEncodeSoundPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_motion", id: 0x63, stage: packetStagePlay, encode: "EncodeEntityVelocity",
		sample: func() []byte {
			return EncodeEntityVelocity(42, 0.1, 0.2, 0.3)
		},
		verifiedBy: []string{"TestClientboundLayoutEntityVelocity", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:explode", id: 0x24, stage: packetStagePlay, encode: "EncodeExplosion",
		sample: func() []byte {
			return EncodeExplosion(1.5, 64, -3.25, 4, 7, ParticleExplosion)
		},
		verifiedBy: []string{"TestEncodeExplosionLayout", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:update_enabled_features", id: 0x0C, stage: packetStageConfiguration, encode: "EncodeFeatureFlags",
		sample: func() []byte {
			return EncodeFeatureFlags([]string{"minecraft:vanilla"})
		},
		verifiedBy: []string{"TestEncodeFeatureFlags"},
		oracle:     true,
	},
	{
		name: "minecraft:code_of_conduct", id: 0x13, stage: packetStageConfiguration, encode: "EncodeCodeOfConduct",
		sample: func() []byte {
			return EncodeCodeOfConduct("Be nice.")
		},
		verifiedBy: []string{"TestEncodeCodeOfConduct"},
		oracle:     false,
	},
	{
		name: "minecraft:finish_configuration", id: 0x03, stage: packetStageConfiguration, encode: "EncodeFinishConfiguration",
		sample: func() []byte {
			return EncodeFinishConfiguration()
		},
		verifiedBy: []string{"TestClientboundOracleRejectsTrailingBytes", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:forget_level_chunk", id: 0x25, stage: packetStagePlay, encode: "EncodeForgetLevelChunk",
		sample: func() []byte {
			return EncodeForgetLevelChunk(3, -7)
		},
		verifiedBy: []string{"TestClientboundLayoutForgetLevelChunk"},
		oracle:     true,
	},
	{
		name: "minecraft:game_event", id: 0x26, stage: packetStagePlay, encode: "EncodeGameEvent",
		sample: func() []byte {
			return EncodeGameEvent(13, 0)
		},
		verifiedBy: []string{"TestClientboundLayoutGameEvent"},
		oracle:     true,
	},
	{
		name: "minecraft:hurt_animation", id: 0x29, stage: packetStagePlay, encode: "EncodeHurtAnimation",
		sample: func() []byte {
			return EncodeHurtAnimation(42, -90)
		},
		verifiedBy: []string{"TestEncodeEntityEventAndHurtAnimation"},
		oracle:     true,
	},
	{
		name: "minecraft:initialize_border", id: 0x2A, stage: packetStagePlay, encode: "EncodeInitializeWorldBorder",
		sample: func() []byte {
			return EncodeInitializeWorldBorder(0, 0, 128, 128, 0, 29999984, 5, 15)
		},
		verifiedBy: []string{"TestEncodeInitializeWorldBorder"},
		oracle:     true,
	},
	{
		name: "minecraft:keep_alive", id: 0x2B, stage: packetStagePlay, encode: "EncodeKeepAlivePlay",
		sample: func() []byte {
			return EncodeKeepAlivePlay(1234567890123)
		},
		verifiedBy: []string{"TestClientboundLayoutKeepAlivePlay"},
		oracle:     true,
	},
	{
		name: "minecraft:select_known_packs", id: 0x0E, stage: packetStageConfiguration, encode: "EncodeKnownPacks",
		sample: func() []byte {
			return EncodeKnownPacks([]KnownPack{{Namespace: "minecraft", ID: "core", Version: "1.21.11"}})
		},
		verifiedBy: []string{"TestEncodeKnownPacks"},
		oracle:     true,
	},
	{
		name: "minecraft:level_particles", id: 0x2E, stage: packetStagePlay, encode: "EncodeLevelParticles",
		sample: func() []byte {
			return EncodeLevelParticles(1, 64, -3, 0.1, 0.2, 0.3, 0.05, 3, ParticleExplosion, true)
		},
		verifiedBy: []string{"TestEncodeLevelParticles", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "login:disconnect", id: 0x00, stage: packetStageLogin, encode: "EncodeLoginDisconnect",
		sample: func() []byte {
			return EncodeLoginDisconnect("banned")
		},
		verifiedBy: []string{"TestClientboundLayoutLoginDisconnect"},
		oracle:     true,
	},
	{
		name: "minecraft:login", id: 0x30, stage: packetStagePlay, encode: "EncodeLoginPlay",
		sample: func() []byte {
			return EncodeLoginPlay(LoginPlayData{
				EntityID:           7,
				DimensionNames:     []string{"minecraft:overworld"},
				MaxPlayers:         20,
				ViewDistance:       10,
				SimulationDistance: 8,
				Spawn: SpawnInfo{
					DimensionName:    "minecraft:overworld",
					GameMode:         1,
					PreviousGameMode: 0xFF,
					SeaLevel:         63,
				},
			})
		},
		verifiedBy: []string{"TestEncodeLoginPlay", "TestClientboundLayoutLoginPlay"},
		oracle:     true,
	},
	{
		name: "login:login_success", id: 0x02, stage: packetStageLogin, encode: "EncodeLoginSuccess",
		sample: func() []byte {
			return EncodeLoginSuccess(packetAuditUUID, "Steve")
		},
		verifiedBy: []string{"TestEncodeLoginSuccess"},
		oracle:     true,
	},
	{
		name: "login:login_success", id: 0x02, stage: packetStageLogin, encode: "EncodeLoginSuccessWithProperties",
		sample: func() []byte {
			return EncodeLoginSuccessWithProperties(packetAuditUUID, "Steve", []GameProfileProperty{
				{Name: "textures", Value: "v", Signed: true, Signature: "sig"},
			})
		},
		verifiedBy: []string{"TestClientboundLayoutLoginSuccessWithProperties"},
		oracle:     true,
	},
	{
		name: "minecraft:map_item_data", id: 0x31, stage: packetStagePlay, encode: "EncodeMapItemData",
		sample: func() []byte {
			patch := &MapPatch{Columns: 1, Rows: 1, X: 0, Z: 0, Colors: []byte{1}}
			return EncodeMapItemData(7, 0, false, nil, patch)
		},
		verifiedBy: []string{"TestClientboundLayoutMapItemData", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:merchant_offers", id: 0x32, stage: packetStagePlay, encode: "EncodeMerchantOffers",
		sample: func() []byte {
			return EncodeMerchantOffers(3, [][]byte{auditMerchantOffer()}, 2, 100, true, false)
		},
		verifiedBy: []string{"TestClientboundLayoutMerchantOffers"},
		oracle:     true,
	},
	{
		name: "minecraft:move_vehicle", id: 0x37, stage: packetStagePlay, encode: "EncodeMoveVehicle",
		sample: func() []byte {
			return EncodeMoveVehicle(1.5, 64, -3.25, 90, -45)
		},
		verifiedBy: []string{"TestClientboundLayoutMoveVehicle"},
		oracle:     true,
	},
	{
		name: "minecraft:block_entity_data", id: 0x06, stage: packetStagePlay, encode: "EncodeMovingPistonBlockEntity",
		sample: func() []byte {
			return EncodeMovingPistonBlockEntity(10, 64, -3, "east", "minecraft:piston_head", nil, 0.5, true, false)
		},
		verifiedBy: []string{"TestEncodeMovingPistonBlockEntity"},
		oracle:     true,
	},
	{
		name: "minecraft:mount_screen_open", id: 0x28, stage: packetStagePlay, encode: "EncodeMountScreenOpen",
		sample: func() []byte {
			return EncodeMountScreenOpen(7, 5, 9001)
		},
		verifiedBy: []string{"TestEncodeMountScreenOpen"},
		oracle:     true,
	},
	{
		name: "minecraft:open_book", id: 0x38, stage: packetStagePlay, encode: "EncodeOpenBook",
		sample: func() []byte {
			return EncodeOpenBook(1)
		},
		verifiedBy: []string{"TestF39S2COpenBook"},
		oracle:     true,
	},
	{
		name: "minecraft:open_screen", id: 0x39, stage: packetStagePlay, encode: "EncodeOpenScreen",
		sample: func() []byte {
			return EncodeOpenScreen(3, MenuTypeGeneric9x3, "Chest")
		},
		verifiedBy: []string{"TestClientboundLayoutOpenScreen"},
		oracle:     true,
	},
	{
		name: "minecraft:open_sign_editor", id: 0x3A, stage: packetStagePlay, encode: "EncodeOpenSignEditor",
		sample: func() []byte {
			return EncodeOpenSignEditor(10, 64, -3, true)
		},
		verifiedBy: []string{"TestF31SignEncodeOpenSignEditor"},
		oracle:     true,
	},
	{
		name: "minecraft:ping", id: 0x3B, stage: packetStagePlay, encode: "EncodePing",
		sample: func() []byte {
			return EncodePing(-123456789)
		},
		verifiedBy: []string{"TestF39S2CPing"},
		oracle:     true,
	},
	{
		name: "minecraft:place_ghost_recipe", id: 0x3D, stage: packetStagePlay, encode: "EncodePlaceGhostRecipe",
		sample: func() []byte {
			return EncodePlaceGhostRecipe(3, auditRecipeDisplay())
		},
		verifiedBy: []string{"TestClientboundLayoutPlaceGhostRecipe"},
		oracle:     true,
	},
	{
		name: "minecraft:disconnect", id: 0x20, stage: packetStagePlay, encode: "EncodePlayDisconnect",
		sample: func() []byte {
			return EncodePlayDisconnect("Kicked")
		},
		verifiedBy: []string{"TestClientboundLayoutPlayDisconnect"},
		oracle:     true,
	},
	{
		name: "minecraft:disconnect", id: 0x20, stage: packetStagePlay, encode: "EncodePlayDisconnectTranslatable",
		sample: func() []byte {
			return EncodePlayDisconnectTranslatable("chat.disabled.chain_broken")
		},
		verifiedBy: []string{"TestClientboundLayoutPlayDisconnectTranslatable"},
		oracle:     true,
	},
	{
		name: "minecraft:player_abilities", id: 0x3E, stage: packetStagePlay, encode: "EncodePlayerAbilities",
		sample: func() []byte {
			return EncodePlayerAbilities(0x07, 0.05, 0.1)
		},
		verifiedBy: []string{"TestEncodePlayerAbilities"},
		oracle:     true,
	},
	{
		name: "minecraft:player_chat", id: 0x3F, stage: packetStagePlay, encode: "EncodePlayerChatMessage",
		sample: func() []byte {
			return EncodePlayerChatMessage(PlayerChatData{
				GlobalIndex: 1,
				SenderUUID:  packetAuditUUID,
				Message:     "hi",
				Timestamp:   1,
				Salt:        2,
				DisplayName: "Steve",
			})
		},
		verifiedBy: []string{"TestEncodePlayerChatMessageSignature", "TestEncodePlayerChatMessageUnsigned"},
		oracle:     true,
	},
	{
		name: "minecraft:player_combat_kill", id: 0x42, stage: packetStagePlay, encode: "EncodePlayerCombatKill",
		sample: func() []byte {
			return EncodePlayerCombatKill(42, "death.attack.generic")
		},
		verifiedBy: []string{"TestEncodePlayerCombatKillLayout", "TestEncodePlayerCombatKillEmptyMessage", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:player_info_update", id: 0x44, stage: packetStagePlay, encode: "EncodePlayerInfoAddPlayer",
		sample: func() []byte {
			return EncodePlayerInfoAddPlayer(packetAuditUUID, "Steve", nil)
		},
		verifiedBy: []string{"TestEncodePlayerInfoAddPlayer"},
		oracle:     true,
	},
	{
		name: "minecraft:player_info_update", id: 0x44, stage: packetStagePlay, encode: "EncodePlayerInfoChatSession",
		sample: func() []byte {
			return EncodePlayerInfoChatSession(packetAuditUUID, ChatSession{
				SessionUUID:  packetAuditUUID,
				ExpireTime:   1,
				PublicKey:    auditPlayerPublicKeyDER(),
				KeySignature: []byte{2},
			})
		},
		verifiedBy: []string{"TestEncodePlayerInfoChatSession"},
		oracle:     true,
	},
	{
		name: "minecraft:player_info_remove", id: 0x43, stage: packetStagePlay, encode: "EncodePlayerInfoRemove",
		sample: func() []byte {
			return EncodePlayerInfoRemove([][16]byte{packetAuditUUID})
		},
		verifiedBy: []string{"TestEncodePlayerInfoRemove"},
		oracle:     true,
	},
	{
		name: "minecraft:pong_response", id: 0x3C, stage: packetStagePlay, encode: "EncodePongResponse",
		sample: func() []byte {
			return EncodePongResponse(0x0102030405060708)
		},
		verifiedBy: []string{"TestF33ProtoEncodePongResponse"},
		oracle:     true,
	},
	{
		name: "minecraft:recipe_book_add", id: 0x48, stage: packetStagePlay, encode: "EncodeRecipeBookAdd",
		sample: func() []byte {
			return EncodeRecipeBookAdd([]RecipeBookAddItem{{
				DisplayID: 7,
				Category:  RecipeCategoryCraftingMisc,
				Display: RecipeDisplay{
					Type:        RecipeDisplayCraftingShapeless,
					Ingredients: [][]int32{{1}},
					ResultItem:  2,
					ResultCount: 1,
				},
			}}, false)
		},
		verifiedBy: []string{"TestEncodeRecipeBookAddShapedGrid", "TestEncodeRecipeBookAddCraftingRequirements"},
		oracle:     true,
	},
	{
		name: "minecraft:recipe_book_remove", id: 0x49, stage: packetStagePlay, encode: "EncodeRecipeBookRemove",
		sample: func() []byte {
			return EncodeRecipeBookRemove([]int32{7, 300})
		},
		verifiedBy: []string{"TestClientboundLayoutRecipeBookRemove"},
		oracle:     true,
	},
	{
		name: "minecraft:recipe_book_settings", id: 0x4A, stage: packetStagePlay, encode: "EncodeRecipeBookSettings",
		sample: func() []byte {
			return EncodeRecipeBookSettings(
				RecipeBookSetting{Open: true},
				RecipeBookSetting{},
				RecipeBookSetting{},
				RecipeBookSetting{Filtering: true},
			)
		},
		verifiedBy: []string{"TestClientboundLayoutRecipeBookSettings"},
		oracle:     true,
	},
	{
		name: "minecraft:registry_data", id: 0x07, stage: packetStageConfiguration, encode: "EncodeRegistryData",
		sample: func() []byte {
			return EncodeRegistryData("minecraft:test", []RegistryEntry{{Name: "test:entry"}})
		},
		verifiedBy: []string{"TestEncodeRegistryData", "TestEncodeRegistryDataWithNBT"},
		oracle:     true,
	},
	{
		name: "minecraft:remove_entities", id: 0x4B, stage: packetStagePlay, encode: "EncodeRemoveEntities",
		sample: func() []byte {
			return EncodeRemoveEntities([]int32{7, 42})
		},
		verifiedBy: []string{"TestEncodeRemoveEntities", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:remove_mob_effect", id: 0x4C, stage: packetStagePlay, encode: "EncodeRemoveMobEffect",
		sample: func() []byte {
			return EncodeRemoveMobEffect(42, 9)
		},
		verifiedBy: []string{"TestEncodeMobEffectPackets", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:reset_score", id: 0x4D, stage: packetStagePlay, encode: "EncodeResetScore",
		sample: func() []byte {
			return EncodeResetScore("Alice", "points", true)
		},
		verifiedBy: []string{"TestClientboundLayoutResetScore"},
		oracle:     true,
	},
	{
		name: "minecraft:respawn", id: 0x50, stage: packetStagePlay, encode: "EncodeRespawn",
		sample: func() []byte {
			return EncodeRespawn(SpawnInfo{
				DimensionName:    "minecraft:overworld",
				GameMode:         1,
				PreviousGameMode: 0xFF,
				SeaLevel:         62,
			}, 0)
		},
		verifiedBy: []string{"TestEncodeRespawn"},
		oracle:     true,
	},
	{
		name: "minecraft:server_links", id: 0x87, stage: packetStagePlay, encode: "EncodeServerLinks",
		sample: func() []byte {
			return EncodeServerLinks([]ServerLink{{KnownType: ServerLinkBugReport, URL: "https://example.com/bugs"}})
		},
		verifiedBy: []string{"TestClientboundLayoutServerLinks"},
		oracle:     true,
	},
	{
		name: "minecraft:set_action_bar_text", id: 0x55, stage: packetStagePlay, encode: "EncodeSetActionBarText",
		sample: func() []byte {
			return EncodeSetActionBarText(AppendNBTString(nil, "Bar"))
		},
		verifiedBy: []string{"TestEncodeTitlePackets", "TestClientboundLayoutSetActionBarText"},
		oracle:     true,
	},
	{
		name: "minecraft:set_border_center", id: 0x56, stage: packetStagePlay, encode: "EncodeSetBorderCenter",
		sample: func() []byte {
			return EncodeSetBorderCenter(1234.5, -0.25)
		},
		verifiedBy: []string{"TestF39S2CSetBorderCenter"},
		oracle:     true,
	},
	{
		name: "minecraft:set_border_lerp_size", id: 0x57, stage: packetStagePlay, encode: "EncodeSetBorderLerpSize",
		sample: func() []byte {
			return EncodeSetBorderLerpSize(100, 200, 300)
		},
		verifiedBy: []string{"TestF39S2CSetBorderLerpSize"},
		oracle:     true,
	},
	{
		name: "minecraft:set_border_size", id: 0x58, stage: packetStagePlay, encode: "EncodeSetBorderSize",
		sample: func() []byte {
			return EncodeSetBorderSize(29999984)
		},
		verifiedBy: []string{"TestF39S2CSetBorderSize"},
		oracle:     true,
	},
	{
		name: "minecraft:set_border_warning_delay", id: 0x59, stage: packetStagePlay, encode: "EncodeSetBorderWarningDelay",
		sample: func() []byte {
			return EncodeSetBorderWarningDelay(128)
		},
		verifiedBy: []string{"TestF39S2CSetBorderWarningDelay"},
		oracle:     true,
	},
	{
		name: "minecraft:set_border_warning_distance", id: 0x5A, stage: packetStagePlay, encode: "EncodeSetBorderWarningDistance",
		sample: func() []byte {
			return EncodeSetBorderWarningDistance(300)
		},
		verifiedBy: []string{"TestF39S2CSetBorderWarningDistance"},
		oracle:     true,
	},
	{
		name: "minecraft:set_camera", id: 0x5B, stage: packetStagePlay, encode: "EncodeSetCamera",
		sample: func() []byte {
			return EncodeSetCamera(300)
		},
		verifiedBy: []string{"TestF39S2CSetCamera"},
		oracle:     true,
	},
	{
		name: "minecraft:set_chunk_cache_center", id: 0x5C, stage: packetStagePlay, encode: "EncodeSetCenterChunk",
		sample: func() []byte {
			return EncodeSetCenterChunk(3, -7)
		},
		verifiedBy: []string{"TestClientboundLayoutSetCenterChunk"},
		oracle:     true,
	},
	{
		name: "minecraft:set_chunk_cache_radius", id: 0x5D, stage: packetStagePlay, encode: "EncodeSetChunkCacheRadius",
		sample: func() []byte {
			return EncodeSetChunkCacheRadius(10)
		},
		verifiedBy: []string{"TestF39S2CSetChunkCacheRadius"},
		oracle:     true,
	},
	{
		name: "login:set_compression", id: 0x03, stage: packetStageLogin, encode: "EncodeSetCompression",
		sample: func() []byte {
			return EncodeSetCompression(256)
		},
		verifiedBy: []string{"TestClientboundLayoutSetCompression"},
		oracle:     true,
	},
	{
		name: "login:custom_query", id: 0x04, stage: packetStageLogin, encode: "EncodeLoginPluginRequest",
		sample: func() []byte {
			return EncodeLoginPluginRequest(1, VelocityForwardingChannel, []byte{VelocityForwardingMaxVersion})
		},
		verifiedBy: []string{"TestLoginPluginRequestAndResponseRoundTrip"},
	},
	{
		name: "minecraft:container_set_data", id: 0x13, stage: packetStagePlay, encode: "EncodeSetContainerProperty",
		sample: func() []byte {
			return EncodeSetContainerProperty(3, 2, 100)
		},
		verifiedBy: []string{"TestClientboundLayoutSetContainerProperty"},
		oracle:     true,
	},
	{
		name: "minecraft:container_set_slot", id: 0x14, stage: packetStagePlay, encode: "EncodeSetContainerSlot",
		sample: func() []byte {
			return EncodeSetContainerSlot(3, 7, 2, []byte{0x00})
		},
		verifiedBy: []string{"TestClientboundLayoutSetContainerSlot"},
		oracle:     true,
	},
	{
		name: "minecraft:cooldown", id: 0x16, stage: packetStagePlay, encode: "EncodeSetCooldown",
		sample: func() []byte {
			return EncodeSetCooldown("minecraft:shield", 100)
		},
		verifiedBy: []string{"TestClientboundLayoutSetCooldown", "TestEncodeSetCooldown"},
		oracle:     true,
	},
	{
		name: "minecraft:set_cursor_item", id: 0x5E, stage: packetStagePlay, encode: "EncodeSetCursorItem",
		sample: func() []byte {
			return EncodeSetCursorItem([]byte{0x00})
		},
		verifiedBy: []string{"TestClientboundLayoutSetCursorItem"},
		oracle:     true,
	},
	{
		name: "minecraft:set_default_spawn_position", id: 0x5F, stage: packetStagePlay, encode: "EncodeSetDefaultSpawnPosition",
		sample: func() []byte {
			return EncodeSetDefaultSpawnPosition("minecraft:overworld", 10, 64, -3, 90, 0)
		},
		verifiedBy: []string{"TestClientboundLayoutSetDefaultSpawnPosition"},
		oracle:     true,
	},
	{
		name: "minecraft:set_display_objective", id: 0x60, stage: packetStagePlay, encode: "EncodeSetDisplayObjective",
		sample: func() []byte {
			return EncodeSetDisplayObjective(ScoreboardSlotSidebar, "points")
		},
		verifiedBy: []string{"TestClientboundLayoutSetDisplayObjective"},
		oracle:     true,
	},
	{
		name: "minecraft:set_entity_link", id: 0x62, stage: packetStagePlay, encode: "EncodeSetEntityLink",
		sample: func() []byte {
			return EncodeSetEntityLink(12, 34)
		},
		verifiedBy: []string{"TestClientboundLayoutSetEntityLink", "TestEncodeSetEntityLink"},
		oracle:     true,
	},
	{
		name: "minecraft:set_equipment", id: 0x64, stage: packetStagePlay, encode: "EncodeSetEquipment",
		sample: func() []byte {
			return EncodeSetEquipment(42, []EquipmentSlotEntry{
				{Slot: EquipmentMainHand, Data: []byte{0x00}},
				{Slot: EquipmentHead, Data: []byte{0x00}},
			})
		},
		verifiedBy: []string{"TestClientboundLayoutSetEquipment"},
		oracle:     true,
	},
	{
		name: "minecraft:set_experience", id: 0x65, stage: packetStagePlay, encode: "EncodeSetExperience",
		sample: func() []byte {
			return EncodeSetExperience(0.5, 7, 100)
		},
		verifiedBy: []string{"TestClientboundLayoutSetExperience"},
		oracle:     true,
	},
	{
		name: "minecraft:select_advancements_tab", id: 0x53, stage: packetStagePlay, encode: "EncodeSelectAdvancementsTab",
		sample: func() []byte {
			return EncodeSelectAdvancementsTab("minecraft:story/root")
		},
		verifiedBy: []string{"TestEncodeSelectAdvancementsTab"},
	},
	{
		name: "minecraft:start_configuration", id: 0x74, stage: packetStagePlay, encode: "EncodeStartConfiguration",
		sample: func() []byte {
			return EncodeStartConfiguration()
		},
		verifiedBy: []string{"TestEncodeStartConfiguration"},
	},
	{
		name: "minecraft:set_held_slot", id: 0x67, stage: packetStagePlay, encode: "EncodeSetHeldSlot",
		sample: func() []byte {
			return EncodeSetHeldSlot(7)
		},
		verifiedBy: []string{"TestEncodeSetHeldSlot"},
		oracle:     true,
	},
	{
		name: "minecraft:set_objective", id: 0x68, stage: packetStagePlay, encode: "EncodeSetObjective",
		sample: func() []byte {
			return EncodeSetObjective("points", "Points", ObjectiveMethodAdd)
		},
		verifiedBy: []string{"TestClientboundLayoutSetObjective"},
		oracle:     true,
	},
	{
		name: "minecraft:set_objective", id: 0x68, stage: packetStagePlay, encode: "EncodeSetObjectiveWithRenderType",
		sample: func() []byte {
			return EncodeSetObjectiveWithRenderType("points", "Points", ObjectiveMethodAdd, 1)
		},
		verifiedBy: []string{"TestClientboundLayoutSetObjectiveWithRenderType", "TestSetObjectiveRenderType"},
		oracle:     true,
	},
	{
		// /scoreboard objectives add 的 JSON 文本组件显示名使用已编码的组件
		// （与上面的纯文本变体共用同一线格式）。
		name: "minecraft:set_objective (component)", id: 0x68, stage: packetStagePlay,
		encode: "EncodeSetObjectiveWithRenderTypeComponent",
		sample: func() []byte {
			return EncodeSetObjectiveWithRenderTypeComponent("points", AppendNBTString(nil, "Points"), ObjectiveMethodAdd, 1)
		},
		verifiedBy: []string{"TestClientboundLayoutSetObjectiveWithRenderType"},
	},
	{
		name: "minecraft:set_passengers", id: 0x69, stage: packetStagePlay, encode: "EncodeSetPassengers",
		sample: func() []byte {
			return EncodeSetPassengers(42, []int32{7, 8})
		},
		verifiedBy: []string{"TestClientboundLayoutSetPassengers"},
		oracle:     true,
	},
	{
		name: "minecraft:set_player_inventory", id: 0x6A, stage: packetStagePlay, encode: "EncodeSetPlayerInventory",
		sample: func() []byte {
			return EncodeSetPlayerInventory(0, []byte{0x00})
		},
		verifiedBy: []string{"TestEncodeSetPlayerInventory"},
		oracle:     true,
	},
	{
		name: "minecraft:set_player_team", id: 0x6B, stage: packetStagePlay, encode: "EncodeSetPlayerTeam",
		sample: func() []byte {
			return EncodeSetPlayerTeam("red", TeamMethodAdd, TeamParameters{DisplayName: "Red", Color: 1}, []string{"Steve"})
		},
		verifiedBy: []string{"TestSetPlayerTeamPacketLayout"},
		oracle:     true,
	},
	{
		name: "minecraft:set_score", id: 0x6C, stage: packetStagePlay, encode: "EncodeSetScore",
		sample: func() []byte {
			return EncodeSetScore("Alice", "points", 7)
		},
		verifiedBy: []string{"TestClientboundLayoutSetScore"},
		oracle:     true,
	},
	{
		name: "minecraft:set_simulation_distance", id: 0x6D, stage: packetStagePlay, encode: "EncodeSetSimulationDistance",
		sample: func() []byte {
			return EncodeSetSimulationDistance(8)
		},
		verifiedBy: []string{"TestF39S2CSetSimulationDistance"},
		oracle:     true,
	},
	{
		name: "minecraft:set_subtitle_text", id: 0x6E, stage: packetStagePlay, encode: "EncodeSetSubtitleText",
		sample: func() []byte {
			return EncodeSetSubtitleText(AppendNBTString(nil, "Sub"))
		},
		verifiedBy: []string{"TestEncodeTitlePackets", "TestClientboundLayoutSetSubtitleText"},
		oracle:     true,
	},
	{
		name: "minecraft:set_title_text", id: 0x70, stage: packetStagePlay, encode: "EncodeSetTitleText",
		sample: func() []byte {
			return EncodeSetTitleText(AppendNBTString(nil, "Hi"))
		},
		verifiedBy: []string{"TestEncodeTitlePackets", "TestClientboundLayoutSetTitleText"},
		oracle:     true,
	},
	{
		name: "minecraft:set_titles_animation", id: 0x71, stage: packetStagePlay, encode: "EncodeSetTitlesAnimation",
		sample: func() []byte {
			return EncodeSetTitlesAnimation(10, 70, 20)
		},
		verifiedBy: []string{"TestEncodeTitlePackets", "TestClientboundLayoutSetTitlesAnimation"},
		oracle:     true,
	},
	{
		name: "minecraft:sound", id: 0x73, stage: packetStagePlay, encode: "EncodeSoundEffect",
		sample: func() []byte {
			return EncodeSoundEffect(1251, 2, 1.5, 64, -3.25, 1, 1, 0)
		},
		verifiedBy: []string{"TestClientboundLayoutSoundEffect", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:stop_sound", id: 0x75, stage: packetStagePlay, encode: "EncodeStopSound",
		sample: func() []byte {
			return EncodeStopSound(nil, "")
		},
		verifiedBy: []string{"TestClientboundLayoutStopSound", "TestEncodeStopSound"},
		oracle:     true,
	},
	{
		name: "minecraft:player_position", id: 0x46, stage: packetStagePlay, encode: "EncodeSynchronizePlayerPosition",
		sample: func() []byte {
			return EncodeSynchronizePlayerPosition(9, 0.5, 64, -0.25, 1, 2, 3, 90, -45)
		},
		verifiedBy: []string{"TestEncodeSynchronizePlayerPosition"},
		oracle:     true,
	},
	{
		name: "minecraft:system_chat", id: 0x77, stage: packetStagePlay, encode: "EncodeSystemChat",
		sample: func() []byte {
			return EncodeSystemChat("hello")
		},
		verifiedBy: []string{"TestEncodeSystemChat", "TestClientboundLayoutSystemChat"},
		oracle:     true,
	},
	{
		name: "minecraft:system_chat", id: 0x77, stage: packetStagePlay, encode: "EncodeSystemChatComponent",
		sample: func() []byte {
			return EncodeSystemChatComponent(AppendNBTString(nil, "hello"), false)
		},
		verifiedBy: []string{"TestClientboundLayoutSystemChatComponent"},
		oracle:     true,
	},
	{
		name: "minecraft:command_suggestions", id: 0x0F, stage: packetStagePlay, encode: "EncodeTabCompleteResponse",
		sample: func() []byte {
			return EncodeTabCompleteResponse(9, 0, 4, []string{"/help"})
		},
		verifiedBy: []string{"TestEncodeTabCompleteResponse"},
		oracle:     true,
	},
	{
		name: "minecraft:transfer", id: 0x7F, stage: packetStagePlay, encode: "EncodeTransfer",
		sample: func() []byte {
			return EncodeTransfer("play.example.com", 25565)
		},
		verifiedBy: []string{"TestClientboundLayoutTransfer"},
		oracle:     true,
	},
	{
		name: "minecraft:update_attributes", id: 0x81, stage: packetStagePlay, encode: "EncodeUpdateAttributes",
		sample: func() []byte {
			return EncodeUpdateAttributes(42, []AttributeSnapshot{{
				AttributeID: AttributeRegistryMaxHealth,
				Base:        30.5,
				Modifiers: []AttributeModifierSnapshot{
					{ID: "minecraft:base_attack_damage", Amount: 4, Operation: AttributeOperationAddValue},
				},
			}})
		},
		verifiedBy: []string{"TestClientboundLayoutUpdateAttributes"},
		oracle:     true,
	},
	{
		name: "minecraft:set_health", id: 0x66, stage: packetStagePlay, encode: "EncodeUpdateHealth",
		sample: func() []byte {
			return EncodeUpdateHealth(19.5, 20, 5)
		},
		verifiedBy: []string{"TestEncodeUpdateHealth", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:update_mob_effect", id: 0x82, stage: packetStagePlay, encode: "EncodeUpdateMobEffect",
		sample: func() []byte {
			return EncodeUpdateMobEffect(42, 9, 0, 600, 3)
		},
		verifiedBy: []string{"TestEncodeMobEffectPackets", "TestClientboundOracleExplosionPackets"},
		oracle:     true,
	},
	{
		name: "minecraft:update_recipes", id: 0x83, stage: packetStagePlay, encode: "EncodeUpdateRecipes",
		sample: func() []byte {
			return EncodeUpdateRecipes(nil, []StonecutterRecipeEntry{{Input: []int32{5}, ResultItem: 42, ResultCount: 1}})
		},
		verifiedBy: []string{"TestEncodeUpdateRecipesIDSetPlainIDs"},
		oracle:     true,
	},
	{
		// EncodeUpdateTags 目前只在 Configuration 阶段发送（0x0D）；Play 阶段的
		// update_tags 使用 0x84，本包没有独立的 Play 编码函数，详见
		// docs/PACKET_ORACLE.md 的“验证级别与测试覆盖”。
		name: "minecraft:update_tags", id: 0x0D, stage: packetStageConfiguration, encode: "EncodeUpdateTags",
		sample: func() []byte {
			return EncodeUpdateTags([]TagRegistry{{
				Registry: "minecraft:damage_type",
				Tags:     []TagEntry{{Name: "minecraft:is_fire", Entries: []int32{7}}},
			}})
		},
		verifiedBy: []string{"TestEncodeUpdateTags", "TestEncodeUpdateTagsEmpty"},
	},
	{
		name: "minecraft:set_time", id: 0x6F, stage: packetStagePlay, encode: "EncodeUpdateTime",
		sample: func() []byte {
			return EncodeUpdateTime(6000, 12000, true)
		},
		verifiedBy: []string{"TestClientboundLayoutUpdateTime"},
		oracle:     true,
	},
	{
		name: "minecraft:level_event", id: 0x2D, stage: packetStagePlay, encode: "EncodeWorldEvent",
		sample: func() []byte {
			return EncodeWorldEvent(WorldEventBrewingStandBrew, 10, 64, -3, 0, false)
		},
		verifiedBy: []string{"TestEncodeWorldEvent"},
		oracle:     true,
	},
	{
		name: "minecraft:tag_query", id: 0x79, stage: packetStagePlay, encode: "EncodeTagQueryResponse",
		sample: func() []byte {
			return EncodeTagQueryResponse(1, []byte{0x00})
		},
		verifiedBy: []string{"TestEncodeAndParseTagQueryResponse"},
	},
	{
		name: "minecraft:waypoint", id: 0x88, stage: packetStagePlay, encode: "EncodeTrackedWaypoint",
		sample: func() []byte {
			return EncodeTrackedWaypoint(WaypointOpTrack, TrackedWaypoint{
				UUID: [16]byte{1, 2, 3, 4},
				Icon: WaypointIcon{Style: "minecraft:default", HasColor: true, Color: 0x00AAFF},
				Type: WaypointTypeVec3i,
				X:    10, Y: 64, Z: -5,
			})
		},
		verifiedBy: []string{"TestTrackedWaypointRoundTrip"},
	},
	{
		name: "minecraft:clear_dialog", id: 0x11, stage: packetStageConfiguration, encode: "EncodeConfigClearDialog",
		sample: func() []byte {
			return EncodeConfigClearDialog()
		},
		verifiedBy: []string{"TestDialogPacketsEncodeAndDecode"},
	},
	{
		name: "minecraft:show_dialog", id: 0x12, stage: packetStageConfiguration, encode: "EncodeConfigShowDialog",
		sample: func() []byte {
			return EncodeConfigShowDialog([]byte{0x0A, 0x00})
		},
		verifiedBy: []string{"TestDialogPacketsEncodeAndDecode"},
	},
	{
		name: "minecraft:clear_dialog", id: 0x89, stage: packetStagePlay, encode: "EncodePlayClearDialog",
		sample: func() []byte {
			return EncodePlayClearDialog()
		},
		verifiedBy: []string{"TestDialogPacketsEncodeAndDecode"},
	},
	{
		name: "minecraft:show_dialog", id: 0x8A, stage: packetStagePlay, encode: "EncodePlayShowDialog",
		sample: func() []byte {
			return EncodePlayShowDialog(0, []byte{0x0A, 0x00})
		},
		verifiedBy: []string{"TestDialogPacketsEncodeAndDecode"},
	},
	{
		name: "minecraft:set_entity_data", id: 0x61, stage: packetStagePlay, encode: "EncodeEntityMetadataEffectParticles",
		sample: func() []byte {
			return EncodeEntityMetadataEffectParticles(1, []int32{-16711936}, false)
		},
		verifiedBy: []string{"TestEncodeEntityMetadataEffectParticles"},
	},
}

// protocolFiles 只返回包内非测试的 .go 文件内容（测试运行目录即包目录）。
func protocolFiles(t *testing.T) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读取包目录失败: %v", err)
	}
	files := make(map[string][]byte)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", name, err)
		}
		files[name] = data
	}
	return files
}

// exportedEncoders 用 go/ast 收集本包非测试文件里的导出 func Encode*。
func exportedEncoders(t *testing.T) map[string]string {
	t.Helper()
	encoders := make(map[string]string)
	for name, data := range protocolFiles(t) {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, data, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", name, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !ast.IsExported(fn.Name.Name) {
				continue
			}
			if strings.HasPrefix(fn.Name.Name, "Encode") {
				encoders[fn.Name.Name] = name
			}
		}
	}
	return encoders
}

// packageTestFunctions 收集包内全部 Test*/Example* 函数名。
func packageTestFunctions(t *testing.T) map[string]string {
	t.Helper()
	tests := make(map[string]string)
	for name, data := range protocolFiles(t) {
		if !strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, data, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", name, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			if strings.HasPrefix(fn.Name.Name, "Test") || strings.HasPrefix(fn.Name.Name, "Example") {
				tests[fn.Name.Name] = name
			}
		}
	}
	return tests
}

// TestClientboundPacketAuditCoversAllEncoders 保证审计表与包内导出 Encode*
// 函数一一对应，且每行的测试依据与 oracle 标记可被静态验证。
func TestClientboundPacketAuditCoversAllEncoders(t *testing.T) {
	encoders := exportedEncoders(t)
	tests := packageTestFunctions(t)
	t.Logf("包内导出 Encode* 函数 %d 个，审计表 %d 行", len(encoders), len(clientboundPackets))

	listed := make(map[string]bool, len(clientboundPackets))
	var missing []string
	for _, row := range clientboundPackets {
		if row.encode == "" {
			t.Fatal("审计表存在 encode 为空的行")
		}
		if listed[row.encode] {
			t.Errorf("%s: 在审计表中重复出现", row.encode)
		}
		listed[row.encode] = true
	}
	for name, file := range encoders {
		if !listed[name] {
			missing = append(missing, fmt.Sprintf("%s (%s)", name, file))
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("以下 %d 个编码函数未加入 clientboundPackets 审计表：\n  %s",
			len(missing), strings.Join(missing, "\n  "))
	}
	for name := range listed {
		if _, ok := encoders[name]; !ok {
			t.Errorf("%s: 审计表列出的函数在包内不存在（可能已重命名或删除）", name)
		}
	}

	oracleSource, ok := protocolFiles(t)["oracle_test.go"]
	if !ok {
		t.Fatal("找不到 oracle_test.go")
	}
	for _, row := range clientboundPackets {
		if len(row.verifiedBy) == 0 {
			t.Errorf("%s: verifiedBy 为空", row.encode)
		}
		for _, testName := range row.verifiedBy {
			if _, ok := tests[testName]; !ok {
				t.Errorf("%s: verifiedBy 引用了不存在的测试函数 %q", row.encode, testName)
			}
		}
		if !row.oracle {
			continue
		}
		pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(row.encode) + `\b`)
		if !pattern.Match(oracleSource) {
			t.Errorf("%s: 标记为 oracle，但 oracle_test.go 没有引用该编码函数", row.encode)
		}
	}
}

// TestClientboundPacketAuditSampleEncoding 校验每行 sample() 的包 ID 前缀与
// 表中 id 一致（编码函数改了包 ID 会立即失败），并检查字段取值合法。
func TestClientboundPacketAuditSampleEncoding(t *testing.T) {
	for _, row := range clientboundPackets {
		row := row
		t.Run(row.encode, func(t *testing.T) {
			switch row.stage {
			case packetStageLogin, packetStageConfiguration, packetStagePlay:
			default:
				t.Fatalf("未知阶段 %q", row.stage)
			}
			if row.name == "" {
				t.Fatal("官方包名为空")
			}
			if row.sample == nil {
				t.Fatal("sample 为空")
			}
			packet := row.sample()
			if len(packet) == 0 {
				t.Fatal("sample 编码结果为空")
			}
			id, _, err := DecodeVarInt(packet)
			if err != nil {
				t.Fatalf("包 ID 解码失败: %v", err)
			}
			if id != row.id {
				t.Fatalf("包 ID = %#x, want %#x (%s, %s)", id, row.id, row.name, row.stage)
			}
		})
	}
}

// auditItemSlot 返回合法的 1.21.11 物品槽位数据（count + itemID + 空组件补丁）。
func auditItemSlot(count, itemID int32) []byte {
	slot := AppendVarInt(nil, count)
	slot = AppendVarInt(slot, itemID)
	slot = AppendVarInt(slot, 0)
	return AppendVarInt(slot, 0)
}

// auditMerchantOffer 返回一个合法 MerchantOffer 流编码（购买项、出售项与数值字段）。
func auditMerchantOffer() []byte {
	offer := AppendVarInt(nil, 2)  // ItemCost item Holder 编码：物品注册表 ID + 1（ID 1）
	offer = AppendVarInt(offer, 1) // count
	offer = AppendVarInt(offer, 0) // expected components 数量
	offer = AppendVarInt(offer, 1) // sell count
	offer = AppendVarInt(offer, 1) // sell item id
	offer = AppendVarInt(offer, 0)
	offer = AppendVarInt(offer, 0)
	offer = AppendBool(offer, false) // no second buy item
	offer = AppendBool(offer, false) // out of stock
	offer = AppendInt32(offer, 0)    // uses
	offer = AppendInt32(offer, 1)    // max uses
	offer = AppendInt32(offer, 0)    // xp
	offer = AppendInt32(offer, 0)    // special price
	offer = AppendFloat32(offer, 1)  // price multiplier
	return AppendInt32(offer, 0)     // demand
}

// auditProfilePayload 返回合法的 ResolvableProfile 负载：非完整档案、无名称/
// UUID/属性，PlayerSkin.Patch 四个可选字段均 absent。
func auditProfilePayload() []byte { return []byte{0, 0, 0, 0, 0, 0, 0, 0} }

// auditRecipeDisplay 返回一个合法且最小的无序合成 RecipeDisplay。
func auditRecipeDisplay() RecipeDisplay {
	return RecipeDisplay{
		Type:        RecipeDisplayCraftingShapeless,
		Ingredients: [][]int32{{1}},
		ResultItem:  1,
		ResultCount: 1,
	}
}

// auditPlayerPublicKeyDER 是测试用合法 RSA-2048 公钥 DER（仅用于解码器布局校验）。
func auditPlayerPublicKeyDER() []byte {
	const hexKey = "30820122300d06092a864886f70d01010105000382010f003082010a02820101009d1f07f1c882fd4c37d89d3db4609c17989a179fc6ca7e7bc1f7424eb1421ec370c1c2b8b24c4f34afdb7de3cb3694781bfffd54f2997b9c3276e1ed754cb5657ac30bbe342f9105e91c35ea2405fda10d1a7407c6db9852a25adcaaead8a4f953f54f3c84d063587bfc38b6dc88dfbbcaf9f57145cab18b37b36101662f5a565933bd155adc97745b8dfc1b3f94dcf81f1a8d51fed45308c282681b5dcf59c47e573aa3dea3c34d7d56ed1534d14961ee85048c575c13bc6a66223c35986a1ef2b532b6d0c8b7bcaa54fbc2fed2d0c550f85855e6596fc75726a9f9ee8fb7cfe8fc75343eec663ca15bb65527f2f3657aa198e8894c2b7164cfa5af6e8669ab0203010001"
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		panic(err)
	}
	return key
}

// TestClientboundAuditCountAnd1216To12111PacketIDs 核对 clientbound 审计表与
// docs/PACKET_ORACLE.md 的包数口径（159 官方 Config+Play ID vs 导出编码函数数），
// 并逐 ID 校验 1.21.6–1.21.11 新增数据包的协议映射。
func TestClientboundAuditCountAnd1216To12111PacketIDs(t *testing.T) {
	uniqueByStage := map[string]map[int32]bool{
		packetStageLogin:         {},
		packetStageConfiguration: {},
		packetStagePlay:          {},
	}
	for _, row := range clientboundPackets {
		uniqueByStage[row.stage][row.id] = true
	}
	if got := len(clientboundPackets); got < 149 {
		t.Fatalf("clientboundPackets 条目数 = %d, want >= 149", got)
	}
	if got := len(uniqueByStage[packetStageConfiguration]); got < 8 {
		t.Fatalf("configuration 唯一包 ID 数 = %d, want >= 8", got)
	}
	if got := len(uniqueByStage[packetStagePlay]); got < 100 {
		t.Fatalf("play 唯一包 ID 数 = %d, want >= 100", got)
	}

	// 核对 docs/PACKET_ORACLE.md 中的官方 1.21.11 包表（20 Config + 139 Play = 159）
	// 及 1.21.6–1.21.11 新增包 ID。
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "PACKET_ORACLE.md"))
	if err != nil {
		t.Fatalf("read docs/PACKET_ORACLE.md: %v", err)
	}
	content := string(data)
	parts := strings.Split(content, "## Play（139 个）")
	if len(parts) < 2 {
		t.Fatal("docs/PACKET_ORACLE.md 缺少 Play（139 个）段落")
	}
	rowRe := regexp.MustCompile(`(?m)^\| (\d+) \| \x60(minecraft:[^\x60]+)\x60 \| ([^|]+) \|$`)
	cfgMatches := rowRe.FindAllStringSubmatch(parts[0], -1)
	playSection := strings.Split(parts[1], "\n## ")[0]
	playMatches := rowRe.FindAllStringSubmatch(playSection, -1)

	if len(cfgMatches) != 20 || len(playMatches) != 139 {
		t.Fatalf("PACKET_ORACLE.md 包数 = Config %d + Play %d, want 20 + 139 (159)", len(cfgMatches), len(playMatches))
	}

	cfgByName := make(map[string]int, len(cfgMatches))
	for _, m := range cfgMatches {
		id, _ := strconv.Atoi(m[1])
		cfgByName[m[2]] = id
	}
	playByName := make(map[string]int, len(playMatches))
	for _, m := range playMatches {
		id, _ := strconv.Atoi(m[1])
		playByName[m[2]] = id
	}

	// 1.21.6–1.21.11 Configuration 新增包 ID 核对。
	wantCfg := map[string]int{
		"minecraft:clear_dialog":    17,
		"minecraft:show_dialog":     18,
		"minecraft:code_of_conduct": 19,
	}
	for name, wantID := range wantCfg {
		if gotID, ok := cfgByName[name]; !ok || gotID != wantID {
			t.Errorf("config %s id = %d (ok=%v), want %d", name, gotID, ok, wantID)
		}
	}

	// 1.21.6–1.21.11 Play clientbound 关键包 ID 核对。
	wantPlay := map[string]int{
		"minecraft:game_test_highlight_pos":    39,
		"minecraft:select_advancements_tab":    83,
		"minecraft:start_configuration":        116,
		"minecraft:test_instance_block_status": 124,
		"minecraft:waypoint":                   136,
		"minecraft:clear_dialog":               137,
		"minecraft:show_dialog":                138,
	}
	for name, wantID := range wantPlay {
		if gotID, ok := playByName[name]; !ok || gotID != wantID {
			t.Errorf("play %s id = %d (ok=%v), want %d", name, gotID, ok, wantID)
		}
	}

	// 校验已实现常量与 1.21.11 协议 774 ID 一致。
	if PlayPacketIDSelectAdvancementsTab != 0x53 || PlayPacketIDStartConfiguration != 0x74 {
		t.Fatalf("SelectAdvancementsTab=%#x StartConfiguration=%#x, want 0x53 / 0x74", PlayPacketIDSelectAdvancementsTab, PlayPacketIDStartConfiguration)
	}
	if PlayServerboundPacketIDChangeGameMode != 0x04 || PlayServerboundPacketIDPickItemFromBlock != 0x23 || PlayServerboundPacketIDPickItemFromEntity != 0x24 || PlayServerboundPacketIDPlayerLoaded != 0x2B {
		t.Fatalf("1.21.4-1.21.11 serverbound IDs mismatch")
	}
}

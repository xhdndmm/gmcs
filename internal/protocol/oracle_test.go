//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"os"
	"testing"

	"gmcs/internal/protocol/oracle"
	"gmcs/internal/registry"
)

// TestClientboundOracleExplosionPackets 用 1.21.11 客户端真实 StreamCodec 解码
// 爆炸相关包。默认跳过；设置 GMCS_ORACLE=1 并提供客户端 jar 后运行。
func TestClientboundOracleExplosionPackets(t *testing.T) {
	if os.Getenv("GMCS_ORACLE") == "" {
		t.Skip("set GMCS_ORACLE=1 to run the official client decoder oracle")
	}
	if !oracle.Available() {
		t.Skip("packet oracle unavailable: need GMCS_CLIENT_JAR and GMCS_MINECRAFT_LIBS")
	}
	tntType, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:tnt")
	if !ok {
		t.Fatal("missing minecraft:tnt entity type")
	}
	tntState, ok := registry.BlockStateIDs["minecraft:tnt"]
	if !ok {
		t.Fatal("missing minecraft:tnt block state")
	}
	explosionSound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.generic.explode")
	if !ok {
		t.Fatal("missing explosion sound event")
	}
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	cases := []struct {
		name   string
		stage  string
		packet []byte
	}{
		{"add_entity", "play", EncodeAddEntity(42, uuid, tntType, 1.5, 64, 2.5, 0.1, 0.2, 0.3, 45, 10)},
		{"change_difficulty", "play", EncodeChangeDifficulty(2, false)},
		{"update_mob_effect", "play", EncodeUpdateMobEffect(42, 9, 0, 600, MobEffectFlagVisible|MobEffectFlagShowIcon)},
		{"remove_mob_effect", "play", EncodeRemoveMobEffect(42, 9)},
		{"set_entity_data_fuse", "play", EncodeEntityMetadataVarInt(42, 8, 80)},
		{"set_entity_data_block_state", "play", EncodeEntityMetadataBlockState(42, 9, int32(tntState))},
		{"explode", "play", EncodeExplosion(1.5, 64, 2.5, 4, 7, ParticleExplosion)},
		{"block_update", "play", EncodeBlockUpdate(1, 64, 2, int32(tntState))},
		{"sound", "play", EncodeSoundEffect(explosionSound, 0, 1.5, 64, 2.5, 1, 1, 123)},
		{"entity_velocity", "play", EncodeEntityVelocity(42, 0.1, 0.2, 0.3)},
		{"remove_entities", "play", EncodeRemoveEntities([]int32{42, 43})},
		{"entity_event", "play", EncodeEntityEvent(42, 3)},
		{"set_health", "play", EncodeUpdateHealth(19.5, 20, 5)},
		{"player_combat_kill", "play", EncodePlayerCombatKill(42, "death.attack.generic")},
		{"boss_add", "play", EncodeBossBarAddTranslatable(uuid, "entity.minecraft.wither", 0.75, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagDarkenSky)},
		{"level_particles", "play", EncodeLevelParticles(1, 64, 2, 0.1, 0.2, 0.3, 0.05, 3, 23, true)},
		{"boss_health", "play", EncodeBossBarHealth(uuid, 0.5)},
		{"boss_style", "play", EncodeBossBarStyle(uuid, BossBarColorRed, BossBarOverlayNotched10)},
		{"boss_properties", "play", EncodeBossBarProperties(uuid, BossBarFlagPlayBossMusic)},
		{"boss_remove", "play", EncodeBossBarRemove(uuid)},
		{"map_patch", "play", EncodeMapItemData(7, 0, false, nil, &MapPatch{Columns: 2, Rows: 2, X: 1, Z: 2, Colors: []byte{1, 2, 3, 4}})},
		{"configuration_brand", "configuration", EncodeBrand("gmcs")},
		{"configuration_finish", "configuration", EncodeFinishConfiguration()},
	}
	oracleCases := make([]oracle.Case, len(cases))
	for i, c := range cases {
		oracleCases[i] = oracle.Case{Stage: c.stage, Packet: c.packet}
	}
	results, err := oracle.CheckBatch(oracleCases)
	if err != nil {
		t.Fatal(err)
	}
	for i, result := range results {
		if !result.OK || result.Remaining != 0 {
			t.Errorf("%s: oracle rejected packet: %+v", cases[i].name, result)
		}
	}
}

// TestClientboundOracleRejectsTrailingBytes 验证 oracle 不是只“能解码”，还会
// 拒绝字段被截断/多出字节的包。Finish Configuration 没有负载，追加一个字节
// 必须被判定为剩余字节。
func TestClientboundOracleRejectsTrailingBytes(t *testing.T) {
	if os.Getenv("GMCS_ORACLE") == "" {
		t.Skip("set GMCS_ORACLE=1 to run the official client decoder oracle")
	}
	if !oracle.Available() {
		t.Skip("packet oracle unavailable: need GMCS_CLIENT_JAR and GMCS_MINECRAFT_LIBS")
	}
	packet := append(EncodeFinishConfiguration(), 0)
	results, err := oracle.CheckBatch([]oracle.Case{{Stage: "configuration", Packet: packet}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].OK || results[0].Remaining != 1 {
		t.Fatalf("trailing byte was not rejected: %+v", results)
	}
}

// TestClientboundOracleAuditSamples 把静态审计表（packet_audit_test.go）中
// 所有 Play/Configuration 阶段的编码函数示例包送入官方客户端解码器，
// 覆盖此前仅有字节级 layout 测试的包。默认跳过；设置 GMCS_ORACLE=1 运行。
func TestClientboundOracleAuditSamples(t *testing.T) {
	if os.Getenv("GMCS_ORACLE") == "" {
		t.Skip("set GMCS_ORACLE=1 to run the official client decoder oracle")
	}
	if !oracle.Available() {
		t.Skip("packet oracle unavailable: need GMCS_CLIENT_JAR and GMCS_MINECRAFT_LIBS")
	}
	type oracleCase struct {
		name   string
		stage  string
		packet []byte
	}
	// ClientOracle 会从客户端 jar 内嵌的 vanilla 数据包加载与官方客户端
	// 相同的动态注册表，因此 login/configuration/play 全部编码函数都应能
	// 交给真实 StreamCodec 解码。
	cases := make([]oracleCase, 0, len(clientboundPackets))
	for _, entry := range clientboundPackets {
		switch entry.stage {
		case packetStageLogin, packetStageConfiguration, packetStagePlay:
		default:
			continue
		}
		if entry.sample == nil {
			continue
		}
		cases = append(cases, oracleCase{name: entry.encode, stage: entry.stage, packet: entry.sample()})
	}
	if len(cases) != len(clientboundPackets) {
		t.Fatalf("oracle 只收集到 %d 个编码函数，审计表共 %d 行", len(cases), len(clientboundPackets))
	}
	oracleCases := make([]oracle.Case, len(cases))
	for i, c := range cases {
		oracleCases[i] = oracle.Case{Stage: c.stage, Packet: c.packet}
	}
	results, err := oracle.CheckBatch(oracleCases)
	if err != nil {
		t.Fatal(err)
	}
	failed := 0
	for i, result := range results {
		if !result.OK || result.Remaining != 0 {
			failed++
			t.Errorf("%s: oracle rejected packet: %+v", cases[i].name, result)
		}
	}
	if failed == 0 {
		t.Logf("official client oracle accepted %d encoders", len(cases))
	}
	if len(cases) != 146 {
		t.Fatalf("oracle 覆盖 %d 个编码函数，期望审计表全部 146 个", len(cases))
	}
}

// TestClientboundOracleAuditSamples 覆盖审计表中的全部 146 个编码函数
// （login / configuration / play，含依赖数据包动态注册表的包）：
//
//   EncodeEncryptionRequest
//   EncodeLoginDisconnect
//   EncodeLoginSuccess
//   EncodeLoginSuccessWithProperties
//   EncodeSetCompression
//   EncodeAddEntity
//   EncodeAddEntityWithData
//   EncodeAnimate
//   EncodeAwardStatistics
//   EncodeBlockAction
//   EncodeBlockChangedAck
//   EncodeBlockDestruction
//   EncodeBlockUpdate
//   EncodeBossBarAdd
//   EncodeBossBarAddString
//   EncodeBossBarAddTranslatable
//   EncodeBossBarHealth
//   EncodeBossBarProperties
//   EncodeBossBarRemove
//   EncodeBossBarStyle
//   EncodeBossBarTitle
//   EncodeBrand
//   EncodeChangeDifficulty
//   EncodeChunkBatchFinished
//   EncodeChunkBatchStart
//   EncodeClearTitles
//   EncodeCollect
//   EncodeConfigurationCookieRequest
//   EncodeConfigurationServerLinks
//   EncodeContainerClose
//   EncodeContainerSetContent
//   EncodeCookieRequest
//   EncodeDamageEvent
//   EncodeDeclareCommands
//   EncodeEntityDestroy
//   EncodeEntityEvent
//   EncodeEntityHeadRotation
//   EncodeEntityMetadataArmadilloState
//   EncodeEntityMetadataBlockState
//   EncodeEntityMetadataBool
//   EncodeEntityMetadataByte
//   EncodeEntityMetadataComponent
//   EncodeEntityMetadataDirection
//   EncodeEntityMetadataFloat
//   EncodeEntityMetadataFrogVariant
//   EncodeEntityMetadataHumanoidArm
//   EncodeEntityMetadataItem
//   EncodeEntityMetadataItemAt
//   EncodeEntityMetadataOptionalBlockPos
//   EncodeEntityMetadataOptionalBlockState
//   EncodeEntityMetadataOptionalInt
//   EncodeEntityMetadataOptionalText
//   EncodeEntityMetadataPaintingVariant
//   EncodeEntityMetadataPose
//   EncodeEntityMetadataProfile
//   EncodeEntityMetadataRegistryHolder
//   EncodeEntityMetadataSkinParts
//   EncodeEntityMetadataVarInt
//   EncodeEntityMetadataVillagerData
//   EncodeEntityMetadataWeatheringCopperState
//   EncodeEntityPositionSync
//   EncodeEntitySoundEffect
//   EncodeEntityVelocity
//   EncodeExplosion
//   EncodeFeatureFlags
//   EncodeFinishConfiguration
//   EncodeForgetLevelChunk
//   EncodeGameEvent
//   EncodeHurtAnimation
//   EncodeInitializeWorldBorder
//   EncodeKeepAlivePlay
//   EncodeKnownPacks
//   EncodeLevelParticles
//   EncodeLoginPlay
//   EncodeMapItemData
//   EncodeMerchantOffers
//   EncodeMountScreenOpen
//   EncodeMoveVehicle
//   EncodeMovingPistonBlockEntity
//   EncodeOpenBook
//   EncodeOpenScreen
//   EncodeOpenSignEditor
//   EncodePing
//   EncodePlaceGhostRecipe
//   EncodePlayDisconnect
//   EncodePlayDisconnectTranslatable
//   EncodePlayerAbilities
//   EncodePlayerChatMessage
//   EncodePlayerCombatKill
//   EncodePlayerInfoAddPlayer
//   EncodePlayerInfoChatSession
//   EncodePlayerInfoRemove
//   EncodePongResponse
//   EncodeRecipeBookAdd
//   EncodeRecipeBookRemove
//   EncodeRecipeBookSettings
//   EncodeRegistryData
//   EncodeRemoveEntities
//   EncodeRemoveMobEffect
//   EncodeResetScore
//   EncodeRespawn
//   EncodeServerLinks
//   EncodeSetActionBarText
//   EncodeSetBorderCenter
//   EncodeSetBorderLerpSize
//   EncodeSetBorderSize
//   EncodeSetBorderWarningDelay
//   EncodeSetBorderWarningDistance
//   EncodeSetCamera
//   EncodeSetCenterChunk
//   EncodeSetChunkCacheRadius
//   EncodeSetContainerProperty
//   EncodeSetContainerSlot
//   EncodeSetCooldown
//   EncodeSetCursorItem
//   EncodeSetDefaultSpawnPosition
//   EncodeSetDisplayObjective
//   EncodeSetEntityLink
//   EncodeSetEquipment
//   EncodeSetExperience
//   EncodeSetHeldSlot
//   EncodeSetObjective
//   EncodeSetObjectiveWithRenderType
//   EncodeSetPassengers
//   EncodeSetPlayerInventory
//   EncodeSetPlayerTeam
//   EncodeSetScore
//   EncodeSetSimulationDistance
//   EncodeSetSubtitleText
//   EncodeSetTitleText
//   EncodeSetTitlesAnimation
//   EncodeSoundEffect
//   EncodeStopSound
//   EncodeSynchronizePlayerPosition
//   EncodeSystemChat
//   EncodeSystemChatComponent
//   EncodeTabCompleteResponse
//   EncodeTransfer
//   EncodeUpdateAttributes
//   EncodeUpdateHealth
//   EncodeUpdateMobEffect
//   EncodeUpdateRecipes
//   EncodeUpdateTime
//   EncodeWorldEvent

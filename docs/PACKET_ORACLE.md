# Clientbound 包覆盖清单（1.21.11 / 协议 774）

本表由官方数据生成器报告 `generated/reports/packets.json` 的 `protocol_id` 生成，
覆盖 **Configuration（20）** 与 **Play（139）** 阶段的全部 clientbound 包。
“编码函数”列列出 gmcs 当前实际用于该包的函数；`—` 表示尚未实现发包路径，
不代表客户端不能接收该包。`world.*` 表示编码函数位于 `internal/world`。
本表已于 2026-12-20 按 HEAD `24be89bd` 复核：`internal/protocol` 当前
导出 **145** 个 `Encode*` 编码函数，验证级别为 oracle 23 / layout 122 /
server 0 / none 0；发送路径存在但未接入 packet oracle 的包均有字节级布局
测试。官方包表的 ID/名称沿用 `packets.json`，编码函数列按当前审计表生成，
级别与测试名见下文“验证级别与测试覆盖”。

Login 阶段的 5 个编码函数（`EncodeLoginDisconnect`、`EncodeEncryptionRequest`、
`EncodeLoginSuccess`、`EncodeLoginSuccessWithProperties`、`EncodeSetCompression`）
不在官方 Configuration/Play 包表内，见下文“验证级别与测试覆盖”。

显示实体 `Set Entity Data`（Play 0x61）的字段索引由
`tools/vgoracle/DisplayEntityData.java` 从官方 1.21.11 服务端 jar 反射导出：
Display 基类 8–22，TextDisplay 23–27，ItemDisplay 23–24，BlockDisplay 23。
Interaction 独立使用 8（width，float）、9（height，float）、10（response，
boolean）；该布局由 `TestInteractionMetadataLayout` 回归。
Mannequin 使用 6（pose，POSE=20）、15（main hand，HUMANOID_ARM=38）、
16（hidden_layers，byte）、18（immovable，boolean）、19（description，
optional component）元数据；对应 `TestEncodeEntityMetadataPose` 与
`TestMannequinMetadataDefaultsAndMutations`。
索引 17 是 ResolvableProfile（serializer=37），编码 name/UUID 与
properties 列表；`TestEncodeEntityMetadataProfile` 与
`TestMannequinProfilePayload` 覆盖布局和属性列表。
玩家/睡眠姿态也使用同一 POSE=20 序列化器；`TestPlayerPoseMetadataPacket`
防止回退成 byte 类型。
HangingEntity/Painting 的朝向使用 DIRECTION=12，Painting variant 使用
registry-holder serializer 30（线上索引为 registry index + 1）；
`TestEncodeEntityMetadataDirectionAndPaintingVariant`
覆盖两个包的索引与负载。
`internal/server/display_entities_test.go` 逐字段校验序列化器类型；
该路径尚未接入 ClientOracle（客户端 jar 已可提供，但对应 oracle 用例尚未补）。

## 实体元数据索引↔序列化器审计（2026-12-15）

字节级 oracle 只校验“能解码且无剩余字节”，不能发现**语义非法**的元数据：
索引存在但注册的序列化器类型不符（issue 52/57）时包仍然可解码，客户端在
`SynchedEntityData` 赋值阶段才断线。为此使用 `tools/vgoracle/EntityDataDump.java`
从官方 1.21.11 客户端 jar 反射导出全部实体类的 accessor（索引 + 序列化器
协议 ID，沿继承链累计），生成 ground truth，并与 gmcs 全部发送点差分。
结果（已修复，均有回归测试）：

- **断线类**：投射物 item_stack 元数据统一发到索引 8，而 AbstractArrow 家族
  （箭/光灵箭/三叉戟）索引 8 是 `ID_FLAGS`（Byte）——投掷三叉戟（玩家/溺尸）、
  射出光灵箭（弓/发射器）都会让客户端协议错误断线。现在只有
  ThrowableItemProjectile 家族（药水/雪球/鸡蛋/末影珍珠/附魔之瓶）与烟花
  火箭（索引 8 = `DATA_ITEM_STACK`）才发送物品元数据；三叉戟改发
  `ID_LOYALTY`(11, Byte)/`ID_FOIL`(12, Boolean)。
  见 `internal/server/projectile_metadata_test.go`。
- **语义类**：猪鞍发到索引 17（原版是 `DATA_BOOST_TIME` INT；鞍在
  SADDLE 装备槽 7，改发 Set Equipment）；Piglin 的 baby 发到索引 16
  （原版 16 是 `DATA_IMMUNE_TO_ZOMBIFICATION`，baby 在 17）；袭击队长的
  索引 16 Boolean（原版 16 是 `DATA_IS_CELEBRATING`，captain 由头部
  ominous banner 装备标识，改为装备 banner）。
- `internal/server/entity_metadata_audit_test.go` 内嵌 90 种生物的
  （索引 → 序列化器）允许集合，逐包断言 `mobMetadataPackets` 输出，
  防止同类回归；升级版本时用 EntityDataDump 重新生成该表。

## Configuration（20 个）

| ID | 官方包名 | gmcs 编码函数 |
| ---: | --- | --- |
| 0 | `minecraft:cookie_request` | `EncodeConfigurationCookieRequest` |
| 1 | `minecraft:custom_payload` | `EncodeBrand` |
| 2 | `minecraft:disconnect` | — |
| 3 | `minecraft:finish_configuration` | `EncodeFinishConfiguration` |
| 4 | `minecraft:keep_alive` | — |
| 5 | `minecraft:ping` | — |
| 6 | `minecraft:reset_chat` | — |
| 7 | `minecraft:registry_data` | `EncodeRegistryData` |
| 8 | `minecraft:resource_pack_pop` | — |
| 9 | `minecraft:resource_pack_push` | — |
| 10 | `minecraft:store_cookie` | — |
| 11 | `minecraft:transfer` | — |
| 12 | `minecraft:update_enabled_features` | `EncodeFeatureFlags` |
| 13 | `minecraft:update_tags` | `EncodeUpdateTags` |
| 14 | `minecraft:select_known_packs` | `EncodeKnownPacks` |
| 15 | `minecraft:custom_report_details` | — |
| 16 | `minecraft:server_links` | `EncodeConfigurationServerLinks` |
| 17 | `minecraft:clear_dialog` | — |
| 18 | `minecraft:show_dialog` | — |
| 19 | `minecraft:code_of_conduct` | — |

## Play（139 个）

| ID | 官方包名 | gmcs 编码函数 |
| ---: | --- | --- |
| 0 | `minecraft:bundle_delimiter` | — |
| 1 | `minecraft:add_entity` | `EncodeAddEntity` / `EncodeAddEntityWithData` |
| 2 | `minecraft:animate` | `EncodeAnimate` |
| 3 | `minecraft:award_stats` | `EncodeAwardStatistics` |
| 4 | `minecraft:block_changed_ack` | `EncodeBlockChangedAck` |
| 5 | `minecraft:block_destruction` | `EncodeBlockDestruction` |
| 6 | `minecraft:block_entity_data` | `EncodeMovingPistonBlockEntity` |
| 7 | `minecraft:block_event` | `EncodeBlockAction` |
| 8 | `minecraft:block_update` | `EncodeBlockUpdate` |
| 9 | `minecraft:boss_event` | `EncodeBossBarAdd` / `EncodeBossBarAddString` / `EncodeBossBarAddTranslatable` / `EncodeBossBarHealth` / `EncodeBossBarProperties` / `EncodeBossBarRemove` / `EncodeBossBarStyle` / `EncodeBossBarTitle` |
| 10 | `minecraft:change_difficulty` | `EncodeChangeDifficulty` |
| 11 | `minecraft:chunk_batch_finished` | `EncodeChunkBatchFinished` |
| 12 | `minecraft:chunk_batch_start` | `EncodeChunkBatchStart` |
| 13 | `minecraft:chunks_biomes` | — |
| 14 | `minecraft:clear_titles` | `EncodeClearTitles` |
| 15 | `minecraft:command_suggestions` | `EncodeTabCompleteResponse` |
| 16 | `minecraft:commands` | `EncodeDeclareCommands` |
| 17 | `minecraft:container_close` | `EncodeContainerClose` |
| 18 | `minecraft:container_set_content` | `EncodeContainerSetContent` |
| 19 | `minecraft:container_set_data` | `EncodeSetContainerProperty` |
| 20 | `minecraft:container_set_slot` | `EncodeSetContainerSlot` |
| 21 | `minecraft:cookie_request` | `EncodeCookieRequest` |
| 22 | `minecraft:cooldown` | `EncodeSetCooldown` |
| 23 | `minecraft:custom_chat_completions` | — |
| 24 | `minecraft:custom_payload` | — |
| 25 | `minecraft:damage_event` | `EncodeDamageEvent` |
| 26 | `minecraft:debug/block_value` | — |
| 27 | `minecraft:debug/chunk_value` | — |
| 28 | `minecraft:debug/entity_value` | — |
| 29 | `minecraft:debug/event` | — |
| 30 | `minecraft:debug_sample` | — |
| 31 | `minecraft:delete_chat` | — |
| 32 | `minecraft:disconnect` | `EncodePlayDisconnect` / `EncodePlayDisconnectTranslatable` |
| 33 | `minecraft:disguised_chat` | — |
| 34 | `minecraft:entity_event` | `EncodeEntityEvent` |
| 35 | `minecraft:entity_position_sync` | `EncodeEntityPositionSync` |
| 36 | `minecraft:explode` | `EncodeExplosion` |
| 37 | `minecraft:forget_level_chunk` | `EncodeForgetLevelChunk` |
| 38 | `minecraft:game_event` | `EncodeGameEvent` |
| 39 | `minecraft:game_test_highlight_pos` | — |
| 40 | `minecraft:mount_screen_open` | `EncodeMountScreenOpen` |
| 41 | `minecraft:hurt_animation` | `EncodeHurtAnimation` |
| 42 | `minecraft:initialize_border` | `EncodeInitializeWorldBorder` |
| 43 | `minecraft:keep_alive` | `EncodeKeepAlivePlay` |
| 44 | `minecraft:level_chunk_with_light` | `world.EncodeChunkDataPacket` |
| 45 | `minecraft:level_event` | `EncodeWorldEvent` |
| 46 | `minecraft:level_particles` | `EncodeLevelParticles` |
| 47 | `minecraft:light_update` | `world.EncodeLightUpdatePacket` |
| 48 | `minecraft:login` | `EncodeLoginPlay` |
| 49 | `minecraft:map_item_data` | `EncodeMapItemData` |
| 50 | `minecraft:merchant_offers` | `EncodeMerchantOffers` |
| 51 | `minecraft:move_entity_pos` | — |
| 52 | `minecraft:move_entity_pos_rot` | — |
| 53 | `minecraft:move_minecart_along_track` | — |
| 54 | `minecraft:move_entity_rot` | — |
| 55 | `minecraft:move_vehicle` | `EncodeMoveVehicle` |
| 56 | `minecraft:open_book` | `EncodeOpenBook` |
| 57 | `minecraft:open_screen` | `EncodeOpenScreen` |
| 58 | `minecraft:open_sign_editor` | `EncodeOpenSignEditor` |
| 59 | `minecraft:ping` | `EncodePing` |
| 60 | `minecraft:pong_response` | `EncodePongResponse` |
| 61 | `minecraft:place_ghost_recipe` | `EncodePlaceGhostRecipe` |
| 62 | `minecraft:player_abilities` | `EncodePlayerAbilities` |
| 63 | `minecraft:player_chat` | `EncodePlayerChatMessage` |
| 64 | `minecraft:player_combat_end` | — |
| 65 | `minecraft:player_combat_enter` | — |
| 66 | `minecraft:player_combat_kill` | `EncodePlayerCombatKill` |
| 67 | `minecraft:player_info_remove` | `EncodePlayerInfoRemove` |
| 68 | `minecraft:player_info_update` | `EncodePlayerInfoAddPlayer` / `EncodePlayerInfoChatSession` |
| 69 | `minecraft:player_look_at` | — |
| 70 | `minecraft:player_position` | `EncodeSynchronizePlayerPosition` |
| 71 | `minecraft:player_rotation` | — |
| 72 | `minecraft:recipe_book_add` | `EncodeRecipeBookAdd` |
| 73 | `minecraft:recipe_book_remove` | `EncodeRecipeBookRemove` |
| 74 | `minecraft:recipe_book_settings` | `EncodeRecipeBookSettings` |
| 75 | `minecraft:remove_entities` | `EncodeEntityDestroy` / `EncodeRemoveEntities` |
| 76 | `minecraft:remove_mob_effect` | `EncodeRemoveMobEffect` |
| 77 | `minecraft:reset_score` | `EncodeResetScore` |
| 78 | `minecraft:resource_pack_pop` | — |
| 79 | `minecraft:resource_pack_push` | — |
| 80 | `minecraft:respawn` | `EncodeRespawn` |
| 81 | `minecraft:rotate_head` | `EncodeEntityHeadRotation` |
| 82 | `minecraft:section_blocks_update` | — |
| 83 | `minecraft:select_advancements_tab` | — |
| 84 | `minecraft:server_data` | — |
| 85 | `minecraft:set_action_bar_text` | `EncodeSetActionBarText` |
| 86 | `minecraft:set_border_center` | `EncodeSetBorderCenter` |
| 87 | `minecraft:set_border_lerp_size` | `EncodeSetBorderLerpSize` |
| 88 | `minecraft:set_border_size` | `EncodeSetBorderSize` |
| 89 | `minecraft:set_border_warning_delay` | `EncodeSetBorderWarningDelay` |
| 90 | `minecraft:set_border_warning_distance` | `EncodeSetBorderWarningDistance` |
| 91 | `minecraft:set_camera` | `EncodeSetCamera` |
| 92 | `minecraft:set_chunk_cache_center` | `EncodeSetCenterChunk` |
| 93 | `minecraft:set_chunk_cache_radius` | `EncodeSetChunkCacheRadius` |
| 94 | `minecraft:set_cursor_item` | `EncodeSetCursorItem` |
| 95 | `minecraft:set_default_spawn_position` | `EncodeSetDefaultSpawnPosition` |
| 96 | `minecraft:set_display_objective` | `EncodeSetDisplayObjective` |
| 97 | `minecraft:set_entity_data` | `EncodeEntityMetadataArmadilloState` / `EncodeEntityMetadataBlockState` / `EncodeEntityMetadataBool` / `EncodeEntityMetadataByte` / `EncodeEntityMetadataComponent` / `EncodeEntityMetadataDirection` / `EncodeEntityMetadataFloat` / `EncodeEntityMetadataFrogVariant` / `EncodeEntityMetadataHumanoidArm` / `EncodeEntityMetadataItem` / `EncodeEntityMetadataItemAt` / `EncodeEntityMetadataOptionalBlockPos` / `EncodeEntityMetadataOptionalBlockState` / `EncodeEntityMetadataOptionalInt` / `EncodeEntityMetadataOptionalText` / `EncodeEntityMetadataPaintingVariant` / `EncodeEntityMetadataPose` / `EncodeEntityMetadataProfile` / `EncodeEntityMetadataSkinParts` / `EncodeEntityMetadataVarInt` / `EncodeEntityMetadataVillagerData` / `EncodeEntityMetadataWeatheringCopperState` |
| 98 | `minecraft:set_entity_link` | `EncodeSetEntityLink` |
| 99 | `minecraft:set_entity_motion` | `EncodeEntityVelocity` |
| 100 | `minecraft:set_equipment` | `EncodeSetEquipment` |
| 101 | `minecraft:set_experience` | `EncodeSetExperience` |
| 102 | `minecraft:set_health` | `EncodeUpdateHealth` |
| 103 | `minecraft:set_held_slot` | `EncodeSetHeldSlot` |
| 104 | `minecraft:set_objective` | `EncodeSetObjective` / `EncodeSetObjectiveWithRenderType` / `EncodeSetObjectiveWithRenderTypeComponent` |
| 105 | `minecraft:set_passengers` | `EncodeSetPassengers` |
| 106 | `minecraft:set_player_inventory` | `EncodeSetPlayerInventory` |
| 107 | `minecraft:set_player_team` | `EncodeSetPlayerTeam` |
| 108 | `minecraft:set_score` | `EncodeSetScore` |
| 109 | `minecraft:set_simulation_distance` | `EncodeSetSimulationDistance` |
| 110 | `minecraft:set_subtitle_text` | `EncodeSetSubtitleText` |
| 111 | `minecraft:set_time` | `EncodeUpdateTime` |
| 112 | `minecraft:set_title_text` | `EncodeSetTitleText` |
| 113 | `minecraft:set_titles_animation` | `EncodeSetTitlesAnimation` |
| 114 | `minecraft:sound_entity` | `EncodeEntitySoundEffect` |
| 115 | `minecraft:sound` | `EncodeSoundEffect` |
| 116 | `minecraft:start_configuration` | — |
| 117 | `minecraft:stop_sound` | `EncodeStopSound` |
| 118 | `minecraft:store_cookie` | — |
| 119 | `minecraft:system_chat` | `EncodeSystemChat` / `EncodeSystemChatComponent` |
| 120 | `minecraft:tab_list` | — |
| 121 | `minecraft:tag_query` | — |
| 122 | `minecraft:take_item_entity` | `EncodeCollect` |
| 123 | `minecraft:teleport_entity` | — |
| 124 | `minecraft:test_instance_block_status` | — |
| 125 | `minecraft:ticking_state` | — |
| 126 | `minecraft:ticking_step` | — |
| 127 | `minecraft:transfer` | `EncodeTransfer` |
| 128 | `minecraft:update_advancements` | — |
| 129 | `minecraft:update_attributes` | `EncodeUpdateAttributes` |
| 130 | `minecraft:update_mob_effect` | `EncodeUpdateMobEffect` |
| 131 | `minecraft:update_recipes` | `EncodeUpdateRecipes` |
| 132 | `minecraft:update_tags` | — |
| 133 | `minecraft:projectile_power` | — |
| 134 | `minecraft:custom_report_details` | — |
| 135 | `minecraft:server_links` | `EncodeServerLinks` |
| 136 | `minecraft:waypoint` | — |
| 137 | `minecraft:clear_dialog` | — |
| 138 | `minecraft:show_dialog` | — |

## 验证级别与测试覆盖

本节逐项列出 `internal/protocol` 全部 **145** 个导出 `Encode*` 编码函数的验证
级别与测试依据（oracle **23** / layout **122** / server 0 / none 0）。唯一数据来源是
`internal/protocol/packet_audit_test.go` 的 `clientboundPackets` 表：

- `TestClientboundPacketAuditCoversAllEncoders` 用 `go/ast` 扫描本包非测试文件，
  保证每个导出 `Encode*` 函数都在表里，并校验每行引用的测试函数真实存在、
  `oracle` 行确实被 `oracle_test.go` 引用；
- `TestClientboundPacketAuditSampleEncoding` 调用每行的 `sample()`，断言输出的
  首个 VarInt（包 ID）与表里的官方 ID 一致。

新增编码函数必须同时补表项（含级别与测试依据），否则上述测试失败。

### 级别定义

- **oracle**：已接入 `internal/protocol/oracle_test.go`，由 1.21.11 官方客户端
  `StreamCodec` 解码并校验“无剩余字节”。2026-12-11 已用官方客户端 jar 运行
  并通过；未提供 jar 时测试会 Skip。
- **layout**：没有官方 codec 校验，但有字节级布局测试：逐字段断言顺序/类型/
  宽度/可选标志，并断言包尾没有剩余字节。
- **server**：只有经服务端行为间接验证，没有直接字节断言。本轮没有函数处于该级别。
- **none**：没有任何测试。本轮没有函数处于该级别。

标记为 **oracle** 的行通常同时有本地布局测试；oracle 只代表“已接入官方 codec
用例”，不代表本机每次运行都执行过 Java 解码。

### 本机验证状态（2026-12-20）

| 检查 | 命令 | 结果 |
| --- | --- | --- |
| 协议包全部测试（含布局与审计表） | `go test ./internal/protocol -count=1` | 通过 |
| 服务端全量 | `go test ./... -count=1` | 通过（2026-12-20，含 protocol） |
| 官方 oracle | `GMCS_ORACLE=1 GMCS_CLIENT_JAR=<1.21.11 client.jar> GMCS_MINECRAFT_LIBS=<官方依赖目录> go test ./internal/protocol -run TestClientboundOracle -count=1` | 本轮未重跑；历史 2026-12-11 通过（24 个用例无剩余字节） |

### 逐函数级别与测试

| 编码函数 | 阶段 | 包 ID | 级别 | 测试依据 |
| --- | --- | ---: | --- | --- |
| `EncodeAddEntity` | play | 0x01 | oracle | `TestEncodeAddEntity`、`TestClientboundOracleExplosionPackets` |
| `EncodeAddEntityWithData` | play | 0x01 | layout | `TestEncodeAddEntityWithData` |
| `EncodeAnimate` | play | 0x02 | layout | `TestClientboundLayoutAnimate` |
| `EncodeAwardStatistics` | play | 0x03 | layout | `TestF35StatsEncodeAwardStatistics` |
| `EncodeBlockAction` | play | 0x07 | layout | `TestClientboundLayoutBlockAction` |
| `EncodeBlockChangedAck` | play | 0x04 | layout | `TestClientboundLayoutBlockChangedAck` |
| `EncodeBlockDestruction` | play | 0x05 | layout | `TestClientboundLayoutBlockDestruction` |
| `EncodeBlockUpdate` | play | 0x08 | oracle | `TestEncodeBlockUpdate`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarAdd` | play | 0x09 | layout | `TestEncodeBossBarAdd` |
| `EncodeBossBarAddString` | play | 0x09 | layout | `TestEncodeBossBarAdd` |
| `EncodeBossBarAddTranslatable` | play | 0x09 | oracle | `TestEncodeBossBarTitleNBT`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarHealth` | play | 0x09 | oracle | `TestEncodeBossBarUpdates`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarProperties` | play | 0x09 | oracle | `TestEncodeBossBarUpdates`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarRemove` | play | 0x09 | oracle | `TestEncodeBossBarUpdates`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarStyle` | play | 0x09 | oracle | `TestEncodeBossBarUpdates`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarTitle` | play | 0x09 | layout | `TestEncodeBossBarUpdates` |
| `EncodeBrand` | configuration | 0x01 | oracle | `TestEncodeBrand`、`TestClientboundOracleExplosionPackets` |
| `EncodeChangeDifficulty` | play | 0x0A | oracle | `TestEncodeChangeDifficulty`、`TestClientboundOracleExplosionPackets` |
| `EncodeChunkBatchFinished` | play | 0x0B | layout | `TestClientboundLayoutChunkBatchFinished` |
| `EncodeChunkBatchStart` | play | 0x0C | layout | `TestClientboundLayoutChunkBatchStart` |
| `EncodeClearTitles` | play | 0x0E | layout | `TestEncodeTitlePackets`、`TestClientboundLayoutClearTitles` |
| `EncodeCollect` | play | 0x7A | layout | `TestEncodeCollect` |
| `EncodeConfigurationCookieRequest` | configuration | 0x00 | layout | `TestClientboundLayoutConfigurationCookieRequest` |
| `EncodeConfigurationServerLinks` | configuration | 0x10 | layout | `TestClientboundLayoutConfigurationServerLinks` |
| `EncodeContainerClose` | play | 0x11 | layout | `TestClientboundLayoutContainerClose` |
| `EncodeContainerSetContent` | play | 0x12 | layout | `TestClientboundLayoutContainerSetContent` |
| `EncodeCookieRequest` | play | 0x15 | layout | `TestClientboundLayoutCookieRequest` |
| `EncodeDamageEvent` | play | 0x19 | layout | `TestEncodeDamageEvent` |
| `EncodeDeclareCommands` | play | 0x10 | layout | `TestEncodeDeclareCommands` |
| `EncodeEncryptionRequest` | login | 0x01 | layout | `TestEncodeEncryptionRequest` |
| `EncodeEntityDestroy` | play | 0x4B | layout | `TestEncodeEntityDestroy` |
| `EncodeEntityEvent` | play | 0x22 | oracle | `TestEncodeEntityEventAndHurtAnimation`、`TestClientboundOracleExplosionPackets` |
| `EncodeEntityHeadRotation` | play | 0x51 | layout | `TestClientboundLayoutEntityHeadRotation` |
| `EncodeEntityMetadataArmadilloState` | play | 0x61 | layout | `TestEncodeEntityMetadataArmadilloState` |
| `EncodeEntityMetadataBlockState` | play | 0x61 | oracle | `TestEncodeEntityMetadataBlockState`、`TestClientboundOracleExplosionPackets` |
| `EncodeEntityMetadataBool` | play | 0x61 | layout | `TestClientboundLayoutEntityMetadataBool` |
| `EncodeEntityMetadataByte` | play | 0x61 | layout | `TestClientboundLayoutEntityMetadataByte` |
| `EncodeEntityMetadataComponent` | play | 0x61 | layout | `TestDisplayEntityMetadataIndices` |
| `EncodeEntityMetadataDirection` | play | 0x61 | layout | `TestEncodeEntityMetadataDirectionAndPaintingVariant` |
| `EncodeEntityMetadataFloat` | play | 0x61 | layout | `TestClientboundLayoutEntityMetadataFloat` |
| `EncodeEntityMetadataFrogVariant` | play | 0x61 | layout | `TestEncodeEntityMetadataFrogVariant` |
| `EncodeEntityMetadataHumanoidArm` | play | 0x61 | layout | `TestEncodeEntityMetadataHumanoidArm` |
| `EncodeEntityMetadataItem` | play | 0x61 | layout | `TestEncodeEntityMetadataItem` |
| `EncodeEntityMetadataItemAt` | play | 0x61 | layout | `TestDisplayEntityMetadataIndices` |
| `EncodeEntityMetadataOptionalBlockPos` | play | 0x61 | layout | `TestEncodeEntityMetadataOptionalBlockPos` |
| `EncodeEntityMetadataOptionalBlockState` | play | 0x61 | layout | `TestEncodeEntityMetadataOptionalBlockState` |
| `EncodeEntityMetadataOptionalInt` | play | 0x61 | layout | `TestEncodeEntityMetadataOptionalInt` |
| `EncodeEntityMetadataOptionalText` | play | 0x61 | layout | `TestEncodeEntityMetadataOptionalText` |
| `EncodeEntityMetadataPaintingVariant` | play | 0x61 | layout | `TestEncodeEntityMetadataDirectionAndPaintingVariant` |
| `EncodeEntityMetadataPose` | play | 0x61 | layout | `TestEncodeEntityMetadataPose` |
| `EncodeEntityMetadataProfile` | play | 0x61 | layout | `TestEncodeEntityMetadataProfile` |
| `EncodeEntityMetadataSkinParts` | play | 0x61 | layout | `TestEncodeEntityMetadataSkinParts` |
| `EncodeEntityMetadataVarInt` | play | 0x61 | oracle | `TestClientboundLayoutEntityMetadataVarInt`、`TestClientboundOracleExplosionPackets` |
| `EncodeEntityMetadataVillagerData` | play | 0x61 | layout | `TestEncodeEntityMetadataVillagerData` |
| `EncodeEntityMetadataWeatheringCopperState` | play | 0x61 | layout | `TestEncodeEntityMetadataWeatheringCopperState` |
| `EncodeEntityPositionSync` | play | 0x23 | layout | `TestEncodeEntityPositionSync` |
| `EncodeEntitySoundEffect` | play | 0x72 | layout | `TestEncodeSoundPackets` |
| `EncodeEntityVelocity` | play | 0x63 | oracle | `TestClientboundLayoutEntityVelocity`、`TestClientboundOracleExplosionPackets` |
| `EncodeExplosion` | play | 0x24 | oracle | `TestEncodeExplosionLayout`、`TestClientboundOracleExplosionPackets` |
| `EncodeFeatureFlags` | configuration | 0x0C | layout | `TestEncodeFeatureFlags` |
| `EncodeFinishConfiguration` | configuration | 0x03 | oracle | `TestClientboundOracleRejectsTrailingBytes`、`TestClientboundOracleExplosionPackets` |
| `EncodeForgetLevelChunk` | play | 0x25 | layout | `TestClientboundLayoutForgetLevelChunk` |
| `EncodeGameEvent` | play | 0x26 | layout | `TestClientboundLayoutGameEvent` |
| `EncodeHurtAnimation` | play | 0x29 | layout | `TestEncodeEntityEventAndHurtAnimation` |
| `EncodeInitializeWorldBorder` | play | 0x2A | layout | `TestEncodeInitializeWorldBorder` |
| `EncodeKeepAlivePlay` | play | 0x2B | layout | `TestClientboundLayoutKeepAlivePlay` |
| `EncodeKnownPacks` | configuration | 0x0E | layout | `TestEncodeKnownPacks` |
| `EncodeLevelParticles` | play | 0x2E | oracle | `TestEncodeLevelParticles`、`TestClientboundOracleExplosionPackets` |
| `EncodeLoginDisconnect` | login | 0x00 | layout | `TestClientboundLayoutLoginDisconnect` |
| `EncodeLoginPlay` | play | 0x30 | layout | `TestEncodeLoginPlay`、`TestClientboundLayoutLoginPlay` |
| `EncodeLoginSuccess` | login | 0x02 | layout | `TestEncodeLoginSuccess` |
| `EncodeLoginSuccessWithProperties` | login | 0x02 | layout | `TestClientboundLayoutLoginSuccessWithProperties` |
| `EncodeMapItemData` | play | 0x31 | oracle | `TestClientboundLayoutMapItemData`、`TestClientboundOracleExplosionPackets` |
| `EncodeMerchantOffers` | play | 0x32 | layout | `TestClientboundLayoutMerchantOffers` |
| `EncodeMountScreenOpen` | play | 0x28 | layout | `TestEncodeMountScreenOpen` |
| `EncodeMoveVehicle` | play | 0x37 | layout | `TestClientboundLayoutMoveVehicle` |
| `EncodeMovingPistonBlockEntity` | play | 0x06 | layout | `TestEncodeMovingPistonBlockEntity` |
| `EncodeOpenBook` | play | 0x38 | layout | `TestF39S2COpenBook` |
| `EncodeOpenScreen` | play | 0x39 | layout | `TestClientboundLayoutOpenScreen` |
| `EncodeOpenSignEditor` | play | 0x3A | layout | `TestF31SignEncodeOpenSignEditor` |
| `EncodePing` | play | 0x3B | layout | `TestF39S2CPing` |
| `EncodePlaceGhostRecipe` | play | 0x3D | layout | `TestClientboundLayoutPlaceGhostRecipe` |
| `EncodePlayDisconnect` | play | 0x20 | layout | `TestClientboundLayoutPlayDisconnect` |
| `EncodePlayDisconnectTranslatable` | play | 0x20 | layout | `TestClientboundLayoutPlayDisconnectTranslatable` |
| `EncodePlayerAbilities` | play | 0x3E | layout | `TestEncodePlayerAbilities` |
| `EncodePlayerChatMessage` | play | 0x3F | layout | `TestEncodePlayerChatMessageSignature`、`TestEncodePlayerChatMessageUnsigned` |
| `EncodePlayerCombatKill` | play | 0x42 | oracle | `TestEncodePlayerCombatKillLayout`、`TestEncodePlayerCombatKillEmptyMessage`、`TestClientboundOracleExplosionPackets` |
| `EncodePlayerInfoAddPlayer` | play | 0x44 | layout | `TestEncodePlayerInfoAddPlayer` |
| `EncodePlayerInfoChatSession` | play | 0x44 | layout | `TestEncodePlayerInfoChatSession` |
| `EncodePlayerInfoRemove` | play | 0x43 | layout | `TestEncodePlayerInfoRemove` |
| `EncodePongResponse` | play | 0x3C | layout | `TestF33ProtoEncodePongResponse` |
| `EncodeRecipeBookAdd` | play | 0x48 | layout | `TestEncodeRecipeBookAddShapedGrid`、`TestEncodeRecipeBookAddCraftingRequirements` |
| `EncodeRecipeBookRemove` | play | 0x49 | layout | `TestClientboundLayoutRecipeBookRemove` |
| `EncodeRecipeBookSettings` | play | 0x4A | layout | `TestClientboundLayoutRecipeBookSettings` |
| `EncodeRegistryData` | configuration | 0x07 | layout | `TestEncodeRegistryData`、`TestEncodeRegistryDataWithNBT` |
| `EncodeRemoveEntities` | play | 0x4B | oracle | `TestEncodeRemoveEntities`、`TestClientboundOracleExplosionPackets` |
| `EncodeRemoveMobEffect` | play | 0x4C | oracle | `TestEncodeMobEffectPackets`、`TestClientboundOracleExplosionPackets` |
| `EncodeResetScore` | play | 0x4D | layout | `TestClientboundLayoutResetScore` |
| `EncodeRespawn` | play | 0x50 | layout | `TestEncodeRespawn` |
| `EncodeServerLinks` | play | 0x87 | layout | `TestClientboundLayoutServerLinks` |
| `EncodeSetActionBarText` | play | 0x55 | layout | `TestEncodeTitlePackets`、`TestClientboundLayoutSetActionBarText` |
| `EncodeSetBorderCenter` | play | 0x56 | layout | `TestF39S2CSetBorderCenter` |
| `EncodeSetBorderLerpSize` | play | 0x57 | layout | `TestF39S2CSetBorderLerpSize` |
| `EncodeSetBorderSize` | play | 0x58 | layout | `TestF39S2CSetBorderSize` |
| `EncodeSetBorderWarningDelay` | play | 0x59 | layout | `TestF39S2CSetBorderWarningDelay` |
| `EncodeSetBorderWarningDistance` | play | 0x5A | layout | `TestF39S2CSetBorderWarningDistance` |
| `EncodeSetCamera` | play | 0x5B | layout | `TestF39S2CSetCamera` |
| `EncodeSetCenterChunk` | play | 0x5C | layout | `TestClientboundLayoutSetCenterChunk` |
| `EncodeSetChunkCacheRadius` | play | 0x5D | layout | `TestF39S2CSetChunkCacheRadius` |
| `EncodeSetCompression` | login | 0x03 | layout | `TestClientboundLayoutSetCompression` |
| `EncodeSetContainerProperty` | play | 0x13 | layout | `TestClientboundLayoutSetContainerProperty` |
| `EncodeSetContainerSlot` | play | 0x14 | layout | `TestClientboundLayoutSetContainerSlot` |
| `EncodeSetCooldown` | play | 0x16 | layout | `TestClientboundLayoutSetCooldown`、`TestEncodeSetCooldown` |
| `EncodeSetCursorItem` | play | 0x5E | layout | `TestClientboundLayoutSetCursorItem` |
| `EncodeSetDefaultSpawnPosition` | play | 0x5F | layout | `TestClientboundLayoutSetDefaultSpawnPosition` |
| `EncodeSetDisplayObjective` | play | 0x60 | layout | `TestClientboundLayoutSetDisplayObjective` |
| `EncodeSetEntityLink` | play | 0x62 | layout | `TestClientboundLayoutSetEntityLink`、`TestEncodeSetEntityLink` |
| `EncodeSetEquipment` | play | 0x64 | layout | `TestClientboundLayoutSetEquipment` |
| `EncodeSetExperience` | play | 0x65 | layout | `TestClientboundLayoutSetExperience` |
| `EncodeSetHeldSlot` | play | 0x67 | layout | `TestEncodeSetHeldSlot` |
| `EncodeSetObjective` | play | 0x68 | layout | `TestClientboundLayoutSetObjective` |
| `EncodeSetObjectiveWithRenderType` | play | 0x68 | layout | `TestClientboundLayoutSetObjectiveWithRenderType`、`TestSetObjectiveRenderType` |
| `EncodeSetObjectiveWithRenderTypeComponent` | play | 0x68 | layout | `TestClientboundLayoutSetObjectiveWithRenderType` |
| `EncodeSetPassengers` | play | 0x69 | layout | `TestClientboundLayoutSetPassengers` |
| `EncodeSetPlayerInventory` | play | 0x6A | layout | `TestEncodeSetPlayerInventory` |
| `EncodeSetPlayerTeam` | play | 0x6B | layout | `TestSetPlayerTeamPacketLayout` |
| `EncodeSetScore` | play | 0x6C | layout | `TestClientboundLayoutSetScore` |
| `EncodeSetSimulationDistance` | play | 0x6D | layout | `TestF39S2CSetSimulationDistance` |
| `EncodeSetSubtitleText` | play | 0x6E | layout | `TestEncodeTitlePackets`、`TestClientboundLayoutSetSubtitleText` |
| `EncodeSetTitleText` | play | 0x70 | layout | `TestEncodeTitlePackets`、`TestClientboundLayoutSetTitleText` |
| `EncodeSetTitlesAnimation` | play | 0x71 | layout | `TestEncodeTitlePackets`、`TestClientboundLayoutSetTitlesAnimation` |
| `EncodeSoundEffect` | play | 0x73 | oracle | `TestClientboundLayoutSoundEffect`、`TestClientboundOracleExplosionPackets` |
| `EncodeStopSound` | play | 0x75 | layout | `TestClientboundLayoutStopSound`、`TestEncodeStopSound` |
| `EncodeSynchronizePlayerPosition` | play | 0x46 | layout | `TestEncodeSynchronizePlayerPosition` |
| `EncodeSystemChat` | play | 0x77 | layout | `TestEncodeSystemChat`、`TestClientboundLayoutSystemChat` |
| `EncodeSystemChatComponent` | play | 0x77 | layout | `TestClientboundLayoutSystemChatComponent` |
| `EncodeTabCompleteResponse` | play | 0x0F | layout | `TestEncodeTabCompleteResponse` |
| `EncodeTransfer` | play | 0x7F | layout | `TestClientboundLayoutTransfer` |
| `EncodeUpdateAttributes` | play | 0x81 | layout | `TestClientboundLayoutUpdateAttributes` |
| `EncodeUpdateHealth` | play | 0x66 | oracle | `TestEncodeUpdateHealth`、`TestClientboundOracleExplosionPackets` |
| `EncodeUpdateMobEffect` | play | 0x82 | oracle | `TestEncodeMobEffectPackets`、`TestClientboundOracleExplosionPackets` |
| `EncodeUpdateRecipes` | play | 0x83 | layout | `TestEncodeUpdateRecipesIDSetPlainIDs` |
| `EncodeUpdateTags` | configuration | 0x0D | layout | `TestEncodeUpdateTags`、`TestEncodeUpdateTagsEmpty` |
| `EncodeUpdateTime` | play | 0x6F | layout | `TestClientboundLayoutUpdateTime` |
| `EncodeWorldEvent` | play | 0x2D | layout | `TestEncodeWorldEvent` |

### 新增包登记与说明

- 2026-12-12 新增的 Transfer、Cookie、PlayerAbilities、ServerLinks 等编码函数
  已并入上方逐函数表；`ParseCookieResponse` 属 serverbound，见
  [SERVERBOUND_COVERAGE.md](SERVERBOUND_COVERAGE.md)。
- `EncodeUpdateTags` 只发出 Configuration 阶段的 `update_tags`（0x0D），调用方是
  配置阶段的 `internal/server/session_part2.go`（`buildRegistryPackets`）；Play 阶段的
  `update_tags`（0x84）目前没有独立编码函数，因此 Play 行写 `—`。
- `EncodeBrand` 用于 Configuration 的 `custom_payload`（0x01）；Play 的
  `custom_payload`（0x18）未发送。
- `EncodeEntityDestroy` 与 `EncodeRemoveEntities` 编码出的字节完全相同（0x4B），
  两个函数各自保留调用点。
- 以下两项仍只有布局测试（尚未加入 oracle 用例）：
  - `EncodeMerchantOffers` 的 `villagerLevel` / `villagerXP` 使用定长 int32。
  - `EncodeForgetLevelChunk` 的 Z、X 使用定长 int32 且顺序为 Z、X。
## Oracle 覆盖情况

`internal/protocol/oracle_test.go`（`TestClientboundOracleExplosionPackets`）当前用官方客户端 `StreamCodec` 校验以下 **23** 个编码函数（2026-12-11 使用真实 1.21.11 客户端 jar 全量通过）：

- `EncodeAddEntity`
- `EncodeBlockUpdate`
- `EncodeBossBarAddTranslatable`
- `EncodeBossBarHealth`
- `EncodeBossBarProperties`
- `EncodeBossBarRemove`
- `EncodeBossBarStyle`
- `EncodeBrand`
- `EncodeChangeDifficulty`
- `EncodeEntityEvent`
- `EncodeEntityMetadataBlockState`
- `EncodeEntityMetadataVarInt`
- `EncodeEntityVelocity`
- `EncodeExplosion`
- `EncodeFinishConfiguration`
- `EncodeLevelParticles`
- `EncodeMapItemData`
- `EncodePlayerCombatKill`
- `EncodeRemoveEntities`
- `EncodeRemoveMobEffect`
- `EncodeSoundEffect`
- `EncodeUpdateHealth`
- `EncodeUpdateMobEffect`

逐函数的级别与本地布局测试见上一节“验证级别与测试覆盖”。

## 运行方式

准备 1.21.11 客户端 jar 与官方依赖 jar（开发机通常已有
`~/.cache/gmcs/libraries`）。在仓库根目录执行：

```bash
export GMCS_ORACLE=1
export GMCS_CLIENT_JAR="$HOME/.cache/gmcs/versions/1.21.11/client.jar"
# 若依赖不在默认目录：
# export GMCS_MINECRAFT_LIBS="$HOME/.cache/gmcs/libraries"
go test ./internal/protocol -run TestClientboundOracleExplosionPackets -v
```

测试首次运行会调用 `javac` 编译 `tools/packetoracle/ClientOracle.java`，然后启动
一个 Java 进程批量解码所有用例。缺少客户端 jar、Java 或依赖时测试会 Skip，
不会失败。CI 可以把上述环境变量放进受保护的任务，而不是默认测试任务。

Oracle 的约定：

- 输入字节包含包 ID（VarInt）与完整负载；
- 使用官方 `RegistryFriendlyByteBuf` 和 `GameProtocols` /
  `ConfigurationProtocols` 的真实 codec；
- 只有 `decode` 成功且缓冲区没有剩余字节才算通过；
- 失败输出官方异常文本与剩余字节数，便于定位字段错误。

## 版本升级注意

`ClientOracle.java` 通过 1.21.11 的混淆类名反射访问
`SharedConstants`、`Bootstrap`、`BuiltInRegistries`、`RegistryFriendlyByteBuf`、
`GameProtocols` 与 `ConfigurationProtocols`。升级 Minecraft 版本时必须同步
更新这些类名/字段名，否则 oracle 会因反射失败而报错；这不是协议实现代码，
但属于版本升级工具链的一部分。`EntityDataDump.java` 同理（`w`/`amv`/
`cgk`/`alw`/`alx`/`aly` 与 accessor 实例的 `a`/`b` 字段名）——升级后用它
重新导出实体元数据表并更新 `internal/server/entity_metadata_audit_test.go`。

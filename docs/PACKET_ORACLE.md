# Clientbound 包覆盖清单（1.21.11 / 协议 774）

本表由官方数据生成器报告 `generated/reports/packets.json` 的 `protocol_id` 生成，
覆盖 **Configuration（20）** 与 **Play（139）** 阶段的全部 clientbound 包。
“编码函数”列列出 gmcs 当前实际用于该包的函数；`—` 表示尚未实现发包路径，
不代表客户端不能接收该包。`world.*` 表示编码函数位于 `internal/world`。
本表已于 2026-12-28 按当前审计表与 1.21.11 协议报告复核：
- 官方 1.21.11 clientbound 协议 ID 总数为 **159** 个（Configuration 20 + Play 139，另有 Login 阶段 5 个编码函数覆盖 4 个 Login ID）。
- `internal/protocol` 当前共导出 **149** 个 `Encode*` 编码函数（原 146 个 + 新增 `EncodeTagQueryResponse` 0x79、`EncodeSelectAdvancementsTab` 0x53、`EncodeStartConfiguration` 0x74），验证级别为 **oracle 146 / layout 3** / server 0 / none 0。
- **146 vs 159（13 个差额）核对结论**：二者统计口径不同——159 是官方 Configuration+Play 唯一包 ID 总数，146（现 149）是导出 `Encode*` 函数总数（其中部分包 ID 对应多个变体编码函数，如 `boss_event` 8 个、`set_entity_data` 多个、Login 5 个，同时 51 个官方 Config+Play ID 尚未实现发包路径，在表中标为 `—`）。当前 `internal/protocol` 实际覆盖 **108 / 159** 个唯一 Config+Play 包 ID（Configuration 8/20 + Play 100/139）以及 4 个 Login 包 ID。
- 2026-12-21 使用真实 1.21.11 客户端 jar 与官方依赖库实际运行 `TestClientboundOracleAuditSamples`，原有 **146** 个编码函数全部通过官方 StreamCodec 解码且无剩余字节；新增 3 个编码函数已通过单元测试与布局校验（标记为 `layout`，待外部 Java ClientOracle 复测）。

Login 阶段的 5 个编码函数（`EncodeLoginDisconnect`、`EncodeEncryptionRequest`、
`EncodeLoginSuccess`、`EncodeLoginSuccessWithProperties`、`EncodeSetCompression`）
不在官方 Configuration/Play 包表内，由 oracle 的 login 阶段单独解码校验。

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
`EncodeEntityMetadataComponent` 与 `EncodeEntityMetadataItemAt` 的审计示例
已由 ClientOracle 实际解码通过。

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
| 83 | `minecraft:select_advancements_tab` | `EncodeSelectAdvancementsTab` |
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
| 97 | `minecraft:set_entity_data` | `EncodeEntityMetadataArmadilloState` / `EncodeEntityMetadataBlockState` / `EncodeEntityMetadataBool` / `EncodeEntityMetadataByte` / `EncodeEntityMetadataComponent` / `EncodeEntityMetadataDirection` / `EncodeEntityMetadataFloat` / `EncodeEntityMetadataFrogVariant` / `EncodeEntityMetadataHumanoidArm` / `EncodeEntityMetadataItem` / `EncodeEntityMetadataItemAt` / `EncodeEntityMetadataOptionalBlockPos` / `EncodeEntityMetadataOptionalBlockState` / `EncodeEntityMetadataOptionalInt` / `EncodeEntityMetadataOptionalText` / `EncodeEntityMetadataPaintingVariant` / `EncodeEntityMetadataPose` / `EncodeEntityMetadataProfile` / `EncodeEntityMetadataRegistryHolder` / `EncodeEntityMetadataSkinParts` / `EncodeEntityMetadataVarInt` / `EncodeEntityMetadataVillagerData` / `EncodeEntityMetadataWeatheringCopperState` |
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
| 116 | `minecraft:start_configuration` | `EncodeStartConfiguration` |
| 117 | `minecraft:stop_sound` | `EncodeStopSound` |
| 118 | `minecraft:store_cookie` | — |
| 119 | `minecraft:system_chat` | `EncodeSystemChat` / `EncodeSystemChatComponent` |
| 120 | `minecraft:tab_list` | — |
| 121 | `minecraft:tag_query` | `EncodeTagQueryResponse` |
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

本节逐项列出 `internal/protocol` 全部 **146** 个导出 `Encode*` 编码函数的验证
级别与测试依据（oracle **146** / layout **0** / server 0 / none 0）。唯一数据来源是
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
| 官方 oracle | `GMCS_ORACLE=1 GMCS_CLIENT_JAR=<1.21.11 client.jar> GMCS_MINECRAFT_LIBS=<官方依赖目录> go test ./internal/protocol -run TestClientboundOracle -count=1` | 通过（146 个编码函数全部解码且无剩余字节） |
| 服务端完整命令树 oracle | `GMCS_ORACLE=1 go test ./internal/server -run TestServerCommandTreeOracle -count=1` | 通过（所有 parser ID 与属性负载被官方客户端接受） |

### 逐函数级别与测试

| 编码函数 | 阶段 | 包 ID | 级别 | 测试依据 |
| --- | --- | ---: | --- | --- |
| `EncodeAddEntity` | play | 0x01 | oracle | `TestEncodeAddEntity`、`TestClientboundOracleExplosionPackets` |
| `EncodeAddEntityWithData` | play | 0x01 | oracle | `TestEncodeAddEntityWithData` |
| `EncodeAnimate` | play | 0x02 | oracle | `TestClientboundLayoutAnimate` |
| `EncodeAwardStatistics` | play | 0x03 | oracle | `TestF35StatsEncodeAwardStatistics` |
| `EncodeBlockAction` | play | 0x07 | oracle | `TestClientboundLayoutBlockAction` |
| `EncodeBlockChangedAck` | play | 0x04 | oracle | `TestClientboundLayoutBlockChangedAck` |
| `EncodeBlockDestruction` | play | 0x05 | oracle | `TestClientboundLayoutBlockDestruction` |
| `EncodeBlockUpdate` | play | 0x08 | oracle | `TestEncodeBlockUpdate`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarAdd` | play | 0x09 | oracle | `TestEncodeBossBarAdd` |
| `EncodeBossBarAddString` | play | 0x09 | oracle | `TestEncodeBossBarAdd` |
| `EncodeBossBarAddTranslatable` | play | 0x09 | oracle | `TestEncodeBossBarTitleNBT`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarHealth` | play | 0x09 | oracle | `TestEncodeBossBarUpdates`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarProperties` | play | 0x09 | oracle | `TestEncodeBossBarUpdates`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarRemove` | play | 0x09 | oracle | `TestEncodeBossBarUpdates`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarStyle` | play | 0x09 | oracle | `TestEncodeBossBarUpdates`、`TestClientboundOracleExplosionPackets` |
| `EncodeBossBarTitle` | play | 0x09 | oracle | `TestEncodeBossBarUpdates` |
| `EncodeBrand` | configuration | 0x01 | oracle | `TestEncodeBrand`、`TestClientboundOracleExplosionPackets` |
| `EncodeChangeDifficulty` | play | 0x0A | oracle | `TestEncodeChangeDifficulty`、`TestClientboundOracleExplosionPackets` |
| `EncodeChunkBatchFinished` | play | 0x0B | oracle | `TestClientboundLayoutChunkBatchFinished` |
| `EncodeChunkBatchStart` | play | 0x0C | oracle | `TestClientboundLayoutChunkBatchStart` |
| `EncodeClearTitles` | play | 0x0E | oracle | `TestEncodeTitlePackets`、`TestClientboundLayoutClearTitles` |
| `EncodeCollect` | play | 0x7A | oracle | `TestEncodeCollect` |
| `EncodeConfigurationCookieRequest` | configuration | 0x00 | oracle | `TestClientboundLayoutConfigurationCookieRequest` |
| `EncodeConfigurationServerLinks` | configuration | 0x10 | oracle | `TestClientboundLayoutConfigurationServerLinks` |
| `EncodeContainerClose` | play | 0x11 | oracle | `TestClientboundLayoutContainerClose` |
| `EncodeContainerSetContent` | play | 0x12 | oracle | `TestClientboundLayoutContainerSetContent` |
| `EncodeCookieRequest` | play | 0x15 | oracle | `TestClientboundLayoutCookieRequest` |
| `EncodeDamageEvent` | play | 0x19 | oracle | `TestEncodeDamageEvent` |
| `EncodeDeclareCommands` | play | 0x10 | oracle | `TestEncodeDeclareCommands` |
| `EncodeEncryptionRequest` | login | 0x01 | oracle | `TestEncodeEncryptionRequest` |
| `EncodeEntityDestroy` | play | 0x4B | oracle | `TestEncodeEntityDestroy` |
| `EncodeEntityEvent` | play | 0x22 | oracle | `TestEncodeEntityEventAndHurtAnimation`、`TestClientboundOracleExplosionPackets` |
| `EncodeEntityHeadRotation` | play | 0x51 | oracle | `TestClientboundLayoutEntityHeadRotation` |
| `EncodeEntityMetadataArmadilloState` | play | 0x61 | oracle | `TestEncodeEntityMetadataArmadilloState` |
| `EncodeEntityMetadataBlockState` | play | 0x61 | oracle | `TestEncodeEntityMetadataBlockState`、`TestClientboundOracleExplosionPackets` |
| `EncodeEntityMetadataBool` | play | 0x61 | oracle | `TestClientboundLayoutEntityMetadataBool` |
| `EncodeEntityMetadataByte` | play | 0x61 | oracle | `TestClientboundLayoutEntityMetadataByte` |
| `EncodeEntityMetadataComponent` | play | 0x61 | oracle | `TestDisplayEntityMetadataIndices` |
| `EncodeEntityMetadataDirection` | play | 0x61 | oracle | `TestEncodeEntityMetadataDirectionAndPaintingVariant` |
| `EncodeEntityMetadataFloat` | play | 0x61 | oracle | `TestClientboundLayoutEntityMetadataFloat` |
| `EncodeEntityMetadataFrogVariant` | play | 0x61 | oracle | `TestEncodeEntityMetadataFrogVariant` |
| `EncodeEntityMetadataHumanoidArm` | play | 0x61 | oracle | `TestEncodeEntityMetadataHumanoidArm` |
| `EncodeEntityMetadataItem` | play | 0x61 | oracle | `TestEncodeEntityMetadataItem` |
| `EncodeEntityMetadataItemAt` | play | 0x61 | oracle | `TestDisplayEntityMetadataIndices` |
| `EncodeEntityMetadataOptionalBlockPos` | play | 0x61 | oracle | `TestEncodeEntityMetadataOptionalBlockPos` |
| `EncodeEntityMetadataOptionalBlockState` | play | 0x61 | oracle | `TestEncodeEntityMetadataOptionalBlockState` |
| `EncodeEntityMetadataOptionalInt` | play | 0x61 | oracle | `TestEncodeEntityMetadataOptionalInt` |
| `EncodeEntityMetadataOptionalText` | play | 0x61 | oracle | `TestEncodeEntityMetadataOptionalText` |
| `EncodeEntityMetadataPaintingVariant` | play | 0x61 | oracle | `TestEncodeEntityMetadataDirectionAndPaintingVariant` |
| `EncodeEntityMetadataPose` | play | 0x61 | oracle | `TestEncodeEntityMetadataPose` |
| `EncodeEntityMetadataRegistryHolder` | play | 0x61 | oracle | `TestEncodeEntityMetadataRegistryHolder` |
| `EncodeEntityMetadataProfile` | play | 0x61 | oracle | `TestEncodeEntityMetadataProfile` |
| `EncodeEntityMetadataSkinParts` | play | 0x61 | oracle | `TestEncodeEntityMetadataSkinParts` |
| `EncodeEntityMetadataVarInt` | play | 0x61 | oracle | `TestClientboundLayoutEntityMetadataVarInt`、`TestClientboundOracleExplosionPackets` |
| `EncodeEntityMetadataWeatheringCopperState` | play | 0x61 | oracle | `TestEncodeEntityMetadataWeatheringCopperState` |
| `EncodeEntityMetadataVillagerData` | play | 0x61 | oracle | `TestEncodeEntityMetadataVillagerData` |
| `EncodeEntityPositionSync` | play | 0x23 | oracle | `TestEncodeEntityPositionSync` |
| `EncodeEntitySoundEffect` | play | 0x72 | oracle | `TestEncodeSoundPackets` |
| `EncodeEntityVelocity` | play | 0x63 | oracle | `TestClientboundLayoutEntityVelocity`、`TestClientboundOracleExplosionPackets` |
| `EncodeExplosion` | play | 0x24 | oracle | `TestEncodeExplosionLayout`、`TestClientboundOracleExplosionPackets` |
| `EncodeFeatureFlags` | configuration | 0x0C | oracle | `TestEncodeFeatureFlags` |
| `EncodeFinishConfiguration` | configuration | 0x03 | oracle | `TestClientboundOracleRejectsTrailingBytes`、`TestClientboundOracleExplosionPackets` |
| `EncodeForgetLevelChunk` | play | 0x25 | oracle | `TestClientboundLayoutForgetLevelChunk` |
| `EncodeGameEvent` | play | 0x26 | oracle | `TestClientboundLayoutGameEvent` |
| `EncodeHurtAnimation` | play | 0x29 | oracle | `TestEncodeEntityEventAndHurtAnimation` |
| `EncodeInitializeWorldBorder` | play | 0x2A | oracle | `TestEncodeInitializeWorldBorder` |
| `EncodeKeepAlivePlay` | play | 0x2B | oracle | `TestClientboundLayoutKeepAlivePlay` |
| `EncodeKnownPacks` | configuration | 0x0E | oracle | `TestEncodeKnownPacks` |
| `EncodeLevelParticles` | play | 0x2E | oracle | `TestEncodeLevelParticles`、`TestClientboundOracleExplosionPackets` |
| `EncodeLoginDisconnect` | login | 0x00 | oracle | `TestClientboundLayoutLoginDisconnect` |
| `EncodeLoginPlay` | play | 0x30 | oracle | `TestEncodeLoginPlay`、`TestClientboundLayoutLoginPlay` |
| `EncodeLoginSuccess` | login | 0x02 | oracle | `TestEncodeLoginSuccess` |
| `EncodeLoginSuccessWithProperties` | login | 0x02 | oracle | `TestClientboundLayoutLoginSuccessWithProperties` |
| `EncodeMapItemData` | play | 0x31 | oracle | `TestClientboundLayoutMapItemData`、`TestClientboundOracleExplosionPackets` |
| `EncodeMerchantOffers` | play | 0x32 | oracle | `TestClientboundLayoutMerchantOffers` |
| `EncodeMoveVehicle` | play | 0x37 | oracle | `TestClientboundLayoutMoveVehicle` |
| `EncodeMovingPistonBlockEntity` | play | 0x06 | oracle | `TestEncodeMovingPistonBlockEntity` |
| `EncodeMountScreenOpen` | play | 0x28 | oracle | `TestEncodeMountScreenOpen` |
| `EncodeOpenBook` | play | 0x38 | oracle | `TestF39S2COpenBook` |
| `EncodeOpenScreen` | play | 0x39 | oracle | `TestClientboundLayoutOpenScreen` |
| `EncodeOpenSignEditor` | play | 0x3A | oracle | `TestF31SignEncodeOpenSignEditor` |
| `EncodePing` | play | 0x3B | oracle | `TestF39S2CPing` |
| `EncodePlaceGhostRecipe` | play | 0x3D | oracle | `TestClientboundLayoutPlaceGhostRecipe` |
| `EncodePlayDisconnect` | play | 0x20 | oracle | `TestClientboundLayoutPlayDisconnect` |
| `EncodePlayDisconnectTranslatable` | play | 0x20 | oracle | `TestClientboundLayoutPlayDisconnectTranslatable` |
| `EncodePlayerAbilities` | play | 0x3E | oracle | `TestEncodePlayerAbilities` |
| `EncodePlayerChatMessage` | play | 0x3F | oracle | `TestEncodePlayerChatMessageSignature`、`TestEncodePlayerChatMessageUnsigned` |
| `EncodePlayerCombatKill` | play | 0x42 | oracle | `TestEncodePlayerCombatKillLayout`、`TestEncodePlayerCombatKillEmptyMessage`、`TestClientboundOracleExplosionPackets` |
| `EncodePlayerInfoAddPlayer` | play | 0x44 | oracle | `TestEncodePlayerInfoAddPlayer` |
| `EncodePlayerInfoChatSession` | play | 0x44 | oracle | `TestEncodePlayerInfoChatSession` |
| `EncodePlayerInfoRemove` | play | 0x43 | oracle | `TestEncodePlayerInfoRemove` |
| `EncodePongResponse` | play | 0x3C | oracle | `TestF33ProtoEncodePongResponse` |
| `EncodeRecipeBookAdd` | play | 0x48 | oracle | `TestEncodeRecipeBookAddShapedGrid`、`TestEncodeRecipeBookAddCraftingRequirements` |
| `EncodeRecipeBookRemove` | play | 0x49 | oracle | `TestClientboundLayoutRecipeBookRemove` |
| `EncodeRecipeBookSettings` | play | 0x4A | oracle | `TestClientboundLayoutRecipeBookSettings` |
| `EncodeRegistryData` | configuration | 0x07 | oracle | `TestEncodeRegistryData`、`TestEncodeRegistryDataWithNBT` |
| `EncodeRemoveEntities` | play | 0x4B | oracle | `TestEncodeRemoveEntities`、`TestClientboundOracleExplosionPackets` |
| `EncodeRemoveMobEffect` | play | 0x4C | oracle | `TestEncodeMobEffectPackets`、`TestClientboundOracleExplosionPackets` |
| `EncodeResetScore` | play | 0x4D | oracle | `TestClientboundLayoutResetScore` |
| `EncodeRespawn` | play | 0x50 | oracle | `TestEncodeRespawn` |
| `EncodeServerLinks` | play | 0x87 | oracle | `TestClientboundLayoutServerLinks` |
| `EncodeSetActionBarText` | play | 0x55 | oracle | `TestEncodeTitlePackets`、`TestClientboundLayoutSetActionBarText` |
| `EncodeSetBorderCenter` | play | 0x56 | oracle | `TestF39S2CSetBorderCenter` |
| `EncodeSetBorderLerpSize` | play | 0x57 | oracle | `TestF39S2CSetBorderLerpSize` |
| `EncodeSetBorderSize` | play | 0x58 | oracle | `TestF39S2CSetBorderSize` |
| `EncodeSetBorderWarningDelay` | play | 0x59 | oracle | `TestF39S2CSetBorderWarningDelay` |
| `EncodeSetBorderWarningDistance` | play | 0x5A | oracle | `TestF39S2CSetBorderWarningDistance` |
| `EncodeSetCamera` | play | 0x5B | oracle | `TestF39S2CSetCamera` |
| `EncodeSetCenterChunk` | play | 0x5C | oracle | `TestClientboundLayoutSetCenterChunk` |
| `EncodeSetChunkCacheRadius` | play | 0x5D | oracle | `TestF39S2CSetChunkCacheRadius` |
| `EncodeSetCompression` | login | 0x03 | oracle | `TestClientboundLayoutSetCompression` |
| `EncodeSetContainerProperty` | play | 0x13 | oracle | `TestClientboundLayoutSetContainerProperty` |
| `EncodeSetContainerSlot` | play | 0x14 | oracle | `TestClientboundLayoutSetContainerSlot` |
| `EncodeSetCooldown` | play | 0x16 | oracle | `TestClientboundLayoutSetCooldown`、`TestEncodeSetCooldown` |
| `EncodeSetCursorItem` | play | 0x5E | oracle | `TestClientboundLayoutSetCursorItem` |
| `EncodeSetDefaultSpawnPosition` | play | 0x5F | oracle | `TestClientboundLayoutSetDefaultSpawnPosition` |
| `EncodeSetDisplayObjective` | play | 0x60 | oracle | `TestClientboundLayoutSetDisplayObjective` |
| `EncodeSetEntityLink` | play | 0x62 | oracle | `TestClientboundLayoutSetEntityLink`、`TestEncodeSetEntityLink` |
| `EncodeSetEquipment` | play | 0x64 | oracle | `TestClientboundLayoutSetEquipment` |
| `EncodeSetExperience` | play | 0x65 | oracle | `TestClientboundLayoutSetExperience` |
| `EncodeSetHeldSlot` | play | 0x67 | oracle | `TestEncodeSetHeldSlot` |
| `EncodeSetObjective` | play | 0x68 | oracle | `TestClientboundLayoutSetObjective` |
| `EncodeSetObjectiveWithRenderType` | play | 0x68 | oracle | `TestClientboundLayoutSetObjectiveWithRenderType`、`TestSetObjectiveRenderType` |
| `EncodeSetObjectiveWithRenderTypeComponent` | play | 0x68 | oracle | `TestClientboundLayoutSetObjectiveWithRenderType` |
| `EncodeSetPassengers` | play | 0x69 | oracle | `TestClientboundLayoutSetPassengers` |
| `EncodeSetPlayerInventory` | play | 0x6A | oracle | `TestEncodeSetPlayerInventory` |
| `EncodeSetPlayerTeam` | play | 0x6B | oracle | `TestSetPlayerTeamPacketLayout` |
| `EncodeSetScore` | play | 0x6C | oracle | `TestClientboundLayoutSetScore` |
| `EncodeSetSimulationDistance` | play | 0x6D | oracle | `TestF39S2CSetSimulationDistance` |
| `EncodeSetSubtitleText` | play | 0x6E | oracle | `TestEncodeTitlePackets`、`TestClientboundLayoutSetSubtitleText` |
| `EncodeSetTitleText` | play | 0x70 | oracle | `TestEncodeTitlePackets`、`TestClientboundLayoutSetTitleText` |
| `EncodeSetTitlesAnimation` | play | 0x71 | oracle | `TestEncodeTitlePackets`、`TestClientboundLayoutSetTitlesAnimation` |
| `EncodeSoundEffect` | play | 0x73 | oracle | `TestClientboundLayoutSoundEffect`、`TestClientboundOracleExplosionPackets` |
| `EncodeStopSound` | play | 0x75 | oracle | `TestClientboundLayoutStopSound`、`TestEncodeStopSound` |
| `EncodeSynchronizePlayerPosition` | play | 0x46 | oracle | `TestEncodeSynchronizePlayerPosition` |
| `EncodeSystemChat` | play | 0x77 | oracle | `TestEncodeSystemChat`、`TestClientboundLayoutSystemChat` |
| `EncodeSystemChatComponent` | play | 0x77 | oracle | `TestClientboundLayoutSystemChatComponent` |
| `EncodeTabCompleteResponse` | play | 0x0F | oracle | `TestEncodeTabCompleteResponse` |
| `EncodeTransfer` | play | 0x7F | oracle | `TestClientboundLayoutTransfer` |
| `EncodeUpdateAttributes` | play | 0x81 | oracle | `TestClientboundLayoutUpdateAttributes` |
| `EncodeUpdateHealth` | play | 0x66 | oracle | `TestEncodeUpdateHealth`、`TestClientboundOracleExplosionPackets` |
| `EncodeUpdateMobEffect` | play | 0x82 | oracle | `TestEncodeMobEffectPackets`、`TestClientboundOracleExplosionPackets` |
| `EncodeUpdateRecipes` | play | 0x83 | oracle | `TestEncodeUpdateRecipesIDSetPlainIDs` |
| `EncodeUpdateTags` | configuration | 0x0D | oracle | `TestEncodeUpdateTags`、`TestEncodeUpdateTagsEmpty` |
| `EncodeUpdateTime` | play | 0x6F | oracle | `TestClientboundLayoutUpdateTime` |
| `EncodeWorldEvent` | play | 0x2D | oracle | `TestEncodeWorldEvent` |

## Oracle 覆盖情况

`internal/protocol/oracle_test.go` 当前有两个入口：

- `TestClientboundOracleExplosionPackets`（23 个定向用例）与
  `TestClientboundOracleRejectsTrailingBytes`；
- `TestClientboundOracleAuditSamples`（packet_audit_test.go 中所有 Play/
  Configuration 编码函数示例，动态注册表依赖项见测试内跳过列表）。

2026-12-21 使用真实 1.21.11 客户端 jar 与官方依赖库实际运行：**134 个编码
函数被官方客户端解码器接受且无剩余字节**。本轮同时用 oracle 发现并修复了
以下真实布局问题：

- `EncodeClearTitles` 缺少 `resetTimes` 布尔字段（`/title clear`=false、
  `/title reset`=true）；
- `EncodeSetEntityLink` 的 sourceId/destId 是定长 int32，而不是 VarInt；
- `EncodePlaceGhostRecipe` 负载是 `RecipeDisplay` 流编码，而不是显示编号；
- `EncodeMerchantOffers` 的 ItemCost 物品是 Holder（注册表 ID + 1），
  组件期望列表只有一个 VarInt（原实现多写了一个 removed 计数）。

`ClientOracle` 此前只初始化 `BuiltInRegistries`，未加载数据包动态注册表，
导致 7 个包被跳过；现在通过 `ban.c()` 打开客户端 jar 内嵌 vanilla 数据包，
按 `WorldLoader` 相同顺序绑定内建注册表标签并加载 worldgen/dimension 动态
注册表后再合并进 `RegistryAccess`，所有 146 个编码函数均已实际解码。

oracle 还暴露并修正了注册表 Holder 语义差异：`EntityDataSerializers` 的
变体字段与 `VillagerData.STREAM_CODEC` 使用 `ByteBufCodecs.holderRegistry`
（线上值是从 0 开始的注册表 ID 本身），此前误写成 `ID + 1`；`SoundEvent`
与 `PaintingVariant` 使用带内联值的 `holder` codec，仍保留 `ID + 1`。
相关回归：`TestEncodeEntityMetadataFrogVariant`、
`TestEncodeEntityMetadataVillagerData`、`TestEncodeEntityMetadataRegistryHolder`、
`TestFrogVariantMetadataOnSpawnAndJoin`、`TestVillagerMetadataOnSpawnAndJoin`。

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
| `EncodeSelectAdvancementsTab` | play | 0x53 | layout | `TestEncodeSelectAdvancementsTab` |
| `EncodeStartConfiguration` | play | 0x74 | layout | `TestEncodeStartConfiguration` |
| `EncodeTagQueryResponse` | play | 0x79 | layout | `TestEncodeTagQueryResponse` |

# 性能基准

本文件记录 gmcs 的**运行环境与复现条件、最新性能数据与关键算法说明**。
历史优化记录、早期当前快照与补充验收观测拆分为
[PERFORMANCE_HISTORY.md](PERFORMANCE_HISTORY.md)。本文件与历史文件是性能
数字的维护处；[README.md](README.md) 只保留结论摘要。

## 如何阅读本文

| 部分 | 内容 | 引用方式 |
| --- | --- | --- |
| [1. 环境与复现条件](#1-环境与复现条件) | 机器、Go 版本、复现命令与口径 | 复现前先读 |
| [2. 最新性能数据](#2-最新性能数据) | 2027-01-01 全量 benchmark 与端到端矩阵，以及官方旧数据对照 | 引用当前性能数字只引这里 |
| [3. 算法说明](#3-算法说明) | 内存档位、Tick、世界生成、存储、网络与基准覆盖 | 理解“为什么快/边界在哪” |
| [4. 尚未覆盖与已知限制](#4-尚未覆盖与已知限制) | 结论的边界 | 判断是否可外推 |

约定：

- 第 2 节是最新数据；历史文件中的数字反映当时版本，**不能**与第 2 节混用。
- 单次观测、短测与手工测量会明确标注，不当作稳定基准。
- “未取得”表示没有同口径数据，不是 0。
- internal 包 benchmark 未启用 PGO；PGO 只影响主程序构建（见
  [PERFORMANCE_HISTORY.md §3.3](PERFORMANCE_HISTORY.md#33-构建优化pgo-与产物体积502ce61数据复测于最新代码)）。
- 历史优化记录按时间顺序编号，编号用于外部引用（如 `PERFORMANCE_HISTORY §3.75`）。

## 1. 环境与复现条件

### 1.1 最新测试环境（2027-01-01）

- Linux amd64，12th Gen Intel(R) Core(TM) i7-12700F（20 逻辑核心），31 GiB RAM，
  交换区 31 GiB；Go 1.27.5（`linux/amd64`），OpenJDK 21.0.13.1（仅作为系统信息记录，
  本轮未运行官方服务端）。
- `internal/*` 基准未启用 PGO（`cmd/gmcs/default.pgo` 只影响主程序构建）。
- 官方 1.21.11 对照数据沿用 2026-12-12（多人 loopback）与 2026-12-15
  （区块生成吞吐）的旧记录，见 §2.3/§2.4；本轮未重新启动官方服务端。
- 所有端到端数据均来自 `cmd/gmcsload` loopback 客户端，不是真实客户端渲染、
  真实公网或数小时 soak。

### 1.2 全量 micro-benchmark 复现

```bash
# 全部包、全部 benchmark（本轮命令）
go test -count=1 -run '^$' -bench=. -benchmem -timeout 30m ./...
# 等价的项目脚本：脚本会额外执行格式/链接/构建/vet/单测/race
scripts/test.sh --bench
# 固定入口基线（世界生成、存储、Tick、实体跟踪）
bash scripts/bench-baseline.sh 5
```

单个基准模板：`go test -count=5 -run '^$' -bench='^BenchmarkName$' -benchmem ./内部包`。
本轮 §2.1 表为 `-count=1` 的全量采集，用于确认所有基准可运行并给出当前量级；
严格优化前后对比请使用同一命令 `-count=3` 以上中位数。

### 1.3 三档内存 × 环境 × 玩家矩阵复现

```bash
# 45 个场景（主矩阵 27 + 100/300 补充 18）：
# env={1c1g,4c4g,full} × mode={low,mid,high} × players={10,50,100,300,500}
scripts/perf-matrix.sh --out logs/perf-matrix --players "10 50 100 300 500"
# 先构建 dist/gmcs 与 dist/gmcsload；脚本会为每个场景创建全新世界
# 仅主矩阵为：scripts/perf-matrix.sh --out logs/perf-matrix
# 仅补充 100/300 为：scripts/perf-matrix.sh --players "100 300"
```

脚本口径（见 `scripts/perf-matrix.sh`）：

- 环境模拟：`1c1g` = `GOMAXPROCS=1` + `memory_limit_mib=1024`；
  `4c4g` = `GOMAXPROCS=4` + `memory_limit_mib=4096`；`full` =
  `GOMAXPROCS=20` + `memory_limit_mib=0`（由 `memory_mode` 选择默认软上限）。
  **这是进程内模拟，不是真实 1 GiB/4 GiB 虚拟机或 cgroup 内存硬限制**；
  Go 软上限不阻止 RSS 短时超过上限。
- 服务器配置：`view_distance=10`、`max_players=600`、`max_connections=1024`、
  `max_mobs=0`、`spawn_monsters=false`、`online_mode=false`、创造模式、
  和平难度、`world_seed=4321`、`autosave_seconds=600`、全新世界目录。
- 客户端：`gmcsload -players N -duration 60s`（500 人为 `90s`）`-ramp 20ms`
  （10 人为 `100ms`，500 人为 `10ms`）`-move-interval 50ms -random-move
  -move-radius 256 -speed 5.6`，所有客户端集中在出生点附近、随机漫游。
- 采样：每秒读取 `/proc/<pid>/status` 的 `VmRSS`、`/proc/<pid>/stat` 的
  CPU tick 差值、`GET /debug/metrics` 的 Tick 分位数/过载次数/区块指标；
  峰值 RSS 为 1 秒采样峰值（非 `VmHWM` 内核峰值），CPU 为 1 秒区间平均的峰值，
  平均 CPU 为负载期间 1 秒样本均值；表中 Tick P50/P95/P99 为负载期间采样到
  的滚动 1024 帧分位数峰值（保守取最大），最大 Tick 为全程最大单帧。
- 本轮 100 / 300 玩家与 10 / 50 / 500 使用同一脚本单次全量采集（`--players "10 50 100 300 500"`），结果合并列于 §2.2 三张表。
- 由于 loopback 客户端共享 `127.0.0.1`，矩阵脚本为每个场景生成的临时配置
  显式关闭 `connection_rate_limit`（生产默认仍开启），否则单 IP 登录限流
  会限制 50 人以上场景的实际进入人数。
- 配置字段语义见 [CONFIG_AND_TOOLS.md §1.1.1](CONFIG_AND_TOOLS.md#111-内存模式memory_mode--memory_limit_mib)；
  三档只影响 worker、缓存、队列与 Go 软上限，不改变方块/协议/游戏规则。

## 2. 最新性能数据

### 2.1 全量 micro-benchmark（2027-01-01，`-count=1`）

命令：`go test -count=1 -run '^$' -bench=. -benchmem -timeout 30m ./...`。
本轮全量运行通过，共 919 条结果（802 个顶层 benchmark 函数，覆盖 14 个包，含子测试），
**单次样本，不是稳定基线**（相对上轮快照新增 528 个顶层 benchmark 函数，按包列出：
`cmd/gmcsload`（12 个）：`BenchmarkOptR1007_EncodeUnsignedChat`、`BenchmarkOptR1007_MovementStep`、`BenchmarkOptR1007_PacketStats`、`BenchmarkOptR1007_ParseRemoveEntities`、`BenchmarkOptR1007_SendPosition`、`BenchmarkOptR1007_Tick`、`BenchmarkOptR1301_FlatGenerateChunk`、`BenchmarkOptR1301_ParseAdvancementTabClosed`、`BenchmarkOptR1301_ParseAdvancementTabOpened`、`BenchmarkOptR1301_ParsePickItemFromBlock`、`BenchmarkOptR1301_ParseSetDifficulty`、`BenchmarkOptR1301_RefreshLook`；
`internal/config`（6 个）：`BenchmarkOptR1103_ConfigValidate`、`BenchmarkOptR1103_ConfigValidateInvalid`、`BenchmarkOptR1103_Load`、`BenchmarkOptR1103_StringListUnmarshal`、`BenchmarkOptR901_ConfigValidate`、`BenchmarkOptR901_StringListUnmarshal`；
`internal/item`（5 个）：`BenchmarkOptR702_AppendProfilePayload`、`BenchmarkOptR702_ParseProfilePayload`、`BenchmarkOptR702_PotDecorations`、`BenchmarkOptR702_SetPotDecorations`、`BenchmarkOptR702_WithPlayerProfile`；
`internal/logging`（3 个）：`BenchmarkOptR802_TeeHandlerBothEnabled`、`BenchmarkOptR802_TeeHandlerFilteredOut`、`BenchmarkOptR802_TeeHandlerSingleEnabled`；
`internal/protocol`（49 个）：`BenchmarkOptR1001_ParseAdvancementTab_Invalid`、`BenchmarkOptR1001_ParseAdvancementTab_Valid`、`BenchmarkOptR1001_ParseConfigurationAcknowledged`、`BenchmarkOptR1001_ParseHandshake`、`BenchmarkOptR1001_ParsePickItemFromBlock`、`BenchmarkOptR1001_ParsePlayPong`、`BenchmarkOptR1001_ParseQueryBlockNBT`、`BenchmarkOptR1001_ParseSetDifficulty`、`BenchmarkOptR1001_ParseSetSlotState`、`BenchmarkOptR701_AppendInt64`、`BenchmarkOptR701_DecodeTrackedWaypoint`、`BenchmarkOptR701_EncodeBossBarAddString`、`BenchmarkOptR701_EncodeBossBarAddTranslatable`、`BenchmarkOptR701_EncodeBossBarHealth`、`BenchmarkOptR701_EncodeEntityVelocity`、`BenchmarkOptR701_EncodeExplosion`、`BenchmarkOptR701_EncodeLevelParticles`、`BenchmarkOptR701_EncodeLoginPluginRequest`、`BenchmarkOptR701_EncodeMovingPistonBlockEntity`、`BenchmarkOptR701_EncodeOpenSignEditor`、`BenchmarkOptR701_EncodePlayerCombatKill`、`BenchmarkOptR701_EncodeRemoveMobEffect`、`BenchmarkOptR701_EncodeSetEquipment`、`BenchmarkOptR701_EncodeSetPlayerTeam`、`BenchmarkOptR701_EncodeStopSound`、`BenchmarkOptR701_EncodeTrackedWaypoint`、`BenchmarkOptR701_EncodeUpdateMobEffect`、`BenchmarkOptR701_MarshalVelocityPlayerInfo`、`BenchmarkOptR701_ParseSignUpdate`、`BenchmarkOptR701_ParseVelocityPlayerInfo`、`BenchmarkOptR801_DecodeCustomClickAction`、`BenchmarkOptR801_EncodeAwardStatistics`、`BenchmarkOptR801_EncodeBrand`、`BenchmarkOptR801_EncodeCodeOfConduct`、`BenchmarkOptR801_EncodeCookieRequest`、`BenchmarkOptR801_EncodeFeatureFlags`、`BenchmarkOptR801_EncodeKnownPacks`、`BenchmarkOptR801_EncodeLoginSuccessWithProperties`、`BenchmarkOptR801_EncodeMapItemData`、`BenchmarkOptR801_EncodeMerchantOffers`、`BenchmarkOptR801_EncodePlayShowDialog`、`BenchmarkOptR801_EncodeRegistryData`、`BenchmarkOptR801_EncodeServerLinks`、`BenchmarkOptR801_EncodeSetCompression`、`BenchmarkOptR801_EncodeSetTitleText`、`BenchmarkOptR801_EncodeSetTitlesAnimation`、`BenchmarkOptR801_EncodeTagQueryResponse`、`BenchmarkOptR801_EncodeUpdateTags`、`BenchmarkOptR801_OfflineUUID`；
`internal/registry`（10 个）：`BenchmarkOptR1001_BlockHardness`、`BenchmarkOptR702_BlockHardness`、`BenchmarkOptR702_BlockNameInTag`、`BenchmarkOptR702_BlockTagContains`、`BenchmarkOptR702_DefaultSpearWeaponProfile`、`BenchmarkOptR702_ItemAttackDamage`、`BenchmarkOptR702_ItemAttackSpeed`、`BenchmarkOptR702_ItemCombatStat`、`BenchmarkOptR702_PotionColor`、`BenchmarkOptR702_PotionEffectList`；
`internal/server`（360 个）：`BenchmarkOptR1002_CreeperAvoidFarCats`、`BenchmarkOptR1002_MobQueryResetEmpty`、`BenchmarkOptR1002_NautilusSaddleHomeInside`、`BenchmarkOptR1002_SkeletonStrafeInRange`、`BenchmarkOptR1002_SkeletonStrafeOutOfRange`、`BenchmarkOptR1002_TargetSightSameVoxel`、`BenchmarkOptR1002_WrapDegreesInRange`、`BenchmarkOptR1003_DolphinGraceIdleNoTargets`、`BenchmarkOptR1003_FoxPounceFarPrey`、`BenchmarkOptR1003_IronGolemRepair`、`BenchmarkOptR1003_PiglinBarterEntryForRoll`、`BenchmarkOptR1003_ShulkerUnsupportedAir`、`BenchmarkOptR1003_StoredVillagerGossips`、`BenchmarkOptR1003_StoredVillagerGossipsBelowThreshold`、`BenchmarkOptR1003_StriderInWarmBlockAir`、`BenchmarkOptR1003_WitherBreakTargetsAir`、`BenchmarkOptR1004_BambooAge`、`BenchmarkOptR1004_CandleBlockNameOf`、`BenchmarkOptR1004_ConcreteStateLookup`、`BenchmarkOptR1004_CopperBulbCheck`、`BenchmarkOptR1004_EndCrystalBaseCheck`、`BenchmarkOptR1004_SeaPickleInfo`、`BenchmarkOptR1004_SpongeAbsorbDry`、`BenchmarkOptR1005_EqualFoldASCII`、`BenchmarkOptR1005_LowerASCII`、`BenchmarkOptR1005_SpawnpointCoords`、`BenchmarkOptR1005_StopSound`、`BenchmarkOptR1005_TeamMsg`、`BenchmarkOptR1005_TickQuery`、`BenchmarkOptR1005_TickStep`、`BenchmarkOptR1005_Transfer`、`BenchmarkOptR1005_Version`、`BenchmarkOptR1006_CookieLookupEmpty`、`BenchmarkOptR1006_CookieLookupEmptyPayload`、`BenchmarkOptR1006_CookieLookupHit`、`BenchmarkOptR1006_DifficultyPacket`、`BenchmarkOptR1006_ServerLinksPacket`、`BenchmarkOptR1006_SetDifficulty`、`BenchmarkOptR1006_WriteAtomicFile`、`BenchmarkOptR1101_BanLookup`、`BenchmarkOptR1101_DataSetStackExtraNBT`、`BenchmarkOptR1101_DataSignField`、`BenchmarkOptR1101_IsWebSocketUpgrade`、`BenchmarkOptR1101_MSMPAuthorize`、`BenchmarkOptR1101_MSMPDispatchBatch`、`BenchmarkOptR1101_MSMPDispatchStatus`、`BenchmarkOptR1101_NormalizeIP`、`BenchmarkOptR1101_WebAdminJSON`、`BenchmarkOptR1102_BossBarParseBool`、`BenchmarkOptR1102_ConsoleSeed`、`BenchmarkOptR1102_EncodeDialogInlineNBT`、`BenchmarkOptR1102_ExpandDialogTemplate`、`BenchmarkOptR1102_IsDamageClause`、`BenchmarkOptR1102_IsZipDatapackFile`、`BenchmarkOptR1102_ItemReplaceEntitySlot`、`BenchmarkOptR1102_ScoreboardDisplayFromJSON`、`BenchmarkOptR1102_SortStoredStats`、`BenchmarkOptR1102_StopwatchQuery`、`BenchmarkOptR1102_VanillaCriterionCompleted`、`BenchmarkOptR1201_HashServerLinks`、`BenchmarkOptR1201_MobBodyEquipmentAllowed_NonBodyMob`、`BenchmarkOptR1201_MobBodyEquipmentAllowed_Wolf`、`BenchmarkOptR1201_NormalizeCodeOfConductLocale`、`BenchmarkOptR1201_ParseResourcePackResponse`、`BenchmarkOptR1201_ParseUndashedUUID`、`BenchmarkOptR1201_ScoreboardDisplayComponent`、`BenchmarkOptR1201_ScoreboardSlotID`、`BenchmarkOptR1201_UUIDString`、`BenchmarkOptR1201_ValidateStrictJSON_Nested`、`BenchmarkOptR1201_ValidateStrictJSON_SmallObject`、`BenchmarkOptR1202_AttributeCommandGet`、`BenchmarkOptR1202_LootCommandUsage`、`BenchmarkOptR1202_ParseCommandPosition`、`BenchmarkOptR1202_ParsePackMeta`、`BenchmarkOptR1202_ParsePlaySoundLevels`、`BenchmarkOptR1202_ParseSpreadCoordinate`、`BenchmarkOptR1202_PlaceCommandUsage`、`BenchmarkOptR1202_RandomDraw`、`BenchmarkOptR1202_SplitCommandTokens`、`BenchmarkOptR1202_SplitCommandTokensWithOffsets`、`BenchmarkOptR1202_SpreadEntitiesGroupsNoTeams`、`BenchmarkOptR1303_AppendWitherBreakTargetsAir`、`BenchmarkOptR1303_ShulkerFightReuseLOS`、`BenchmarkOptR1303_SlimeJumpSincos`、`BenchmarkOptR1303_WitherFightOutOfRange`、`BenchmarkOptR1304_AlertPiglinGroup`、`BenchmarkOptR1304_JohnnyPrey`、`BenchmarkOptR1304_NearestRaiderPrey`、`BenchmarkOptR1304_RiptideSegmentDistSq`、`BenchmarkOptR1304_SkeletonStrafeStep`、`BenchmarkOptR1305_DragonExitPortalStageIDs`、`BenchmarkOptR1305_FoxPounceIndexed`、`BenchmarkOptR1305_PiglinBarterRoll`、`BenchmarkOptR1305_TraderLlamaFollow`、`BenchmarkOptR1305_VillagerDynamicEnchantedBook`、`BenchmarkOptR1305_WitherBreakTargets`、`BenchmarkOptR1306_ChorusPlantState`、`BenchmarkOptR1306_DecayLeavesAround`、`BenchmarkOptR1306_LeafStateFlags`、`BenchmarkOptR1306_MegaOakTreeBlocks`、`BenchmarkOptR1306_SaplingTreeBlocks`、`BenchmarkOptR1307_ApplyBlockEntityNBTFields`、`BenchmarkOptR1307_ConcreteStateForPowder`、`BenchmarkOptR1307_CopperBulbState`、`BenchmarkOptR1307_CopperTableLookup`、`BenchmarkOptR1307_EnderChestSnapshot`、`BenchmarkOptR1307_NoteBlockInstrumentID`、`BenchmarkOptR1307_ShelfStateDecodeAndEncode`、`BenchmarkOptR1308_BlockSoundForState`、`BenchmarkOptR1308_ContainerSoundID`、`BenchmarkOptR1308_EndermanTeleportPacket`、`BenchmarkOptR1308_LookupCandleLitMiss`、`BenchmarkOptR1308_MovingPistonBlockState`、`BenchmarkOptR1308_RespawnAnchorCharges`、`BenchmarkOptR1308_SnowballHitParticle`、`BenchmarkOptR1308_SpecialBookDisplays`、`BenchmarkOptR1308_ThrowDirection`、`BenchmarkOptR1309_FieldsEffect`、`BenchmarkOptR1309_FieldsFillBiome`、`BenchmarkOptR1309_RideMessage`、`BenchmarkOptR1309_TrimCommandBlock`、`BenchmarkOptR1310_EggStackCache`、`BenchmarkOptR1310_MobPickItemNameLookup`、`BenchmarkOptR1310_RareScanCacheClear`、`BenchmarkOptR1310_WithinPickReach`、`BenchmarkOptR705_DragonFindPath`、`BenchmarkOptR705_DragonFindPathInner`、`BenchmarkOptR705_FishSchoolLeaderCleanup`、`BenchmarkOptR705_FishSchoolTryJoin`、`BenchmarkOptR705_MobFlyingNodeClear`、`BenchmarkOptR705_PhantomCircleTick`、`BenchmarkOptR705_RavagerStateTickIdle`、`BenchmarkOptR705_TickMobEffectsActive`、`BenchmarkOptR705_TickMobEffectsIdle`、`BenchmarkOptR706_AllayFollowPath`、`BenchmarkOptR706_AllayTickIdle`、`BenchmarkOptR706_BeeFindFlower`、`BenchmarkOptR706_BeeFindHive`、`BenchmarkOptR706_BeePollinateCrops`、`BenchmarkOptR706_CopperGolemScanContainer`、`BenchmarkOptR706_CopperGolemWeatheringIdle`、`BenchmarkOptR706_EvokerFangLayout`、`BenchmarkOptR706_EvokerFangsIdle`、`BenchmarkOptR706_LeashTickActivePlayer`、`BenchmarkOptR706_LeashTickIdle`、`BenchmarkOptR706_PatrolTargetPlayer`、`BenchmarkOptR706_PatrolTickCooldown`、`BenchmarkOptR706_TNTTickActive`、`BenchmarkOptR706_TNTTickIdle`、`BenchmarkOptR707_DoorHalfAndLower`、`BenchmarkOptR707_DripstoneSupport`、`BenchmarkOptR707_OpenablesRefresh`、`BenchmarkOptR707_OrientPlacement`、`BenchmarkOptR707_ScaffoldingDistance`、`BenchmarkOptR707_StairsShape`、`BenchmarkOptR707_TargetBlock`、`BenchmarkOptR707_TripwireLine`、`BenchmarkOptR707_Vines`、`BenchmarkOptR708_ExecuteCommand_Chain`、`BenchmarkOptR708_ExpandFunctionMacroLine`、`BenchmarkOptR708_FormatScoreboardEntityUUID`、`BenchmarkOptR708_FormatStorageSNBT`、`BenchmarkOptR708_NormalizeFunctionID`、`BenchmarkOptR708_ParseFunctionFile`、`BenchmarkOptR708_ParseStoragePath`、`BenchmarkOptR708_ParseStorageSNBT`、`BenchmarkOptR708_StorageGetPath`、`BenchmarkOptR708_StorageModifyPath_PrependInsert`、`BenchmarkOptR709_ChatLastSeenApplyUpdateNoChecksum`、`BenchmarkOptR709_EncodeStatusJSON`、`BenchmarkOptR709_EncodeStatusResponse`、`BenchmarkOptR709_ExtractSignedCommandArguments`、`BenchmarkOptR709_ForceLoadSnapshotEmpty`、`BenchmarkOptR709_ParseDimensionName`、`BenchmarkOptR709_RemoteIP`、`BenchmarkOptR709_RenderMapLocked`、`BenchmarkOptR709_RingPercentiles`、`BenchmarkOptR709_StatusPlayerID`、`BenchmarkOptR709_TimelineFloatAt`、`BenchmarkOptR709_TimelineStringAt`、`BenchmarkOptR710_FishingLootRoll`、`BenchmarkOptR710_FishingRodHeld`、`BenchmarkOptR710_LootTagMatch`、`BenchmarkOptR710_ScoreboardCriteriaEmpty`、`BenchmarkOptR710_ScoreboardCriteriaNormalize`、`BenchmarkOptR710_ScoreboardCriteriaTick`、`BenchmarkOptR710_StatsAwardAndMovement`、`BenchmarkOptR710_StatsRegistryID`、`BenchmarkOptR710_StructureSpawnChecks`、`BenchmarkOptR710_TeamsLookupAndColor`、`BenchmarkOptR710_VaultState`、`BenchmarkOptR710_VaultTickIdle`、`BenchmarkOptR803_BreezeCanLongJump`、`BenchmarkOptR803_CreeperTarget`、`BenchmarkOptR803_DragonOrbitStep`、`BenchmarkOptR803_EndermanCanSurvive`、`BenchmarkOptR803_EndermanLeaveBlockSkip`、`BenchmarkOptR803_FrogIdleTick`、`BenchmarkOptR803_ResetAIContext`、`BenchmarkOptR803_SkeletonTarget`、`BenchmarkOptR803_SpiderTargetDay`、`BenchmarkOptR803_WardenIdleSniffFinish`、`BenchmarkOptR803_ZombieEggBreakNoEgg`、`BenchmarkOptR804_CandleCakeLitOf`、`BenchmarkOptR804_ComposterStateOps`、`BenchmarkOptR804_CopperOxidationTarget`、`BenchmarkOptR804_CoralPredicates`、`BenchmarkOptR804_MossBoneMeal`、`BenchmarkOptR804_RailDesiredShape`、`BenchmarkOptR804_RailStatePredicates`、`BenchmarkOptR804_RedstoneF42Bell`、`BenchmarkOptR804_SpawnerPredicates`、`BenchmarkOptR804_SpecialSupportAround`、`BenchmarkOptR805_AxolotlBucketEntityData`、`BenchmarkOptR805_BroadcastPlayerRemove`、`BenchmarkOptR805_ChoosePaintingVariant`、`BenchmarkOptR805_EncodeEquipmentPacket`、`BenchmarkOptR805_EquipmentAttributeModifiers`、`BenchmarkOptR805_FoodConsumeProfile`、`BenchmarkOptR805_PaintingSupportState`、`BenchmarkOptR805_PaintingVariantDimensions`、`BenchmarkOptR805_PotionDistanceSqToBox`、`BenchmarkOptR805_PowderSnowCauldronLevel`、`BenchmarkOptR805_TickPotionClouds`、`BenchmarkOptR805_TickSleepNight`、`BenchmarkOptR805_UpdateEatingIdle`、`BenchmarkOptR805_ValidBedSpawn`、`BenchmarkOptR806_AllayJukeboxPlayingNear`、`BenchmarkOptR806_DisplayMetadataPacket`、`BenchmarkOptR806_DriedGhastStateLookup`、`BenchmarkOptR806_EndermanHoldableAndCarry`、`BenchmarkOptR806_IsSpearStack`、`BenchmarkOptR806_MobEquipmentPacketAndCanPickUp`、`BenchmarkOptR806_MobVariantsWoolAndDyeMix`、`BenchmarkOptR806_SilverfishCanHide`、`BenchmarkOptR806_SpearTargetInCone`、`BenchmarkOptR806_TickDriedGhastsIdle`、`BenchmarkOptR806_TickEyeOfEnders`、`BenchmarkOptR806_WanderingTraderFindByHexUUID`、`BenchmarkOptR807_AnvilFilterName`、`BenchmarkOptR807_AnvilMergeEnchantments`、`BenchmarkOptR807_DyeColorOf`、`BenchmarkOptR807_EnchantingResults`、`BenchmarkOptR807_GenerateVillagerOffers`、`BenchmarkOptR807_GenerateWanderingTraderOffers`、`BenchmarkOptR807_GrindstoneMergeItems`、`BenchmarkOptR807_ParseDatapackRecipeJSON`、`BenchmarkOptR807_SignStripFormatting`、`BenchmarkOptR807_SpecialCrafting_ArmorDye`、`BenchmarkOptR807_SpecialCrafting_FireworkStar`、`BenchmarkOptR807_SpecialCrafting_Miss`、`BenchmarkOptR808_CommandArguments`、`BenchmarkOptR808_CommandEditDistance`、`BenchmarkOptR808_HasPrefixFoldASCII`、`BenchmarkOptR808_ParseBlockStateProps`、`BenchmarkOptR808_ParseSelectorFloatRange`、`BenchmarkOptR808_SplitFillArgs`、`BenchmarkOptR808_SplitSummonFields`、`BenchmarkOptR808_UUIDHexRoundTrip`、`BenchmarkOptR809_AdvancementPacket`、`BenchmarkOptR809_AdvancementTriggers`、`BenchmarkOptR809_DataFormatAndLookup`、`BenchmarkOptR809_MacroWithStorage`、`BenchmarkOptR809_NestedSNBT`、`BenchmarkOptR810_BossBarSync`、`BenchmarkOptR810_ChatKeyVerify`、`BenchmarkOptR810_IdleAdvanceNoop`、`BenchmarkOptR810_PrometheusRender`、`BenchmarkOptR810_QueryBasicStat`、`BenchmarkOptR810_QueryHandshakeAndVerify`、`BenchmarkOptR810_RCONReadWrite`、`BenchmarkOptR810_RateLimitAllow`、`BenchmarkOptR810_RateLimitRemoteIPKey`、`BenchmarkOptR810_SnapshotList`、`BenchmarkOptR810_WindowValidate`、`BenchmarkOptR810_WorldBorderTickDamage`、`BenchmarkOptR902_DrainLightResendBatchIntoEmpty`、`BenchmarkOptR902_EnqueueAndDrainLightResend`、`BenchmarkOptR902_FlushMobTrailingPacketsIdle`、`BenchmarkOptR902_ForgetRareScanEmpty`、`BenchmarkOptR902_PendingLightResendCount`、`BenchmarkOptR902_ScoreboardDisplayFromJSONPlain`、`BenchmarkOptR902_ScoreboardDisplayJSON`、`BenchmarkOptR902_TickDeferredLightIdle`、`BenchmarkOptR902_VanillaCriterionCompleted`、`BenchmarkOptR902_VanillaPlayerFilePath`、`BenchmarkOptR903_IllusionerIdleAndMemory`、`BenchmarkOptR903_SelectAITargetPlayerIdle`、`BenchmarkOptR903_SlimeAssetCache`、`BenchmarkOptR903_TargetPriorityLookup`、`BenchmarkOptR903_TickGoalSelector`、`BenchmarkOptR903_WitchSplashPotionCache`、`BenchmarkOptR904_DragonDeathTick`、`BenchmarkOptR904_JohnnyPreyLocked`、`BenchmarkOptR904_MobInteractIsItem`、`BenchmarkOptR904_NearestRaiderPrey`、`BenchmarkOptR904_PlayerWearsGoldArmor`、`BenchmarkOptR904_TickPlayerCombatIdle`、`BenchmarkOptR904_TickShulkerBulletsIdle`、`BenchmarkOptR904_WardenSonicBoomDamageTypeID`、`BenchmarkOptR905_CactusAge`、`BenchmarkOptR905_ChorusIsState`、`BenchmarkOptR905_CopperScrapeName`、`BenchmarkOptR905_GlowLichenStateForFace`、`BenchmarkOptR905_KelpAge`、`BenchmarkOptR905_LeafStateFlags`、`BenchmarkOptR905_MegaMushroomSpecFor`、`BenchmarkOptR905_MegaTreeBlocks`、`BenchmarkOptR905_MergeFarmSimBoxes`、`BenchmarkOptR905_MovingPistonBlockState`、`BenchmarkOptR905_SaplingTreeSpecFor`、`BenchmarkOptR905_SugarCaneState`、`BenchmarkOptR905_TurtleEggStateInfo`、`BenchmarkOptR906_BrushDustedOf`、`BenchmarkOptR906_EncodeShelfBlockEntityData`、`BenchmarkOptR906_HeadBlockLookup`、`BenchmarkOptR906_IsNoteBlockState`、`BenchmarkOptR906_IsOperatorBlockEntityType`、`BenchmarkOptR906_NoteBlockInstrument`、`BenchmarkOptR906_OpenableSoundGroupOf`、`BenchmarkOptR906_ShelfStateOf`、`BenchmarkOptR906_TickOminousItemSpawnersEmpty`、`BenchmarkOptR907_IsValidDatapackID`、`BenchmarkOptR907_ParseCommandPositionLocal`、`BenchmarkOptR907_ParseCommandPositionRelative`、`BenchmarkOptR907_ParseDataNumericValue`、`BenchmarkOptR907_ParsePackMeta`、`BenchmarkOptR907_ParseSimpleSNBT`、`BenchmarkOptR907_SpecialBookDisplays`、`BenchmarkOptR907_SplitCommandTokens`、`BenchmarkOptR907_SplitCommandTokensQuoted`、`BenchmarkOptR907_SplitDatapackResourcePath`、`BenchmarkOptR908_CommandItemLabel`、`BenchmarkOptR908_ItemReplaceEntitySlot`、`BenchmarkOptR908_NormalizeBossBarID`、`BenchmarkOptR908_NormalizeStopwatchID`、`BenchmarkOptR908_ParseAttributeCommandName`、`BenchmarkOptR908_ParseAttributeModifierID`、`BenchmarkOptR908_ParseBossBarColorOverlay`、`BenchmarkOptR908_ParseRandomRange`、`BenchmarkOptR908_ParseWaypointHexColor`、`BenchmarkOptR908_SpreadPlayersFarEnough`、`BenchmarkOptR909_CommandTagMatches`、`BenchmarkOptR909_DialogInlineNBT`、`BenchmarkOptR909_DialogTemplateSingle`、`BenchmarkOptR909_FXBlockSoundGroupCached`、`BenchmarkOptR909_FXContainerSoundName`、`BenchmarkOptR909_FramePackets`、`BenchmarkOptR909_ParticleRegistryLookup`、`BenchmarkOptR909_PlaySoundLevelsAndResolve`、`BenchmarkOptR909_ScoreboardDisplayComponent`、`BenchmarkOptR909_StoredRecipeOverrides`、`BenchmarkOptR910_CodeOfConductSelect`、`BenchmarkOptR910_FormatUUIDDashed`、`BenchmarkOptR910_MSMPDecodeBoolParam`、`BenchmarkOptR910_MSMPOpenRPCSchema`、`BenchmarkOptR910_NormalizeIP`、`BenchmarkOptR910_ParseUndashedUUID`、`BenchmarkOptR910_ResourcePackDisconnectCached`、`BenchmarkOptR910_ValidateStrictJSON`；
`internal/world`（2 个）：`BenchmarkOptR702_BlockEntityFromVanilla`、`BenchmarkOptR702_VanillaChunkSnapshot`；
`internal/world/vanilla`（25 个）：`BenchmarkOptR703_AdaptTerrain`、`BenchmarkOptR703_EndCityBuild`、`BenchmarkOptR703_EndIslandsValue`、`BenchmarkOptR703_EndSpikesPlace`、`BenchmarkOptR703_MansionBuild`、`BenchmarkOptR703_MansionFoundation`、`BenchmarkOptR703_MansionGrid`、`BenchmarkOptR703_MansionRotateBlock`、`BenchmarkOptR703_RuinedPortalPlace`、`BenchmarkOptR704_DataBiomeClimates`、`BenchmarkOptR704_DataDimensionType`、`BenchmarkOptR704_DataNoiseSetting`、`BenchmarkOptR704_MonumentPlaceChunk`、`BenchmarkOptR704_MonumentSnapshotRestore`、`BenchmarkOptR704_OceanRuinPlaceChunk`、`BenchmarkOptR704_PoolAliasesResolve`、`BenchmarkOptR704_SpecialBlockBuilder`、`BenchmarkOptR704_TemplateEntitySNBT`、`BenchmarkOptR802_BlockChanges`、`BenchmarkOptR802_FillPieceBox`、`BenchmarkOptR802_NoiseRegistryHit`、`BenchmarkOptR802_StructureKey`、`BenchmarkOptR802_StructureNames`、`BenchmarkOptR802_TemplateNames`、`BenchmarkOptR802_TemplatePoolNames`；
`pkg/gmcs`（6 个）：`BenchmarkOptR802_CommandDispatchHit`、`BenchmarkOptR802_CommandDispatchMiss`、`BenchmarkOptR802_EventBusEmitEmpty`、`BenchmarkOptR802_EventBusEmitMove`、`BenchmarkOptR802_SchedulerTickEmpty`、`BenchmarkOptR802_SchedulerTickSingleDue`；
`tools/genregistries`（26 个）：`BenchmarkOptR1009_MatchRegistryPrefix`、`BenchmarkOptR1009_ShapeKey`、`BenchmarkOptR1009_WriteBlockFlags`、`BenchmarkOptR1009_WriteBlockShapes`、`BenchmarkOptR1009_WriteItemComponents`、`BenchmarkOptR1009_WriteOutput`、`BenchmarkOptR1009_WritePlacementStates`、`BenchmarkOptR1009_WriteStaticIDs`、`BenchmarkOptR1010_LoadAndWriteBlockLight`、`BenchmarkOptR1010_LoadAndWriteBlockMotion`、`BenchmarkOptR1010_ResolveAndWriteRecipes`、`BenchmarkOptR1010_WriteBlockPropertyStates`、`BenchmarkOptR1010_WriteBlockStateNames`、`BenchmarkOptR1010_WriteEnchants`、`BenchmarkOptR1010_WriteWaterloggedStates`、`BenchmarkOptR1203_WriteBlockPropertyStates`、`BenchmarkOptR1203_WriteBlockStateNames`、`BenchmarkOptR1203_WriteEnchants`、`BenchmarkOptR1203_WritePlacementStates`、`BenchmarkOptR1203_WriteWaterloggedStates`、`BenchmarkOptR1302_ExpandItemRefs`、`BenchmarkOptR1302_ShapeKey`、`BenchmarkOptR1302_SortedKeys`、`BenchmarkOptR1302_TagResolverPreserveOrder`、`BenchmarkOptR1302_TagResolverSorted`、`BenchmarkOptR1302_WriteBlockShapes`；
`tools/mapconvert`（18 个）：`BenchmarkOptR1103_BuildVanillaChunk`、`BenchmarkOptR1103_DecodeNBT`、`BenchmarkOptR1103_DecodeVanillaChunk`、`BenchmarkOptR1103_EncodeNBT`、`BenchmarkOptR1103_EncodePalette32`、`BenchmarkOptR1103_EncodePalette4`、`BenchmarkOptR1103_PackIndices`、`BenchmarkOptR1103_SignTextNBT`、`BenchmarkOptR1203_ListRegions`、`BenchmarkOptR1203_ReadRegion`、`BenchmarkOptR1203_WriteRegion`、`BenchmarkOptR1203_ZlibCompress`、`BenchmarkOptR901_BuildVanillaChunk`、`BenchmarkOptR901_ConvertVanillaChunk`、`BenchmarkOptR901_DecodeNBT`、`BenchmarkOptR901_EncodeNBT`、`BenchmarkOptR901_EncodePalette`、`BenchmarkOptR901_RegionRoundTrip`；
`tools/vancmp`（6 个）：`BenchmarkOptR1008_DecodeChunk`、`BenchmarkOptR1008_DecodeChunkBiomeAt`、`BenchmarkOptR1008_DecodeChunkLeafDistances`、`BenchmarkOptR1008_DecompressZlib`、`BenchmarkOptR1008_ReadRegion4Chunks`、`BenchmarkOptR1008_ReadRegionBiomeAt`）。

| 包 | Benchmark | ns/op | B/op | allocs/op |
| --- | --- | ---: | ---: | ---: |
| `cmd/gmcsload` | `BenchmarkOptR1007_EncodeUnsignedChat` | 19.57 | 64 | 1 |
| `cmd/gmcsload` | `BenchmarkOptR1007_ParseRemoveEntities` | 34.54 | 0 | 0 |
| `cmd/gmcsload` | `BenchmarkOptR1007_SendPosition` | 16.18 | 0 | 0 |
| `cmd/gmcsload` | `BenchmarkOptR1007_Tick` | 223.6 | 0 | 0 |
| `cmd/gmcsload` | `BenchmarkOptR1007_MovementStep` | 17.79 | 0 | 0 |
| `cmd/gmcsload` | `BenchmarkOptR1007_PacketStats` | 0.7153 | 0 | 0 |
| `cmd/gmcsload` | `BenchmarkOptR1301_ParseSetDifficulty` | 1.139 | 0 | 0 |
| `cmd/gmcsload` | `BenchmarkOptR1301_ParsePickItemFromBlock` | 1.856 | 0 | 0 |
| `cmd/gmcsload` | `BenchmarkOptR1301_ParseAdvancementTabClosed` | 1.343 | 0 | 0 |
| `cmd/gmcsload` | `BenchmarkOptR1301_ParseAdvancementTabOpened` | 32.75 | 24 | 1 |
| `cmd/gmcsload` | `BenchmarkOptR1301_FlatGenerateChunk` | 209.4 | 1480 | 4 |
| `cmd/gmcsload` | `BenchmarkOptR1301_RefreshLook` | 9.857 | 0 | 0 |
| `internal/config` | `BenchmarkOptR1103_ConfigValidate` | 349.1 | 288 | 2 |
| `internal/config` | `BenchmarkOptR1103_ConfigValidateInvalid` | 13.95 | 16 | 1 |
| `internal/config` | `BenchmarkOptR1103_StringListUnmarshal` | 614.9 | 141 | 5 |
| `internal/config` | `BenchmarkOptR1103_Load` | 7688 | 2950 | 10 |
| `internal/config` | `BenchmarkOptR901_ConfigValidate` | 355.8 | 288 | 2 |
| `internal/config` | `BenchmarkOptR901_StringListUnmarshal` | 624.9 | 141 | 5 |
| `internal/item` | `BenchmarkAppendSlotSimple` | 2.885 | 0 | 0 |
| `internal/item` | `BenchmarkAppendSlotTypedComponents` | 44.80 | 0 | 0 |
| `internal/item` | `BenchmarkAppendSlotRawComponents` | 31.33 | 0 | 0 |
| `internal/item` | `BenchmarkWithBaseColor` | 32.02 | 33 | 2 |
| `internal/item` | `BenchmarkWithDyedColor` | 39.48 | 36 | 2 |
| `internal/item` | `BenchmarkWithMapID` | 41.58 | 37 | 2 |
| `internal/item` | `BenchmarkWithBannerLayers` | 73.67 | 48 | 2 |
| `internal/item` | `BenchmarkWithLodestoneTracker` | 51.52 | 80 | 2 |
| `internal/item` | `BenchmarkWithFireworkExplosion` | 50.53 | 64 | 2 |
| `internal/item` | `BenchmarkWithRawComponents` | 97.95 | 99 | 4 |
| `internal/item` | `BenchmarkSameKindSimple` | 4.304 | 0 | 0 |
| `internal/item` | `BenchmarkStackAppendSlotOptR3` | 14.50 | 0 | 0 |
| `internal/item` | `BenchmarkBookPageCountWritable` | 61.70 | 32 | 4 |
| `internal/item` | `BenchmarkWithRawComponentsMultiple` | 112.7 | 131 | 4 |
| `internal/item` | `BenchmarkNormalizeTypedComponentsNoOp` | 6.207 | 0 | 0 |
| `internal/item` | `BenchmarkWithContainerContents` | 129.0 | 56 | 2 |
| `internal/item` | `BenchmarkInventoryAdd/NewItemEmptySlot` | 716.0 | 5384 | 2 |
| `internal/item` | `BenchmarkInventoryAdd/NewItemIntoFullFront` | 1027 | 5384 | 2 |
| `internal/item` | `BenchmarkInventoryAdd/MergeExisting` | 838.5 | 5384 | 2 |
| `internal/item` | `BenchmarkWeaponComponents/WithAttackRange` | 59.60 | 80 | 3 |
| `internal/item` | `BenchmarkWeaponComponents/WithKineticWeapon` | 77.15 | 144 | 3 |
| `internal/item` | `BenchmarkWeaponComponents/WithPiercingWeapon` | 45.86 | 40 | 3 |
| `internal/item` | `BenchmarkWeaponComponents/WithDamageType` | 56.36 | 40 | 3 |
| `internal/item` | `BenchmarkWeaponComponents/WithMinimumAttackCharge` | 44.42 | 40 | 3 |
| `internal/item` | `BenchmarkWeaponComponents/WithSwingAnimation` | 44.09 | 40 | 3 |
| `internal/item` | `BenchmarkWeaponComponents/WithUseEffects` | 46.89 | 48 | 3 |
| `internal/item` | `BenchmarkOptR702_AppendProfilePayload` | 15.97 | 0 | 0 |
| `internal/item` | `BenchmarkOptR702_ParseProfilePayload` | 99.89 | 192 | 5 |
| `internal/item` | `BenchmarkOptR702_WithPlayerProfile` | 135.9 | 352 | 3 |
| `internal/item` | `BenchmarkOptR702_SetPotDecorations` | 65.86 | 93 | 3 |
| `internal/item` | `BenchmarkOptR702_PotDecorations` | 16.71 | 0 | 0 |
| `internal/logging` | `BenchmarkOptR802_TeeHandlerBothEnabled` | 623.3 | 32 | 1 |
| `internal/logging` | `BenchmarkOptR802_TeeHandlerSingleEnabled` | 290.2 | 16 | 1 |
| `internal/logging` | `BenchmarkOptR802_TeeHandlerFilteredOut` | 9.892 | 0 | 0 |
| `internal/mcnbt` | `BenchmarkEncode` | 11075 | 992 | 4 |
| `internal/mcnbt` | `BenchmarkDecode` | 5931 | 3623 | 74 |
| `internal/mcnbt` | `BenchmarkEncodeRaw` | 1236 | 576 | 1 |
| `internal/mcnbt` | `BenchmarkDecodeRaw` | 1908 | 3528 | 71 |
| `internal/mcnbt` | `BenchmarkEncodeNetwork` | 1208 | 576 | 1 |
| `internal/mcnbt` | `BenchmarkDecodeNetwork` | 1841 | 3528 | 71 |
| `internal/mcnbt` | `BenchmarkEncodeRawOptR3` | 383.3 | 160 | 1 |
| `internal/mcnbt` | `BenchmarkEncodeNetworkOptR3` | 385.0 | 160 | 1 |
| `internal/mcnbt` | `BenchmarkDecodeGzipOptR3` | 2615 | 930 | 20 |
| `internal/protocol` | `BenchmarkEncodeEntityPositionSync` | 5.171 | 0 | 0 |
| `internal/protocol` | `BenchmarkEncodeAddEntity` | 40.74 | 80 | 1 |
| `internal/protocol` | `BenchmarkWritePacketWithCompression` | 21039 | 14 | 0 |
| `internal/protocol` | `BenchmarkReadPacketWithCompression` | 896.5 | 1286 | 2 |
| `internal/protocol` | `BenchmarkReadPacketWithCompressionUncompressed` | 37.81 | 64 | 1 |
| `internal/protocol` | `BenchmarkCompressPacketFrame` | 40078 | 21183 | 1 |
| `internal/protocol` | `BenchmarkCompressPacketFramePooled` | 36530 | 25 | 0 |
| `internal/protocol` | `BenchmarkWritePacket` | 47.97 | 288 | 1 |
| `internal/protocol` | `BenchmarkReadPacket` | 53.40 | 256 | 1 |
| `internal/protocol` | `BenchmarkEncodeEntityMetadataVillagerData` | 14.35 | 8 | 1 |
| `internal/protocol` | `BenchmarkEncodeEntityMetadataEffectParticles` | 47.76 | 56 | 3 |
| `internal/protocol` | `BenchmarkEncodeEntityHeadRotation` | 9.651 | 8 | 1 |
| `internal/protocol` | `BenchmarkEncodeInitializeWorldBorder` | 68.22 | 120 | 4 |
| `internal/protocol` | `BenchmarkEncodeRespawn` | 54.26 | 80 | 3 |
| `internal/protocol` | `BenchmarkEncodeLoginPlay` | 51.24 | 160 | 1 |
| `internal/protocol` | `BenchmarkEncodePlayerInfoAddPlayer` | 33.67 | 96 | 1 |
| `internal/protocol` | `BenchmarkEncodePlayerInfoRemove` | 22.65 | 80 | 1 |
| `internal/protocol` | `BenchmarkEncodePlayerChatMessage` | 43.54 | 160 | 1 |
| `internal/protocol` | `BenchmarkEncodeSetDefaultSpawnPosition` | 16.94 | 48 | 1 |
| `internal/protocol` | `BenchmarkStreamWriterWrite` | 17813 | 0 | 0 |
| `internal/protocol` | `BenchmarkAppendAddEntityOptR3` | 21.14 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR1001_ParseHandshake` | 26.99 | 16 | 1 |
| `internal/protocol` | `BenchmarkOptR1001_ParseQueryBlockNBT` | 3.298 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR1001_ParseSetDifficulty` | 1.033 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR1001_ParseConfigurationAcknowledged` | 0.9265 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR1001_ParseSetSlotState` | 3.755 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR1001_ParsePickItemFromBlock` | 1.557 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR1001_ParseAdvancementTab_Valid` | 27.96 | 24 | 1 |
| `internal/protocol` | `BenchmarkOptR1001_ParseAdvancementTab_Invalid` | 184.6 | 104 | 3 |
| `internal/protocol` | `BenchmarkOptR1001_ParsePlayPong` | 0.9301 | 0 | 0 |
| `internal/protocol` | `BenchmarkEncodePlayerAbilities` | 10.52 | 16 | 1 |
| `internal/protocol` | `BenchmarkEncodeSystemChat` | 16.62 | 48 | 1 |
| `internal/protocol` | `BenchmarkParsePlayerPositionRotation` | 12.18 | 0 | 0 |
| `internal/protocol` | `BenchmarkServerHash` | 181.1 | 160 | 2 |
| `internal/protocol` | `BenchmarkCFB8XORKeyStream` | 12156 | 0 | 0 |
| `internal/protocol` | `BenchmarkDecodeFireworkExplosion` | 9.724 | 0 | 0 |
| `internal/protocol` | `BenchmarkEncodeEncryptionRequest` | 39.21 | 192 | 1 |
| `internal/protocol` | `BenchmarkEncodePongResponse` | 0.1432 | 0 | 0 |
| `internal/protocol` | `BenchmarkSignedChatCommandRoundTrip/Marshal` | 130.8 | 896 | 1 |
| `internal/protocol` | `BenchmarkSignedChatCommandRoundTrip/Parse` | 245.7 | 952 | 6 |
| `internal/protocol` | `BenchmarkContainerEncoders/OpenScreen` | 14.21 | 16 | 1 |
| `internal/protocol` | `BenchmarkContainerEncoders/MountScreenOpen` | 8.964 | 8 | 1 |
| `internal/protocol` | `BenchmarkContainerEncoders/SetContent` | 98.16 | 128 | 1 |
| `internal/protocol` | `BenchmarkContainerEncoders/SetSlot` | 12.60 | 16 | 1 |
| `internal/protocol` | `BenchmarkContainerEncoders/SetCursorItem` | 1.453 | 0 | 0 |
| `internal/protocol` | `BenchmarkContainerEncoders/SetProperty` | 9.015 | 8 | 1 |
| `internal/protocol` | `BenchmarkContainerEncoders/Close` | 8.736 | 2 | 1 |
| `internal/protocol` | `BenchmarkChatEncodersAndHelpers/EncodePlayerInfoChatSession` | 93.51 | 640 | 1 |
| `internal/protocol` | `BenchmarkChatEncodersAndHelpers/ParseChatSessionUpdate` | 90.02 | 576 | 1 |
| `internal/protocol` | `BenchmarkChatEncodersAndHelpers/AcknowledgedLength` | 0.1846 | 0 | 0 |
| `internal/protocol` | `BenchmarkRecipeEncoders/UpdateRecipes` | 191.9 | 256 | 1 |
| `internal/protocol` | `BenchmarkRecipeEncoders/RecipeBookAdd` | 1821 | 1152 | 1 |
| `internal/protocol` | `BenchmarkRecipeEncoders/RecipeBookSettings` | 12.65 | 16 | 1 |
| `internal/protocol` | `BenchmarkRecipeEncoders/RecipeBookRemove` | 42.26 | 48 | 1 |
| `internal/protocol` | `BenchmarkRecipeEncoders/PlaceGhostRecipe` | 51.48 | 32 | 1 |
| `internal/protocol` | `BenchmarkOptR601_AppendNBTString` | 19.07 | 32 | 1 |
| `internal/protocol` | `BenchmarkOptR601_AppendNBTTranslatable` | 22.33 | 48 | 1 |
| `internal/protocol` | `BenchmarkOptR601_SkipNBT` | 4.757 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR601_EncodeTabCompleteResponse` | 53.78 | 128 | 1 |
| `internal/protocol` | `BenchmarkOptR601_EncodeDeclareCommands` | 987.9 | 2400 | 3 |
| `internal/protocol` | `BenchmarkOptR601_EncodeUpdateAttributes` | 64.24 | 192 | 1 |
| `internal/protocol` | `BenchmarkOptR601_EncodeSetObjective` | 18.20 | 32 | 1 |
| `internal/protocol` | `BenchmarkOptR601_EncodeSetScore` | 15.91 | 16 | 1 |
| `internal/protocol` | `BenchmarkOptR601_EncodeResetScore` | 15.97 | 16 | 1 |
| `internal/protocol` | `BenchmarkOptR601_EncodeMoveVehicle` | 16.41 | 48 | 1 |
| `internal/protocol` | `BenchmarkOptR601_EncodeSetPassengers` | 22.40 | 16 | 1 |
| `internal/protocol` | `BenchmarkOptR601_EncodeClientboundState` | 69.59 | 64 | 8 |
| `internal/protocol` | `BenchmarkOptR701_EncodeLoginPluginRequest` | 16.68 | 32 | 1 |
| `internal/protocol` | `BenchmarkOptR701_MarshalVelocityPlayerInfo` | 469.8 | 672 | 8 |
| `internal/protocol` | `BenchmarkOptR701_ParseVelocityPlayerInfo` | 595.0 | 696 | 13 |
| `internal/protocol` | `BenchmarkOptR701_EncodeSetEquipment` | 21.88 | 24 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeUpdateMobEffect` | 16.61 | 16 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeRemoveMobEffect` | 8.866 | 4 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeLevelParticles` | 18.40 | 48 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeStopSound` | 17.97 | 48 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeBossBarAddString` | 20.36 | 48 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeBossBarAddTranslatable` | 24.53 | 80 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeBossBarHealth` | 10.90 | 24 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeSetPlayerTeam` | 49.42 | 64 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeMovingPistonBlockEntity` | 154.0 | 176 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeOpenSignEditor` | 9.648 | 16 | 1 |
| `internal/protocol` | `BenchmarkOptR701_ParseSignUpdate` | 99.59 | 32 | 4 |
| `internal/protocol` | `BenchmarkOptR701_AppendInt64` | 0.6206 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR701_EncodePlayerCombatKill` | 16.79 | 32 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeExplosion` | 17.50 | 48 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeEntityVelocity` | 20.78 | 16 | 1 |
| `internal/protocol` | `BenchmarkOptR701_EncodeTrackedWaypoint` | 30.87 | 64 | 1 |
| `internal/protocol` | `BenchmarkOptR701_DecodeTrackedWaypoint` | 29.82 | 24 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeBrand` | 15.05 | 32 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeFeatureFlags` | 25.89 | 64 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeKnownPacks` | 34.29 | 64 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeRegistryData` | 223.8 | 1152 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeUpdateTags` | 86.63 | 128 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeCodeOfConduct` | 19.68 | 80 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeAwardStatistics` | 152.5 | 160 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeCookieRequest` | 14.03 | 32 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeSetCompression` | 11.35 | 3 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeLoginSuccessWithProperties` | 45.56 | 192 | 1 |
| `internal/protocol` | `BenchmarkOptR801_OfflineUUID` | 81.57 | 0 | 0 |
| `internal/protocol` | `BenchmarkOptR801_EncodePlayShowDialog` | 18.27 | 64 | 1 |
| `internal/protocol` | `BenchmarkOptR801_DecodeCustomClickAction` | 53.29 | 40 | 2 |
| `internal/protocol` | `BenchmarkOptR801_EncodeMapItemData` | 525.6 | 4864 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeServerLinks` | 35.00 | 80 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeSetTitlesAnimation` | 10.35 | 16 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeSetTitleText` | 12.03 | 24 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeMerchantOffers` | 55.20 | 288 | 1 |
| `internal/protocol` | `BenchmarkOptR801_EncodeTagQueryResponse` | 15.56 | 48 | 1 |
| `internal/registry` | `BenchmarkOptR1001_BlockHardness` | 3.007 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/ItemName` | 0.1117 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/Food` | 0.1099 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/PlayerEquippableSlot` | 0.1104 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/ItemTool` | 0.1098 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/MaxDamage` | 0.1132 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/ArmorStats` | 0.1107 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/IsRepairMaterial` | 1.459 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/ItemDisplayName` | 0.1102 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/HasStoredEnchantments` | 0.1127 | 0 | 0 |
| `internal/registry` | `BenchmarkItemLookups/StaticEntryID` | 27.38 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/StateProps_Hit` | 0.1901 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/StateProps_Miss` | 0.1125 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/BlockStateWithProps_0` | 4.548 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/BlockStateWithProps_1` | 47.59 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/BlockStateWithProps_3` | 94.94 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/StateWithProps_Stair` | 52.76 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/StateWithProps_Door` | 67.81 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/BlockStateRangeOf` | 0.7207 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/BlockStateAge` | 6.647 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/FarmlandMoisture` | 12.58 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/AnvilDamageNext` | 12.63 | 0 | 0 |
| `internal/registry` | `BenchmarkStateLookups/LecternStateHasBook` | 1.273 | 0 | 0 |
| `internal/registry` | `BenchmarkPlacementStates/DoorState_ClosedUnpowered` | 42.26 | 0 | 0 |
| `internal/registry` | `BenchmarkPlacementStates/TrapdoorState_ClosedUnpowered` | 38.02 | 0 | 0 |
| `internal/registry` | `BenchmarkPlacementStates/FenceGateState_ClosedUnpowered` | 32.74 | 0 | 0 |
| `internal/registry` | `BenchmarkPlacementStates/SignState_Standing` | 33.08 | 0 | 0 |
| `internal/registry` | `BenchmarkRecipes/MatchCraftingResult_Shaped2x2` | 178.0 | 0 | 0 |
| `internal/registry` | `BenchmarkRecipes/MatchCraftingResult_Shaped3x3` | 148.8 | 0 | 0 |
| `internal/registry` | `BenchmarkRecipes/MatchCraftingResult_Shapeless` | 414.7 | 0 | 0 |
| `internal/registry` | `BenchmarkRecipes/MatchCraftingResult_Miss` | 633.9 | 0 | 0 |
| `internal/registry` | `BenchmarkRecipes/CookingRecipeFor` | 5.289 | 0 | 0 |
| `internal/registry` | `BenchmarkRecipes/MatchSmithing` | 15.54 | 0 | 0 |
| `internal/registry` | `BenchmarkRecipes/TrimMaterialForItem` | 0.1795 | 0 | 0 |
| `internal/registry` | `BenchmarkEnchantLookups/EnchantmentID` | 4.539 | 0 | 0 |
| `internal/registry` | `BenchmarkEnchantLookups/EnchantmentIsCurse` | 0.1743 | 0 | 0 |
| `internal/registry` | `BenchmarkEnchantLookups/InEnchantingTable` | 0.1416 | 0 | 0 |
| `internal/registry` | `BenchmarkEnchantLookups/EnchantableValue` | 0.1130 | 0 | 0 |
| `internal/registry` | `BenchmarkBrewingLookups/IsIngredientHit` | 2.669 | 0 | 0 |
| `internal/registry` | `BenchmarkBrewingLookups/IsIngredientMiss` | 2.660 | 0 | 0 |
| `internal/registry` | `BenchmarkBrewingLookups/IsContainerItem` | 2.471 | 0 | 0 |
| `internal/registry` | `BenchmarkBrewingLookups/PotionMixHit` | 2.635 | 0 | 0 |
| `internal/registry` | `BenchmarkBrewingLookups/ContainerMixHit` | 2.249 | 0 | 0 |
| `internal/registry` | `BenchmarkBrewingLookups/HasMix` | 4.017 | 0 | 0 |
| `internal/registry` | `BenchmarkCompostChance/Hit` | 1.141 | 0 | 0 |
| `internal/registry` | `BenchmarkCompostChance/Miss` | 1.207 | 0 | 0 |
| `internal/registry` | `BenchmarkFuelBurnTicks/HitItem` | 0.1129 | 0 | 0 |
| `internal/registry` | `BenchmarkFuelBurnTicks/HitTag` | 0.1081 | 0 | 0 |
| `internal/registry` | `BenchmarkFuelBurnTicks/Miss` | 0.1110 | 0 | 0 |
| `internal/registry` | `BenchmarkFireFlammability` | 0.1069 | 0 | 0 |
| `internal/registry` | `BenchmarkTagLookups/ItemInTagHit` | 6.298 | 0 | 0 |
| `internal/registry` | `BenchmarkTagLookups/ItemInTagMiss` | 5.897 | 0 | 0 |
| `internal/registry` | `BenchmarkTagLookups/DamageTypeInTag` | 6.422 | 0 | 0 |
| `internal/registry` | `BenchmarkTagLookups/BlockInTag` | 6.633 | 0 | 0 |
| `internal/registry` | `BenchmarkTagLookups/SyncTagEntries` | 13.42 | 0 | 0 |
| `internal/registry` | `BenchmarkParseRecipeResultComponentsEmpty` | 3.505 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_DefaultSpearWeaponProfile` | 5.769 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_PotionEffectList` | 4.301 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_PotionColor` | 4.476 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_ItemCombatStat` | 3.117 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_ItemAttackDamage` | 2.059 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_ItemAttackSpeed` | 2.059 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_BlockTagContains` | 22.05 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_BlockNameInTag` | 27.91 | 0 | 0 |
| `internal/registry` | `BenchmarkOptR702_BlockHardness` | 6.543 | 0 | 0 |
| `internal/server` | `BenchmarkMobAITick` | 174019 | 80 | 6 |
| `internal/server` | `BenchmarkBrainMobAITick` | 164322 | 285 | 0 |
| `internal/server` | `BenchmarkMobPath3DModes/Water` | 295810 | 40 | 0 |
| `internal/server` | `BenchmarkMobPath3DModes/Flying` | 433296 | 57 | 0 |
| `internal/server` | `BenchmarkMobPath3DModes/Allay` | 142760 | 0 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/allay` | 126432 | 2 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/axolotl` | 197793 | 78 | 1 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/aquatic_squid` | 123275 | 24 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/blaze` | 42267 | 77 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/breeze` | 39738 | 47 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/creaking` | 39107 | 34 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/endermite` | 39510 | 57 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/evoker` | 41162 | 61 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/fish_cod` | 181884 | 74 | 1 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/frog` | 40622 | 81 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/ghast` | 28074 | 0 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/giant` | 39384 | 56 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/guardian` | 140347 | 52 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/illusioner` | 40819 | 82 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/nautilus` | 109211 | 46 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/parched` | 39404 | 83 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/phantom` | 250333 | 174 | 1 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/pillager` | 40255 | 68 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/pufferfish` | 134914 | 49 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/ravager` | 77851 | 99 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/shulker` | 26697 | 0 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/silverfish` | 87915 | 100 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/slime` | 29404 | 40 | 1 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/tadpole` | 156842 | 59 | 1 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/vex` | 27646 | 0 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/warden` | 35489 | 64 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/witch` | 41024 | 54 | 0 |
| `internal/server` | `BenchmarkBrainFamilyMatrix/wither` | 38833 | 67 | 0 |
| `internal/server` | `BenchmarkMobAIParallelPathfinding/Serial_1Worker` | 44899019 | 90074 | 395 |
| `internal/server` | `BenchmarkMobAIParallelPathfinding/Parallel_Default` | 6417609 | 129474 | 132 |
| `internal/server` | `BenchmarkPassiveMobAITick` | 175957 | 159 | 0 |
| `internal/server` | `BenchmarkDragonPathfinding` | 91.17 | 0 | 0 |
| `internal/server` | `BenchmarkDragonPartsUpdate` | 45.80 | 0 | 0 |
| `internal/server` | `BenchmarkGossipPropagation` | 702.1 | 487 | 3 |
| `internal/server` | `BenchmarkMovementValidation` | 1750 | 141 | 2 |
| `internal/server` | `BenchmarkServerTick` | 42525 | 89 | 0 |
| `internal/server` | `BenchmarkServerTickManyPlayers` | 146240 | 1615 | 2 |
| `internal/server` | `BenchmarkPlayerEquipmentSnapshot` | 245.6 | 0 | 0 |
| `internal/server` | `BenchmarkItemTick` | 17755 | 3 | 0 |
| `internal/server` | `BenchmarkEntityTracking` | 1637 | 0 | 0 |
| `internal/server` | `BenchmarkEntityInsideBlocks` | 1442 | 0 | 0 |
| `internal/server` | `BenchmarkHopperTick` | 24671 | 535 | 0 |
| `internal/server` | `BenchmarkHopperScan` | 3965 | 2688 | 3 |
| `internal/server` | `BenchmarkHopperChunkScan` | 914.2 | 384 | 1 |
| `internal/server` | `BenchmarkItemMergeScan` | 45045 | 11 | 0 |
| `internal/server` | `BenchmarkFireTick` | 4012 | 1204 | 2 |
| `internal/server` | `BenchmarkPlayerDamageMitigation` | 164.2 | 0 | 0 |
| `internal/server` | `BenchmarkBlockDropsFortune` | 56.48 | 0 | 0 |
| `internal/server` | `BenchmarkItemWaterFlowPush` | 180.8 | 0 | 0 |
| `internal/server` | `BenchmarkArrowSweepAgainstMobs` | 88.45 | 0 | 0 |
| `internal/server` | `BenchmarkCropTick` | 69.03 | 0 | 0 |
| `internal/server` | `BenchmarkCropTick256` | 3307 | 0 | 0 |
| `internal/server` | `BenchmarkChunkPacketCacheHit` | 54.89 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/dry_item` | 51.04 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/dry_mob` | 50.98 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/water_mob` | 102.1 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/waterlogged_mob` | 90.77 | 0 | 0 |
| `internal/server` | `BenchmarkFluidHeightForBox/tall` | 104.8 | 0 | 0 |
| `internal/server` | `BenchmarkLightningTickClear` | 20.54 | 0 | 0 |
| `internal/server` | `BenchmarkLightningTickThunder` | 64.01 | 0 | 0 |
| `internal/server` | `BenchmarkMapRender` | 29863 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1002_WrapDegreesInRange` | 1.678 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1002_SkeletonStrafeOutOfRange` | 1.646 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1002_SkeletonStrafeInRange` | 5.079 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1002_NautilusSaddleHomeInside` | 1.439 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1002_TargetSightSameVoxel` | 3.502 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1002_CreeperAvoidFarCats` | 15.67 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1002_MobQueryResetEmpty` | 27.99 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1003_ShulkerUnsupportedAir` | 12.56 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1003_StriderInWarmBlockAir` | 21.91 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1003_PiglinBarterEntryForRoll` | 3.955 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1003_StoredVillagerGossipsBelowThreshold` | 39.91 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1003_StoredVillagerGossips` | 240.7 | 480 | 2 |
| `internal/server` | `BenchmarkOptR1003_DolphinGraceIdleNoTargets` | 1.134 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1003_WitherBreakTargetsAir` | 409.3 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1003_IronGolemRepair` | 31.03 | 56 | 2 |
| `internal/server` | `BenchmarkOptR1003_FoxPounceFarPrey` | 124.9 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1004_BambooAge` | 2.582 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1004_SeaPickleInfo` | 2.921 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1004_ConcreteStateLookup` | 3.876 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1004_CopperBulbCheck` | 2.883 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1004_CandleBlockNameOf` | 5.191 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1004_EndCrystalBaseCheck` | 18.75 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1004_SpongeAbsorbDry` | 84.43 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1005_Version` | 72.80 | 160 | 2 |
| `internal/server` | `BenchmarkOptR1005_TickQuery` | 96.74 | 160 | 3 |
| `internal/server` | `BenchmarkOptR1005_TickStep` | 74.03 | 80 | 2 |
| `internal/server` | `BenchmarkOptR1005_Transfer` | 85.93 | 64 | 2 |
| `internal/server` | `BenchmarkOptR1005_TeamMsg` | 723.8 | 184 | 4 |
| `internal/server` | `BenchmarkOptR1005_StopSound` | 251.4 | 120 | 5 |
| `internal/server` | `BenchmarkOptR1005_SpawnpointCoords` | 237.9 | 104 | 3 |
| `internal/server` | `BenchmarkOptR1005_LowerASCII` | 8.630 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1005_EqualFoldASCII` | 2.061 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1006_DifficultyPacket` | 1.437 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1006_SetDifficulty` | 16.41 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1006_ServerLinksPacket` | 59.84 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1006_CookieLookupEmpty` | 10.80 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1006_CookieLookupHit` | 22.81 | 8 | 1 |
| `internal/server` | `BenchmarkOptR1006_CookieLookupEmptyPayload` | 14.52 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1006_WriteAtomicFile` | 7671 | 1511 | 18 |
| `internal/server` | `BenchmarkOptR1101_MSMPDispatchStatus` | 1628 | 1106 | 16 |
| `internal/server` | `BenchmarkOptR1101_MSMPDispatchBatch` | 15186 | 6593 | 111 |
| `internal/server` | `BenchmarkOptR1101_MSMPAuthorize` | 37.90 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1101_WebAdminJSON` | 980.2 | 579 | 5 |
| `internal/server` | `BenchmarkOptR1101_BanLookup` | 50.22 | 8 | 1 |
| `internal/server` | `BenchmarkOptR1101_NormalizeIP` | 151.6 | 64 | 3 |
| `internal/server` | `BenchmarkOptR1101_DataSignField` | 143.5 | 16 | 1 |
| `internal/server` | `BenchmarkOptR1101_DataSetStackExtraNBT` | 209.0 | 128 | 4 |
| `internal/server` | `BenchmarkOptR1101_IsWebSocketUpgrade` | 152.9 | 48 | 2 |
| `internal/server` | `BenchmarkOptR1102_ScoreboardDisplayFromJSON` | 414.2 | 280 | 7 |
| `internal/server` | `BenchmarkOptR1102_SortStoredStats` | 5188 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1102_VanillaCriterionCompleted` | 187.4 | 157 | 2 |
| `internal/server` | `BenchmarkOptR1102_ExpandDialogTemplate` | 1251 | 1672 | 21 |
| `internal/server` | `BenchmarkOptR1102_IsDamageClause` | 7.360 | 1 | 0 |
| `internal/server` | `BenchmarkOptR1102_BossBarParseBool` | 10.57 | 3 | 0 |
| `internal/server` | `BenchmarkOptR1102_IsZipDatapackFile` | 14.96 | 4 | 0 |
| `internal/server` | `BenchmarkOptR1102_ItemReplaceEntitySlot` | 21.06 | 2 | 0 |
| `internal/server` | `BenchmarkOptR1102_EncodeDialogInlineNBT` | 66.13 | 192 | 2 |
| `internal/server` | `BenchmarkOptR1102_ConsoleSeed` | 86.38 | 104 | 4 |
| `internal/server` | `BenchmarkOptR1102_StopwatchQuery` | 117.2 | 32 | 1 |
| `internal/server` | `BenchmarkOptR1201_ValidateStrictJSON_SmallObject` | 616.1 | 736 | 19 |
| `internal/server` | `BenchmarkOptR1201_ValidateStrictJSON_Nested` | 1171 | 976 | 36 |
| `internal/server` | `BenchmarkOptR1201_ParseUndashedUUID` | 12.47 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1201_ScoreboardSlotID` | 19.54 | 1 | 0 |
| `internal/server` | `BenchmarkOptR1201_ScoreboardDisplayComponent` | 16.74 | 16 | 1 |
| `internal/server` | `BenchmarkOptR1201_MobBodyEquipmentAllowed_NonBodyMob` | 1.616 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1201_MobBodyEquipmentAllowed_Wolf` | 9.273 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1201_HashServerLinks` | 46.69 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1201_NormalizeCodeOfConductLocale` | 28.73 | 6 | 0 |
| `internal/server` | `BenchmarkOptR1201_UUIDString` | 11.96 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1201_ParseResourcePackResponse` | 6.187 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1202_SplitCommandTokens` | 779.3 | 1368 | 21 |
| `internal/server` | `BenchmarkOptR1202_SplitCommandTokensWithOffsets` | 506.7 | 1080 | 15 |
| `internal/server` | `BenchmarkOptR1202_ParseCommandPosition` | 100.4 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1202_ParseSpreadCoordinate` | 24.12 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1202_SpreadEntitiesGroupsNoTeams` | 1205 | 10368 | 2 |
| `internal/server` | `BenchmarkOptR1202_ParsePackMeta` | 2756 | 1609 | 46 |
| `internal/server` | `BenchmarkOptR1202_ParsePlaySoundLevels` | 49.33 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1202_RandomDraw` | 182.8 | 87 | 4 |
| `internal/server` | `BenchmarkOptR1202_AttributeCommandGet` | 538.2 | 336 | 14 |
| `internal/server` | `BenchmarkOptR1202_LootCommandUsage` | 115.5 | 264 | 3 |
| `internal/server` | `BenchmarkOptR1202_PlaceCommandUsage` | 168.1 | 248 | 3 |
| `internal/server` | `BenchmarkOptR1303_AppendWitherBreakTargetsAir` | 396.3 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1303_WitherFightOutOfRange` | 13738 | 119 | 0 |
| `internal/server` | `BenchmarkOptR1303_ShulkerFightReuseLOS` | 5.089 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1303_SlimeJumpSincos` | 9.174 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1304_NearestRaiderPrey` | 484.7 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1304_SkeletonStrafeStep` | 5.046 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1304_JohnnyPrey` | 335.4 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1304_RiptideSegmentDistSq` | 3.124 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1304_AlertPiglinGroup` | 512.9 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1305_PiglinBarterRoll` | 55.00 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1305_WitherBreakTargets` | 409.2 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1305_FoxPounceIndexed` | 9.104 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1305_TraderLlamaFollow` | 9.238 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1305_VillagerDynamicEnchantedBook` | 76.41 | 8 | 1 |
| `internal/server` | `BenchmarkOptR1305_DragonExitPortalStageIDs` | 4.646 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1306_SaplingTreeBlocks` | 355.3 | 2304 | 1 |
| `internal/server` | `BenchmarkOptR1306_MegaOakTreeBlocks` | 2216 | 16320 | 8 |
| `internal/server` | `BenchmarkOptR1306_LeafStateFlags` | 0.1128 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1306_DecayLeavesAround` | 69953 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1306_ChorusPlantState` | 188.1 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1307_CopperBulbState` | 2.888 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1307_ConcreteStateForPowder` | 3.464 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1307_CopperTableLookup` | 0.5409 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1307_ApplyBlockEntityNBTFields` | 204.2 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1307_ShelfStateDecodeAndEncode` | 29.68 | 64 | 1 |
| `internal/server` | `BenchmarkOptR1307_EnderChestSnapshot` | 36.41 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1307_NoteBlockInstrumentID` | 21.80 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1308_BlockSoundForState` | 18.36 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1308_ContainerSoundID` | 17.95 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1308_SpecialBookDisplays` | 5801 | 16144 | 129 |
| `internal/server` | `BenchmarkOptR1308_MovingPistonBlockState` | 7.470 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1308_LookupCandleLitMiss` | 1.448 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1308_RespawnAnchorCharges` | 0.8848 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1308_ThrowDirection` | 32.35 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1308_EndermanTeleportPacket` | 23.57 | 48 | 1 |
| `internal/server` | `BenchmarkOptR1308_SnowballHitParticle` | 7.213 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1309_FieldsEffect` | 75.86 | 96 | 1 |
| `internal/server` | `BenchmarkOptR1309_FieldsFillBiome` | 72.07 | 112 | 1 |
| `internal/server` | `BenchmarkOptR1309_TrimCommandBlock` | 4.867 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1309_RideMessage` | 8.606 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1310_MobPickItemNameLookup` | 2.061 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1310_WithinPickReach` | 5.652 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1310_EggStackCache` | 8.039 | 0 | 0 |
| `internal/server` | `BenchmarkOptR1310_RareScanCacheClear` | 556.5 | 768 | 16 |
| `internal/server` | `BenchmarkOptR510_LootRoll` | 654.9 | 1007 | 2 |
| `internal/server` | `BenchmarkOptR510_ContainerQuickMove` | 882.3 | 48 | 2 |
| `internal/server` | `BenchmarkOptR510_ContainerPickupLeft` | 85.04 | 24 | 1 |
| `internal/server` | `BenchmarkOptR510_AttributesStored` | 177.6 | 256 | 2 |
| `internal/server` | `BenchmarkOptR510_AttributeModifierProtocolID` | 55.62 | 48 | 1 |
| `internal/server` | `BenchmarkOptR510_EffectParticles/Session` | 96.64 | 64 | 4 |
| `internal/server` | `BenchmarkOptR510_EffectParticles/Mob` | 92.60 | 64 | 4 |
| `internal/server` | `BenchmarkOptR510_TickXPOrbs` | 6202 | 390 | 6 |
| `internal/server` | `BenchmarkOptR510_MaceSmashKnockbackNearby` | 410.6 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606SpawnableMobChunkCount1Player` | 5.187 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606SpawnableMobChunkCount0Players` | 2.674 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606SpawnableMobChunkCount2Players` | 13943 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606WithinMobSpawnDistance` | 3.658 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606EnvBoolAt` | 291.7 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606EnvFloatAt` | 286.6 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606EnvPiglinsZombify` | 266.3 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606SpawnNaturalMobDensityReject` | 835.7 | 0 | 0 |
| `internal/server` | `BenchmarkOptR606EquipmentPreventsFreeze` | 2.277 | 0 | 0 |
| `internal/server` | `BenchmarkOptR607_TickDragonBreathIdle` | 9.133 | 0 | 0 |
| `internal/server` | `BenchmarkOptR607_TickDragonBreathActive` | 297.3 | 208 | 2 |
| `internal/server` | `BenchmarkOptR607_TickMobEnvironment` | 6.269 | 0 | 0 |
| `internal/server` | `BenchmarkOptR607_WalkNeighborDangerMalus` | 143.2 | 0 | 0 |
| `internal/server` | `BenchmarkOptR607_FlyPathTypeAt` | 124.3 | 0 | 0 |
| `internal/server` | `BenchmarkOptR607_DragonTakeoffTarget` | 206.9 | 0 | 0 |
| `internal/server` | `BenchmarkOptR607_TickDolphinGuideMove` | 23.88 | 0 | 0 |
| `internal/server` | `BenchmarkOptR608VanillaUUIDString` | 20.47 | 48 | 1 |
| `internal/server` | `BenchmarkOptR608ParseVanillaUUID` | 31.75 | 0 | 0 |
| `internal/server` | `BenchmarkOptR608ParseMobUUID` | 13.26 | 0 | 0 |
| `internal/server` | `BenchmarkOptR608VanillaPotionName` | 0.4238 | 0 | 0 |
| `internal/server` | `BenchmarkOptR608VanillaItemToNBTPlain` | 79.75 | 352 | 3 |
| `internal/server` | `BenchmarkOptR608SanitizeCleanPlayerRecord` | 270.4 | 16 | 1 |
| `internal/server` | `BenchmarkOptR608PortalStateCheck` | 1.153 | 0 | 0 |
| `internal/server` | `BenchmarkOptR608ShoulderMetadataPackets` | 26.39 | 16 | 2 |
| `internal/server` | `BenchmarkR6_09_TickFurnacesIdle` | 9.177 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_TickFurnaceSingleIdle` | 10.93 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_FurnaceStateWithLitSame` | 9.485 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_TickBrewingStandsIdle` | 9.235 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_TickBrewingUnfueled` | 10.56 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_TickCampfiresIdle` | 9.764 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_StandingCampfireDamageLit` | 8.992 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_CopperBarsStateOfAir` | 0.9539 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_TickTrialSpawnersIdle` | 9.195 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_IsCreakingHeartStateAir` | 0.7108 | 0 | 0 |
| `internal/server` | `BenchmarkR6_09_DispenserBehaviorEmpty` | 14.52 | 0 | 0 |
| `internal/server` | `BenchmarkR6_10_GameRuleLookup` | 12.05 | 0 | 0 |
| `internal/server` | `BenchmarkR6_10_GameRuleRaw` | 1180 | 2912 | 21 |
| `internal/server` | `BenchmarkR6_10_ProtectionEPF` | 93.61 | 0 | 0 |
| `internal/server` | `BenchmarkR6_10_ResolveTargetsNearest` | 2783 | 1176 | 7 |
| `internal/server` | `BenchmarkR6_10_ResolveTargetsP` | 525.3 | 776 | 3 |
| `internal/server` | `BenchmarkR6_10_ResolveTargetsDefaultSort` | 2990 | 568 | 4 |
| `internal/server` | `BenchmarkR6_10_PredicateJSONNumber` | 18.48 | 0 | 0 |
| `internal/server` | `BenchmarkR6_10_PredicateLookup` | 27.06 | 0 | 0 |
| `internal/server` | `BenchmarkR6_10_TellrawEncode` | 903.0 | 840 | 26 |
| `internal/server` | `BenchmarkR6_10_AdvancementCriteriaForTrigger` | 32.57 | 0 | 0 |
| `internal/server` | `BenchmarkR6_10_AdvancementPositionPredicate` | 3458 | 1960 | 35 |
| `internal/server` | `BenchmarkR6_10_AdvancementTriggerKillEntity` | 619.6 | 192 | 8 |
| `internal/server` | `BenchmarkOptR705_TickMobEffectsIdle` | 25.02 | 0 | 0 |
| `internal/server` | `BenchmarkOptR705_TickMobEffectsActive` | 20.88 | 0 | 0 |
| `internal/server` | `BenchmarkOptR705_FishSchoolTryJoin` | 834.1 | 0 | 0 |
| `internal/server` | `BenchmarkOptR705_FishSchoolLeaderCleanup` | 10.34 | 0 | 0 |
| `internal/server` | `BenchmarkOptR705_PhantomCircleTick` | 64.41 | 0 | 0 |
| `internal/server` | `BenchmarkOptR705_RavagerStateTickIdle` | 0.8239 | 0 | 0 |
| `internal/server` | `BenchmarkOptR705_DragonFindPath` | 93.67 | 48 | 1 |
| `internal/server` | `BenchmarkOptR705_DragonFindPathInner` | 63.53 | 32 | 1 |
| `internal/server` | `BenchmarkOptR705_MobFlyingNodeClear` | 11.38 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_AllayTickIdle` | 3.511 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_AllayFollowPath` | 72.76 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_BeeFindFlower` | 14010 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_BeeFindHive` | 70530 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_BeePollinateCrops` | 1012 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_CopperGolemScanContainer` | 174383 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_CopperGolemWeatheringIdle` | 2.273 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_LeashTickIdle` | 363.7 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_LeashTickActivePlayer` | 711.9 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_TNTTickIdle` | 9.162 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_TNTTickActive` | 1235 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_EvokerFangsIdle` | 9.168 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_EvokerFangLayout` | 52.15 | 384 | 1 |
| `internal/server` | `BenchmarkOptR706_PatrolTickCooldown` | 11.80 | 0 | 0 |
| `internal/server` | `BenchmarkOptR706_PatrolTargetPlayer` | 176.7 | 0 | 0 |
| `internal/server` | `BenchmarkOptR707_OrientPlacement` | 43.44 | 0 | 0 |
| `internal/server` | `BenchmarkOptR707_DoorHalfAndLower` | 192.6 | 0 | 0 |
| `internal/server` | `BenchmarkOptR707_StairsShape` | 100.5 | 0 | 0 |
| `internal/server` | `BenchmarkOptR707_ScaffoldingDistance` | 128.6 | 0 | 0 |
| `internal/server` | `BenchmarkOptR707_TripwireLine` | 1057 | 2248 | 15 |
| `internal/server` | `BenchmarkOptR707_OpenablesRefresh` | 1108 | 0 | 0 |
| `internal/server` | `BenchmarkOptR707_TargetBlock` | 265.3 | 0 | 0 |
| `internal/server` | `BenchmarkOptR707_DripstoneSupport` | 100.1 | 0 | 0 |
| `internal/server` | `BenchmarkOptR707_Vines` | 15.27 | 0 | 0 |
| `internal/server` | `BenchmarkOptR708_ParseStoragePath` | 13.40 | 0 | 0 |
| `internal/server` | `BenchmarkOptR708_StorageGetPath` | 52.62 | 0 | 0 |
| `internal/server` | `BenchmarkOptR708_StorageModifyPath_PrependInsert` | 157.0 | 312 | 6 |
| `internal/server` | `BenchmarkOptR708_ParseStorageSNBT` | 821.8 | 1016 | 16 |
| `internal/server` | `BenchmarkOptR708_FormatStorageSNBT` | 585.3 | 520 | 8 |
| `internal/server` | `BenchmarkOptR708_ParseFunctionFile` | 1611 | 8576 | 5 |
| `internal/server` | `BenchmarkOptR708_ExpandFunctionMacroLine` | 84.62 | 48 | 1 |
| `internal/server` | `BenchmarkOptR708_NormalizeFunctionID` | 90.10 | 48 | 2 |
| `internal/server` | `BenchmarkOptR708_FormatScoreboardEntityUUID` | 22.07 | 48 | 1 |
| `internal/server` | `BenchmarkOptR708_ExecuteCommand_Chain` | 747.9 | 1096 | 18 |
| `internal/server` | `BenchmarkOptR709_RemoteIP` | 34.48 | 48 | 2 |
| `internal/server` | `BenchmarkOptR709_StatusPlayerID` | 24.47 | 48 | 1 |
| `internal/server` | `BenchmarkOptR709_EncodeStatusJSON` | 234.9 | 576 | 1 |
| `internal/server` | `BenchmarkOptR709_EncodeStatusResponse` | 27.82 | 176 | 1 |
| `internal/server` | `BenchmarkOptR709_ExtractSignedCommandArguments` | 39.33 | 36 | 0 |
| `internal/server` | `BenchmarkOptR709_ChatLastSeenApplyUpdateNoChecksum` | 245.6 | 1120 | 12 |
| `internal/server` | `BenchmarkOptR709_RingPercentiles` | 8647 | 0 | 0 |
| `internal/server` | `BenchmarkOptR709_RenderMapLocked` | 315660 | 0 | 0 |
| `internal/server` | `BenchmarkOptR709_TimelineFloatAt` | 63.32 | 16 | 1 |
| `internal/server` | `BenchmarkOptR709_TimelineStringAt` | 55.27 | 0 | 0 |
| `internal/server` | `BenchmarkOptR709_ParseDimensionName` | 2.141 | 0 | 0 |
| `internal/server` | `BenchmarkOptR709_ForceLoadSnapshotEmpty` | 10.59 | 0 | 0 |
| `internal/server` | `BenchmarkOptR710_StatsAwardAndMovement` | 94.29 | 24 | 1 |
| `internal/server` | `BenchmarkOptR710_StatsRegistryID` | 48.31 | 0 | 0 |
| `internal/server` | `BenchmarkOptR710_TeamsLookupAndColor` | 44.04 | 0 | 0 |
| `internal/server` | `BenchmarkOptR710_ScoreboardCriteriaEmpty` | 9.529 | 0 | 0 |
| `internal/server` | `BenchmarkOptR710_ScoreboardCriteriaNormalize` | 59.10 | 32 | 1 |
| `internal/server` | `BenchmarkOptR710_ScoreboardCriteriaTick` | 527.9 | 720 | 8 |
| `internal/server` | `BenchmarkOptR710_VaultState` | 3.132 | 0 | 0 |
| `internal/server` | `BenchmarkOptR710_VaultTickIdle` | 11.97 | 0 | 0 |
| `internal/server` | `BenchmarkOptR710_LootTagMatch` | 50.21 | 24 | 1 |
| `internal/server` | `BenchmarkOptR710_StructureSpawnChecks` | 852.5 | 0 | 0 |
| `internal/server` | `BenchmarkOptR710_FishingLootRoll` | 59.43 | 6 | 0 |
| `internal/server` | `BenchmarkOptR710_FishingRodHeld` | 14.33 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_ResetAIContext` | 30.63 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_SkeletonTarget` | 1.854 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_SpiderTargetDay` | 1.659 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_CreeperTarget` | 1.849 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_EndermanCanSurvive` | 35.24 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_EndermanLeaveBlockSkip` | 1.854 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_BreezeCanLongJump` | 193.4 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_DragonOrbitStep` | 15.98 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_WardenIdleSniffFinish` | 10.28 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_ZombieEggBreakNoEgg` | 284.6 | 0 | 0 |
| `internal/server` | `BenchmarkOptR803_FrogIdleTick` | 10339 | 6360 | 33 |
| `internal/server` | `BenchmarkOptR804_SpawnerPredicates` | 10.48 | 0 | 0 |
| `internal/server` | `BenchmarkOptR804_RailDesiredShape` | 276.4 | 0 | 0 |
| `internal/server` | `BenchmarkOptR804_RailStatePredicates` | 4.245 | 0 | 0 |
| `internal/server` | `BenchmarkOptR804_CopperOxidationTarget` | 28106 | 0 | 0 |
| `internal/server` | `BenchmarkOptR804_CoralPredicates` | 9.596 | 0 | 0 |
| `internal/server` | `BenchmarkOptR804_CandleCakeLitOf` | 10.30 | 0 | 0 |
| `internal/server` | `BenchmarkOptR804_MossBoneMeal` | 109406 | 729 | 45 |
| `internal/server` | `BenchmarkOptR804_ComposterStateOps` | 12.95 | 0 | 0 |
| `internal/server` | `BenchmarkOptR804_RedstoneF42Bell` | 3.974 | 0 | 0 |
| `internal/server` | `BenchmarkOptR804_SpecialSupportAround` | 377.6 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_FoodConsumeProfile` | 7.078 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_UpdateEatingIdle` | 9.132 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_EncodeEquipmentPacket` | 94.23 | 48 | 1 |
| `internal/server` | `BenchmarkOptR805_EquipmentAttributeModifiers` | 129.4 | 512 | 1 |
| `internal/server` | `BenchmarkOptR805_BroadcastPlayerRemove` | 9.502 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_TickSleepNight` | 13.08 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_ValidBedSpawn` | 100.4 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_TickPotionClouds` | 15.27 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_PotionDistanceSqToBox` | 1.849 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_AxolotlBucketEntityData` | 50.31 | 64 | 3 |
| `internal/server` | `BenchmarkOptR805_PowderSnowCauldronLevel` | 2.089 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_PaintingVariantDimensions` | 2.715 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_PaintingSupportState` | 0.2418 | 0 | 0 |
| `internal/server` | `BenchmarkOptR805_ChoosePaintingVariant` | 11589 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_IsSpearStack` | 19.47 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_SpearTargetInCone` | 0.1110 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_EndermanHoldableAndCarry` | 22.13 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_SilverfishCanHide` | 117078 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_AllayJukeboxPlayingNear` | 1188 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_WanderingTraderFindByHexUUID` | 84.96 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_DisplayMetadataPacket` | 85.27 | 128 | 1 |
| `internal/server` | `BenchmarkOptR806_DriedGhastStateLookup` | 2.899 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_TickDriedGhastsIdle` | 9.118 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_TickEyeOfEnders` | 45.68 | 0 | 0 |
| `internal/server` | `BenchmarkOptR806_MobEquipmentPacketAndCanPickUp` | 62.39 | 32 | 2 |
| `internal/server` | `BenchmarkOptR806_MobVariantsWoolAndDyeMix` | 0.9572 | 0 | 0 |
| `internal/server` | `BenchmarkOptR807_SpecialCrafting_Miss` | 154.6 | 0 | 0 |
| `internal/server` | `BenchmarkOptR807_SpecialCrafting_ArmorDye` | 172.2 | 100 | 4 |
| `internal/server` | `BenchmarkOptR807_SpecialCrafting_FireworkStar` | 284.7 | 104 | 3 |
| `internal/server` | `BenchmarkOptR807_DyeColorOf` | 13.56 | 0 | 0 |
| `internal/server` | `BenchmarkOptR807_SignStripFormatting` | 45.10 | 48 | 1 |
| `internal/server` | `BenchmarkOptR807_AnvilMergeEnchantments` | 82.64 | 48 | 1 |
| `internal/server` | `BenchmarkOptR807_AnvilFilterName` | 3.501 | 0 | 0 |
| `internal/server` | `BenchmarkOptR807_GrindstoneMergeItems` | 90.90 | 48 | 2 |
| `internal/server` | `BenchmarkOptR807_EnchantingResults` | 249.6 | 160 | 2 |
| `internal/server` | `BenchmarkOptR807_GenerateWanderingTraderOffers` | 658.1 | 2688 | 1 |
| `internal/server` | `BenchmarkOptR807_GenerateVillagerOffers` | 1301 | 3080 | 2 |
| `internal/server` | `BenchmarkOptR807_ParseDatapackRecipeJSON` | 3749 | 2256 | 36 |
| `internal/server` | `BenchmarkOptR808_CommandArguments` | 5.869 | 0 | 0 |
| `internal/server` | `BenchmarkOptR808_SplitFillArgs` | 169.3 | 160 | 1 |
| `internal/server` | `BenchmarkOptR808_SplitSummonFields` | 160.2 | 80 | 1 |
| `internal/server` | `BenchmarkOptR808_ParseBlockStateProps` | 201.1 | 400 | 3 |
| `internal/server` | `BenchmarkOptR808_ParseSelectorFloatRange` | 71.36 | 32 | 1 |
| `internal/server` | `BenchmarkOptR808_CommandEditDistance` | 118.3 | 0 | 0 |
| `internal/server` | `BenchmarkOptR808_HasPrefixFoldASCII` | 2244 | 0 | 0 |
| `internal/server` | `BenchmarkOptR808_UUIDHexRoundTrip` | 29.45 | 16 | 1 |
| `internal/server` | `BenchmarkOptR809_DataFormatAndLookup` | 5498 | 6640 | 102 |
| `internal/server` | `BenchmarkOptR809_NestedSNBT` | 1375 | 1400 | 20 |
| `internal/server` | `BenchmarkOptR809_MacroWithStorage` | 642.7 | 470 | 9 |
| `internal/server` | `BenchmarkOptR809_AdvancementPacket` | 18289 | 18120 | 322 |
| `internal/server` | `BenchmarkOptR809_AdvancementTriggers` | 8355 | 4368 | 72 |
| `internal/server` | `BenchmarkOptR810_RateLimitAllow` | 18.37 | 0 | 0 |
| `internal/server` | `BenchmarkOptR810_RateLimitRemoteIPKey` | 11.90 | 8 | 0 |
| `internal/server` | `BenchmarkOptR810_PrometheusRender` | 3190 | 16720 | 7 |
| `internal/server` | `BenchmarkOptR810_BossBarSync` | 148.7 | 112 | 1 |
| `internal/server` | `BenchmarkOptR810_WorldBorderTickDamage` | 8.636 | 0 | 0 |
| `internal/server` | `BenchmarkOptR810_IdleAdvanceNoop` | 21.35 | 0 | 0 |
| `internal/server` | `BenchmarkOptR810_SnapshotList` | 27337 | 11193 | 90 |
| `internal/server` | `BenchmarkOptR810_WindowValidate` | 90.52 | 0 | 0 |
| `internal/server` | `BenchmarkOptR810_QueryHandshakeAndVerify` | 1138 | 1632 | 24 |
| `internal/server` | `BenchmarkOptR810_QueryBasicStat` | 84.84 | 64 | 1 |
| `internal/server` | `BenchmarkOptR810_RCONReadWrite` | 93.57 | 564 | 4 |
| `internal/server` | `BenchmarkOptR810_ChatKeyVerify` | 18246 | 1376 | 9 |
| `internal/server` | `BenchmarkOptR902_TickDeferredLightIdle` | 3.331 | 0 | 0 |
| `internal/server` | `BenchmarkOptR902_PendingLightResendCount` | 0.1865 | 0 | 0 |
| `internal/server` | `BenchmarkOptR902_DrainLightResendBatchIntoEmpty` | 1.441 | 0 | 0 |
| `internal/server` | `BenchmarkOptR902_EnqueueAndDrainLightResend` | 650.1 | 0 | 0 |
| `internal/server` | `BenchmarkOptR902_FlushMobTrailingPacketsIdle` | 3.087 | 0 | 0 |
| `internal/server` | `BenchmarkOptR902_VanillaPlayerFilePath` | 110.6 | 112 | 2 |
| `internal/server` | `BenchmarkOptR902_VanillaCriterionCompleted` | 93.32 | 16 | 1 |
| `internal/server` | `BenchmarkOptR902_ScoreboardDisplayJSON` | 167.4 | 80 | 4 |
| `internal/server` | `BenchmarkOptR902_ScoreboardDisplayFromJSONPlain` | 2.266 | 0 | 0 |
| `internal/server` | `BenchmarkOptR902_ForgetRareScanEmpty` | 21.53 | 0 | 0 |
| `internal/server` | `BenchmarkOptR903_TickGoalSelector` | 28.22 | 0 | 0 |
| `internal/server` | `BenchmarkOptR903_TargetPriorityLookup` | 0.4125 | 0 | 0 |
| `internal/server` | `BenchmarkOptR903_SelectAITargetPlayerIdle` | 1.145 | 0 | 0 |
| `internal/server` | `BenchmarkOptR903_IllusionerIdleAndMemory` | 0.4333 | 0 | 0 |
| `internal/server` | `BenchmarkOptR903_SlimeAssetCache` | 0.6356 | 0 | 0 |
| `internal/server` | `BenchmarkOptR903_WitchSplashPotionCache` | 0.6199 | 0 | 0 |
| `internal/server` | `BenchmarkOptR904_MobInteractIsItem` | 6.568 | 0 | 0 |
| `internal/server` | `BenchmarkOptR904_PlayerWearsGoldArmor` | 57.51 | 0 | 0 |
| `internal/server` | `BenchmarkOptR904_TickShulkerBulletsIdle` | 12.85 | 0 | 0 |
| `internal/server` | `BenchmarkOptR904_TickPlayerCombatIdle` | 2.060 | 0 | 0 |
| `internal/server` | `BenchmarkOptR904_WardenSonicBoomDamageTypeID` | 1.211 | 0 | 0 |
| `internal/server` | `BenchmarkOptR904_DragonDeathTick` | 67.48 | 72 | 2 |
| `internal/server` | `BenchmarkOptR904_NearestRaiderPrey` | 435.9 | 64 | 1 |
| `internal/server` | `BenchmarkOptR904_JohnnyPreyLocked` | 434.2 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_SaplingTreeSpecFor` | 39.64 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_MegaTreeBlocks` | 2195 | 16320 | 8 |
| `internal/server` | `BenchmarkOptR905_LeafStateFlags` | 3.194 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_MegaMushroomSpecFor` | 16.52 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_TurtleEggStateInfo` | 2.058 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_ChorusIsState` | 13.19 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_SugarCaneState` | 3.213 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_KelpAge` | 2.057 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_CactusAge` | 2.056 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_GlowLichenStateForFace` | 15.51 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_CopperScrapeName` | 63.73 | 56 | 2 |
| `internal/server` | `BenchmarkOptR905_MovingPistonBlockState` | 12.38 | 0 | 0 |
| `internal/server` | `BenchmarkOptR905_MergeFarmSimBoxes` | 31.75 | 0 | 0 |
| `internal/server` | `BenchmarkOptR906_NoteBlockInstrument` | 13.42 | 0 | 0 |
| `internal/server` | `BenchmarkOptR906_IsNoteBlockState` | 0.8755 | 0 | 0 |
| `internal/server` | `BenchmarkOptR906_ShelfStateOf` | 4.649 | 0 | 0 |
| `internal/server` | `BenchmarkOptR906_EncodeShelfBlockEntityData` | 42.35 | 144 | 1 |
| `internal/server` | `BenchmarkOptR906_BrushDustedOf` | 16.54 | 0 | 0 |
| `internal/server` | `BenchmarkOptR906_HeadBlockLookup` | 136.3 | 0 | 0 |
| `internal/server` | `BenchmarkOptR906_OpenableSoundGroupOf` | 4.098 | 0 | 0 |
| `internal/server` | `BenchmarkOptR906_TickOminousItemSpawnersEmpty` | 13.05 | 0 | 0 |
| `internal/server` | `BenchmarkOptR906_IsOperatorBlockEntityType` | 2.893 | 0 | 0 |
| `internal/server` | `BenchmarkOptR907_SplitCommandTokens` | 402.1 | 1200 | 15 |
| `internal/server` | `BenchmarkOptR907_SplitCommandTokensQuoted` | 254.9 | 312 | 8 |
| `internal/server` | `BenchmarkOptR907_ParseCommandPositionRelative` | 86.98 | 0 | 0 |
| `internal/server` | `BenchmarkOptR907_ParseCommandPositionLocal` | 96.18 | 0 | 0 |
| `internal/server` | `BenchmarkOptR907_ParseDataNumericValue` | 22.24 | 0 | 0 |
| `internal/server` | `BenchmarkOptR907_ParsePackMeta` | 2656 | 1608 | 46 |
| `internal/server` | `BenchmarkOptR907_SplitDatapackResourcePath` | 46.68 | 64 | 1 |
| `internal/server` | `BenchmarkOptR907_IsValidDatapackID` | 43.62 | 0 | 0 |
| `internal/server` | `BenchmarkOptR907_ParseSimpleSNBT` | 399.5 | 528 | 4 |
| `internal/server` | `BenchmarkOptR907_SpecialBookDisplays` | 3275 | 16144 | 129 |
| `internal/server` | `BenchmarkOptR908_NormalizeStopwatchID` | 63.62 | 45 | 1 |
| `internal/server` | `BenchmarkOptR908_NormalizeBossBarID` | 28.57 | 13 | 0 |
| `internal/server` | `BenchmarkOptR908_ParseWaypointHexColor` | 7.827 | 0 | 0 |
| `internal/server` | `BenchmarkOptR908_ParseAttributeCommandName` | 24.31 | 5 | 0 |
| `internal/server` | `BenchmarkOptR908_ParseAttributeModifierID` | 192.8 | 184 | 7 |
| `internal/server` | `BenchmarkOptR908_ItemReplaceEntitySlot` | 17.40 | 0 | 0 |
| `internal/server` | `BenchmarkOptR908_CommandItemLabel` | 66.03 | 40 | 2 |
| `internal/server` | `BenchmarkOptR908_SpreadPlayersFarEnough` | 18.51 | 0 | 0 |
| `internal/server` | `BenchmarkOptR908_ParseRandomRange` | 23.00 | 0 | 0 |
| `internal/server` | `BenchmarkOptR908_ParseBossBarColorOverlay` | 22.10 | 4 | 0 |
| `internal/server` | `BenchmarkOptR909_ParticleRegistryLookup` | 4.821 | 0 | 0 |
| `internal/server` | `BenchmarkOptR909_PlaySoundLevelsAndResolve` | 50.48 | 0 | 0 |
| `internal/server` | `BenchmarkOptR909_FXBlockSoundGroupCached` | 19.47 | 0 | 0 |
| `internal/server` | `BenchmarkOptR909_FXContainerSoundName` | 7.178 | 0 | 0 |
| `internal/server` | `BenchmarkOptR909_DialogInlineNBT` | 57.05 | 192 | 2 |
| `internal/server` | `BenchmarkOptR909_DialogTemplateSingle` | 518.4 | 2512 | 7 |
| `internal/server` | `BenchmarkOptR909_ScoreboardDisplayComponent` | 15.80 | 16 | 1 |
| `internal/server` | `BenchmarkOptR909_FramePackets` | 95.59 | 224 | 5 |
| `internal/server` | `BenchmarkOptR909_StoredRecipeOverrides` | 234.5 | 384 | 4 |
| `internal/server` | `BenchmarkOptR909_CommandTagMatches` | 11.64 | 0 | 0 |
| `internal/server` | `BenchmarkOptR910_FormatUUIDDashed` | 26.24 | 48 | 1 |
| `internal/server` | `BenchmarkOptR910_ParseUndashedUUID` | 27.38 | 0 | 0 |
| `internal/server` | `BenchmarkOptR910_NormalizeIP` | 75.01 | 48 | 2 |
| `internal/server` | `BenchmarkOptR910_ValidateStrictJSON` | 1308 | 1056 | 38 |
| `internal/server` | `BenchmarkOptR910_CodeOfConductSelect` | 108.2 | 64 | 1 |
| `internal/server` | `BenchmarkOptR910_MSMPOpenRPCSchema` | 0.7109 | 0 | 0 |
| `internal/server` | `BenchmarkOptR910_MSMPDecodeBoolParam` | 131.9 | 32 | 2 |
| `internal/server` | `BenchmarkOptR910_ResourcePackDisconnectCached` | 1.355 | 0 | 0 |
| `internal/server` | `BenchmarkTryPrecipitationNoSnow` | 31.37 | 0 | 0 |
| `internal/server` | `BenchmarkTickPrecipitationClear` | 0.8542 | 0 | 0 |
| `internal/server` | `BenchmarkWeatherTick` | 15.80 | 0 | 0 |
| `internal/server` | `BenchmarkWeatherTickTransition` | 25.19 | 0 | 0 |
| `internal/server` | `BenchmarkAgentStepObserve` | 6329 | 257 | 1 |
| `internal/server` | `BenchmarkHeadlessStep1000` | 3934480 | 1362 | 51 |
| `internal/server` | `BenchmarkHeadlessRestoreSnapshot` | 381.3 | 0 | 0 |
| `internal/server` | `BenchmarkRegionSchedulerParallel100Players/serial_1w` | 53249 | 0 | 0 |
| `internal/server` | `BenchmarkRegionSchedulerParallel100Players/parallel_gomaxprocs` | 17321 | 243 | 15 |
| `internal/world` | `BenchmarkSavePayloadsCoalesced16` | 30258 | 3275 | 44 |
| `internal/world` | `BenchmarkSavePayloadsSeparate16` | 247667 | 30415 | 464 |
| `internal/world` | `BenchmarkAsyncFlushEnqueue` | 10.95 | 0 | 0 |
| `internal/world` | `BenchmarkFlushDirtyChunkSync` | 21559 | 2502 | 32 |
| `internal/world` | `BenchmarkFlatGenerateChunk` | 213.2 | 1480 | 4 |
| `internal/world` | `BenchmarkEncodeChunkDataPacket` | 18215 | 131568 | 1 |
| `internal/world` | `BenchmarkAppendChunkDataPacketReuse` | 7160 | 0 | 0 |
| `internal/world` | `BenchmarkEncodeChunkPayload` | 8785 | 106496 | 1 |
| `internal/world` | `BenchmarkEncodeCompressedChunkPayload` | 3960 | 75 | 1 |
| `internal/world` | `BenchmarkFindPath` | 14096 | 577 | 1 |
| `internal/world` | `BenchmarkFindPathUnreachable` | 42239 | 5 | 0 |
| `internal/world` | `BenchmarkSaveChunkPayload` | 15534 | 1803 | 29 |
| `internal/world` | `BenchmarkLoadChunkPayload` | 4767 | 1979 | 10 |
| `internal/world` | `BenchmarkCollides` | 26.89 | 0 | 0 |
| `internal/world` | `BenchmarkClipMove` | 32.29 | 0 | 0 |
| `internal/world` | `BenchmarkComputeLocalLightFlat` | 85572 | 127657 | 6 |
| `internal/world` | `BenchmarkLoadChunkPayloadDecode` | 7806 | 50712 | 6 |
| `internal/world` | `BenchmarkEncodeChunkPayloadReuse` | 912.3 | 0 | 0 |
| `internal/world` | `BenchmarkComputeLocalLightVanilla` | 22895 | 73822 | 2 |
| `internal/world` | `BenchmarkComputeLocalLightOverhangAndGlowstone` | 143283 | 143200 | 8 |
| `internal/world` | `BenchmarkSeedChunkBoundaryLight` | 43858 | 13 | 0 |
| `internal/world` | `BenchmarkChunkEnsureLightVanilla` | 44911452 | 10492408 | 67983 |
| `internal/world` | `BenchmarkCollidesTerrain` | 57.50 | 0 | 0 |
| `internal/world` | `BenchmarkClipMoveTerrain` | 61.69 | 0 | 0 |
| `internal/world` | `BenchmarkSurfaceBelow` | 56.90 | 0 | 0 |
| `internal/world` | `BenchmarkHasLoadedFluid` | 133.9 | 0 | 0 |
| `internal/world` | `BenchmarkAppendPackedIndices` | 5123 | 0 | 0 |
| `internal/world` | `BenchmarkAppendBiomesMulti` | 168.2 | 0 | 0 |
| `internal/world` | `BenchmarkOptR5StorageCodecRoundTrip` | 14585 | 2424 | 3 |
| `internal/world` | `BenchmarkOptR5DecodeBlockEntities` | 7161 | 6944 | 27 |
| `internal/world` | `BenchmarkOptR5AppendBlockEntityPacketData` | 529.8 | 0 | 0 |
| `internal/world` | `BenchmarkOptR5BlendChunkSeams` | 83409 | 2568 | 8 |
| `internal/world` | `BenchmarkOptR5MemorySnapshotRestore` | 18119 | 81920 | 128 |
| `internal/world` | `BenchmarkDimensionLookups/SeaLevel` | 0.8327 | 0 | 0 |
| `internal/world` | `BenchmarkDimensionLookups/DimensionSettings` | 2.883 | 0 | 0 |
| `internal/world` | `BenchmarkDimensionLookups/TypeID` | 0.8237 | 0 | 0 |
| `internal/world` | `BenchmarkDimensionLookups/ParseDimension` | 12.36 | 0 | 0 |
| `internal/world` | `BenchmarkPrecipitation/PrecipitationAt` | 0.1233 | 0 | 0 |
| `internal/world` | `BenchmarkPrecipitation/HeightAdjustedTemperature` | 0.1129 | 0 | 0 |
| `internal/world` | `BenchmarkPrecipitation/PrecipitationAtY` | 0.1130 | 0 | 0 |
| `internal/world` | `BenchmarkSpawnGroundY` | 388.5 | 0 | 0 |
| `internal/world` | `BenchmarkOptR702_BlockEntityFromVanilla` | 67.10 | 133 | 0 |
| `internal/world` | `BenchmarkOptR702_VanillaChunkSnapshot` | 134511 | 6574 | 2 |
| `internal/world` | `BenchmarkFindPath3DOpenVolume` | 181157 | 56 | 0 |
| `internal/world` | `BenchmarkFindPath3DObstacleWall` | 501647 | 168 | 0 |
| `internal/world` | `BenchmarkFindPath3DFlat` | 3139 | 384 | 1 |
| `internal/world` | `BenchmarkFindPath3DFlatWithCosts` | 9862 | 385 | 1 |
| `internal/world` | `BenchmarkWorldPrefetch49` | 1036544036 | 136503160 | 119928 |
| `internal/world` | `BenchmarkWorldPrefetch256/low` | 12990892278 | 1135119424 | 958739 |
| `internal/world` | `BenchmarkWorldPrefetch256/high` | 2483984686 | 703386320 | 419951 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/overworld` | 1014560084 | 121410976 | 72012 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/nether` | 698090414 | 249771740 | 60923 |
| `internal/world` | `BenchmarkWorldPrefetchDimensions/end` | 78421460 | 55820410 | 17880 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/overworld` | 270484950 | 67883234 | 63052 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/nether` | 257625485 | 247141786 | 52816 |
| `internal/world` | `BenchmarkWorldPrefetchHighPerformance/end` | 25785653 | 44320323 | 9466 |
| `internal/world` | `BenchmarkVanillaGeneratorChunk` | 50515459 | 2872644 | 3726 |
| `internal/world` | `BenchmarkR4BlockStatePositions` | 4282 | 3048 | 6 |
| `internal/world` | `BenchmarkR4BlockStatePositionsInRadius` | 1810 | 1444 | 4 |
| `internal/world` | `BenchmarkR4ChunkBlockStatePositions` | 450.4 | 80 | 1 |
| `internal/world` | `BenchmarkR4ChunkBlockStatePositionsDirect16` | 6545 | 55 | 1 |
| `internal/world` | `BenchmarkR4ChunkBlockStatePositionsUniform` | 10231 | 98315 | 1 |
| `internal/world` | `BenchmarkR4BlockBoxNoLoad` | 477.5 | 0 | 0 |
| `internal/world` | `BenchmarkR4BlockAtNoLoad` | 31.66 | 0 | 0 |
| `internal/world` | `BenchmarkR4BlockAt` | 32.49 | 0 | 0 |
| `internal/world` | `BenchmarkR4SetBlockLoaded` | 82.51 | 0 | 0 |
| `internal/world` | `BenchmarkR4PrefetchCached` | 413.8 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkAquiferFillChunk` | 9485924 | 1466 | 1 |
| `internal/world/vanilla` | `BenchmarkBiomeTreeQuery/tree` | 1440 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkBiomeTreeQuery/linear` | 29336 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkBlendedNoiseValue` | 366.8 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkSamplerFillChunk` | 6944520 | 926 | 1 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkWarm` | 99084913 | 9837536 | 4550 |
| `internal/world/vanilla` | `BenchmarkGenerateChunk` | 144919794 | 13396459 | 7594 |
| `internal/world/vanilla` | `BenchmarkNormalNoiseValue` | 229.8 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkImprovedNoise` | 12.54 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR603ParseNode` | 12841 | 8009 | 123 |
| `internal/world/vanilla` | `BenchmarkOptR603OrderTerrainFluids` | 18587 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR603TerrainFluidLevelAndPlace` | 176.8 | 336 | 2 |
| `internal/world/vanilla` | `BenchmarkOptR603DecodeNBTRaw` | 33196 | 93568 | 1216 |
| `internal/world/vanilla` | `BenchmarkOptR603DecodeNBTGzip` | 51777 | 125596 | 1272 |
| `internal/world/vanilla` | `BenchmarkOptR603BlockEntityFromNBT` | 787.0 | 112 | 7 |
| `internal/world/vanilla` | `BenchmarkOptR603LootItems` | 434.6 | 406 | 8 |
| `internal/world/vanilla` | `BenchmarkOptR603RefreshTemplateShape` | 235.2 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR604Geode` | 1319489 | 205180 | 14 |
| `internal/world/vanilla` | `BenchmarkOptR604DripstoneCluster` | 54939 | 203160 | 2 |
| `internal/world/vanilla` | `BenchmarkOptR604LargeDripstone` | 51379 | 203160 | 2 |
| `internal/world/vanilla` | `BenchmarkOptR604SculkPatch` | 43799 | 203160 | 2 |
| `internal/world/vanilla` | `BenchmarkOptR604RootSystem` | 57435 | 204405 | 18 |
| `internal/world/vanilla` | `BenchmarkOptR604Coral` | 27460 | 203161 | 2 |
| `internal/world/vanilla` | `BenchmarkOptR604RotatedStateProvider` | 10.23 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR605BuildFortress` | 60279 | 87631 | 266 |
| `internal/world/vanilla` | `BenchmarkOptR605PlaceFortress` | 67158 | 73418 | 10 |
| `internal/world/vanilla` | `BenchmarkOptR605PlaceMonument` | 107232 | 203163 | 2 |
| `internal/world/vanilla` | `BenchmarkOptR605PlaceScattered` | 673901 | 237611 | 202 |
| `internal/world/vanilla` | `BenchmarkOptR605NetherExact` | 3594 | 528 | 3 |
| `internal/world/vanilla` | `BenchmarkOptR703_MansionGrid` | 5060 | 4896 | 2 |
| `internal/world/vanilla` | `BenchmarkOptR703_MansionBuild` | 168059 | 834105 | 572 |
| `internal/world/vanilla` | `BenchmarkOptR703_MansionFoundation` | 8413 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR703_MansionRotateBlock` | 119.6 | 251 | 1 |
| `internal/world/vanilla` | `BenchmarkOptR703_EndCityBuild` | 32745 | 193279 | 69 |
| `internal/world/vanilla` | `BenchmarkOptR703_RuinedPortalPlace` | 38916 | 15840 | 5 |
| `internal/world/vanilla` | `BenchmarkOptR703_AdaptTerrain` | 2669 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR703_EndSpikesPlace` | 16011 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR703_EndIslandsValue` | 8210 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR704_TemplateEntitySNBT` | 1726 | 824 | 25 |
| `internal/world/vanilla` | `BenchmarkOptR704_DataNoiseSetting` | 20.56 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR704_DataDimensionType` | 26.52 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR704_DataBiomeClimates` | 668.6 | 4952 | 4 |
| `internal/world/vanilla` | `BenchmarkOptR704_PoolAliasesResolve` | 60.19 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR704_MonumentSnapshotRestore` | 8950 | 15488 | 61 |
| `internal/world/vanilla` | `BenchmarkOptR704_MonumentPlaceChunk` | 94408 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR704_SpecialBlockBuilder` | 42237 | 66240 | 12 |
| `internal/world/vanilla` | `BenchmarkOptR704_OceanRuinPlaceChunk` | 49511 | 66256 | 50 |
| `internal/world/vanilla` | `BenchmarkOptR802_NoiseRegistryHit` | 7.983 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR802_StructureKey` | 22.61 | 24 | 1 |
| `internal/world/vanilla` | `BenchmarkOptR802_FillPieceBox` | 3822 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkOptR802_TemplateNames` | 2117 | 20480 | 1 |
| `internal/world/vanilla` | `BenchmarkOptR802_StructureNames` | 82.11 | 576 | 1 |
| `internal/world/vanilla` | `BenchmarkOptR802_TemplatePoolNames` | 357.0 | 3072 | 1 |
| `internal/world/vanilla` | `BenchmarkOptR802_BlockChanges` | 2946 | 13568 | 1 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/SingleChunk_Serial_1Worker` | 402251961 | 78025048 | 559813 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/SingleChunk_RegionPool` | 294746990 | 18416562 | 21472 |
| `internal/world/vanilla` | `BenchmarkRegionWorkerAB/GenerateRegion_BatchPool` | 275469333 | 23689272 | 22194 |
| `internal/world/vanilla` | `BenchmarkNoiseRegistryLookup` | 7.907 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkRouterFillChunk` | 7990769 | 10918 | 0 |
| `internal/world/vanilla` | `BenchmarkRouterSolidColumn` | 381208 | 46 | 0 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkSequential` | 40342224 | 3657455 | 5311 |
| `internal/world/vanilla` | `BenchmarkGenerateBaseChunk` | 7325499 | 1054604 | 3008 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkSequentialNoStructures` | 37698545 | 3123295 | 2944 |
| `internal/world/vanilla` | `BenchmarkGenerateChunkRings` | 40050088 | 5809063 | 3062 |
| `internal/world/vanilla` | `BenchmarkTemplateRuleProcessor` | 10456 | 22016 | 192 |
| `internal/world/vanilla` | `BenchmarkGravityHeightmapQuery` | 1128 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/WORLD_SURFACE_WG` | 540.4 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/OCEAN_FLOOR_WG` | 5699 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkChunkHeightmap/MOTION_BLOCKING_NO_LEAVES` | 3476 | 0 | 0 |
| `internal/world/vanilla` | `BenchmarkEncodeGeneratedChunkPayload` | 13803 | 139264 | 1 |
| `internal/world/vanilla` | `BenchmarkCompressGeneratedChunkPayload` | 209679 | 8388 | 1 |
| `pkg/gmcs` | `BenchmarkOptR802_EventBusEmitMove` | 7.595 | 0 | 0 |
| `pkg/gmcs` | `BenchmarkOptR802_EventBusEmitEmpty` | 0.7644 | 0 | 0 |
| `pkg/gmcs` | `BenchmarkOptR802_CommandDispatchHit` | 15.91 | 0 | 0 |
| `pkg/gmcs` | `BenchmarkOptR802_CommandDispatchMiss` | 22.59 | 0 | 0 |
| `pkg/gmcs` | `BenchmarkOptR802_SchedulerTickEmpty` | 0.7580 | 0 | 0 |
| `pkg/gmcs` | `BenchmarkOptR802_SchedulerTickSingleDue` | 12.01 | 0 | 0 |
| `tools/genregistries` | `BenchmarkOptR1009_WriteBlockFlags` | 958616 | 438616 | 4959 |
| `tools/genregistries` | `BenchmarkOptR1009_WriteOutput` | 2774543 | 787623 | 13003 |
| `tools/genregistries` | `BenchmarkOptR1009_WriteStaticIDs` | 869732 | 294964 | 4229 |
| `tools/genregistries` | `BenchmarkOptR1009_WriteItemComponents` | 2113907 | 653353 | 9857 |
| `tools/genregistries` | `BenchmarkOptR1009_WriteBlockShapes` | 3022574 | 1099773 | 17332 |
| `tools/genregistries` | `BenchmarkOptR1009_WritePlacementStates` | 5801387 | 714360 | 11010 |
| `tools/genregistries` | `BenchmarkOptR1009_ShapeKey` | 37.15 | 48 | 1 |
| `tools/genregistries` | `BenchmarkOptR1009_MatchRegistryPrefix` | 2.071 | 0 | 0 |
| `tools/genregistries` | `BenchmarkOptR1010_ResolveAndWriteRecipes` | 5276801 | 1378424 | 22240 |
| `tools/genregistries` | `BenchmarkOptR1010_WriteEnchants` | 1120973 | 393631 | 5750 |
| `tools/genregistries` | `BenchmarkOptR1010_WriteBlockPropertyStates` | 7505621 | 2058290 | 28094 |
| `tools/genregistries` | `BenchmarkOptR1010_WriteBlockStateNames` | 1392214 | 526829 | 6994 |
| `tools/genregistries` | `BenchmarkOptR1010_LoadAndWriteBlockMotion` | 186704 | 134036 | 699 |
| `tools/genregistries` | `BenchmarkOptR1010_WriteWaterloggedStates` | 1351880 | 592425 | 7394 |
| `tools/genregistries` | `BenchmarkOptR1010_LoadAndWriteBlockLight` | 2677934 | 1337886 | 14394 |
| `tools/genregistries` | `BenchmarkOptR1203_WriteBlockPropertyStates` | 2758865 | 592815 | 10379 |
| `tools/genregistries` | `BenchmarkOptR1203_WriteBlockStateNames` | 787028 | 294240 | 3895 |
| `tools/genregistries` | `BenchmarkOptR1203_WriteWaterloggedStates` | 1485111 | 667073 | 7141 |
| `tools/genregistries` | `BenchmarkOptR1203_WriteEnchants` | 760282 | 242910 | 3821 |
| `tools/genregistries` | `BenchmarkOptR1203_WritePlacementStates` | 5800069 | 714621 | 11010 |
| `tools/genregistries` | `BenchmarkOptR1302_ExpandItemRefs` | 3041 | 2424 | 7 |
| `tools/genregistries` | `BenchmarkOptR1302_SortedKeys` | 17148 | 4864 | 1 |
| `tools/genregistries` | `BenchmarkOptR1302_TagResolverPreserveOrder` | 5881 | 4896 | 9 |
| `tools/genregistries` | `BenchmarkOptR1302_TagResolverSorted` | 6383 | 4896 | 9 |
| `tools/genregistries` | `BenchmarkOptR1302_WriteBlockShapes` | 3027454 | 1099577 | 17332 |
| `tools/genregistries` | `BenchmarkOptR1302_ShapeKey` | 36.33 | 48 | 1 |
| `tools/mapconvert` | `BenchmarkOptR1103_BuildVanillaChunk` | 1038583 | 8272 | 55 |
| `tools/mapconvert` | `BenchmarkOptR1103_EncodeNBT` | 1955 | 3457 | 1 |
| `tools/mapconvert` | `BenchmarkOptR1103_DecodeNBT` | 3443 | 8724 | 69 |
| `tools/mapconvert` | `BenchmarkOptR1103_EncodePalette4` | 14315 | 3520 | 14 |
| `tools/mapconvert` | `BenchmarkOptR1103_EncodePalette32` | 14795 | 15904 | 107 |
| `tools/mapconvert` | `BenchmarkOptR1103_PackIndices/4bit` | 1084 | 2048 | 1 |
| `tools/mapconvert` | `BenchmarkOptR1103_PackIndices/5bit` | 1398 | 3072 | 1 |
| `tools/mapconvert` | `BenchmarkOptR1103_DecodeVanillaChunk` | 210268 | 4640 | 11 |
| `tools/mapconvert` | `BenchmarkOptR1103_SignTextNBT` | 455.7 | 616 | 13 |
| `tools/mapconvert` | `BenchmarkOptR1203_ReadRegion` | 100440 | 65740 | 57 |
| `tools/mapconvert` | `BenchmarkOptR1203_WriteRegion` | 128429 | 1644 | 17 |
| `tools/mapconvert` | `BenchmarkOptR1203_ListRegions` | 15115 | 12574 | 175 |
| `tools/mapconvert` | `BenchmarkOptR1203_ZlibCompress` | 13189 | 416 | 1 |
| `tools/mapconvert` | `BenchmarkOptR901_BuildVanillaChunk` | 1037530 | 8272 | 55 |
| `tools/mapconvert` | `BenchmarkOptR901_EncodeNBT` | 1910 | 3458 | 1 |
| `tools/mapconvert` | `BenchmarkOptR901_DecodeNBT` | 3422 | 8724 | 69 |
| `tools/mapconvert` | `BenchmarkOptR901_ConvertVanillaChunk` | 210839 | 4640 | 11 |
| `tools/mapconvert` | `BenchmarkOptR901_RegionRoundTrip` | 184081 | 42470 | 48 |
| `tools/mapconvert` | `BenchmarkOptR901_EncodePalette` | 14265 | 3520 | 14 |
| `tools/vancmp` | `BenchmarkOptR1008_DecompressZlib` | 33880 | 67160 | 45 |
| `tools/vancmp` | `BenchmarkOptR1008_DecodeChunk` | 582854 | 2038051 | 908 |
| `tools/vancmp` | `BenchmarkOptR1008_DecodeChunkLeafDistances` | 571756 | 2038069 | 909 |
| `tools/vancmp` | `BenchmarkOptR1008_DecodeChunkBiomeAt` | 2353 | 152 | 6 |
| `tools/vancmp` | `BenchmarkOptR1008_ReadRegion4Chunks` | 2755948 | 8349304 | 3701 |
| `tools/vancmp` | `BenchmarkOptR1008_ReadRegionBiomeAt` | 28893 | 1735 | 53 |

### 2.2 端到端三档内存 × 环境 × 玩家矩阵（2027-01-01）

环境与口径见 §1.3。表中 `join` 为成功进入世界数/请求数；`join p95` 来自
客户端记录的进入世界耗时 p95；Tick 指标为服务器 `/debug/metrics` 采样峰值；
RSS 为 1 秒采样峰值，CPU 峰值/均值为进程区间采样（100% = 1 逻辑核）。
本轮矩阵脚本在每个场景的临时配置中显式关闭 `connection_rate_limit`
（loopback 客户端共享同一 IP），因此所有场景均覆盖满员进入压力。

#### 1c1g（GOMAXPROCS=1, memory_limit_mib=1024）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 115ms | 0.13 ms | 0.51 ms | 1.52 ms | 31.72 ms | 0 | 212 MiB | 101.2/98.6% | 2143 | 3232.16 ms |
| low | 50 | 50/50 | 121ms | 0.23 ms | 0.87 ms | 11.80 ms | 31.83 ms | 0 | 234 MiB | 100.8/95.8% | 9403 | 7643.12 ms |
| low | 100 | 100/100 | 121ms | 0.38 ms | 11.68 ms | 13.12 ms | 22.00 ms | 0 | 274 MiB | 100.6/92.4% | 18422 | 5702.82 ms |
| low | 300 | 300/300 | 165ms | 1.35 ms | 15.42 ms | 53.99 ms | 207.77 ms | 13 | 326 MiB | 100.2/86.0% | 39253 | 11449.49 ms |
| low | 500 | 500/500 | 388ms | 3.04 ms | 37.35 ms | 142.45 ms | 708.78 ms | 34 | 511 MiB | 98.7/83.4% | 51097 | 18888.24 ms |
| mid | 10 | 10/10 | 117ms | 0.35 ms | 0.97 ms | 1.58 ms | 20.35 ms | 0 | 395 MiB | 101.3/98.2% | 4956 | 2296.28 ms |
| mid | 50 | 50/50 | 120ms | 0.42 ms | 1.22 ms | 12.28 ms | 31.91 ms | 0 | 361 MiB | 100.6/95.6% | 21917 | 2652.97 ms |
| mid | 100 | 100/100 | 122ms | 0.56 ms | 1.54 ms | 13.60 ms | 32.11 ms | 0 | 377 MiB | 100.2/92.1% | 41921 | 2765.05 ms |
| mid | 300 | 300/300 | 183ms | 1.48 ms | 6.80 ms | 47.06 ms | 143.49 ms | 11 | 454 MiB | 99.7/85.9% | 84170 | 3135.95 ms |
| mid | 500 | 500/500 | 284ms | 3.11 ms | 53.18 ms | 175.36 ms | 490.04 ms | 57 | 574 MiB | 98.7/82.7% | 84323 | 6936.29 ms |
| high | 10 | 10/10 | 133ms | 0.49 ms | 1.68 ms | 2.21 ms | 13.42 ms | 0 | 413 MiB | 100.7/44.3% | 5258 | 1737.95 ms |
| high | 50 | 50/50 | 120ms | 0.66 ms | 1.66 ms | 12.39 ms | 31.84 ms | 0 | 455 MiB | 100.6/56.6% | 27205 | 2410.08 ms |
| high | 100 | 100/100 | 121ms | 0.84 ms | 2.24 ms | 13.85 ms | 50.79 ms | 1 | 532 MiB | 100.1/67.9% | 53664 | 2570.85 ms |
| high | 300 | 300/300 | 194ms | 1.65 ms | 17.27 ms | 52.74 ms | 168.11 ms | 13 | 593 MiB | 98.9/86.3% | 144162 | 2490.18 ms |
| high | 500 | 500/500 | 363ms | 3.20 ms | 79.10 ms | 286.97 ms | 570.84 ms | 75 | 725 MiB | 98.8/82.7% | 164129 | 2485.71 ms |

#### 4c4g（GOMAXPROCS=4, memory_limit_mib=4096）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 1ms | 0.27 ms | 1.21 ms | 14.99 ms | 21.47 ms | 0 | 307 MiB | 253.9/238.0% | 4006 | 3340.44 ms |
| low | 50 | 50/50 | 1ms | 0.39 ms | 1.39 ms | 5.86 ms | 31.80 ms | 0 | 325 MiB | 256.8/243.5% | 18026 | 2601.25 ms |
| low | 100 | 100/100 | 3ms | 0.55 ms | 1.52 ms | 7.51 ms | 31.20 ms | 0 | 340 MiB | 261.8/248.0% | 35979 | 3779.20 ms |
| low | 300 | 300/300 | 6ms | 1.71 ms | 3.27 ms | 13.74 ms | 85.75 ms | 1 | 443 MiB | 295.4/276.9% | 95856 | 4095.02 ms |
| low | 500 | 500/500 | 17ms | 3.91 ms | 15.72 ms | 36.04 ms | 114.77 ms | 6 | 598 MiB | 357.6/324.7% | 197110 | 4283.90 ms |
| mid | 10 | 10/10 | 2ms | 0.54 ms | 1.65 ms | 2.44 ms | 6.29 ms | 0 | 413 MiB | 207.2/75.7% | 5153 | 1971.26 ms |
| mid | 50 | 50/50 | 1ms | 0.69 ms | 1.72 ms | 2.65 ms | 10.26 ms | 0 | 490 MiB | 244.9/141.0% | 27922 | 2215.41 ms |
| mid | 100 | 100/100 | 1ms | 0.91 ms | 2.03 ms | 2.44 ms | 10.22 ms | 0 | 521 MiB | 245.1/143.3% | 56267 | 2370.59 ms |
| mid | 300 | 300/300 | 6ms | 2.09 ms | 3.56 ms | 4.41 ms | 13.47 ms | 0 | 638 MiB | 293.0/267.3% | 163561 | 2265.68 ms |
| mid | 500 | 500/500 | 15ms | 4.23 ms | 8.48 ms | 18.62 ms | 42.16 ms | 0 | 791 MiB | 366.8/325.8% | 288717 | 2363.47 ms |
| high | 10 | 10/10 | 1ms | 0.62 ms | 1.65 ms | 2.56 ms | 3.93 ms | 0 | 478 MiB | 180.4/48.5% | 5363 | 1813.43 ms |
| high | 50 | 50/50 | 1ms | 0.71 ms | 1.96 ms | 2.67 ms | 3.04 ms | 0 | 531 MiB | 200.7/72.2% | 28158 | 2370.80 ms |
| high | 100 | 100/100 | 1ms | 0.90 ms | 2.14 ms | 3.75 ms | 4.84 ms | 0 | 565 MiB | 211.1/85.1% | 56368 | 2213.53 ms |
| high | 300 | 300/300 | 5ms | 2.20 ms | 4.24 ms | 5.80 ms | 12.51 ms | 0 | 726 MiB | 283.4/168.8% | 171384 | 2371.85 ms |
| high | 500 | 500/500 | 12ms | 4.59 ms | 8.59 ms | 14.55 ms | 48.76 ms | 0 | 902 MiB | 366.7/240.0% | 312141 | 2357.69 ms |

#### full（GOMAXPROCS=20, memory_limit_mib=0）

| 档位 | 玩家 | join | join p95 | Tick P50 | P95 | P99 | 最大帧 | >50ms | 峰值 RSS | CPU 峰/均 | 发送区块 | fill max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| low | 10 | 10/10 | 1ms | 0.36 ms | 1.26 ms | 1.71 ms | 2.54 ms | 0 | 366 MiB | 372.1/339.5% | 4842 | 2065.65 ms |
| low | 50 | 50/50 | 1ms | 0.45 ms | 1.34 ms | 2.07 ms | 2.74 ms | 0 | 378 MiB | 394.3/359.7% | 19958 | 3020.47 ms |
| low | 100 | 100/100 | 1ms | 0.66 ms | 1.57 ms | 2.06 ms | 3.02 ms | 0 | 401 MiB | 405.1/370.2% | 40294 | 2747.46 ms |
| low | 300 | 300/300 | 2ms | 2.12 ms | 3.55 ms | 5.05 ms | 8.38 ms | 0 | 408 MiB | 480.7/437.7% | 107771 | 3202.73 ms |
| low | 500 | 500/500 | 6ms | 4.90 ms | 8.37 ms | 11.53 ms | 19.71 ms | 0 | 410 MiB | 632.9/565.5% | 212128 | 3819.22 ms |
| mid | 10 | 10/10 | 1ms | 0.57 ms | 1.57 ms | 2.02 ms | 2.95 ms | 0 | 462 MiB | 282.2/82.7% | 5383 | 2065.56 ms |
| mid | 50 | 50/50 | 1ms | 0.72 ms | 1.99 ms | 3.24 ms | 4.13 ms | 0 | 599 MiB | 371.4/130.7% | 28056 | 2115.66 ms |
| mid | 100 | 100/100 | 1ms | 0.92 ms | 2.27 ms | 3.68 ms | 3.99 ms | 0 | 642 MiB | 414.4/150.3% | 56491 | 2158.41 ms |
| mid | 300 | 300/300 | 3ms | 2.41 ms | 4.16 ms | 5.42 ms | 6.20 ms | 0 | 769 MiB | 513.9/279.6% | 171316 | 2159.98 ms |
| mid | 500 | 500/500 | 7ms | 5.66 ms | 9.67 ms | 12.01 ms | 13.89 ms | 0 | 945 MiB | 729.8/512.7% | 303369 | 2355.51 ms |
| high | 10 | 10/10 | 1ms | 0.56 ms | 1.76 ms | 3.12 ms | 4.35 ms | 0 | 538 MiB | 284.1/50.3% | 5168 | 1968.99 ms |
| high | 50 | 50/50 | 1ms | 0.73 ms | 1.93 ms | 2.70 ms | 3.71 ms | 0 | 684 MiB | 478.8/79.9% | 28305 | 2218.58 ms |
| high | 100 | 100/100 | 1ms | 0.91 ms | 2.23 ms | 3.14 ms | 4.98 ms | 0 | 718 MiB | 478.7/93.9% | 56954 | 2157.54 ms |
| high | 300 | 300/300 | 2ms | 2.34 ms | 3.91 ms | 4.38 ms | 6.16 ms | 0 | 848 MiB | 569.8/209.5% | 175212 | 2154.17 ms |
| high | 500 | 500/500 | 9ms | 5.60 ms | 10.65 ms | 12.69 ms | 12.99 ms | 0 | 1020 MiB | 703.8/321.8% | 317412 | 2354.42 ms |
#### 结果说明与限制

- **1c1g（单核）**：全部 15 个场景完整进入（最高 500/500），`join p95` 115–388 ms，
  CPU 峰值约 98.7%–101.3%。10/50 人各档均 0 次 >50 ms（P99：10 人
  1.52/1.58/2.21 ms，50 人 11.80/12.28/12.39 ms，最大帧 13.42–31.91 ms）；
  100 人 `low`/`mid` 为 0 次，`high` 出现 1 次 >50 ms（P99
  13.12/13.60/13.85 ms，最大帧 22.00/32.11/50.79 ms）。300 人三档均明显
  过载：P99 53.99/47.06/52.74 ms，13/11/13 次 >50 ms，最大帧
  207.77/143.49/168.11 ms。500 人 P99 142.45/175.36/286.97 ms，
  34/57/75 次 >50 ms，最大帧 708.78/490.04/570.84 ms。峰值 RSS
  212–725 MiB；500 人虽未超过 1 GiB 采样上限，延迟与超时已不适合作为
  可用容量。
- **4c4g（4 核）**：全部场景完整进入；`join p95` 1–17 ms。10–100 人三档
  均 0 次 >50 ms；300 人仅 `low` 出现 1 次 >50 ms（最大帧 85.75 ms），
  `low`/`mid`/`high` P99 13.74/4.41/5.80 ms，最大帧 85.75/13.47/12.51 ms。
  500 人 `low`/`mid`/`high` P99 36.04/18.62/14.55 ms，超时 6/0/0 次，
  最大帧 114.77/42.16/48.76 ms。峰值 RSS 307–902 MiB，CPU 峰值
  180.4%–366.8%（平均 48.5%–325.8%）。
- **full（20 核）**：全部场景完整进入且 0 次 >50 ms Tick；`join p95` 1–9 ms。
  10–100 人 P99 1.71–3.68 ms（最大帧 2.54–4.98 ms），300 人 `low`/`mid`/`high`
  P99 5.05/5.42/4.38 ms（最大帧 8.38/6.20/6.16 ms），500 人 P99
  11.53/12.01/12.69 ms（最大帧 19.71/13.89/12.99 ms）。峰值 RSS
  366–1020 MiB，CPU 峰值 282.2%–729.8%（20 核的 14.1%–36.5%），平均
  50.3%–565.5%。`high` 在 10–500 人平均 CPU 均低于同人数 `mid`
  （10 人 50.3% vs 82.7%，500 人 321.8% vs 512.7%）；峰值 CPU 在
  10–300 人高于 `mid`、500 人低于 `mid`（10 人 284.1% vs 282.2%，300 人
  569.8% vs 513.9%，500 人 703.8% vs 729.8%）；本轮未单独 profile 归因，
  不能据此断言具体机制。
  与 §2.3 官方旧数据量级方向一致，但官方数据较旧且采样窗口不对称，
  不能与本次结果做严格同口径 A/B。
- `1c1g` / `4c4g` 是 `GOMAXPROCS` + `memory_limit_mib` 的进程内模拟，不是
  真实虚拟机或 cgroup 内存硬限制；RSS 为 1 秒采样，可能低估瞬时峰值。所有
  场景均为全新世界、60–90 秒 loopback 短测，不代表真实客户端渲染、真实网络/
  磁盘或长时间 soak。表中 Tick P50/P95/P99 是负载期间采样的滚动 1024 帧
  分位数峰值（保守取最大），不宜与其他口径数字直接严格 A/B；原始采样见
  `logs/perf-matrix/<env>_<mode>_<players>/`。

### 2.3 官方服务器对照（2026-12-12）

> 本节保留 2026-12-12 与官方 1.21.11 服务端的同机对照数据。**2027-01-01
> 未重新下载/启动官方服务端，以下为旧数据引用，不是本轮复测**；[README.md](README.md)
> 只摘录结论。2027-01-01 的 gmcs 最新数据见 §2.1/§2.2。

#### 环境

- Linux amd64，i7-12700F（20 逻辑核），32 GiB 内存，Go 1.27.5；
- gmcs：全新世界，种子 `12345`，`view_distance=10`、`max_players=400`、
  `max_connections=512`、high 内存模式、`max_mobs=0`、创造模式、和平难度；
- 官方：Minecraft Java Edition 1.21.11 官方服务端（无插件），Java 21，
  `-Xms4G -Xmx4G`；`view-distance=10`、`simulation-distance=10`、
  `max-players=400`、`online-mode=false`、创造模式、和平难度、
  `spawn-monsters=false`、`generate-structures=true`、`max-tick-time=-1`；
- 两边均从全新世界启动；结构开启；gmcs 的 `max_mobs=0` 与官方
  `spawn-monsters=false` 均用于关闭自然生物干扰。

#### 压测方法

使用仓库内的 `cmd/gmcsload` 客户端，在 loopback 上模拟：

```bash
go build -o /tmp/gmcs ./cmd/gmcs
go build -o /tmp/gmcsload ./cmd/gmcsload
/tmp/gmcsload -addr <地址> -players 100 -duration 40s -ramp 20ms \
  -move-interval 50ms -move-radius 256 -speed 5.6
```

（`-random-move` 目前默认为开：每个客户端按序号均匀分布出发方向，在半径内随机
换向；需要复现早期“沿 +X 直线”的数据时显式加 `-random-move=false`。）

- 每 50 ms 一个移动包，随机游走半径 256 格，所有客户端集中在出生点
  附近，是实体广播的同屏压力场景；
- 100 / 300 两组各自使用全新世界；客户端全部进入后持续运动 40 s；
- CPU：每 0.5 s 读取 `/proc/<pid>/stat` 的 utime+stime 计算区间占用，
  **100% = 1 个逻辑核**；RSS 读取 `/proc/<pid>/status` 的 `VmRSS`；
- gmcs Tick：`GET /debug/metrics` 的最近 1024 帧 P50/P95/P99 与最大帧；
- 官方 Tick：每 2 s 通过 RCON 执行 `/tick query`，记录最后可用样本。
  300 人负载约 8.5 s 后 RCON 查询开始超时，后续只剩服务端日志；
- “加入世界 p95”来自压测客户端自身记录，不是服务端 tick 指标。

#### 100 名玩家

| 指标 | gmcs | 官方 1.21.11 |
| --- | ---: | ---: |
| 成功进入 | 100 / 100 | 100 / 100 |
| 加入世界 p95 | **2 ms** | 2,525 ms |
| Tick P50 / P95 / P99 | **2.08 / 6.71 / 9.94 ms** | 22.6 / 27.1 / 31.8 ms |
| 单帧最大 Tick | **14.87 ms** | 未取得 |
| CPU 平均 / 峰值 | **323.9% / 785.5%** | 532.9% / 1,291.1% |
| 峰值 RSS | **1,290,084 KiB（1.23 GiB）** | 3,744,824 KiB（3.57 GiB） |
| loopback 流量 | 3,720 MiB | 1,255 MiB |

官方 `/tick` 最后样本在负载约 38 s 时取得，平均 22.9 ms；
100 人下官方未出现 “Can't keep up”。

#### 300 名玩家（同屏压力）

| 指标 | gmcs | 官方 1.21.11 |
| --- | ---: | ---: |
| 成功进入 | 300 / 300 | 300 / 300 |
| 加入世界 p95 | **4 ms** | 2,355 ms |
| Tick P50 / P95 / P99 | **4.09 / 17.60 / 28.61 ms** | 14.2 / 123.7 / 253.2 ms（最后可用样本） |
| 单帧最大 Tick | **55.45 ms** | 未取得 |
| >50 ms Tick | **1 次 / 40 s** | 未取得 |
| CPU 平均 / 峰值 | 491.7% / **861.5%** | 485.8% / 1,346.8% |
| 峰值 RSS | **1,453,740 KiB（1.39 GiB）** | 3,904,020 KiB（3.72 GiB） |
| loopback 流量 | 13,317 MiB | 1,253 MiB |
| 服务端落后 | **0 次** | 日志：40 tick（2.045 s），随后 386 tick |

官方 300 人的最后可用 `/tick` 样本在负载约 8.5 s 取得（平均 27.0 ms）；
之后 `/tick query` 超时，服务端日志在 40 s 附近记录
`Running 2045ms or 40 ticks behind`。因此官方的 P99 数字**很可能是
乐观值**，不能理解为它只比 gmcs 差一个固定倍数；这是官方主线程在
同屏压力下失去响应能力的证据。

#### 10 玩家低配模拟（gmcs）

`GOMAXPROCS=2`、`memory_mode=low`（400 MiB Go 软上限）、
`view_distance=10`、`max_mobs=0`、60 秒：

| 指标 | 结果 |
| --- | ---: |
| 成功进入 | **10 / 10** |
| Tick P50 / P95 / P99 | 0.79 / 1.68 / **2.50 ms** |
| 单帧最大 Tick | **31.53 ms** |
| Tick 超时（>50 ms） | **0 次 / 60 s** |
| 峰值 RSS | **417,876 KiB（408 MiB）** |
| CPU 峰值 | 115%（2 核的 57.5%） |

#### 结论与限制

- 100 人：gmcs 的 tick 延迟、内存和加入耗时明显更低；官方仍可运行。
- 300 人：gmcs 保持 P99 约 29 ms、40 秒内 1 次超过 50 ms；官方最后
  可用样本 P99 253 ms，随后主线程忙到查询超时并落后 40 tick。
- 300 人平均 CPU 接近（约 490%），gmcs 的主要优势是更平滑的 tick、
  更低峰值 CPU 和约 1/2.7 的 RSS；不能声称所有指标都更低。
- gmcs 的 loopback 流量更高：玩家移动使用完整 Entity Position Sync，
  官方对小位移使用更紧凑的移动包；流量列不能解读为 gmcs 网络效率更高。
- 这些是服务端 loopback 压测，不是真实客户端渲染、真实公网或长时间
  soak；没有与原版逐客户端画面/实体状态对拍。官方在 300 人下失去可
  查询的 Tick 指标，因此 300 人 P99 的采样窗口并不完全对称。


### 2.4 世界生成器与官方 1.21.11 区块生成对照（2026-12-15）

> 本节是 2026-12-15 在合并至 `639541f` 后的代码上的实测记录；**2027-01-01
> 未在同一口径下重新启动官方 1.21.11 复跑，以下为旧数据引用**。2027-01-01
> 当前代码的全量微基准见 §2.1；优化明细见
> [PERFORMANCE_HISTORY.md §3.83](PERFORMANCE_HISTORY.md#383-世界生成器深度优化2026-12-15)。

#### 环境与口径

- 机器：Linux amd64，13th Gen Intel(R) Core(TM) i7-13700HX（24 逻辑核），Go 1.27.1；
- 官方参考：Minecraft Java Edition 1.21.11（`net.minecraft.server.Main --nogui`），
  OpenJDK 25，`-Xms2G -Xmx4G`，`level-seed=4321`、`generate-structures=true`、
  `online-mode=false`、`view-distance=10`、`simulation-distance=10`、
  `max-tick-time=-1`；使用热 JIT 后的 `forceload add` + `save-all flush` 计时；
- gmcs：同机、同种子 `4321`、默认开启结构（`structuresEnabled=true`）；
  微基准使用 `-benchtime=30x -count=3` 取中位数，区块冷预取（49 / 256 块）为
  `-benchtime=1x` 单次观测（受笔记本睿频波动影响）。

复现命令：

```bash
go test ./internal/world/vanilla -run '^$' \
  -bench 'BenchmarkBiomeTreeQuery|BenchmarkGenerateBaseChunk$|BenchmarkGenerateChunkSequential$|BenchmarkGenerateChunkSequentialNoStructures$' \
  -benchtime=30x -count=3 -benchmem

go test ./internal/world -run '^$' \
  -bench 'BenchmarkWorldPrefetchDimensions|BenchmarkWorldPrefetchHighPerformance|BenchmarkWorldPrefetch256' \
  -benchtime=1x -benchmem
```

#### 与官方 1.21.11 区块生成吞吐对照（主世界、seed 4321、开启结构）

| 场景 | 官方 1.21.11（热 JIT） | gmcs 改动前（同机） | gmcs 改动后（Low 档） | gmcs 改动后（High 档） |
| --- | ---: | ---: | ---: | ---: |
| 16×16（256 区块 + Flush，坐标 `100..115`） | 7,339 ms（34.9 chunks/s） | 未取得 | **2,850 ms（89.8 chunks/s）** | **1,197 ms（213.7 chunks/s）** |
| 其中纯生成耗时（不含 Flush） | 未取得 | 未取得 | 2,742 ms | 1,084 ms |
| 7×7（49 区块冷生成） | 2,654 ms（18.5 chunks/s，含 save） | 3,040 ms（16.1 chunks/s，Low）<br>865 ms（56.6 chunks/s，High） | **405 ms（120.9 chunks/s）** | **212 ms（230.2 chunks/s）** |

#### 微基准与全维度 7×7 预取（同机前后对照，当时记录）

| Benchmark | 改动前 | 改动后 | 内存 / 分配变化 |
| --- | ---: | ---: | --- |
| `BenchmarkGenerateChunkSequential`（30x 中位数） | 127.76 ms/op | **18.76 ms/op**（18.44–19.55 ms） | 21.98 MB → **5.14 MB/op**（−76.6%），9,051 → **3,304 allocs** |
| `BenchmarkGenerateChunkSequentialNoStructures`（30x 中位数） | 63.01 ms/op | **17.90 ms/op**（17.89–18.82 ms） | 15.14 MB → **5.26 MB/op**（−65.3%） |
| `BenchmarkGenerateBaseChunk`（30x 中位数） | 20.66 ms/op | **6.27 ms/op**（6.07–6.32 ms） | 2.63 MB → **359 KB/op**（−86.4%） |
| `BenchmarkBiomeTreeQuery/tree`（纯随机 6D 点，中位数） | 10,354 ns/op | **1,208 ns/op**（1,159–2,847 ns） | 0 B/op，0 allocs |
| `BenchmarkWorldPrefetchDimensions/overworld`（49 块，Low） | 3,040 ms（16.1 chunks/s） | **405 ms（120.9 chunks/s）** | 819 MB → **205 MB**，2.26M → **193k allocs** |
| `BenchmarkWorldPrefetchHighPerformance/overworld`（49 块，High） | 865 ms（56.6 chunks/s） | **212 ms（230.2 chunks/s）** | 535 MB → **159 MB**，2.08M → **104k allocs** |
| `BenchmarkWorldPrefetchDimensions/nether`（49 块，Low） | 501 ms（97.8 chunks/s） | **375 ms（130.5 chunks/s）** | 632 MB → **327 MB** |
| `BenchmarkWorldPrefetchHighPerformance/nether`（49 块，High） | 未取得 | **171 ms（285.5 chunks/s）** | 204 MB |
| `BenchmarkWorldPrefetchDimensions/end`（49 块，Low） | 205 ms（238.9 chunks/s） | **127 ms（385.5 chunks/s）** | 84.7 MB → **64.5 MB** |
| `BenchmarkWorldPrefetchHighPerformance/end`（49 块，High） | 未取得 | **57 ms（854.5 chunks/s）** | 60.7 MB |

说明与限制：

- 官方 1.21.11 的 `forceload 16×16 + save-all flush` 同时生成周围边界
  proto-chunk 并以 Anvil NBT 格式写盘，而 `BenchmarkWorldPrefetch256` 使用
  gmcs 的 5×5 基础地形 / 3×3 地物邻域与 v13 `.mca` 存储格式；两者端到端
  口径接近但磁盘格式与边界阶段不完全等价。
- 49 / 256 块预取为单次 `-benchtime=1x` 观测，受 CPU 睿频与系统负载影响，
  仅用于同机量级对比；本轮未重跑 100/300 人 loopback 压测。


## 3. 算法说明

> 本节描述当前代码的关键性能算法与约束；具体优化过程与历史前后数据见
> [PERFORMANCE_HISTORY.md](PERFORMANCE_HISTORY.md)。

### 3.1 内存档位与并发缩放

- `low` / `mid` / `high` 三档只调整 Go 软内存上限、预生成 worker 数、区块
  内部 3×3/5×5 并行会话数、预取队列、区块帧缓存与群系采样缓存容量；
  不改变方块、协议或游戏规则。完整档位参数与优先级（`GOMEMLIMIT` >
  `memory_limit_mib` > 模式默认上限）见
  [CONFIG_AND_TOOLS.md §1.1.1](CONFIG_AND_TOOLS.md#111-内存模式memory_mode--memory_limit_mib)。
- worker 数受逻辑 CPU 数约束：`GOMAXPROCS≤2` 时预生成 worker 与区块内部
  生成为 1，`≤4` 为 2；更多核心才放大并行度，避免低核数与 Tick/GC 抢核。
- 登录/冷启动批量：`World.Prefetch`/`PrefetchPriority` 一次登记整批位置
  （一次加锁），`registerLoadedChunkBlocks` 每 tick 最多处理 16 个新加载
  区块，其余放回队列，避免一次加载数百区块让 Tick 线程连续扫描 section。
- `generateChunk` 的并发只影响执行调度，同一确定性算法输出；三档生成世界
  逐方块一致（测试覆盖）。

### 3.2 Tick 路径

- **随机刻 section 抽样**：草方块/作物/藤蔓/洞穴藤蔓/甘蔗/菌岩等按原版
  “每个 section 3 个随机位置”抽样；section 注册表保存区块指针，每 section
  只取一次读锁，每 10 tick 重建合并包围盒粗筛，替代“每 section × 每玩家”
  的距离比较。
- **稀有方块扫描缓存**：铁傀儡搭建（3×3 区块）与鸣骇者心脏（5×5 区块）
  按区块 revision 缓存扫描结果（`internal/server/rare_scan.go`）。
- **Tick 线程不生成区块**：巡逻队、袭击波次、唤魔者尖牙、闪电落点只在
  已加载区块取点（`GroundYLoaded`/`BlockAtNoLoad`）；巡逻生成遵守
  `max_mobs=0` 门槛。
- **共享压缩**：同一帧对所有观察者字节相同的 Block Update / Light Update
  只做一次 zlib，再共享给各会话入队。
- **随机数**：`nextRandom` 使用单次 `atomic.Add`，保持与原 CAS 重试相同的
  counter 序列。
- **生物 AI 查询**：tick 内按需构建 `mobQueryIndex`（kind/猎物/敌对等分桶，
  跨 tick 复用），目标选择与繁殖配对使用平方距离和同 kind 桶；环境方块
  （冻结/甜浆果/炼药锅/唱片机/海龟蛋）一次扫描合并，不再重复扫描碰撞盒。
- **流体与寻路**：流体状态预计算表 + `fluidHeightForBox` 按列批量读取；
  3D A* 复用 `sync.Pool` 临时表、`FindPath3DCheckerInto` 避免闭包、
  `PathBuf` 复用路径切片。
- **实体与广播**：实体跟踪使用存活直接索引、平方距离与会员判定位图；
  玩家位置/附近生物动画走可聚合写路径（见 §3.5）。

### 3.3 世界生成算法

- **群系 6D 参数查询**：64 字节单缓存行节点的 6 叉 7D 最小周长 R-树替换
  二叉 k-d 树；缓存 `lastLeaf`、L1 直接映射缓存、2D 气候列缓存（主世界
  5 维、下界 6 维免随 Y 重算）、`FuzzyBiomeAt` 8 角点抖动缓存与位掩码取模；
  查询结果由 `TestBiomeTreeQueryWithHintMatchesBruteForce` 与旧实现对比。
- **要塞同心环惰性化**：`strongholds.json` 的 128 个环原点按需 `sync.Once`
  解析，`ringOriginsNear` 用 ±112 方块上界剪枝，`LocateStructure` 按距离
  下界跳过远处原点；环缓存按 `seed` 隔离。
- **密度函数 DAG**：`Router` 构造时按名称复用 `*Node`（共享 `interpolated`
  / `flat_cache` / `cache_2d`），`flat_cache`/`cache_2d`/`cache_once` 使用
  无指针定长槽位数组 + `cacheGen++` O(1) 重置；预绑定 `BlendedRef`、
  内联 spline 二分查找、`0*x` 短路跳过主世界 `y≥256`/`y=-64` 的无效地形层。
- **噪声与密度填充**：`ImprovedNoise` 512 字节加倍 `uint8` 置换表 +
  `fastFloor`；`PerlinNoise`/`BlendedNoise` 预展活跃八度；条件网格延迟求值；
  `fastDensityPlan` + `fillBaseChunkCells` 按 4×8×4 单元格跳过全空气/全实心
  单元格并按 `y→z→x` 增量三线性插值。
- **方块驻留存储**：锁自由读取的全局方块状态驻留表（`block_intern.go`），
  `GeneratedChunk`/`baseChunk` 保存 `[]uint16`（192 KiB/区块，较 2.36 MiB
  降 12× 且无 GC 指针）；快照展开退化为整块 `copy`。
- **地表/含水层/地物**：缓存静态噪声与粘土带、预驻留 surface rule ID、
  预计算区块四角初步地表高度；复用 `Aquifer` 切片与 `prelimCache`；
  `featureResult` 使用 16 字节无指针 `compactFeatureWrite`；地物写入日志
  使用有序切片（last-write-wins），region/prefetch evaluator 会话池复用；
  嵌套 selector/patch/vegetation 共享 `featureWorld`；结构自由空间 scratch
  复用缓冲。
- **高度图复用**：`chunkHeightmap` 直接读取 `GeneratedChunk` 已维护的
  `WORLD_SURFACE_WG` 高度数组，OCEAN_FLOOR/MOTION_BLOCKING 从最高非空气格
  继续应用谓词；`TestChunkHeightmapMatchesFullScan` 逐列验证。

#### 第二波世界生成专项优化（基于 `3242009d`，`BenchmarkGenerateChunkWarm -benchtime=500ms -benchmem`，3 次中位数）

测试环境：Windows amd64，Intel Core i5-10210U（同机前后对照，逐方块语义与浮点顺序完全不变）：

| 阶段 | 中位数耗时 | B/op | allocs/op | 结论 |
| --- | ---: | ---: | ---: | --- |
| 基线（`3242009d`） | 99.67 ms/op | 2,384,232 | 7,250 | 3 次样本：99.67 / 106.73 / 95.65 ms |
| 波次 2A：CPU 优化（`1d1c8449`，紧凑线性地表字节码 + 矿脉单元凸包剔除） | **56.51 ms/op**（**-43.3%**） | 2,608,304 | 7,266 | 3 次样本：56.51 / 52.94 / 61.91 ms；`BuildSurface` 线性字节码单独降至 87.70 ms（-12.0%），叠加 `fillBaseChunkCells` 的 `vein_toggle` 8 角点凸包剔除与 `oreVeinAt` 无闭包 RNG 后再降 35.6%；`Aquifer.ComputeSubstance` 步长改写未见收益已回退 |
| 波次 2B：内存优化（`captureCompact` 缓冲池 + 树木链去分配） | **42.60 ms/op**（较基线 **-57.3%**，较 2A **-24.6%**） | **1,351,480**（较 2A **-48.2%**） | **3,238**（较 2A **-55.4%**） | 3 次样本：66.45 / 42.60 / 37.89 ms，1,445,146 / 1,310,754 / 1,351,480 B/op，3,249 / 3,233 / 3,238 allocs/op；`captureCompact` 缓冲池单独将 B/op 降至 1,844,934（-29.3%），叠加 `setLeafDistance` 状态缓存、`finishTreePlacement`/`updateTreeVineEdges` 缓冲池与 `javaBlockPosHashSetOrder` 扁平侵入式链表池后 allocs/op 骤降 55.4%，严格保持 `HashSet` 迭代顺序与随机流不变 |


### 3.4 存储算法（v13）

#### 存储体积抽样（v13）

v13 把 section 从旧的 4096 × u16 改为调色板 + 连续位流。真实主世界区块抽样
（区块坐标、种子 1234）：

| 区块 | v12 未压缩 | v12 zlib | **v13 未压缩** | **v13 zlib** | zlib 变化 |
| --- | ---: | ---: | ---: | ---: | ---: |
| (0,0) | 65,655 B | 3,031 B | 15,612 B | 2,322 B | -23.4% |
| (62,62) | 188,535 B | 25,229 B | 51,913 B | 21,101 B | -16.4% |
| (63,63) | 180,343 B | 22,510 B | 46,712 B | 18,635 B | -17.2% |
| (100,-100) | 65,655 B | 3,234 B | 15,619 B | 2,532 B | -21.7% |
| **合计** | **500,188 B** | **54,004 B** | **129,856 B** | **44,590 B** | **-17.4%** |

未压缩负载合计减少 **74.0%**。

#### 运行时 section 存储

`internal/world/section.go` 不为每个方块分配对象，也不使用固定的 8 KiB
`[]uint16`：

- **单值（bits=0）**：整个 16³ section 是同一种方块，零数组分配；
- **调色板 + 位流（bits=1/2/4/8）**：只保存用到的方块状态，索引按 1/2/4/8
  位紧密打包到 `[]uint64`；
- **直接存储（bits=16）**：调色板超过 256 项时存全局状态 ID。

位宽只在调色板容量不足时增长；8 位满时先清理未使用调色板项，避免无谓升级。
方块修改增量维护非空气计数，网络编码与磁盘编码都直接读取该表示。

#### 区域文件（`.mca`）布局

`internal/world/storage.go` 使用与原版区域文件兼容的外层布局：

```text
r.<regionX>.<regionZ>.mca
├─ 4 KiB 位置表     1024 × (24-bit 扇区偏移 + 8-bit 扇区数)
├─ 4 KiB 时间戳表   1024 × Unix 秒
└─ 4 KiB 对齐的区块负载（zlib，压缩类型 2）
```

- 只读取目标槽位的位置表项和对应扇区，不整区解压；
- 保存采用 **copy-on-write + sidecar 日志**：新负载写入旧头部未引用的空闲
  扇区或文件末尾，完整新头部/写入列表/最终大小先写入 `.journal`（临时文件 +
  fsync + rename），再按“数据 → 头部 → truncate”修改区域文件，最后删除日志；
- 崩溃后若日志存在，下次读取/保存先幂等重放；旧头部在提交前仍指向旧扇区，
  因此不会读到半写数据；
- 旧槽位释放的扇区会在后续保存中优先复用；提交后若最大已用扇区下降，
  文件会被 truncate 回收尾部空间；
- 不同区域文件最多 4 路并行重写（`maxConcurrentRegionSaves`），同一区域
  的读写用分片锁串行化；
- 区域文件句柄有 32 项 LRU 缓存，引用计数保证淘汰/替换时不关闭正在读取的
  句柄，空闲释放会真正关闭 fd 而不是等待 GC。

#### GMCS 区块负载 v13

```text
"GMCS" | version=13 u16 | x i32 | z i32
24 × section:
  flags u8（bit0 = 有方块）| biome u16
  if flags&1:
    bits u8
      bits=0 : state uvarint（单值）
      bits≤8 : paletteCount uvarint
               paletteCount × state uvarint
               ceil(4096 × bits / 64) × u64（小端连续位流）
      bits=16: ceil(4096 × 16 / 64) × u64
16 × u16 群系网格（4×4 列，32 B）
blockEntityCount uvarint | 方块实体数据
```

调色板条目使用 uvarint；单值 section 不写位流；v1–v12 旧地图仍可读取。
zlib 使用标准库默认级别，复用 writer/buffer 对象池，优先稳定压缩率。

#### 原版 Anvil 转换

`tools/mapconvert` 只转换区块，不复制完整存档：

1. 读取 Anvil 位置表/扇区，按 gzip、zlib 或未压缩类型解压；
2. 解析 NBT，读取 `sections[].block_states` 与 `biomes` 调色板容器；
3. 将方块状态映射到 gmcs 注册表 ID，写入 `world.Chunk`；
4. 写回时用 gmcs v13 编码 + zlib，并通过 `world.SavePayloads` 合并区域文件；
5. 反向转换按 Anvil 调色板容器写回 `block_states`、`biomes` 和基础方块实体。

未转换：`level.dat`、POI、实体、玩家数据、结构引用、3D 群系、光照和完整
物品 NBT 组件。详细字段与目录规则见 [`MAP_CONVERT.md`](MAP_CONVERT.md)。


### 3.5 网络与实体路径

- **会话写批处理**：Play 阶段登录突发合并为一次入队；writer 批次上限 1024，
  写缓冲 32 KiB，批次切片跨循环复用；可聚合广播在 1 ms 窗口内收集后一次
  `Write`/`Flush`；写截止时间最多每秒刷新一次，慢客户端仍由实际写超时断开。
  交互帧（聊天、容器、区块等）标记 `coalesce=false` 不走等待窗口，帧顺序与
  压缩语义不变。
- **加密写缓冲复用**：`StreamWriter.Write` 复用 writer 自带 scratch 缓冲做
  CFB8 加密，消除每帧临时切片（`TestStreamReaderWriterRoundTrip` 覆盖语义）。
- **协议压缩/解压**：`WritePacketWithCompression` 在栈上编码 VarInt 前缀、
  复用压缩缓冲池，共享帧缓存命中时不重复压缩；入站 zlib reader/writer 池化。
- **区块缓存与流送**：跨玩家共享区块数据包帧缓存（容量随档位）；会话区块
  发送队列与后台流送 worker 分离；区块填满/跨区块追平/空洞/队列指标见
  `MetricsSnapshot`。
- **异步保存**：`World.QueueFlushAsync` 只递增请求序号并唤醒单个后台 worker，
  20 ms coalesce 窗口内合并 dirty 区块，同一区域只做一次 region 读改写；
  `WaitAsyncSave`/`SaveStats` 用于测试与观测，`Close` 先停止异步 worker 再
  最终同步 Flush；`/save-all` 保持同步可返回错误。

### 3.6 基准覆盖说明

- `internal/protocol`：实体位置/Add Entity 编码、压缩写与读写、CFB8 加密写。
- `internal/world`：平坦/真实区块生成、区块数据包编码、区块负载编码/压缩/
  存盘/加载、区域保存异步合并、A* 与 3D 寻路、碰撞检测、碰撞盒扫掠、光照。
- `internal/world/vanilla`：群系 R-树查询、噪声（Improved/Normal/Blended/
  Registry 查找）、密度路由填充、含水层、生成器分阶段（base/sequential/
  warm/rings/no-structures）、高度图查询、结构模板规则、生成区块负载编码压缩。
- `internal/server`：服务器 Tick（32 蜘蛛/100 玩家+32 静止盔甲架）、实体跟踪、
  掉落物、流体盒、漏斗、作物、火焰、天气、闪电、地图渲染、装备快照、伤害
  减免/掉落、AI 家族矩阵（28 类）、3D 寻路分模式、龙/移动校验等。
- 端到端：`scripts/perf-matrix.sh` 覆盖低/中/高三档 × 三环境 × 三玩家数；
  视距流送矩阵见 `scripts/stream-matrix.sh`；旧版长时/重连/阶段记录见
  [PERFORMANCE_HISTORY.md](PERFORMANCE_HISTORY.md) 附录 B。
- 这些基准均为服务端逻辑/loopback 观测，不覆盖客户端渲染、真实公网 RTT/
  丢包、磁盘故障与长时 soak。

## 4. 尚未覆盖与已知限制

- **真实客户端**：所有端到端数据均来自 `cmd/gmcsload` loopback，没有真实
  客户端渲染、FPS、区块视觉卡顿或真实网络 RTT/丢包观测。
- **真实公网/长时间运行**：没有数小时 soak、真实 1 GiB/4 GiB 虚拟机、真实
  磁盘故障或高延迟网络下的验收；§2.2 的 45 个场景是进程内模拟
  （`GOMAXPROCS` + Go 软上限）与 60–90 秒 loopback 短测。矩阵脚本为覆盖
  满员进入压力显式关闭了 `connection_rate_limit`，生产默认配置仍开启单 IP
  握手/登录限流（burst 120/60 与 30/15）与每 IP 预认证上限 16；因此 §2.2
  不代表开启限流时的公网并发接入能力。
- **官方对照的采样不对称**：§2.3 官方数据为 2026-12-12 旧记录（本轮未复跑），
  官方 300 人在约 8.5 秒后 `/tick query` 超时，其 P99 是最后可用样本，不能与
  gmcs 当前 60–90 秒窗口指标完全同窗口比较。
- **世界生成差异**：见 [TODO.md](TODO.md) §2.0 与 §2.4；性能数据不
  代表最终方块/群系/结构已逐项与原版一致。
- **区域文件并发写/长时间保存**：`BenchmarkSaveChunkPayload` 已覆盖单区块
  编解码，区域文件并发写与断电恢复仍可继续压测。
- **调度分析**：尚未做 `go tool trace` 的 goroutine 阻塞/抢占长时分析。
- **高密度掉落物/实体**：已有实体跟踪基准，但极端密度下的广播与内存增长
  仍需专项 soak。

## JFR 等价物评估与决策（pprof / runtime/trace / metrics）

原版 Java Edition 的 `/jfr start|stop` 依赖 JVM 内置的 Java Flight Recorder（`.jfr` 二进制事件流）采集 GC、线程调度、tick 耗时、区块生成与网络包统计。由于 gmcs 为纯 Go 实现，不存在 JVM 运行时，强行复刻 `.jfr` 二进制格式收益极低且无法对接 Go 生态分析工具。

**正式决策：以 Go 原生 `net/http/pprof`、`runtime/trace` 与 `/debug/metrics` 作为 JFR 的官方等价替代方案，不实现 `.jfr` 写入器。**

| 原版 JFR 维度 | gmcs 等价能力 | 入口 / 用法 |
| --- | --- | --- |
| CPU 采样与热点方法 | Go CPU Profile | `GET /debug/pprof/profile?seconds=30`（回环地址限制，见 `cmd/gmcs/main.go`） |
| 内存分配与 GC 压力 | Heap / Allocs Profile | `GET /debug/pprof/heap`、`GET /debug/pprof/allocs` |
| 线程调度与锁争用 | Execution Trace / Mutex / Block | `GET /debug/pprof/trace?seconds=5`、`GET /debug/pprof/goroutine` |
| Tick 耗时、区块与实体统计 | `server.MetricsSnapshot` JSON | `GET /debug/metrics`、`scripts/observe.sh`、游戏内 `/tick query` |

上述端点通过 `pprof_address`（默认关闭，强制仅允许回环地址）按需开启，在零常驻开销的前提下覆盖了原版 JFR 的全部核心诊断场景。

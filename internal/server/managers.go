//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件把原 Server 上帝结构体中按子系统划分的状态与锁归拢为独立 Manager，
// 作为多线程区域化 Tick（Folia 架构）的前置解耦边界：
//   - accessControlManager：白名单、玩家/IP 封禁、OP 与强加载区块
//   - datapackManager：战利品表、标签、时间线、环境属性、对话框、函数、谓词、计划函数与进度
//   - msmpManager：1.21.11 MSMP 运维协议与自定义 Boss 条
//   - commandStateManager：实体标签、自定义 NBT、记分板/队伍、数据存储、秒表、路径点与随机序列
//   - worldEventManager：袭击、巡逻队、试炼密室、末影龙战斗与结构刷怪缓存
//   - redstoneManager：红石计划刻、幽匿、霜冰、漏斗与堆肥桶
//   - farmingManager：农作物、耕地、铜氧化与 section 随机刻
//   - blockTickManager：流体计划刻、容器、地图、熔炉、营火、干燥恶魂、信标与酿造台

// accessControlManager 封装访问控制与强加载区块状态。
type accessControlManager struct {
	// whitelistMu 保护白名单状态；文件为世界目录下的 whitelist.json。
	whitelistMu        sync.Mutex
	whitelistSaveMu    sync.Mutex
	whitelistCommandMu sync.Mutex
	whitelistEnabled   bool
	whitelistPlayers   map[string]struct{}
	whitelistUUIDs     map[[16]byte]string
	// banMu 保护 banned-players.json 的内存名单。
	banMu           sync.Mutex
	banSaveMu       sync.Mutex
	banCommandMu    sync.Mutex
	bannedPlayers   map[string]string
	bannedUUIDs     map[[16]byte]string
	opsMu           sync.Mutex
	opsSaveMu       sync.Mutex
	opsCommandMu    sync.Mutex
	forceLoadMu     sync.Mutex
	forceLoadSaveMu sync.Mutex
	forceLoaded     map[world.Dimension]map[world.ChunkPos]struct{}
	banIPMu         sync.Mutex
	bannedIPs       map[string]string
}

// datapackManager 封装数据包与 1.21.11 数据驱动定义注册表。
type datapackManager struct {
	// lootMu 保护战利品表注册表（见 loot.go）；lootTables 惰性创建，按规范化 id 索引。
	lootMu       sync.Mutex
	lootTables   map[string]lootTable
	datapackTags map[string]map[string][]string

	// 1.21.11 Timelines（data/<ns>/timeline/<id>.json）。
	timelinesMu sync.RWMutex
	timelines   map[string]timelineDefinition
	// 1.21.11 Environment Attributes（dimension_type / worldgen/biome）。
	envAttrsMu sync.RWMutex
	envDims    map[string]dimensionTypeEnvConfig
	envBiomes  map[string]biomeEnvConfig
	// 1.21.11 Dialogs 对话框注册表与暂停菜单快捷操作列表。
	dialogsMu          sync.RWMutex
	dialogs            map[string]dialogDefinition
	dialogQuickActions []string

	// /function 的数据包函数与函数标签，首次执行 /function 时从
	// WorldDir/datapacks 惰性加载；受 functionMu 保护。
	functionMu      sync.Mutex
	functions       map[string][]string
	functionTags    map[string][]string
	functionLoadErr error
	// predicates 是数据包谓词注册表（见 predicates.go），首次使用惰性加载。
	predicateMu      sync.Mutex
	predicates       map[string]json.RawMessage
	predicateLoadErr error
	// advancements 是进度定义的惰性注册表（见 advancements.go）。
	advancements advancementRegistry
	// scheduledMu 保护 /schedule 注册的计划函数（见 functions.go）。
	scheduledMu        sync.Mutex
	scheduledFunctions []scheduledFunction

	// 数据包启停状态（/datapack enable|disable）与自定义配方表（见 datapack_recipes.go）。
	datapackStateMu        sync.RWMutex
	disabledDatapacks      map[string]bool
	customRecipesMu        sync.RWMutex
	customShapedRecipes    []registry.ShapedRecipe
	customShapelessRecipes []registry.ShapelessRecipe
	customCookingRecipes   []registry.CookingRecipe
	recipeBookMu           sync.RWMutex

	// 集中排列布尔标志，减少结构体对齐填充。
	timelinesLoaded     bool
	envAttrsLoaded      bool
	dialogsLoaded       bool
	functionsLoaded     bool
	predicatesLoaded    bool
	functionLoadTagDone bool // 表示 #minecraft:load 已在本生命周期执行；受 functionMu 保护。
}

// msmpManager 封装 MSMP 协议客户端与自定义 Boss 条状态。
type msmpManager struct {
	// 1.21.11 MSMP（Minecraft Server Management Protocol）连接与运行时设置锁。
	msmpMu         sync.Mutex
	msmpClients    map[*msmpClient]struct{}
	msmpPending    int
	msmpSettingsMu sync.RWMutex
	// customBossMu 保护 /bossbar 创建的自定义 Boss 条；自定义条使用负数
	// 协议 id，避免与实体（Wither/末影龙）的正数 id 冲突。
	customBossMu   sync.Mutex
	customBossBars map[string]*customBossBar
	customBossSeq  atomic.Int32
	// bossSyncMu 线性化 tick 与 /bossbar 命令的 Boss 条快照/发送。
	bossSyncMu sync.Mutex
}

// commandStateManager 封装命令运行时状态（标签、自定义数据、记分板、存储、秒表、路径点、随机序列）。
type commandStateManager struct {
	// 命令标签（/tag）、记分板与队伍按实体 UUID / 名称保存，并随 command_state.json 持久化。
	tagMu      sync.Mutex
	entityTags map[[16]byte][]string
	// entityDataMu 保护 /data 写入的任意自定义 NBT 字段（按 UUID 与顶层键
	// 保存简化 SNBT），随 command_state.json 持久化。
	entityDataMu      sync.Mutex
	entityCustomData  map[string]map[string]string
	scoreboardMu      sync.Mutex
	objectives        map[string]*scoreboardObjective
	scores            map[string]map[string]int32
	scoreboardDisplay map[string]string
	teams             map[string]*scoreboardTeam
	// dataStorage 保存 /data storage 命名空间数据（持久化到 data_storage.json）。
	dataStorageMu sync.RWMutex
	dataStorage   map[string]map[string]any
	snapshotMu    sync.Mutex
	lecternMu     sync.Mutex
	// stopwatchMu 保护 /stopwatch 秒表状态（见 commands_stopwatch.go）。
	stopwatchMu  sync.Mutex
	stopwatches  map[string]time.Time
	stopwatchNow func() time.Time
	// waypointMu 保护 /waypoint 实体路径点图标配置（见 commands_waypoint.go）。
	waypointMu    sync.Mutex
	waypointIcons map[[16]byte]waypointIconConfig
	// randomSeqMu 保护 /random 命名随机序列状态（见 commands_random.go）。
	randomSeqMu               sync.Mutex
	randomSeqs                map[string]*randomSequenceState
	randomSeqSalt             int64
	randomSeqIncludeWorldSeed bool
	randomSeqIncludeSeqID     bool
	randomSeqCustomDefaults   bool
}

// worldEventManager 封装袭击、巡逻队、试炼密室、末影龙进度与结构刷怪缓存。
type worldEventManager struct {
	// 试炼密室运行时状态（试炼刷怪笼/宝库）：运行时表在内存中，状态快照
	// 写入区块方块实体并随区块保存（见 trial_spawner.go / vault.go）。
	trialMu       sync.Mutex
	trialSpawners map[trialChamberBlockKey]*trialSpawnerRuntime
	vaultMu       sync.Mutex
	vaults        map[trialChamberBlockKey]*vaultRuntime
	// trialChamberScanCounter 是扫描已加载区块恢复试炼密室状态的计数
	// （每 trialChamberScanInterval tick 一次）。
	trialChamberScanCounter int
	// raids 是进行中的袭击（受 raidMu 保护，持久化到 raids.json）。
	raidMu                 sync.Mutex
	raids                  map[int32]*raidState
	raidSeq                int32
	dragonKilled           bool
	dragonPreviouslyKilled bool
	// dragonFight 状态持久化（level.json 的 dragon_fight 字段）。
	dragonFightMu  sync.Mutex
	dragonGateways []int
	// patrols 是活动巡逻队与巡逻生成冷却（受 patrolMu 保护；内存态，
	// 不持久化，见 patrol.go）。
	patrolMu       sync.Mutex
	patrols        map[int32]*patrolState
	patrolCooldown int
	// structureSpawnMu/structureSpawnCache 缓存结构专属刷怪的区块识别结果
	// （见 structure_spawns.go）。
	structureSpawnMu    sync.Mutex
	structureSpawnCache map[structureSpawnKey]structureSpawnCacheEntry
}

// redstoneManager 封装红石计划刻、幽匿、霜冰、漏斗与堆肥桶子系统。
type redstoneManager struct {
	// 红石：计划刻表、火把熔断统计与 tick 计数（均受 redstoneMu 保护）。
	redstoneMu    sync.Mutex
	redstoneTicks map[scheduledTickKey]int
	// redstoneDue/redstoneBuckets 按目标 tick 分桶索引计划刻，避免每 tick 持锁全表遍历。
	redstoneDue         map[scheduledTickKey]int64
	redstoneBuckets     map[int64][]scheduledTickKey
	redstoneChunkCounts map[redstoneChunkKey]int
	redstoneOrder       map[scheduledTickKey]int64
	// redstonePriority 对应原版 TickPriority（越小越先执行）。
	redstonePriority  map[scheduledTickKey]int
	redstoneSeq       int64
	torchToggles      map[containerKey][]int64
	redstoneTickCount int64
	// movingPistons 是进行中的活塞移动动画（目标格 → 最终方块）；受 redstoneMu 保护。
	movingPistons        map[containerKey]*movingPistonBlock
	redstoneUpdateMu     sync.Mutex
	redstoneUpdateQueue  []containerKey
	redstoneUpdateQueued map[containerKey]struct{}

	// 幽匿（sculk）：传感器相位、尖啸者尖啸计时与尖啸警告等级，受
	// sculkMu 保护（见 sculk.go）。
	sculkMu             sync.Mutex
	sculkSensors        map[containerKey]sculkSensorState
	sculkShriekers      map[containerKey]int
	sculkWarning        int
	sculkWarningIdle    int
	sculkPlayerWarnings map[[16]byte]*sculkPlayerWarningState
	sculkBloomTimers    map[containerKey]int
	// sculkCursors 保存未耗尽的幽匿催发体传播游标，跨 tick 与存档持久化推进。
	sculkCursorsMu sync.Mutex
	sculkCursors   []sculkCursorRecord

	// frostedIceTicks 保存服务端级（含离线/重载恢复）冰霜行者霜冰老化计划刻。
	frostedIceMu    sync.Mutex
	frostedIceTicks map[containerKey]int32

	// 漏斗传输：hoppers 是已注册的漏斗运行时状态（受 hopperMu 保护）；
	// containerTransferMu 串行化“从方块实体载入容器内容”与漏斗搬运事务。
	hopperMu             sync.Mutex
	hoppers              map[containerKey]*hopperState
	hopperTickBuf        []*hopperState
	hopperTypeID         int32
	hoppersEnabled       bool
	redstoneUpdateActive bool
	hopperScanCounter    int
	containerTransferMu  sync.Mutex

	// 堆肥桶定时转换：composterDue 是待转换堆肥桶的到期表（受 composterMu
	// 保护）；composterScanCounter 是 level-7 兜底扫描计数。
	composterMu          sync.Mutex
	composterDue         map[composterKey]int64
	composterScanCounter int
}

// farmingManager 封装农作物、耕地、铜氧化与 section 随机刻抽样状态。
type farmingManager struct {
	farmMu               sync.RWMutex
	crops                map[containerKey]struct{}
	farmlands            map[containerKey]struct{}
	copperBlocks         map[containerKey]struct{}
	grassSections        map[farmSection]struct{}
	randomTickSections   map[farmSection]*world.Chunk
	farmCropScratch      []containerKey
	farmFarmlandScratch  []containerKey
	farmCopperScratch    []containerKey
	randomSectionScratch []farmSectionEntry
	soundHoeTill         int32
	soundCropPlant       int32
	soundBoneMealUse     int32
}

// blockTickManager 封装流体计划刻与方块实体（容器、地图、熔炉、营火、干燥恶魂、信标、酿造台）。
type blockTickManager struct {
	// 流体（水/岩浆）计划刻表（受 fluidMu 保护，见 fluids.go）。
	fluidMu      sync.Mutex
	fluidTickNow int
	fluidTicks   map[scheduledTickKey]int
	fluidBuckets map[int][]scheduledTickKey
	fluidOrder   map[scheduledTickKey]int64
	fluidSeq     int64

	// containers 是已打开容器（按维度 + 方块坐标索引），受 containerMu 保护。
	containerDefs map[string]*containerDef
	containerMu   sync.Mutex
	containers    map[containerKey]*containerState

	// maps 是服务端地图数据（MapItemSavedData 的 gmcs 实现，受 mapMu 保护）。
	mapMu     sync.Mutex
	maps      map[int32]*mapState
	nextMapID int32

	// 熔炉系统：furnaces 是已注册的熔炉运行时状态（按维度 + 方块坐标索引）。
	furnaceMu          sync.Mutex
	furnaces           map[containerKey]*furnaceState
	cookKinds          map[int32]registry.CookingKind
	furnaceScanCounter int

	// 营火系统：campfires 是已注册的营火运行时状态（按维度 + 方块坐标索引）。
	campfireMu          sync.Mutex
	campfires           map[containerKey]*campfireState
	campfireScanCounter int

	// 干燥恶魂水合：driedGhasts 是已登记的水合计时（按维度 + 方块坐标索引）。
	driedGhastMu sync.Mutex
	driedGhasts  map[containerKey]*driedGhastProgress

	// 信标系统：beacons 是已激活信标的位置（按维度 + 方块坐标索引）及其效果选择。
	beaconMu sync.Mutex
	beacons  map[containerKey]beaconSelection

	// 酿造台系统：brewings 是已注册的酿造台运行时状态（按维度 + 方块坐标索引）。
	brewingMu          sync.Mutex
	brewings           map[containerKey]*brewingState
	brewingScanCounter int
}

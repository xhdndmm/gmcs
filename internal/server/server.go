//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/logging"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const clientTimeout = 5 * time.Second

// defaultTickInterval 是实体 Tick 的默认间隔（20 TPS）。
const defaultTickInterval = 50 * time.Millisecond

// maxPreAuthPerIP 限制单个 IP 同时处于握手/登录/配置阶段的连接数，
// 防止仅靠占用预认证连接槽耗尽全服连接配额。
const maxPreAuthPerIP = 16

// preAuthLease 是单个连接占用的预认证配额；release 幂等。
type preAuthLease struct {
	server *Server
	ip     string
	once   sync.Once
}

func (l *preAuthLease) release() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		l.server.preAuthMu.Lock()
		if n := l.server.preAuth[l.ip]; n <= 1 {
			delete(l.server.preAuth, l.ip)
		} else {
			l.server.preAuth[l.ip] = n - 1
		}
		l.server.preAuthMu.Unlock()
	})
}

// scheduledTickKey 是计划刻队列键：位置 + 类型名（方块名或流体名）。
// 对应原版 LevelChunkTicks 的 ScheduledTick(type,pos) 去重语义：同一位置
// 可以同时存在不同方块/流体类型的计划刻；换方块后旧类型的计划刻到期时因
// 类型不匹配而被丢弃，不会误触发新方块。
type scheduledTickKey struct {
	containerKey
	kind string
}

type Server struct {
	config  config.Config
	metrics serverMetrics
	clients chan struct{}
	// serverLinks 是配置转换后的 Server Links 条目（启动时校验一次）。
	serverLinks []protocol.ServerLink
	// chatServicesKeys 是用于验证 Mojang 会话公钥 KeySignature 的服务
	// 公钥列表（来自 api.minecraftservices.com/publickeys 的
	// playerCertificateKeys）。为空时跳过 KeySignature 验证（保持旧行为）；
	// chatServicesKeyMu 保护启动时后台拉取与登录并发读取。
	chatServicesKeyMu    sync.RWMutex
	chatServicesKeys     []*rsa.PublicKey
	chatPublicKeysURL    string
	chatPublicKeysClient *http.Client
	// resourcePack 是配置阶段推送的资源包（SetResourcePack 预编码）；
	// nil 表示不推送。会话在 Known Packs 协商完成后读取一次。
	resourcePack atomic.Pointer[resourcePackPush]

	// worlds 是各维度的世界（惰性创建）；worldMu 保护 worlds 与 spawns。
	// 读多写少（tick 热路径按实体取世界），使用读写锁。
	// worldsCache 是 worlds 的无锁读快照（见 publishWorldsCacheLocked）。
	worldMu     sync.RWMutex
	spawnMu     sync.Mutex
	worlds      map[world.Dimension]*world.World
	worldsCache atomic.Pointer[[3]*world.World]
	spawns      map[world.Dimension]spawnPoint

	// 实体数据按维度惰性加载（维度世界首次创建时加载该维度的 entities.json）。
	entityLoadMu   sync.Mutex
	entitiesLoaded map[world.Dimension]bool
	// entitySaveMu 串行化 entities.json 的原子写入（自动保存与空闲释放可能并发）。
	entitySaveMu sync.Mutex

	// keepAliveInterval 等测试钩子之外的最小构造同样可用。
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	// preAuth 是每 IP 的预认证连接计数（受 preAuthMu 保护）。
	preAuthMu sync.Mutex
	preAuth   map[string]int
	players   map[[16]byte]*session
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
	opsMu           sync.Mutex
	opsSaveMu       sync.Mutex
	opsCommandMu    sync.Mutex
	forceLoadMu     sync.Mutex
	forceLoadSaveMu sync.Mutex
	forceLoaded     map[world.Dimension]map[world.ChunkPos]struct{}
	banIPMu         sync.Mutex
	bannedIPs       map[string]string
	// lootMu 保护战利品表注册表（见 loot.go）；lootTables 惰性创建，按规范化 id 索引。
	lootMu       sync.Mutex
	lootTables   map[string]lootTable
	datapackTags map[string]map[string][]string

	// 1.21.11 Timelines（data/<ns>/timeline/<id>.json）。
	timelinesMu     sync.RWMutex
	timelines       map[string]timelineDefinition
	timelinesLoaded bool
	// 1.21.11 Environment Attributes（dimension_type / worldgen/biome）。
	envAttrsMu     sync.RWMutex
	envDims        map[string]dimensionTypeEnvConfig
	envBiomes      map[string]biomeEnvConfig
	envAttrsLoaded bool
	// 1.21.11 Dialogs 对话框注册表与暂停菜单快捷操作列表。
	dialogsMu          sync.RWMutex
	dialogs            map[string]dialogDefinition
	dialogQuickActions []string
	dialogsLoaded      bool
	// 1.21.11 MSMP（Minecraft Server Management Protocol）连接与运行时设置锁。
	msmpMu         sync.Mutex
	msmpClients    map[*msmpClient]struct{}
	msmpSettingsMu sync.RWMutex
	// customBossMu 保护 /bossbar 创建的自定义 Boss 条；自定义条使用负数
	// 协议 id，避免与实体（Wither/末影龙）的正数 id 冲突。
	customBossMu   sync.Mutex
	customBossBars map[string]*customBossBar
	customBossSeq  atomic.Int32
	// pendingBeeHiveUpdates 记录 tickMobs 持有 entityMu 期间被填满的蜂箱，
	// 释放 entityMu 后统一触发红石邻居更新（修复比较器延迟）。
	pendingBeeHiveUpdates []containerKey
	// bossSyncMu 线性化 tick 与 /bossbar 命令的 Boss 条快照/发送。
	bossSyncMu sync.Mutex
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
	// /function 的数据包函数与函数标签，首次执行 /function 时从
	// WorldDir/datapacks 惰性加载；受 functionMu 保护。
	functionMu      sync.Mutex
	functions       map[string][]string
	functionTags    map[string][]string
	functionsLoaded bool
	functionLoadErr error
	// predicates 是数据包谓词注册表（见 predicates.go），首次使用惰性加载。
	predicateMu      sync.Mutex
	predicates       map[string]json.RawMessage
	predicatesLoaded bool
	predicateLoadErr error
	// advancements 是进度定义的惰性注册表（见 advancements.go）。
	advancements advancementRegistry
	// functionLoadTagDone 表示 #minecraft:load 已在本生命周期执行；
	// 受 functionMu 保护。
	functionLoadTagDone bool
	// scheduledMu 保护 /schedule 注册的计划函数（见 functions.go）。
	scheduledMu        sync.Mutex
	scheduledFunctions []scheduledFunction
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
	// playersSnap 是在线玩家列表的无锁快照（每次进出时重建）：
	// 写缓冲 drain 在读循环每个包后遍历它（零分配零锁）。
	playersSnap atomic.Pointer[[]*session]
	wg          sync.WaitGroup
	closing     bool
	// stopOnce/stopCh 允许 /stop 请求 Serve 优雅关闭。
	stopOnce sync.Once
	stopCh   chan struct{}
	// savesOff 是 /save-off 的运行时开关；显式 /save-all 与关闭仍会保存。
	savesOff atomic.Bool

	entityIDs         atomic.Int32
	keepAliveInterval time.Duration
	// worldAge 是世界时间（tick，每次 tick 递增；用于昼夜与 Update Time）。
	worldAge atomic.Int64

	// 实体状态：mobs、items 与各自的字段受 entityMu 保护。
	entityMu sync.Mutex
	mobs     map[int32]*mob
	items    map[int32]*itemEntity
	// mobSpawnTicks 是各类别独立的刷怪计时器（见 spawn_quota.go）。
	mobSpawnTicks [mobCategoryCount]int
	// mobVanillaSpawnTicks 是各原版 MobCategory 独立的刷怪计时器（见 spawn_quota.go）。
	mobVanillaSpawnTicks [vanillaMobCategoryTotal]int
	randState            atomic.Uint64
	// entityTrack 是各玩家已下发的实体集合（为靠近的玩家补发实体、
	// 为离开范围的实体补发移除；见 entity_tracking.go），受 entityMu 保护。
	entityTrack map[*session]*sessionTracker

	// tickInterval 是实体 Tick 间隔；<= 0 时禁用后台 Tick（测试手动驱动）。
	tickInterval time.Duration
	// playTimeout 是 Play 阶段单次读超时；生产默认 30 秒，测试可放宽以覆盖
	// race 模式下耗时较长的维度首次区块生成。
	playTimeout time.Duration
	// /tick 运行时控制：冻结、待执行步数、覆盖的 tick 间隔（纳秒）。
	tickFrozen    atomic.Bool
	tickSteps     atomic.Int32
	tickRateNanos atomic.Int64

	// chunkUnloadInterval 是区块内存卸载扫描的周期；<= 0 时禁用后台周期卸载
	// （测试通过显式调用 unloadFarChunks 驱动，保证断言不被周期卸载干扰）。
	chunkUnloadInterval time.Duration
	// chunkUnloadGrace 是区块卸载宽限期（见 unloadFarChunks）：区块连续
	// 远离所有玩家超过该时长才真正卸载，避免玩家在卸载边界来回移动时
	// 反复加载/卸载/写盘；<= 0 时立即卸载。
	chunkUnloadGrace time.Duration
	// dimensionIdleGrace 是“无已加入玩家的已打开维度”释放全部区块前的
	// 空闲宽限（玩家切维度/传送后旧维度短期保留，快速切回无需重建）。
	dimensionIdleGrace time.Duration
	// dimIdleSince 记录各维度最近一次“无已加入玩家”的时刻（受 dimIdleMu 保护）。
	dimIdleMu    sync.Mutex
	dimIdleSince map[world.Dimension]time.Time

	// chunkUnloadMu 串行化区块卸载与最终关服保存，避免卸载/关闭世界并发
	// 造成“世界已关闭”错误或在关闭后继续写盘。
	chunkUnloadMu sync.Mutex

	// unloadNow 由最后一名玩家退出时唤醒（容量 1、non-blocking），
	// 使空闲服务器立即释放区块资源而不必等待下一个扫描周期。
	unloadNow chan struct{}

	// 空闲资源逐级释放：服务器没有已加入玩家时，按 idleStage1Delay /
	// idleStage2Delay / idleStage3Delay / idleStage4Delay 依次释放运行时缓存、
	// 实体、非主世界维度和全部维度。任一值为 0 表示禁用对应阶段；默认值见 newServer。
	idleMu          sync.Mutex
	idleSince       time.Time
	idleStage       int
	idleStage1Delay time.Duration
	idleStage2Delay time.Duration
	idleStage3Delay time.Duration
	idleStage4Delay time.Duration
	// idleReleaseMu 串行化阶段释放，避免周期卸载与显式调用同时保存实体/关闭世界。
	idleReleaseMu sync.Mutex

	// playerAutosaveInterval 是玩家数据的周期保存间隔；<= 0 时禁用
	// （测试可显式调用 saveAllPlayerData 驱动）。
	playerAutosaveInterval time.Duration

	// 出生点（世界坐标，脚部位置）；按维度惰性计算。
	// 世界边界：中心、半边长与读写锁；0 表示未启用边界。
	borderMu            sync.RWMutex
	borderCenterX       float64
	borderCenterZ       float64
	borderHalfSize      float64
	borderDamageAmount  float64
	borderDamageBuffer  float64
	borderWarningBlocks int32
	borderWarningTime   int32
	borderTargetHalf    float64
	borderStep          float64
	borderTicksLeft     int
	// defaultGameMode 是新玩家的游戏模式。
	defaultGameMode uint8
	// difficulty/difficultyLockFlag 是世界难度与锁定标志（原版 Difficulty 序号）。
	// difficultyMu 串行化 Play 阶段客户端的难度修改与锁定切换，保证
	// “锁定检查 + 写入”原子（原版在服务器主线程串行处理这两个包）。
	difficultyMu       sync.Mutex
	difficulty         atomic.Uint32
	difficultyLockFlag atomic.Bool
	// rules 是已实现的游戏规则（持久化到 level.json）。
	rules gameRuleState
	// mobsEnabled 为 false 时禁用全部生物逻辑（注册表数据缺失时）。
	mobsEnabled bool
	// wanderingTrader 是流浪商人生成/消失生命周期状态（仅 tick goroutine 读写）。
	wanderingTrader wanderingTraderSpawner
	// emptyWorldTicks / hadJoinedPlayer 对齐原版 1.21.9+ ServerLevel.emptyTime：
	// 1.21.9 移除永久出生点区块后，无玩家时仅在存在 /forceload 强加载区块或
	// 最后一名玩家离开后的 300 tick（EMPTY_TIME_NO_TICK）窗口内继续推进实体与计划刻。
	emptyWorldTicks atomic.Int64
	hadJoinedPlayer atomic.Bool
	// sculkCursors 保存未耗尽的幽匿催发体传播游标，跨 tick 与存档持久化推进。
	sculkCursorsMu sync.Mutex
	sculkCursors   []sculkCursorRecord
	// frostedIceTicks 保存服务端级（含离线/重载恢复）冰霜行者霜冰老化计划刻。
	frostedIceMu    sync.Mutex
	frostedIceTicks map[containerKey]int32
	// 命令聊天使用的 chat_type 注册表 ID（emote / msg incoming/outgoing）。
	chatTypeEmoteID       int32
	chatTypeMsgIncomingID int32
	chatTypeMsgOutgoingID int32
	// 玩家实体同步（注册表缺少玩家实体类型时禁用）。
	playerTypeID          int32
	playerEntitiesEnabled bool
	// 生物/伤害系统使用的注册表 ID（按种类索引）。
	zombieTypeID             int32
	mobTypeIDs               map[mobKind]int32
	mobHurtSounds            map[mobKind]int32
	mobDeathSounds           map[mobKind]int32
	mobAttackDamageTypeID    int32
	playerAttackDamageTypeID int32
	fallDamageTypeID         int32
	borderDamageTypeID       int32
	arrowDamageTypeID        int32
	explosionDamageTypeID    int32
	magicDamageTypeID        int32
	witherDamageTypeID       int32
	// 环境伤害（岩浆/着火/溺水/岩浆块/仙人掌）。
	lavaDamageTypeID     int32
	fireDamageTypeID     int32
	drownDamageTypeID    int32
	hotFloorDamageTypeID int32
	cactusDamageTypeID   int32
	campfireDamageTypeID int32
	starveDamageTypeID   int32
	soundMobHurt         int32
	soundMobDeath        int32
	soundPlayerHurt      int32
	soundShieldBlock     int32

	// 箭矢系统（骷髅的远程攻击；与生物系统一同启用/禁用）。
	arrowTypeID            int32
	spectralArrowTypeID    int32
	tridentTypeID          int32
	enderPearlTypeID       int32
	breezeWindChargeTypeID int32
	// pathCheck 是 AI 三维寻路复用的节点检查上下文（避免每帧闭包分配）。
	pathCheck              mobPathCheck
	witherSkullTypeID      int32
	snowballTypeID         int32
	eggTypeID              int32
	experienceBottleTypeID int32
	llamaSpitTypeID        int32
	smallFireballTypeID    int32
	largeFireballTypeID    int32
	splashPotionTypeID     int32
	lingeringPotionTypeID  int32
	soundArrowShoot        int32
	soundArrowHit          int32
	soundArrowHitBlock     int32
	soundTridentThrow      int32
	soundTridentHit        int32
	soundTridentHitGround  int32
	soundTridentReturn     int32
	soundTridentRiptide1   int32
	soundTridentRiptide2   int32
	soundTridentRiptide3   int32
	soundCreeperPrime      int32
	arrowsEnabled          bool
	// arrows 是飞行中的箭矢（受 entityMu 保护）。
	arrows map[int32]*arrowEntity
	// potionClouds 是滞留药水形成的地面效果云（受 entityMu 保护）。
	potionClouds []*potionCloud
	// areaEffectClouds 是 /summon 生成的独立区域云（受 entityMu 保护）。
	areaEffectClouds []*dragonBreathCloud
	// entityPassengers 是非生物父实体（展示框/画/末地水晶/显示实体）的
	// 递归 Passengers 子生物列表；受 entityMu 保护，仅运行时保存。
	entityPassengers map[int32][]*mob

	// TNT 实体（发射器/打火石点燃；注册表缺少时禁用）。
	tntTypeID     int32
	soundTntPrime int32
	tntsEnabled   bool
	// tnts 是点燃中的 TNT（受 entityMu 保护）。
	tnts map[int32]*primedTnt

	// 传送门音效（点燃/激活/传送；New 中解析）。
	soundFlintUse           int32
	soundEndPortalFrameFill int32
	soundEndPortalSpawn     int32
	soundPortalTravel       int32
	// soundEndermanTeleport 是末影人传送音效（缺失时静默跳过）。
	soundEndermanTeleport int32

	// 生成阶段产生的展示框（例如末地船鞘翅）；受 entityMu 保护。
	itemFrameTypeID      int32
	glowItemFrameTypeID  int32
	paintingTypeID       int32
	frames               map[int32]*frameEntity
	paintings            map[int32]*paintingEntity
	textDisplayTypeID    int32
	itemDisplayTypeID    int32
	blockDisplayTypeID   int32
	markerTypeID         int32
	interactionTypeID    int32
	displays             map[int32]*displayEntity
	fallingBlocks        map[int32]*fallingBlock
	fallingTypeID        int32
	fireworkRocketTypeID int32
	fireworkRocketItemID int32
	shulkerBullets       map[int32]*shulkerBullet
	shulkerBulletTypeID  int32
	// evokerFangs 是唤魔者尖牙（20 tick 预警后伤害周围实体；不持久化）。
	evokerFangs      map[int32]*evokerFang
	evokerFangTypeID int32
	// ominousItemSpawners 是不祥物品生成器（倒计时后掉落物品；受 entityMu
	// 保护，不持久化）。
	ominousItemSpawners      map[int32]*ominousItemSpawner
	ominousItemSpawnerTypeID int32
	eyeOfEnders              map[int32]*eyeOfEnderEntity
	eyeOfEnderTypeID         int32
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
	raidMu  sync.Mutex
	raids   map[int32]*raidState
	raidSeq int32
	// dataStorage 保存 /data storage 命名空间数据（持久化到 data_storage.json）。
	dataStorageMu sync.Mutex
	dataStorage   map[string]map[string]any
	// dragonFight 状态持久化（level.json 的 dragon_fight 字段）。
	dragonFightMu          sync.Mutex
	dragonKilled           bool
	dragonPreviouslyKilled bool
	dragonGateways         []int
	// patrols 是活动巡逻队与巡逻生成冷却（受 patrolMu 保护；内存态，
	// 不持久化，见 patrol.go）。
	patrolMu       sync.Mutex
	patrols        map[int32]*patrolState
	patrolCooldown int
	// 结构刷怪笼扫描计数（每 20 tick 一次）。
	spawnerTicks int
	// structureSpawnMu/structureSpawnCache 缓存结构专属刷怪的区块识别结果
	// （见 structure_spawns.go）。
	structureSpawnMu    sync.Mutex
	structureSpawnCache map[structureSpawnKey]structureSpawnCacheEntry
	// 末影龙与末地水晶（受 entityMu 保护）。
	dragonTypeID         int32
	dragonFireballTypeID int32
	endCrystalTypeID     int32
	dragon               *dragonEntity
	dragonCrystals       []*endCrystal
	// 龙死亡后出口传送门逐阶段构建状态（受 entityMu 保护）：
	// 0=完成/空闲，1=基座，2=传送门核心，3=龙蛋，4=折跃门。
	dragonPortalStage     int
	dragonPortalFirstKill bool
	dragonPortalCenterY   int

	// 简单载具（船/矿车）：受 entityMu 保护。
	vehicles       map[int32]*vehicle
	vehicleTypeIDs map[string]int32
	vehicleTypeMu  sync.Mutex

	// 掉落物系统（注册表缺少物品实体类型或拾取音效时禁用）。
	itemTypeID      int32
	soundItemPickup int32
	itemsEnabled    bool

	// 经验球系统（注册表缺少经验球实体类型时禁用）；xpOrbs 受 entityMu 保护。
	xpOrbTypeID   int32
	xpOrbsEnabled bool
	xpOrbs        map[int32]*xpOrb

	// 雷暴闪电（注册表缺少闪电实体/音效/伤害类型时禁用）；
	// lightningBolts 是仍在显示的闪电实体（受 entityMu 保护，见 lightning.go）。
	lightningTypeID       int32
	soundLightningThunder int32
	soundLightningImpact  int32
	lightningDamageTypeID int32
	fireworkDamageTypeID  int32
	lightningEnabled      bool
	lightningBolts        map[int32]*lightningBolt
	// lightningRods 是已加载区块中的避雷针位置索引（受 lightningMu 保护），
	// 避免落雷时扫描 128 格范围内的全部方块。
	lightningMu   sync.Mutex
	lightningRods map[containerKey]struct{}

	// precipitationCursor 是群系降水抽样的玩家轮转游标（只由主 tick 线程访问，
	// 见 precipitation.go）。
	precipitationCursor int

	// 漏斗传输：hoppers 是已注册的漏斗运行时状态（受 hopperMu 保护）；
	// containerTransferMu 串行化“从方块实体载入容器内容”与漏斗搬运事务。
	hopperMu            sync.Mutex
	hoppers             map[containerKey]*hopperState
	hopperTickBuf       []*hopperState
	hopperTypeID        int32
	hoppersEnabled      bool
	hopperScanCounter   int
	containerTransferMu sync.Mutex
	// gameTicks 是单调递增的游戏刻计数（漏斗错峰规则用）。
	gameTicks atomic.Int64
	// 堆肥桶定时转换：composterDue 是待转换堆肥桶的到期表（受 composterMu
	// 保护）；composterScanCounter 是 level-7 兜底扫描计数。
	composterMu          sync.Mutex
	composterDue         map[composterKey]int64
	composterScanCounter int
	// 农业：crops/farmlands 是已登记的作物与耕地位置（受 farmMu 保护）；
	// 三个 scratch 切片是 tick 热路径复用的“本帧被随机刻选中”的键快照
	// （仅 tick goroutine 使用）。农场表可能包含大量草方块，因此 tick 只
	// 复制被 3/4096 选中的键，不逐帧复制全表。
	farmMu       sync.RWMutex
	crops        map[containerKey]struct{}
	farmlands    map[containerKey]struct{}
	copperBlocks map[containerKey]struct{}
	// grassSections 是含草方块的 section 集合。草方块是最常见的随机刻
	// 方块，逐方块登记会让 registry 随已加载地表面积线性膨胀；改为每 tick
	// 对每个 section 抽 3 个随机位置（与原版随机刻选择方式一致），成本只
	// 取决于 section 数而不是草方块数。
	grassSections map[farmSection]struct{}
	// randomTickSections 是含“section 抽样”随机刻方块（藤蔓/洞穴藤蔓/
	// 甘蔗/菌岩等世界生成密集方块）的 section 集合，见 tickRandomTickSections。
	randomTickSections   map[farmSection]*world.Chunk
	farmCropScratch      []containerKey
	farmFarmlandScratch  []containerKey
	farmCopperScratch    []containerKey
	randomSectionScratch []farmSectionEntry
	// soundHoeTill/soundCropPlant/soundBoneMealUse 是农业音效（缺失时为 0，静默）。
	soundHoeTill     int32
	soundCropPlant   int32
	soundBoneMealUse int32

	// 天气（见 weather.go）：weather 受 weatherMu 保护（tick goroutine 写、
	// 命令与登录路径读）；rainingFlag 是只读快照，供实体环境扫描等热路径
	// 无锁查询（每只生物每 tick 都会问一次）；fxRand 是与玩法随机流
	// （randState）分离的确定性随机源，天气与音高抖动共用，避免改变
	// 既有测试依赖的 nextRandom 序列；weatherEnabled 为 false 时
	// 完全不推进天气（测试通过 joinServer 关闭，保证既有用例的确定性）。
	weatherMu          sync.Mutex
	weather            weatherState
	rainingFlag        atomic.Bool
	fxRand             atomic.Uint64
	deterministicOrder bool
	hibernating        atomic.Bool
	hibernateMu        sync.Mutex
	hibernatedDims     []world.Dimension
	hibernateSince     atomic.Int64
	hibernateCount     atomic.Int64
	wakeCount          atomic.Int64
	agentMu            sync.RWMutex
	agents             map[string]*VirtualAgent
	agentSnapshots     map[string]*MemorySnapshot
	agentSnapSeq       atomic.Int64
	weatherEnabled     bool

	// 延迟光照重发队列（超大范围红石/爆炸分帧重发，不丢弃超额 dirty chunk）。
	lightResendMu    sync.Mutex
	lightResendQueue []lightResendEntry
	lightResendSet   map[lightResendEntry]struct{}
	// tickScratch 是 tick 热路径复用的临时切片（由单线程 tick 驱动填充，
	// 见 tickScratch 的说明）。
	tickScratch tickScratch
	// aiPool 是有界可复用的跨生物 AI 并行预计算工作池（见 ai_parallel.go）。
	aiPool aiWorkerPool

	// 门/活板门/栅栏门开合音效（按 BlockSetType 分组；缺失时为 0，静默）。
	soundDoorOpen       [openableSoundGroups]int32
	soundDoorClose      [openableSoundGroups]int32
	soundTrapdoorOpen   [openableSoundGroups]int32
	soundTrapdoorClose  [openableSoundGroups]int32
	soundFenceGateOpen  int32
	soundFenceGateClose int32

	// 压力板点击音效（按木质/石质/金属分组；缺失时播放时静默跳过）。
	plateClickOn  [plateSoundGroups]int32
	plateClickOff [plateSoundGroups]int32

	// 容器系统：containerDefs 是方块名 → 容器定义（注册表数据缺失时为空）；
	// 红石：计划刻表、火把熔断统计与 tick 计数（均受 redstoneMu 保护）。
	redstoneMu    sync.Mutex
	redstoneTicks map[scheduledTickKey]int
	redstoneOrder map[scheduledTickKey]int64
	// redstonePriority 对应原版 TickPriority（越小越先执行）。
	redstonePriority  map[scheduledTickKey]int
	redstoneSeq       int64
	torchToggles      map[containerKey][]int64
	redstoneTickCount int64
	// movingPistons 是进行中的活塞移动动画（目标格 → 最终方块）；受 redstoneMu 保护。
	movingPistons map[containerKey]*movingPistonBlock

	// 幽匿（sculk）：传感器相位、尖啸者尖啸计时与尖啸警告等级，受
	// sculkMu 保护（见 sculk.go）。
	sculkMu             sync.Mutex
	sculkSensors        map[containerKey]sculkSensorState
	sculkShriekers      map[containerKey]int
	sculkWarning        int
	sculkWarningIdle    int
	sculkPlayerWarnings map[[16]byte]*sculkPlayerWarningState
	sculkBloomTimers    map[containerKey]int
	// creakingHearts 是鸣骇者心脏方块 → 绑定的鸣骇者实体 ID（受 entityMu
	// 保护，见 creaking_heart.go）。
	creakingHearts map[containerKey]int32
	// pendingCreakingHeartBreaks 是伤害转嫁耗尽生命、待移除的心脏方块
	// （受 entityMu 保护；在持有 entityMu 的伤害路径登记，tick 末尾在锁外
	// 移除，见 creaking_heart.go）。
	pendingCreakingHeartBreaks []containerKey

	// 流体（水/岩浆）计划刻表（受 fluidMu 保护，见 fluids.go）。
	// fluidTicks 记录每个 key 的到期刻（相对于 fluidTickNow），
	// fluidBuckets 按到期刻分桶，使 tickFluids 仅处理本 tick 到期条目（O(due)）。
	fluidMu      sync.Mutex
	fluidTickNow int
	fluidTicks   map[scheduledTickKey]int
	fluidBuckets map[int][]scheduledTickKey
	// fluidOrder/fluidSeq 记录调度顺序，保证同一 tick 到期的流体计划刻
	// 不依赖 map 遍历顺序（对应 LevelTicks 的 subTickOrder）。
	fluidOrder map[scheduledTickKey]int64
	fluidSeq   int64

	// containers 是已打开容器（按维度 + 方块坐标索引），受 containerMu 保护。
	containerDefs map[string]*containerDef
	containerMu   sync.Mutex
	containers    map[containerKey]*containerState

	// maps 是服务端地图数据（MapItemSavedData 的 gmcs 实现，受 mapMu 保护）。
	mapMu     sync.Mutex
	maps      map[int32]*mapState
	nextMapID int32

	// 熔炉系统：furnaces 是已注册的熔炉运行时状态（按维度 + 方块坐标索引），
	// 受 furnaceMu 保护；cookKinds 是方块实体类型 → 烹饪类型映射。
	furnaceMu          sync.Mutex
	furnaces           map[containerKey]*furnaceState
	cookKinds          map[int32]registry.CookingKind
	furnaceScanCounter int

	// 营火系统：campfires 是已注册的营火运行时状态（按维度 + 方块坐标索引），
	// 受 campfireMu 保护（见 campfire.go）。
	campfireMu          sync.Mutex
	campfires           map[containerKey]*campfireState
	campfireScanCounter int

	// 干燥恶魂水合：driedGhasts 是已登记的水合计时（按维度 + 方块坐标索引），
	// 受 driedGhastMu 保护（见 dried_ghast.go）。hydration 阶段本身保存在
	// 方块状态里，这里只保存当前阶段的计时。
	driedGhastMu sync.Mutex
	driedGhasts  map[containerKey]*driedGhastProgress

	// 信标系统：beacons 是已激活信标的位置（按维度 + 方块坐标索引）及其效果
	// 选择，受 beaconMu 保护（见 blocks.go 的信标实现）。激活状态与选择只存
	// 内存：重启后需要重新放入支付物品（world.BlockEntity 没有原版的效数字段）。
	beaconMu sync.Mutex
	beacons  map[containerKey]beaconSelection

	// 酿造台系统：brewings 是已注册的酿造台运行时状态（按维度 + 方块坐标索引），
	// 受 brewingMu 保护。
	brewingMu          sync.Mutex
	brewings           map[containerKey]*brewingState
	brewingScanCounter int

	// fallDamageMultipliers 是落点方块的摔落伤害倍率（New 中解析）。
	fallDamageMultipliers map[uint16]float32

	// recipeBook 是启动时构建的配方书共享数据（注册表缺失时为 nil）。
	recipeBook *recipeBook

	// 配置阶段共享的预编码数据包（内容与玩家无关，只读共享）。
	registryPackets [][]byte
	tagsPacket      []byte

	// chunkPackets 是跨玩家共享的区块数据包缓存（见 chunkPacket）。
	chunkPackets chunkPacketCache
	// chunkCacheGeneration 在空闲全量卸载时递增，丢弃此前开始编码、
	// 卸载后才完成的迟到帧，避免它们重新填充已清空的帧缓存。
	chunkCacheGeneration atomic.Uint64
	// chunkCacheIdle 在空闲全量卸载期间/之后为 true；新玩家注册后清除。
	// 它阻止在途区块流在无玩家时重新填充帧缓存。
	chunkCacheIdle atomic.Bool
	// chunkSendMu 串行化“区块帧入队”和“方块更新入队”，保证迟到的
	// 旧区块帧不会覆盖已经发送的 TNT/方块变化。
	chunkSendMu sync.Mutex

	// rareScans 缓存附近区块的稀有方块扫描结果（铁傀儡南瓜、鸣骇者心脏），
	// 按区块 revision 失效；见 rare_scan.go。
	rareScans rareScanCache
	// 以下 scratch 只在 Tick goroutine 中使用，跨帧复用避免逐帧分配。
	creakingChunkScratch     map[ironGolemBuildChunk]struct{}
	creakingHeartSeenScratch map[containerKey]struct{}
	// 农场/草方块随机刻的玩家模拟范围包围盒缓存（见 farm_sim.go）。
	farmBoxes        []farmSimBox
	farmBoxesScratch []farmSimBox
	farmBoxesTick    int64
	farmBoxesValid   bool

	// rsaKey 用于正版登录的加密握手（仅在线模式生成）。
	rsaKey *rsa.PrivateKey
	// httpClient 用于访问会话服务器。
	httpClient *http.Client
	// profileAPIURL 是 /fetchprofile 按玩家名查询档案的服务基地址
	// （默认 https://api.mojang.com）；测试可替换为 httptest 服务。
	profileAPIURL string

	// 玩家数据（players.json）：受 playerDataMu 保护，按 UUID 索引。
	playerDataMu sync.Mutex
	playerData   map[[16]byte]playerRecord

	// permissionIndex 是 players → 权限节点的索引（玩家名小写；
	// "*" 条目对所有玩家生效）。在 New 中从配置构建。
	permissionIndex map[string][]string

	// audit 是审计日志（聊天/命令/玩家进出，JSONL 格式）；
	// auditClose 在服务器关闭时关闭文件。
	audit      *slog.Logger
	auditClose io.Closer
}

// spawnPoint 是一个维度的出生点（脚部世界坐标）。
type spawnPoint struct {
	x, y, z float64
}

// worldFor 返回维度对应的世界；未创建时惰性创建（下界/末地按需加载，
// 避免不进入这些维度的服务器/测试承担启动成本）。无法创建时回退主世界。
// 首次创建维度时加载该维度的实体数据。
func (s *Server) worldFor(dim world.Dimension) *world.World {
	// 快路径：已创建的维度直接返回（tick 热路径每个实体每帧调用一次）。
	// 走无锁快照，避免每实体一次 RWMutex；快照在创建/替换维度时重建。
	if cache := s.worldsCache.Load(); cache != nil && int(dim) < len(cache) {
		if existing := cache[dim]; existing != nil {
			return existing
		}
	}
	s.worldMu.RLock()
	if existing, ok := s.worlds[dim]; ok {
		s.worldMu.RUnlock()
		return existing
	}
	s.worldMu.RUnlock()
	s.worldMu.Lock()
	_, existed := s.worlds[dim]
	gameWorld := s.worldForLocked(dim)
	s.worldMu.Unlock()
	if !existed && gameWorld != nil && s.config.WorldDir != "" && gameWorld.Dimension() == dim {
		s.ensureEntitiesLoaded(dim)
	}
	return gameWorld
}

// publishWorldsCacheLocked 在持有 worldMu 时重建 worldFor 的无锁读快照。
// 快照只包含已创建的维度（nil 槽走慢路径，语义不变）。
func (s *Server) publishWorldsCacheLocked() {
	var cache [3]*world.World
	for dim, gameWorld := range s.worlds {
		if int(dim) < len(cache) {
			cache[dim] = gameWorld
		}
	}
	s.worldsCache.Store(&cache)
}

// ensureEntitiesLoaded 首次访问维度时加载该维度的持久化实体（幂等）。
func (s *Server) ensureEntitiesLoaded(dim world.Dimension) {
	if !s.mobsEnabled && !s.itemsEnabled {
		return
	}
	s.entityLoadMu.Lock()
	defer s.entityLoadMu.Unlock()
	if s.entitiesLoaded == nil {
		s.entitiesLoaded = make(map[world.Dimension]bool, 3)
	}
	if s.entitiesLoaded[dim] {
		return
	}
	s.entitiesLoaded[dim] = true
	if err := s.loadEntitiesFor(dim); err != nil {
		slog.Error("加载实体数据失败", "dimension", dim, "error", err)
	}
}

// worldForLocked 在持有 worldMu 时获取/创建维度世界。
// 世界目录为空（测试中的轻量服务器）或创建失败时返回 nil / 已加载的主世界。
func (s *Server) worldForLocked(dim world.Dimension) *world.World {
	if existing, ok := s.worlds[dim]; ok {
		return existing
	}
	if s.config.WorldDir == "" {
		return nil // 未配置世界目录（仅命令/权限测试的轻量服务器）
	}
	if s.worlds == nil {
		s.worlds = make(map[world.Dimension]*world.World)
	}
	dir := s.config.WorldDir
	if sub := world.DimensionDir(dim); sub != "" {
		dir = filepath.Join(dir, sub)
	}
	generator, err := world.NewGenerator(dim, s.config.WorldSeed)
	if err != nil {
		slog.Error("创建维度生成器失败，回退到主世界", "dimension", dim, "error", err)
		return s.worlds[world.DimensionOverworld]
	}
	if vanilla, ok := generator.(*world.VanillaGenerator); ok && s.config.WorldDir != "" {
		vanilla.SetStructureCacheDir(filepath.Join(s.config.WorldDir, "structure_starts"))
	}
	gameWorld, err := world.OpenDimension(dir, generator, dim)
	if err != nil {
		slog.Error("打开维度世界失败，回退到主世界", "dimension", dim, "error", err)
		return s.worlds[world.DimensionOverworld]
	}
	// 区块加载跟踪：新加载的区块里可能有漏斗，需要在加载后立即注册。
	gameWorld.EnableChunkLoadTracking()
	s.worlds[dim] = gameWorld
	s.publishWorldsCacheLocked()
	slog.Info("dimension loaded", "dimension", dim, "dir", dir)
	return gameWorld
}

// spawnPositionFor 返回维度出生点（脚部世界坐标），惰性计算并缓存。
func (s *Server) spawnPositionFor(dim world.Dimension) (x, y, z float64) {
	// spawnMu 串行化出生点搜索（可能生成多个区块），但不持有 worldMu：
	// 搜索期间其他维度/区块加载不能被一个慢速出生点阻塞。
	s.spawnMu.Lock()
	defer s.spawnMu.Unlock()

	s.worldMu.Lock()
	if point, ok := s.spawns[dim]; ok {
		s.worldMu.Unlock()
		return point.x, point.y, point.z
	}
	if s.spawns == nil {
		s.spawns = make(map[world.Dimension]spawnPoint)
	}
	gameWorld := s.worldForLocked(dim)
	s.worldMu.Unlock()
	if gameWorld == nil {
		return 0, world.FlatSpawnY, 0
	}

	_, _, borderHalf := s.worldBorderSnapshot()
	x, y, z, ok := gameWorld.FindSpawn(borderHalf)
	if !ok {
		// 搜索范围内没有可用地势：回退到原点上方（生成器给出的高度）。
		x, y, z = 0.5, float64(gameWorld.SurfaceY(0, 0)+1), 0.5
		slog.Warn("未在搜索范围内找到出生点，回退到原点", "dimension", dim)
	}

	s.worldMu.Lock()
	if point, exists := s.spawns[dim]; exists {
		x, y, z = point.x, point.y, point.z
	} else {
		s.spawns[dim] = spawnPoint{x: x, y: y, z: z}
	}
	s.worldMu.Unlock()
	return x, y, z
}

// closeWorlds 关闭全部已加载的维度世界（保存区块）。
func (s *Server) closeWorlds() error {
	if err := s.saveCommandState(); err != nil {
		slog.Error("保存命令状态失败", "error", err)
	}
	s.finishMovingPistons(true)
	s.chunkUnloadMu.Lock()
	defer s.chunkUnloadMu.Unlock()
	s.worldMu.Lock()
	worlds := make([]*world.World, 0, len(s.worlds))
	for _, gameWorld := range s.worlds {
		worlds = append(worlds, gameWorld)
	}
	s.worldMu.Unlock()
	var firstErr error
	for _, gameWorld := range worlds {
		if err := gameWorld.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// autosaveLoop 周期保存全部已加载维度世界，直到 ctx 取消。
func (s *Server) autosaveLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.savesOff.Load() {
				continue
			}
			s.worldMu.Lock()
			worlds := make([]*world.World, 0, len(s.worlds))
			for _, gameWorld := range s.worlds {
				worlds = append(worlds, gameWorld)
			}
			s.worldMu.Unlock()
			// 区块保存异步入队 + 写合并：不阻塞自动保存循环继续写
			// level.dat/地图/命令状态，多次周期保存/短期修改由 World 的
			// async worker 合并为同区域一次写盘；/save-all 与 Close 仍走
			// 同步 Flush 保证立即持久化。
			for _, gameWorld := range worlds {
				gameWorld.QueueFlushAsync()
			}
			// 世界时间与天气（原版写入主世界 level.dat）。
			if err := s.saveLevelState(); err != nil {
				slog.Error("保存世界级别状态失败", "error", err)
			}
			if err := s.saveMaps(); err != nil {
				slog.Error("保存地图数据失败", "error", err)
			}
			if err := s.saveCommandState(); err != nil {
				slog.Error("保存命令状态失败", "error", err)
			}
		}
	}
}

func New(cfg config.Config) (*Server, error) {
	return newServer(cfg, nil)
}

// newServer 是 New 的内部实现。overworldGenerator 仅用于测试注入固定地形；
// 生产路径传 nil，由 world.NewGenerator 创建原版算法生成器。
func newServer(cfg config.Config, overworldGenerator world.Generator) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	serverLinks, err := serverLinkEntries(cfg.ServerLinks)
	if err != nil {
		return nil, err
	}
	gameMode, ok := config.GameModeID(cfg.GameMode)
	if !ok {
		return nil, fmt.Errorf("未知游戏模式 %q", cfg.GameMode)
	}
	seedChanged, err := handleWorldSeedChange(cfg.WorldDir, cfg.WorldSeed, cfg.WorldSeedChangePolicy)
	if err != nil {
		return nil, err
	}
	generator := overworldGenerator
	if generator == nil {
		generator, err = world.NewGenerator(world.DimensionOverworld, cfg.WorldSeed)
		if err != nil {
			return nil, err
		}
	}
	if vanilla, ok := generator.(*world.VanillaGenerator); ok && cfg.WorldDir != "" {
		vanilla.SetStructureCacheDir(filepath.Join(cfg.WorldDir, "structure_starts"))
	}
	gameWorld, err := world.OpenDimension(cfg.WorldDir, generator, world.DimensionOverworld)
	if err != nil {
		return nil, err
	}
	// 区块加载跟踪：新加载的区块里可能有漏斗，需要在加载后立即注册。
	gameWorld.EnableChunkLoadTracking()
	if seedChanged && strings.EqualFold(strings.TrimSpace(cfg.WorldSeedChangePolicy), config.WorldSeedPolicyBlend) {
		gameWorld.SetSeamBlending(true)
	}
	// 在线模式：为加密握手生成服务器密钥对（1024 位，与客户端兼容）。
	var rsaKey *rsa.PrivateKey
	if cfg.OnlineMode {
		key, err := rsa.GenerateKey(rand.Reader, 1024)
		if err != nil {
			// 世界已启动预生成 worker：初始化失败时必须关闭，避免 goroutine 泄漏。
			_ = gameWorld.Close()
			return nil, fmt.Errorf("生成 RSA 密钥：%w", err)
		}
		rsaKey = key
	}
	server := &Server{
		config:                 cfg,
		serverLinks:            serverLinks,
		clients:                make(chan struct{}, cfg.MaxConnections),
		conns:                  make(map[net.Conn]struct{}),
		preAuth:                make(map[string]int),
		players:                make(map[[16]byte]*session),
		stopCh:                 make(chan struct{}),
		keepAliveInterval:      defaultKeepAliveInterval,
		mobs:                   make(map[int32]*mob),
		frames:                 make(map[int32]*frameEntity),
		displays:               make(map[int32]*displayEntity),
		fallingBlocks:          make(map[int32]*fallingBlock),
		items:                  make(map[int32]*itemEntity),
		xpOrbs:                 make(map[int32]*xpOrb),
		entityTrack:            make(map[*session]*sessionTracker),
		hoppers:                make(map[containerKey]*hopperState),
		tickInterval:           defaultTickInterval,
		playTimeout:            playTimeout,
		chunkUnloadInterval:    defaultChunkUnloadInterval,
		chunkUnloadGrace:       defaultChunkUnloadGrace,
		dimensionIdleGrace:     defaultDimensionIdleGrace,
		unloadNow:              make(chan struct{}, 1),
		idleStage1Delay:        30 * time.Second,
		idleStage2Delay:        2 * time.Minute,
		idleStage3Delay:        5 * time.Minute,
		idleStage4Delay:        15 * time.Minute,
		playerAutosaveInterval: defaultPlayerAutosaveInterval,
		borderHalfSize:         float64(cfg.WorldBorderSize) / 2,
		borderDamageAmount:     0.2,
		borderDamageBuffer:     5,
		borderWarningBlocks:    5,
		borderWarningTime:      15,
		defaultGameMode:        uint8(gameMode),
		rsaKey:                 rsaKey,
		httpClient:             &http.Client{Timeout: 10 * time.Second},
		profileAPIURL:          defaultProfileAPIURL,
		playerData:             make(map[[16]byte]playerRecord),
		containers:             make(map[containerKey]*containerState),
		permissionIndex:        buildPermissionIndex(cfg),
		worlds:                 map[world.Dimension]*world.World{world.DimensionOverworld: gameWorld},
		spawns:                 make(map[world.Dimension]spawnPoint),
		weatherEnabled:         true,
	}
	server.publishWorldsCacheLocked()
	difficulty, _ := config.DifficultyID(cfg.Difficulty)
	server.difficulty.Store(uint32(difficulty))
	server.difficultyLockFlag.Store(cfg.DifficultyLocked)
	server.rules.reset()
	server.fxRand.Store(fxRandDefaultSeed)
	// 预计算主世界出生点（进入世界的第一个玩家必须立即得到可用坐标）。
	server.spawnPositionFor(world.DimensionOverworld)
	server.resolveMobRegistryIDs()
	server.resolveChatTypeIDs()
	server.resolvePlayerEntityType()
	server.resolveItemRegistryIDs()
	server.resolveXPOrbRegistryIDs()
	server.resolveHopperRegistryIDs()
	server.resolveTntRegistryIDs()
	server.resolveFallingRegistryID()
	server.resolveFireworkIDs()
	server.resolveShulkerBulletID()
	server.resolveOminousItemSpawnerID()
	server.resolveEyeOfEnderID()
	server.resolveLightningIDs()
	server.resolvePlateSounds()
	server.resolveOpenableSounds()
	server.resolveFallDamageBlocks()
	server.resolveContainerDefs()
	server.initFurnaceKinds()
	server.buildRecipeBook()
	server.furnaces = make(map[containerKey]*furnaceState)
	server.brewings = make(map[containerKey]*brewingState)
	server.campfires = make(map[containerKey]*campfireState)
	server.beacons = make(map[containerKey]beaconSelection)
	server.initBrewingItems()
	initFurnaceItems()
	if server.registryPackets, server.tagsPacket, err = buildRegistryPackets(); err != nil {
		// 世界预生成 worker 已启动，构造注册表失败时同样需要释放。
		_ = gameWorld.Close()
		return nil, fmt.Errorf("构造注册表数据包：%w", err)
	}
	if len(server.containerDefs) == 0 {
		slog.Warn("容器交互已禁用：注册表数据缺失")
	}
	if !server.mobsEnabled {
		slog.Warn("生物系统已禁用：注册表数据缺失")
	}
	if !server.itemsEnabled {
		slog.Warn("掉落物系统已禁用：注册表数据缺失")
	}
	if !server.xpOrbsEnabled {
		slog.Warn("经验球系统已禁用：注册表数据缺失")
	}
	if !server.hoppersEnabled {
		slog.Warn("漏斗传输已禁用：注册表数据缺失")
	}
	// 恢复世界时间与天气（level.json；不存在时从 0 开始，与原版新世界一致）。
	if err := server.loadLevelState(); err != nil {
		slog.Error("加载世界级别状态失败", "error", err)
	}
	// 恢复 /tag 与 /scoreboard 状态（command_state.json）。
	if err := server.loadCommandState(); err != nil {
		slog.Error("加载命令状态失败", "error", err)
	}
	// 恢复 /data storage 命名空间数据（data_storage.json）。
	if err := server.loadDataStorage(); err != nil {
		slog.Error("加载 data storage 失败", "error", err)
	}
	// 恢复进行中的袭击（raids.json）。
	if err := server.loadRaids(); err != nil {
		slog.Error("加载袭击状态失败", "error", err)
	}
	// 管理名单损坏时必须 fail-fast，不能静默当成“空名单/白名单关闭”启动。
	if err := server.loadWhitelist(); err != nil {
		return nil, fmt.Errorf("加载白名单失败：%w", err)
	}
	if err := server.loadBanList(); err != nil {
		return nil, fmt.Errorf("加载封禁名单失败：%w", err)
	}
	if err := server.loadOps(); err != nil {
		return nil, fmt.Errorf("加载管理员名单失败：%w", err)
	}
	if err := server.loadForceload(); err != nil {
		return nil, fmt.Errorf("加载 forceload 失败：%w", err)
	}
	if err := server.loadBanIPs(); err != nil {
		return nil, fmt.Errorf("加载 IP 封禁名单失败：%w", err)
	}
	if err := server.loadMaps(); err != nil {
		slog.Error("加载地图数据失败", "error", err)
	}
	// 恢复上次保存的生物与掉落物（各维度的 entities.json；不存在时不做任何事）。
	// 下界/末地在对应维度第一次被访问时加载（见 worldFor/ensureEntitiesLoaded）。
	server.ensureEntitiesLoaded(world.DimensionOverworld)
	// 恢复已保存的玩家数据（players.json；不存在时按新玩家处理）。
	if err := server.loadPlayerData(); err != nil {
		slog.Error("加载玩家数据失败", "error", err)
	}
	// 审计日志（聊天/命令/玩家事件）；初始化失败不阻止启动。
	auditLogger, auditCloser, err := logging.NewAuditLogger(cfg.AuditLogFile, int64(cfg.LogMaxSizeMB)<<20)
	if err != nil {
		slog.Error("初始化审计日志失败，已禁用", "error", err)
	} else {
		server.audit = auditLogger
		server.auditClose = auditCloser
	}
	if cfg.OnlineMode && strings.TrimRight(cfg.SessionServerURL, "/") == defaultMojangSessionServerURL {
		go server.refreshChatServicesKeys()
	}
	return server, nil
}

// auditLog 写一条审计日志（event 为事件类型：chat/command/join/leave/kick 等）。
// requestStop 请求当前 Serve 优雅关闭；可重复调用。
func (s *Server) requestStop() {
	s.stopOnce.Do(func() {
		if s.stopCh != nil {
			close(s.stopCh)
		}
	})
}

func (s *Server) auditLog(event string, attrs ...any) {
	if s.audit == nil {
		return
	}
	s.audit.Info(event, attrs...)
}

// uuidString 返回 UUID 的十六进制字符串形式（审计日志与持久化用）。
func uuidString(uuid [16]byte) string {
	return hex.EncodeToString(uuid[:])
}

// spawnInfo 构造带出生点信息的世界状态（Login 与 Respawn 共用）。
func (s *Server) spawnInfo(dim world.Dimension, gameMode uint8) protocol.SpawnInfo {
	return protocol.SpawnInfo{
		DimensionTypeID:  dim.TypeID(),
		DimensionName:    dim.Name(),
		HashedSeed:       s.config.WorldSeed,
		GameMode:         gameMode,
		PreviousGameMode: 0xFF, // 未定义
		SeaLevel:         int32(dim.SeaLevel()),
	}
}

// insideBorder 报告坐标是否位于世界边界内（未启用边界时恒为 true）。
func (s *Server) insideBorder(x, z float64) bool {
	centerX, centerZ, half := s.worldBorderSnapshot()
	if half <= 0 {
		return true
	}
	return math.Abs(x-centerX) <= half && math.Abs(z-centerZ) <= half
}

func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	// 后台循环使用独立的 runCtx：/stop 关闭 stopCh 后也必须停止这些循环，
	// 否则 Serve 可能在 closeWorlds 后仍让它们访问已关闭的 World。调用方
	// 的 ctx 取消时同样通过 shutdown -> cancelRun 传播。
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	var shutdownOnce sync.Once
	shutdownDone := make(chan struct{})
	shutdown := func() {
		shutdownOnce.Do(func() {
			cancelRun()
			_ = listener.Close()
			s.mu.Lock()
			s.closing = true
			for conn := range s.conns {
				_ = conn.Close()
			}
			s.mu.Unlock()
			close(shutdownDone)
		})
	}
	stopShutdown := context.AfterFunc(ctx, shutdown)
	serveDone := make(chan struct{})
	defer close(serveDone)
	go func() {
		select {
		case <-s.stopCh:
			shutdown()
		case <-ctx.Done():
		case <-serveDone:
		}
	}()

	var loops sync.WaitGroup
	startLoop := func(loop func(context.Context)) {
		loops.Add(1)
		go func() {
			defer loops.Done()
			loop(runCtx)
		}()
	}
	// 自动保存循环：runCtx 取消（服务器关闭）时退出；最终保存由 Serve 结尾执行。
	if interval := s.config.AutosaveSeconds; interval > 0 {
		startLoop(func(loopCtx context.Context) {
			s.autosaveLoop(loopCtx, time.Duration(interval)*time.Second)
		})
	}
	// 实体 Tick 循环：推进生物 AI 并提供确定性测试入口（tickInterval <= 0 时禁用）。
	startLoop(s.tickLoop)
	// 后台 Tick 被禁用时（测试手动驱动 tick），启动低频写缓冲刷写循环：
	// 直接调用内部 API 产生的广播（不经读循环）也能在有限时间内到达
	// 客户端，不依赖调用方恰好触发其它 flush 时机。生产模式（tick > 0）
	// 由 Tick 结尾的 drain 覆盖，无需该循环。
	startLoop(s.writeDrainLoop)
	// 实体数据周期保存：runCtx 取消（服务器关闭）时退出。
	if s.mobsEnabled || s.itemsEnabled {
		startLoop(s.entityAutosaveLoop)
	}
	// 玩家数据周期保存：runCtx 取消（服务器关闭）时退出。
	if s.playerAutosaveInterval > 0 {
		startLoop(s.playerAutosaveLoop)
	}
	// 区块卸载循环：周期性把远离所有玩家的区块移出内存缓存，
	// 避免长时间跑图导致内存占用持续增长。
	startLoop(s.chunkUnloadLoop)
	startLoop(s.forceloadLoop)
	if s.config.RCONEnabled {
		startLoop(s.rconLoop)
	}
	if s.config.QueryEnabled {
		startLoop(s.queryLoop)
	}
	if s.config.ManagementServerEnabled {
		startLoop(s.msmpLoop)
	}
	if s.config.MetricsEnabled {
		startLoop(s.prometheusLoop)
	}
	if s.config.SnapshotEnabled {
		startLoop(s.snapshotLoop)
	}
	if s.config.IdleHibernateSeconds > 0 {
		startLoop(s.idleHibernateLoop)
	}
	if s.config.WebAdminEnabled {
		startLoop(s.webAdminLoop)
	}

	var serveErr error
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				serveErr = err
			}
			break
		}
		if ctx.Err() != nil {
			_ = conn.Close()
			break
		}
		select {
		case s.clients <- struct{}{}:
			s.mu.Lock()
			if s.closing {
				s.mu.Unlock()
				<-s.clients
				_ = conn.Close()
				break
			}
			s.conns[conn] = struct{}{}
			s.wg.Add(1)
			s.mu.Unlock()
			go s.serveClient(conn)
		default:
			_ = conn.Close()
		}
	}

	shutdown()
	if !stopShutdown() {
		<-shutdownDone
	}
	<-shutdownDone
	s.wg.Wait()
	loops.Wait()
	s.aiPool.close()
	// 全部会话结束、后台循环停止：保存全部已加载维度世界。
	if err := s.closeWorlds(); err != nil {
		slog.Error("failed to save the world", "error", err)
		if serveErr == nil {
			serveErr = err
		}
	}
	if s.auditClose != nil {
		_ = s.auditClose.Close()
	}
	// 保存实体数据（生物与掉落物；与世界的保存相互独立）。
	if s.mobsEnabled || s.itemsEnabled {
		if err := s.saveEntities(); err != nil {
			slog.Error("failed to save entities", "error", err)
		}
	}
	// 保存世界时间与天气（最后一次，保证时间不因重启回退）。
	if err := s.saveLevelState(); err != nil {
		slog.Error("failed to save level state", "error", err)
	}
	if err := s.saveMaps(); err != nil {
		slog.Error("failed to save map data", "error", err)
	}
	return serveErr
}

// registerPlayer 把玩家加入在线列表，返回当前在线的其他玩家。
func (s *Server) registerPlayer(player *session) []*session {
	s.mu.Lock()
	old := s.players[player.uuid]
	others := make([]*session, 0, len(s.players))
	for _, other := range s.players {
		if other != old && other != player {
			others = append(others, other)
		}
	}
	s.players[player.uuid] = player
	s.chunkCacheIdle.Store(false)
	s.publishPlayersSnapshotLocked()
	s.mu.Unlock()
	if old != nil && old != player {
		// 同 UUID 重连必须替换旧会话，不能允许两个会话同时读写同一份玩家数据。
		// 先让旧会话写入断连包并退出，再让新会话恢复存档。
		// 旧玩家实体必须从观察者处移除，但 Player Info 不能移除：新会话
		// 使用同一个 UUID，仍需要该档案条目。unregisterPlayer 在检测到
		// 在线表已指向新会话时会跳过全局 Remove/离开广播。
		s.broadcastPlayerRemove(old)
		old.kickWithComponent("multiplayer.disconnect.duplicate_login")
		if !old.waitDone(5 * time.Second) {
			slog.Warn("等待旧会话退出超时，强制关闭", "name", old.name, "uuid", uuidString(old.uuid))
			_ = old.conn.Close()
			_ = old.waitDone(time.Second)
		}
	}
	// 玩家重新加入会取消空闲释放进度；若实体曾在空闲阶段被清空，
	// 重新加载该维度持久化的实体。
	s.idleReleaseMu.Lock()
	s.resetIdleRelease()
	s.idleReleaseMu.Unlock()
	s.ensureEntitiesLoaded(player.dimensionID())
	return others
}

// publishPlayersSnapshotLocked 重建在线玩家无锁快照（调用方持有 s.mu）。
// 快照供写缓冲 drain 使用（读循环每包一次遍历事务会话，必须零分配零锁）。
func (s *Server) publishPlayersSnapshotLocked() {
	snapshot := make([]*session, 0, len(s.players))
	for _, player := range s.players {
		snapshot = append(snapshot, player)
	}
	s.playersSnap.Store(&snapshot)
}

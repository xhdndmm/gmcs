//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bufio"
	"io"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 登录/配置阶段的单次读超时：超时未收到任何数据即断开连接。
// 声明为包级变量而非常量，唯一目的是让测试把等待缩短到毫秒级
// （见 session_login_timeout_test.go）；生产默认值仍是 30 秒。
var (
	loginTimeout         = 30 * time.Second
	configurationTimeout = 30 * time.Second
)

const (
	// configurationStageTimeout 是配置阶段不可续期的绝对总时限：
	// 只重置单次读超时会让客户端用低频包无限占用预认证连接槽。
	configurationStageTimeout = 60 * time.Second
	// configurationMaxPackets 限制配置阶段数据包数量，避免无限未知包刷取。
	configurationMaxPackets = 4096
	playTimeout             = 30 * time.Second
	// 压缩阈值，与 Set Compression 发送的值一致。
	compressionThreshold = 256
	// 默认的 Keep Alive 发送间隔（测试中可调整）。
	defaultKeepAliveInterval = 10 * time.Second
)

// corePack 是本服务器参与 Known Packs 协商的 1.21.11 原版数据包。
// 协商成功后，同步注册表条目可以省略 NBT 内容，由客户端本地数据包提供。
var corePack = protocol.KnownPack{Namespace: "minecraft", ID: "core", Version: "1.21.11"}

// supportedProtocolVersion 是本服务器实现的 Minecraft 协议版本（1.21.11）。
// 其他版本的客户端会被拒绝，避免协议不匹配导致的错误行为。
const supportedProtocolVersion = 774

// session 承载一个已握手连接从登录到进入游戏的生命周期。
type session struct {
	server          *Server
	conn            net.Conn
	protocolVersion int32

	// reader/writer 是会话的读写通道；正版登录后包装为 AES/CFB8 加密流。
	// Login/Configuration 阶段 writer 指向 buffered，由同步写路径聚合并
	// Flush；进入 Play 后由 sessionOutput 的 writer goroutine 独占 writer，
	// Tick 只把完整帧放入有界队列，不再执行网络 I/O。
	reader io.Reader
	writer io.Writer
	// buffered 是网络写缓冲；测试中的轻量会话（writer 直接指向内存
	// 缓冲）保持 nil，flush 自动退化。
	buffered *bufio.Writer
	// writePending 标记缓冲中是否有未 flush 的数据（无锁检查，避免
	// Tick 结尾对每个会话反复取锁）。
	writePending atomic.Bool

	writeMu sync.Mutex
	// output 是进入 Play 阶段后的异步写队列。设置后所有网络写都只入队，
	// Tick 不再直接执行可能阻塞的 Write/Flush（见 session_output.go）。
	output *sessionOutput
	// done 在会话生命周期结束时关闭；重连替换用它等待旧会话完成保存/清理。
	done     chan struct{}
	doneOnce sync.Once
	// preAuth 是每 IP 预认证连接配额；配置完成后释放，连接本身仍受
	// MaxConnections 限制。
	preAuth *preAuthLease

	name     string
	uuid     [16]byte
	entityID int32
	// system 标记服务器自身构造的虚拟会话（函数标签与计划函数的服务器
	// 执行来源）：没有真实连接，权限校验按控制台放行。
	system      bool
	systemLevel int
	teleportID  atomic.Int32
	// teleportPending 是已发送但尚未收到 Confirm Teleportation 的 ID；
	// 用于客户端预测回滚的确认与陈旧确认包过滤。
	teleportPending atomic.Int32
	teleportSentAt  atomic.Int64
	// elytraGliding 表示玩家已通过空中跳跃输入进入鞘翅滑翔。
	elytraGliding atomic.Bool
	// poseState 是当前已广播姿态 +1（0 表示尚未设置），用于去重。
	poseState atomic.Uint32
	// absorptionSent 记录上次广播的玩家吸收生命值（Float32bits），
	// 初始 0 与进入世界时下发的默认 0 一致；变化时同步 Metadata。
	absorptionSent atomic.Uint32
	// lastMoveYaw / lastMoveYawSet 记录上一次广播的偏航角（Float32bits），
	// 用于跳过未变化的 Entity Head Rotation 包；广播可能来自读循环和
	// 物理路径，使用原子值避免竞争。
	lastMoveYaw    atomic.Uint32
	lastMoveYawSet atomic.Bool
	// clientInfo 是客户端最近一次 Client Information 上报的选项（stateMu 保护）。
	clientInfo protocol.ClientInformation
	// clientViewDistanceSet 表示客户端已经上报过 view_distance。gmcs 的
	// 测试/极简客户端可能从不发送 Client Information；此时沿用服务端视距，
	// 与原版“配置阶段必有 Client Information、默认视距 2”的路径区分开。
	clientViewDistanceSet bool
	// clientBrand 是客户端在 Custom Payload 的 minecraft:brand 通道上报的
	// 品牌名（stateMu 保护）；空字符串表示尚未上报。1.21.11 原版服务端
	// 监听器直接丢弃 Custom Payload，gmcs 记录该值仅供观察/测试，
	// 不参与玩法判定。
	clientBrand string

	// profileProperties 是会话服务器返回的玩家属性（在线模式）。
	profileProperties []protocol.GameProfileProperty
	// forwardedIP 是 Velocity 现代转发透传的真实玩家 IP（未启用代理转发时为空）。
	forwardedIP string

	// recipeMu 保护配方书的显式解锁/加锁覆盖（/recipe give|take）。
	// 覆盖值随 players.json 持久化，重连时重放。
	recipeMu        sync.Mutex
	recipeOverrides map[string]bool

	// cookieMu 保护连接级 cookie 存储与待返回请求：读循环写入，
	// 服务器 API/测试读取。
	cookieMu       sync.Mutex
	cookies        map[string][]byte
	pendingCookies map[string]struct{}

	// chatMu 保护聊天相关状态（chatSession/chatChain/chatLastSeen/
	// chatGlobalIndex）：会话读循环写入，广播路径（其他玩家的 goroutine）
	// 读取或记录待确认消息。
	chatMu sync.Mutex
	// chatSession 是客户端上报的聊天会话公钥（chat_session_update）。
	chatSession *protocol.ChatSession
	// chatChain 是聊天消息链状态（会话更新时重建；见 chat_validation.go）。
	chatChain *chatChainState
	// chatLastSeen 是消息确认窗口（每个连接一份，见 chat_validation.go）。
	chatLastSeen *chatLastSeenValidator
	// chatGlobalIndex 是发给该客户端的聊天序号（每个连接独立递增）。
	chatGlobalIndex int32

	// 区块流式加载状态：sentChunks / chunkQueue 由会话 goroutine 与后台
	// 区块流 worker 共同访问，统一由 chunkMu 保护；centerChunk 仅会话
	// goroutine 访问。
	chunkMu    sync.Mutex
	sentChunks map[world.ChunkPos]struct{}
	// chunkWindow / chunkFillStart / chunkFillDone 是区块流送服务端指标的
	// 观测状态，均由 chunkMu 保护（不新增锁），只用于 metrics.go 的诊断
	// 指标，不参与发送决策。chunkWindow 是当前中心窗口的计时/空洞状态；
	// chunkFillStart 是“进入世界铺满”的计时起点（0 = 首次登录未经过
	// resetChunkTracking，取首次 syncChunks 开始时刻）；chunkFillDone
	// 表示本次进入世界的铺满样本已记录（之后中心变化按追平窗口统计）。
	chunkWindow    chunkStreamWindow
	chunkFillStart int64
	chunkFillDone  bool
	// pendingBlockUpdates 暂存尚未发送区块的方块更新；区块帧入队后再补发，
	// 避免客户端在未加载区块时丢弃 Block Update。
	pendingBlockUpdates map[world.ChunkPos][][]byte
	// pendingBlockUpdatesFrame 与 pendingBlockUpdates 同义，保存已压缩帧
	// （广播路径压缩一次、多会话共享）。
	pendingBlockUpdatesFrame map[world.ChunkPos][][]byte
	chunkQueue               []world.ChunkPos
	chunkQueueHead           int
	chunkStreamGen           uint64
	chunkStreamDim           world.Dimension
	chunkStreamActive        bool
	chunkStop                chan struct{}
	chunkStreamOnce          sync.Once
	centerChunk              world.ChunkPos
	// desiredChunksPerTick 是客户端通过 Chunk Batch Received 回报的期望
	// 每 tick 区块数（Float32bits 原子存储；0 表示尚未回报/不限制）。
	desiredChunksPerTick atomic.Uint32

	// airCapacity 是氧气上限（原版 300 + 呼吸附魔等级×20）；由读循环在
	// 装备快照刷新时更新，Tick 线程只读，避免每 tick 读取物品栏。
	airCapacity atomic.Int32

	// 进食状态（1.6 秒过程）：eating 为进行中标志，eatDeadline 是完成时刻，
	// eatingSlot/eatingItemID 用于校验物品未变。字段受 useMu 保护：测试会
	// 直接在会话 goroutine 之外调用 handleUseItem/completeEating，而读循环
	// 同时可能执行 updateEating。
	useMu        sync.Mutex
	eating       bool
	eatingSlot   int
	eatingItemID int32
	eatDeadline  time.Time
	// 收纳袋长按取出状态（原版 BundleItem.onUseTick）：bundleUsing 为进行中，
	// bundleUseSlot 是主手槽位，bundleUseDeadline 是最长 200 tick 的截止时刻，
	// bundleUseNext 是下一次取出时刻（每 2 tick 一件）。与进食一样由 useMu 保护。
	bundleUsing       bool
	bundleUseSlot     int
	bundleUseDeadline time.Time
	bundleUseNext     time.Time
	// bundleSelection 是收纳袋选中条目（槽位 → bundle_contents 列表下标，
	// 0 = 最后存入的条目）。原版由 ServerboundSelectBundleItemPacket 写入；
	// 本仓库由 Play 0x02 的 handleSelectBundleItemPacket 与测试直接调用维护。
	// 由 useMu 保护。
	bundleSelection map[int]int
	// useYaw/usePitch 是最近一次 Use Item 包携带的朝向。原版在开始使用物品
	// 时记录朝向（拉弓/投三叉戟的射线方向）；这里用于发射/弹射方向判定，
	// 避免仅依赖可能滞后的移动包。useRotationSet=false 时回退到当前朝向。
	useYaw         float32
	usePitch       float32
	usePoseYaw     float32
	usePosePitch   float32
	useRotationSet bool
	// 刷子考古状态（原版 BrushableBlock 的使用过程）：brushing 为进行中，
	// brushDim/brushPos 是目标方块，brushSlot/brushItemID 校验手持物品，
	// brushStart 是开始时刻，brushDusted 是已写入方块的 dusted 阶段。
	// 与进食一样由 useMu 保护：测试会在会话 goroutine 之外调用
	// updateBrushing，而读循环可能同时推进进度。
	brushing    bool
	brushDim    world.Dimension
	brushPos    [3]int
	brushSlot   int
	brushItemID int32
	brushStart  time.Time
	brushDusted int
	// 望远镜使用状态（原版 SpyglassItem 的 startUsingItem）：scoping 为
	// 进行中，scopingSlot/scopingItemID 记录手持物品用于校验。同样由
	// useMu 保护（测试直接调用 useSpyglass/stopSpyglass）。
	scoping       bool
	scopingSlot   int
	scopingItemID int32
	// livingFlagsSent 记录上一次同步给客户端的 living flags（存储值 = flags+1，
	// 0 表示尚未同步），避免使用状态在多个清除路径上重复广播。
	// 见 spyglass.go 的 syncLivingFlags。
	livingFlagsSent atomic.Uint32
	// sharedFlagsSent 记录上一次同步给客户端的 Entity 共享 flags（存储值 =
	// flags+1，0 表示尚未同步）。玩家共享 flags 由环境 Tick 与 Player Input
	// 共同写入，因此用原子值去重；见 entity_metadata.go。
	sharedFlagsSent atomic.Uint32
	// lastMapUse 限制手持地图重复使用时的全图重采样频率（仅读循环访问）。
	lastMapUse time.Time

	// 弓蓄力状态（仅由读循环访问）：bowCharging 为 true 时记录槽位/物品/
	// 开始时刻；释放使用键时按蓄力时长发射。
	bowCharging bool
	bowSlot     int
	bowItemID   int32
	bowStart    time.Time

	// 弩蓄力状态；与原版一致需要完成蓄力后再次使用/释放才发射。
	crossbowCharging bool
	crossbowSlot     int
	crossbowItemID   int32
	crossbowStart    time.Time

	// 三叉戟投掷蓄力状态。
	tridentCharging bool
	tridentSlot     int
	tridentItemID   int32
	tridentStart    time.Time

	// 长矛使用/蓄力状态（Phase 5.3）。
	spearCharging       bool
	spearSlot           int
	spearItemID         int32
	spearStart          time.Time
	spearCooldownUntil  time.Time
	spearChargeHitTicks map[int32]int64

	// 盾牌格挡状态：伤害结算在 Tick 线程读取，因此用原子字段发布。
	blocking    atomic.Bool
	blockSlot   atomic.Int32
	blockItemID atomic.Int32
	// shieldDisabledUntil 是斧头破盾后的禁用截止时间（UnixNano）。
	shieldDisabledUntil atomic.Int64

	// portalCooldown 是传送门冷却剩余 tick（传送后 300 tick）：
	// 读循环在传送后设置，服务器 Tick 线程递减。
	portalCooldown atomic.Int32
	// portalTicks/portalKind 对应原版 PortalProcessor 的进入计时与传送门
	// 类型（0 无 / 1 下界 / 2 末地 / 3 折跃门）；由服务器 tick 串行推进。
	portalTicks atomic.Int32
	portalKind  atomic.Int32
	// lastHurtEntityID/lastHurtAt 记录最近一次伤害来源（生物或玩家实体 ID）
	// 与世界 tick；驯服狼据此保护主人。由伤害线程写，AI Tick 读。
	lastHurtEntityID atomic.Int32
	lastHurtAt       atomic.Int64
	// lastAttackEntityID/lastAttackAt 记录玩家最近攻击的实体与世界 tick，
	// 供驯服狼的 OwnerHurtTargetGoal 保护主人攻击目标。
	lastAttackEntityID atomic.Int32
	lastAttackAt       atomic.Int64
	// attackChargeTicks 是原版 Player.attackStrengthTicker 的近似：每次攻击
	// 后清零、每 tick +1，用于 1.9+ 攻击冷却蓄力倍率（见 player_combat.go）。
	attackChargeTicks atomic.Int32
	// hasAttacked 表示该会话已经进行过至少一次近战攻击；未攻击过的会话
	// 首次攻击按满蓄力处理。
	hasAttacked atomic.Bool
	// arrowCount 是插在玩家身上的箭矢数量（原版 LivingEntity 的
	// DATA_ARROW_COUNT_ID，元数据索引 12）；箭矢命中时递增，每 20 tick 递减。
	arrowCount atomic.Int32
	// corpseTicks 是死亡后尸体实体在观察者客户端上保留的剩余 tick 数
	// （原版 LivingEntity 死亡 20 tick 后移除实体）。0 表示无待移除尸体。
	corpseTicks atomic.Int32
	// enderPearlCooldown 是末影珍珠物品冷却剩余 tick（原版 use_cooldown 默认
	// 1 秒 = 20 tick）：读循环检查/设置，Tick 线程递减。原版 ItemCooldowns
	// 不写入玩家数据，重连会清空，因此这里也不持久化。
	enderPearlCooldown atomic.Int32
	// goatHornCooldown 是山羊角物品冷却剩余 tick（原版 instrument 的
	// use_duration = 7 秒 = 140 tick）：读循环检查/设置，Tick 线程递减，
	// 与 enderPearlCooldown 同一模式，同样不写入玩家数据。
	goatHornCooldown atomic.Int32
	// chorusFruitCooldown 是紫颂果 1 秒物品冷却（use_cooldown）；与末影珍珠/
	// 山羊角相同，不持久化，重连清空。
	chorusFruitCooldown atomic.Int32
	// fishingBobberID 是玩家当前放出的钓鱼浮标实体 ID（0 = 未放出）。
	// 读循环负责收杆，Tick 线程在浮标过期/玩家离开时清理；使用原子值
	// 避免两条路径竞争。
	fishingBobberID atomic.Int32
	// inventory 是玩家物品栏，由会话串行访问。
	inventory item.Inventory
	// selectedSlot 是当前选中的快捷栏槽位（0–8）。写入由读循环进行，
	// 但周期自动保存（后台 goroutine）与玩家数据快照也会读取，故用原子字段。
	selectedSlot atomic.Int32

	// 容器窗口状态（由会话串行访问）：openContainer 是当前打开的容器，
	// windowID 是窗口编号（0 保留给玩家物品栏），windowState 是槽位状态号，
	// cursor 是鼠标持有的物品，drag 是进行中的拖拽分发。
	// windowMu 只保护 openContainer 指针：测试会从测试 goroutine 直接调用
	// 容器处理器，而会话 goroutine 在断开时调用 closeContainer；生产路径
	// 由读循环串行访问，但测试与关闭路径仍需要 happens-before 边。
	windowMu      sync.Mutex
	openContainer *containerState
	// invCraft / openCraft 是合成格状态：invCraft 为窗口 0 的 2×2 格
	// （随物品栏生命周期），openCraft 为工作台 3×3 格（随窗口生命周期）。
	invCraft  *craftingState
	openCraft *craftingState
	// stonecutter / smithing 是切石机与锻造台窗口的临时状态（随窗口生命周期）。
	stonecutter *stonecutterState
	smithing    *smithingState
	// anvil 是铁砧窗口的临时状态（随窗口生命周期）。
	anvil *anvilState
	// grindstone 是砂轮机窗口的临时状态（随窗口生命周期）。
	grindstone *grindstoneState
	// enchanting 是附魔台窗口的临时状态（随窗口生命周期）。
	enchanting *enchantingState
	// loom / cartography / lectern 是织布机、制图台与讲台窗口的临时状态。
	loom        *loomState
	cartography *cartographyState
	lectern     *lecternState
	// enchantmentSeed 是玩家的附魔种子（原版 Player.enchantmentSeed）：
	// 决定附魔台选项的随机序列，每次附魔后重播。
	enchantmentSeed int32
	// recipeBookOpen/Filtering 记录客户端上报的配方书开关与过滤状态（仅记录）。
	recipeBookOpen      [4]bool
	recipeBookFiltering [4]bool
	// enderChest 是玩家的末影箱内容（按玩家独立存储，随玩家数据持久化）。
	enderChest enderChestStorage
	// equipSnapshot 是最近一次观察到的 6 个装备槽（主手/副手/盔甲，随实体元数据
	// 广播给其他玩家）；equipPending 表示自上次广播以来有变化。
	// 快照由会话读循环刷新（物品栏由会话串行访问），Tick 线程只读取。
	equipSnapshot [protocol.EquipmentSlotCount]item.Stack
	equipPending  bool
	equipDirty    atomic.Bool
	// awaitingConfigAck 标记服务端已发送 Start Configuration（0x74），
	// 正等待客户端回送 Configuration Acknowledged（0x0F）。
	awaitingConfigAck atomic.Bool
	// reconfiguring 标记会话正处于运行时重配置（Configuration 阶段），
	// 期间丢弃 Play 阶段广播包以避免协议状态错乱。
	reconfiguring atomic.Bool
	// selectedAdvancementTab 记录客户端当前选中的进度页签（受 stateMu 保护）。
	selectedAdvancementTab string
	// openEnder 标记末影箱窗口是否打开。
	openEnder   bool
	windowID    int32
	windowState int32
	cursor      item.Stack
	drag        *dragState
	// windowCounter 是窗口编号分配计数器。
	windowCounter int32
	// sneaking 记录客户端上报的潜行状态（潜行时交互不打开容器）。
	sneaking bool
	// mountedVehicle 是玩家当前乘坐的载具实体 ID（0 表示未乘坐）。
	mountedVehicle atomic.Int32
	// vehicleInput 记录玩家输入位标志（Player Input），供船桨/载具物理使用。
	vehicleInput atomic.Uint32

	keepAliveMu      sync.Mutex
	pendingKeepAlive int64

	// pingMu 保护 Play Ping 探针的待回应 ID 与发送时刻。Ping 只用于测量
	// 往返时延；客户端未回应时由 Keep Alive 负责超时断开。
	pingMu      sync.Mutex
	pendingPing int32
	pingSentAt  time.Time
	// latencyMillis 是最近一次 Ping/Pong 往返时延（毫秒）。
	latencyMillis atomic.Int64

	// configurationDeadline / configurationPackets 仅由会话 goroutine 访问。
	configurationDeadline time.Time
	configurationPackets  int
	readDeadlineAt        time.Time
	lastReadTimeout       time.Duration
	// 玩家战斗与位置状态：由读循环与实体 Tick 共同访问。位置/朝向/维度
	// 与死亡/游戏模式是高频只读字段（实体 Tick 每 mob × 每玩家都要读）：
	// pose 以不可变快照 + 原子指针发布、dead/gameMode 原子存储，热路径
	// 无锁读取；其余字段（生命/饥饿/经验/无敌帧）仍受 stateMu 保护。
	//
	// pose 的更新一律在 stateMu 内做读-改-写（写者少，避免相互覆盖），
	// 读者无需加锁即可取得同一时刻的一致位置快照。
	stateMu          sync.Mutex
	pose             atomic.Pointer[playerPose]
	positionHistory  [16]playerPositionSample
	positionHistoryI int
	positionHistoryN int
	dead             atomic.Bool
	gameMode         atomic.Uint32
	// cameraID 是客户端视角当前跟随的实体 ID（0 表示自身）。由 Spectate
	// 设置，离开旁观模式时恢复为自身实体（原版 ServerPlayer.setCamera）。
	cameraID atomic.Int32
	// flying 是服务端认可的能力飞行状态（原版 Abilities.flying）：
	// 只有 Serverbound Player Abilities（0x27）在 mayfly 模式下才能置位；
	// 原版 maybeBackOffFromEdge 在 flying 时不启用潜行边缘保护。
	flying     atomic.Bool
	health     float32
	food       int32
	saturation float32
	// absorption 是吸收效果提供的额外“黄心”生命值；由 stateMu 保护。
	absorption float32
	// exhaustion 是饥饿系统的疲劳度：累计到 4 点消耗 1 点饥饿值。
	exhaustion float32
	// foodTimer 驱动自然恢复/饥饿伤害的 4 秒（80 tick）计时。
	foodTimer int
	// sprinting 记录客户端上报的疾跑状态（用于计算疲劳度）。
	sprinting bool
	// experience 是经验值（总量与等级）。
	experience    int32
	experienceBar float32
	lastHurt      time.Time
	// effects 是 0..39 号静态效果槽；由 stateMu 保护。
	effects [mobEffectCount]mobEffectInstance
	// attributes 是玩家属性表（见 attributes.go）；惰性分配，与生命/效果
	// 共用 stateMu，保证最大生命结算与效果加成读到一致状态。
	attributes attributeSet
	// bossBars 是玩家当前显示的 Boss 血条（id -> 已发送状态）；
	// 由 bossMu 保护，避免与实体 tick/网络写锁互相等待。
	bossMu   sync.Mutex
	bossBars map[int32]bossBarSeen
	// bedSpawn 是通过右键床设置的重生点；由 stateMu 保护。
	bedSpawn *bedSpawnPoint
	// sleeping/sleepTicks 是床睡觉状态（状态锁保护）；sleepBed 是当前
	// 正在使用的床（脚格坐标），用于同步 occupied=true/false。
	sleeping       bool
	sleepTicks     int
	sleepBed       *bedSpawnPoint
	sleepBedHead   *[3]int
	sleepBedFacing int
	// restTicks 是连续未睡觉的 tick 数（原版 Phantom 失眠）；由 stateMu 保护。
	restTicks int
	// advancementProgress 是玩家已完成的进度条件（advancement id ->
	// criterion -> 已完成）；由 stateMu 保护。见 advancements.go。
	advancementProgress map[string]map[string]bool
	// advancementPosition 是上一次求值位置类进度触发器时的脚下方块与
	// 群系快照；advancementPositionValid 为 false 时下一次位置更新必须
	// 重新求值（新会话或切换维度）。由 stateMu 保护。见 advancements.go。
	advancementPosition      advancementPosition
	advancementPositionValid bool
	// 统计计数器（原版 ServerStatsCounter 的近似，见 stats.go）：
	// stats 是 (stat_type, 条目) → 数值，statsDirty 是自上次下发以来
	// 新增/变化的键。统计事件来自会话读循环（移动/跳跃/请求）、服务器 Tick
	// 线程（摔落/死亡/击杀）与周期自动保存 goroutine，因此由 statsMu 单独
	// 保护，不去抢高频读取的 stateMu。
	statsMu    sync.Mutex
	stats      map[statKey]int32
	statsDirty map[statKey]struct{}

	// 服务端重力状态：读循环从被接受的位置包估算每 tick 速度向量，服务器
	// Tick 在没有新位置包时继续推进下落（客户端与服务器双重模拟，超过阈值
	// 才回拉，避免正常客户端每 tick 包造成抖动）。水平分量只用于鞘翅滑翔
	// 补算：原版 updateFallFlyingMovement 迭代 deltaMovement，需要水平动量。
	physicsMu           sync.Mutex
	verticalVelocity    float64
	horizontalVelocityX float64
	horizontalVelocityZ float64
	// elytraRocketTicks 是滑翔烟花剩余的加速 tick（原版火箭寿命
	// 10×(flight+1)）；期间每个服务端滑翔补算 tick 施加一次原版加速公式。
	elytraRocketTicks int
	lastPhysicsMove   time.Time

	// 下落跟踪（摔落伤害）：以服务器端地面检测驱动，仅由会话读循环访问。
	fallStartY float64
	airborne   atomic.Bool
	// airRise 是本次腾空累计上升（方块）：悬空上升限制（防飞行）用，
	// 落地/入水时清零。
	airRise float64
	// airHoverTicks 是腾空且无支撑时近零竖直位移的连续包计数：防止
	// 以恒定高度悬停绕过“只检测上升”的飞行检测（鞘翅/漂浮/水/蛛网等豁免）。
	airHoverTicks int
	// moveSpeedStreak/moveExcessBudget 累计连续小幅超速：单包不超旧上限但
	// 持续高于合法水平速度时累计超额，超过预算回拉；一次正常击退/位移后
	// 合法速度会清零 streak。
	moveAccelMu      sync.Mutex
	moveSpeedStreak  int
	moveExcessBudget float64
	// slimeBounceRise 是黏液块反弹剩余的允许上升量（方块，0 表示无反弹）：
	// 客户端落在黏液块上会自行反弹，服务端把这次落差记为上升预算，
	// acceptRise 在预算内不判飞行。仅由会话读循环访问（与 airRise 相同）；
	// 传送/重生后由下一次落地或下降的移动包清零。
	slimeBounceRise float64

	// 冰霜行者霜冰：frostWalkerIce 记录本会话冻出的霜冰格与下一次老化检查的
	// 剩余 tick（原版 FrostedIceBlock 的方块计划刻，见 player_physics.go）。
	// 生成在读循环的移动包路径（写），老化由 Tick 线程推进（读-改-写），
	// 因此由 frostWalkerMu 保护；没有方块计划刻分派点时这是唯一的驱动途径。
	frostWalkerMu          sync.Mutex
	frostWalkerIce         map[containerKey]int32
	r2009HasFrostWalkerIce atomic.Bool

	// 挖掘状态（原版 ServerPlayerGameMode，受 stateMu 保护：读循环处理
	// START/STOP/ABORT，服务器 Tick 线程推进进度）：
	// miningDestroying 为正在挖掘；miningPos/miningStartTick 是目标与开始刻；
	// miningDelayed 是提前停止后的延迟破坏（原版按原开始刻继续计时，
	// 进度满后破坏）；miningLastProgress 是最近发送的破坏进度（-1 = 未发送，
	// 与原版 n 字段一致）；miningAckSequence 是待回的 Block Changed Ack 序号
	// （-1 = 无，原版下一次连接 tick 发送）。
	miningDestroying       bool
	miningPos              [3]int
	miningStartTick        int64
	miningDelayed          bool
	miningDelayedPos       [3]int
	miningDelayedStartTick int64
	miningLastProgress     int32
	miningAckSequence      int32
	// miningDeferredCompletion 表示 Tick 线程不能安全完成的延迟破坏
	// （破坏会触碰会话窗口状态：容器/铁砧/砂轮机/附魔台/活塞联动），
	// 交由读循环在下个数据包处完成（见 mining.go）。
	miningDeferredCompletion bool
	// miningPendingDamage 是 Tick 线程延迟破坏完成后待补发的工具耐久损耗；
	// 由读循环在下一个数据包处应用到当前选中槽位。
	miningPendingDamage atomic.Int32
	// onGround 记录客户端上报的着地状态（原版 Player.onGround）：挖掘速度在
	// 悬空时 ÷5（Player.getDestroySpeed）。
	onGround bool
	// horizontalCollision 记录移动包 flags 的 bit1（原版
	// MovementFlags.hasHorizontalCollision / Entity.horizontalCollision）。
	// 服务端玩家移动以客户端为准，该位只保存供状态查询与后续物理路径使用。
	horizontalCollision bool
	// jumpInput 是最近一次 Player Input（0x2A）的跳跃位，用于跳跃统计的
	// 上升沿判定（见 stats.go 的 noteJumpInput）。仅由会话读循环访问。
	jumpInput bool

	// 环境效果状态由服务器 Tick goroutine 推进；周期自动保存（后台
	// goroutine）与 players.json 快照需要读取，因此用原子字段发布。
	// fireTicks 是剩余着火 tick（岩浆点燃 15 秒；每秒 1 点火焰伤害）；
	// air 是剩余氧气（300 = 满，头部浸水时下降，低于 -20 后每秒 2 点溺水伤害）；
	// envAirSynced 记录最近同步给客户端的氧气值（仅 Tick goroutine 访问），
	// 避免重复发送；着火位由 entity_metadata.go 的共享 flags 统一同步。
	fireTicks    atomic.Int32
	air          atomic.Int32
	envAirSynced int32
	// ticksFrozen 是玩家的累计冻结 tick（原版 Entity.ticksFrozen，0–140），
	// freezeHurtCooldown 是完全冻结后下一次冻结伤害的倒计时，envFreezeSynced
	// 是最近同步给客户端的冻结 tick（Entity Data 索引 7）。三者都只由服务器
	// Tick goroutine 访问（不随玩家数据持久化）。
	ticksFrozen        atomic.Int32
	freezeHurtCooldown int
	envFreezeSynced    int32

	// 高频包限流（令牌桶，仅读循环访问）：聊天/命令与移动都会转发给
	// 其他玩家，防止单客户端包洪泛放大广播成本。
	chatBudget       packetBudget
	moveBudget       packetBudget
	actionBudget     packetBudget
	swingBudget      packetBudget
	tabBudget        packetBudget
	clientInfoBudget packetBudget
	pingBudget       packetBudget

	// lastMoveTime 是上一个被接受的移动包时间（逐 tick 速度上限用）。
	lastMoveTime time.Time
	// stepVibrationDistance 是步行累计水平位移（幽匿 step 振动的节拍，
	// 见 sculk.go）；仅由会话读循环访问。
	stepVibrationDistance float64
	// swimVibrationDistance 是游泳累计水平位移（幽匿 swim 振动的节拍）；
	// 仅由会话读循环访问。
	swimVibrationDistance float64
	// wasInWater 记录上一个被接受的移动包是否在水中，用于离开水时发出
	// splash 振动；仅由会话读循环访问。
	wasInWater bool

	// joined 在初始数据包全部发送后置位；在此之前生物不会索敌该玩家。
	joined atomic.Bool
}

// nextWindowID 分配一个新的容器窗口编号（1–100 循环，0 保留给玩家物品栏）。
func (s *session) nextWindowID() int32 {
	s.windowCounter++
	if s.windowCounter > 100 {
		s.windowCounter = 1
	}
	return s.windowCounter
}

// chatSessionSnapshot 返回当前聊天会话（没有时为 nil）。
func (s *session) chatSessionSnapshot() *protocol.ChatSession {
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	return s.chatSession
}

// markJoined 标记玩家已完成进入世界的初始化。
func (s *session) markJoined() {
	s.joined.Store(true)
}

// isJoined 报告玩家的初始数据包是否已发送完毕。
func (s *session) isJoined() bool {
	return s.joined.Load()
}

func newSession(server *Server, conn net.Conn, protocolVersion int32) *session {
	sess := &session{
		server:          server,
		conn:            conn,
		protocolVersion: protocolVersion,
		reader:          conn,
		health:          maxPlayerHealth,
		food:            maxPlayerFood,
		saturation:      playerSaturation,
		envAirSynced:    maxPlayerAir,
		sentChunks:      make(map[world.ChunkPos]struct{}),
		chunkStop:       make(chan struct{}),
		done:            make(chan struct{}),
		// 附魔种子与原版一致在会话创建时随机初始化（Player.enchantmentSeed）。
		enchantmentSeed: int32(server.nextRandom()),
		// 破坏进度缓存与原版一致初始为 -1（下一次发送不跳过 0）。
		miningLastProgress: -1,
		miningAckSequence:  -1,
		// Client Information 到达前使用原版玩家实体的默认主手（右手）；
		// 配置阶段的 Client Information 会在进入世界前覆盖它。
		clientInfo: protocol.ClientInformation{MainHand: humanoidArmRight},
	}
	sess.airCapacity.Store(maxPlayerAir)
	// 登录后首次攻击按满蓄力处理（客户端进入世界时攻击指示条为满）。
	sess.attackChargeTicks.Store(attackChargeFullTicks)
	sess.buffered = bufio.NewWriterSize(conn, sessionWriteBufferSize)
	sess.writer = sess.buffered
	sess.gameMode.Store(uint32(server.defaultGameMode))
	sess.pose.Store(&playerPose{dim: world.DimensionOverworld})
	return sess
}

// playerPose 是玩家位置/朝向/所在维度的不可变快照，经 atomic.Pointer
// 原子发布：tick 热路径（生物索敌、广播半径、掉落物拾取）每帧按
// “实体数 × 玩家数”读取玩家位置，独占锁会随并发玩家数放大成本；
// 读者一次加载即可取得一致快照。更新一律在 stateMu 内做读-改-写。
type playerPose struct {
	x, y, z    float64
	yaw, pitch float32
	dim        world.Dimension
}

// playerPositionSample 是一次已接受的服务端位置，用于客户端预测回滚。
type playerPositionSample struct {
	x, y, z    float64
	yaw, pitch float32
}

// loadPose 返回当前姿态快照；未经 newSession 构造的会话（零值测试字面量）
// 返回零值姿态（维度零值即主世界，与旧字段零值行为一致）。
func (s *session) loadPose() *playerPose {
	if pose := s.pose.Load(); pose != nil {
		return pose
	}
	return &zeroPlayerPose
}

var zeroPlayerPose playerPose

// dimensionID 返回玩家所在维度。
func (s *session) dimensionID() world.Dimension {
	return s.loadPose().dim
}

// setDimension 设置玩家所在维度。
func (s *session) setDimension(dimension world.Dimension) {
	s.stateMu.Lock()
	pose := *s.loadPose()
	pose.dim = dimension
	s.pose.Store(&pose)
	// 维度变化后下一次位置更新必须重新求值位置类进度触发器。
	s.advancementPositionValid = false
	s.stateMu.Unlock()
}

// playerWorld 返回玩家当前维度的世界。
func (s *session) playerWorld() *world.World {
	return s.server.worldFor(s.dimensionID())
}

// playerPosition 返回玩家的最新位置与朝向。
func (s *session) playerPosition() (x, y, z float64, yaw, pitch float32) {
	pose := s.loadPose()
	return pose.x, pose.y, pose.z, pose.yaw, pose.pitch
}

// setPlayerPosition 更新位置与朝向（由移动数据包与传送路径调用）。
func (s *session) setPlayerPosition(x, y, z float64, yaw, pitch float32) {
	if !finitePose(x, y, z, yaw, pitch) {
		return
	}
	s.stateMu.Lock()
	pose := *s.loadPose()
	pose.x, pose.y, pose.z, pose.yaw, pose.pitch = x, y, z, yaw, pitch
	s.pose.Store(&pose)
	s.positionHistory[s.positionHistoryI] = playerPositionSample{x: x, y: y, z: z, yaw: yaw, pitch: pitch}
	s.positionHistoryI = (s.positionHistoryI + 1) % len(s.positionHistory)
	if s.positionHistoryN < len(s.positionHistory) {
		s.positionHistoryN++
	}
	dim := pose.dim
	var wakeBed *bedSpawnPoint
	wasSleeping := s.sleeping
	if s.sleeping {
		wakeBed = s.sleepBed
		s.sleepBed = nil
		s.sleepBedHead = nil
		s.sleepBedFacing = 0
	}
	s.sleeping = false
	s.sleepTicks = 0
	s.stateMu.Unlock()
	if wakeBed != nil && s.server != nil {
		s.server.setBedOccupied(*wakeBed, false)
	}
	if wasSleeping && s.server != nil {
		s.server.broadcastPlayerSleepingPos(s, nil)
		s.server.broadcastPlayerPose(s, playerPoseStanding)
	}
	// 玩家进入方块（压力板）：与原版实体移动后调用 checkInsideBlocks 一致。
	if s.server != nil {
		s.server.entityInsideBlocks(s.server.worldFor(dim), dim, playerBox(x, y, z))
		// 位置类进度触发器（enter_block/location）只在脚下方块或维度/
		// 群系变化时求值，见 advancements.go。
		advancementTriggerPosition(s.server, s, dim, x, y, z)
	}
}

// lastClearPosition 从位置历史中向前寻找最近一个不与碰撞形状相交的位置。
// 只在拒绝移动时调用；返回 false 表示历史里也没有可恢复位置。
func (s *session) lastClearPosition(w *world.World) (x, y, z float64, yaw, pitch float32, ok bool) {
	var samples [16]playerPositionSample
	s.stateMu.Lock()
	count := s.positionHistoryN
	if count > len(s.positionHistory) {
		count = len(s.positionHistory)
	}
	for i := 0; i < count; i++ {
		index := (s.positionHistoryI - 1 - i + len(s.positionHistory)) % len(s.positionHistory)
		samples[i] = s.positionHistory[index]
	}
	s.stateMu.Unlock()
	for i := 0; i < count; i++ {
		sample := samples[i]
		if positionClear(w, sample.x, sample.y, sample.z) {
			return sample.x, sample.y, sample.z, sample.yaw, sample.pitch, true
		}
	}
	return 0, 0, 0, 0, 0, false
}

// setPlayerRotation 更新朝向。
func (s *session) setPlayerRotation(yaw, pitch float32) {
	if !finitePose(0, 0, 0, yaw, pitch) {
		return
	}
	s.stateMu.Lock()
	pose := *s.loadPose()
	pose.yaw, pose.pitch = yaw, pitch
	s.pose.Store(&pose)
	s.stateMu.Unlock()
}

// finitePose 是会话层的最后一道 NaN/Inf 防线：协议解析已拒绝非法移动包，
// 但命令、传送或测试路径仍可能直接传入非有限值。
func finitePose(x, y, z float64, yaw, pitch float32) bool {
	y64, p64 := float64(yaw), float64(pitch)
	return !math.IsNaN(x) && !math.IsInf(x, 0) &&
		!math.IsNaN(y) && !math.IsInf(y, 0) &&
		!math.IsNaN(z) && !math.IsInf(z, 0) &&
		!math.IsNaN(y64) && !math.IsInf(y64, 0) &&
		!math.IsNaN(p64) && !math.IsInf(p64, 0)
}

// isDead 报告玩家是否处于死亡状态。
func (s *session) isDead() bool {
	return s.dead.Load()
}

// canBeAttacked 报告玩家能否成为生物的攻击目标：已完成进入世界的初始化、
// 未死亡，且不是创造/旁观模式。
func (s *session) canBeAttacked() bool {
	if !s.isJoined() {
		return false
	}
	mode := uint8(s.gameMode.Load())
	return !s.dead.Load() && mode != uint8(config.GameModeCreative) && mode != uint8(config.GameModeSpectator)
}

// maxMoveDistance 是单个移动数据包允许的最大位移（方块）。
// 超出该值的位移（瞬移式作弊的典型特征）会被拒绝并回拉。
// 更细的速度限制见 maxMoveSpeedPerTick。
const maxMoveDistance = 100.0

// moveSpeedPerTick 是逐 tick 允许的位移基数（方块）。
// 与原版（ServerGamePacketListenerImpl）一致：允许移动距离的平方不超过
// 100 × 经过的 tick 数，即距离 ≤ 10 × √tick 数；tick 数按距上一个被接受
// 的移动包的时间折算（至少 1 tick）。闲置超过 moveTicksReset（1 秒）时
// 按 1 tick 计，避免“先挂机再瞬移”绕过限制。
const (
	moveSpeedPerTick = 10.0
	moveTicksReset   = 20.0
)

// handleMove 处理玩家移动（位置或位置+朝向）：位移/速度、穿墙、悬空上升
// （防飞行）与潜行边缘保护校验通过后更新位置并广播；否则回拉。
// 仅由会话读循环调用。
func (s *session) handleMove(x, y, z float64, yaw, pitch float32, rotate bool, now time.Time) {
	if s.teleportAwaitingConfirmation() {
		return // 原版：等待客户端 Confirm Teleportation 前忽略移动包
	}
	if !s.moveBudget.allow(now, moveRate, moveBurst) {
		return // 移动包洪泛：静默丢弃（服务器位置保持不变）
	}
	pose := s.loadPose()
	prevX, prevY, prevZ, prevYaw, prevPitch := pose.x, pose.y, pose.z, pose.yaw, pose.pitch
	if !rotate {
		yaw, pitch = prevYaw, prevPitch
	}
	// 骑乘时位置由 Move Vehicle 驱动，忽略普通 Player Position；否则
	// 客户端/插件发送的位置包会把玩家从座位上拉走。
	if s.mountedVehicle.Load() != 0 {
		return
	}
	w := s.server.worldFor(pose.dim)
	if !s.server.insideBorder(x, z) {
		s.resyncPosition()
		return
	}
	moveCheck := s.acceptMoveAtChecked(w, prevX, prevY, prevZ, x, y, z, now)
	if !moveCheck.accepted {
		s.resyncPosition()
		return
	}
	// 旁观者可以穿过方块（原版 Player.isSpectator 时 noPhysics，服务端不做
	// 穿墙校验）：否则切换旁观者后无法下潜观察地下。
	spectator := s.gameModeID() == uint8(config.GameModeSpectator)
	clearTarget := true
	if !spectator {
		_, clearTarget = s.r2009MovementClearHeight(w, x, y, z)
	}
	if !spectator && !clearTarget {
		// 目标位置嵌在方块里：正常情况下是穿墙作弊；但如果服务器记录的
		// 当前位置本身已经嵌在方块内（活塞推入、门/活板门关闭、方块生长、
		// 恢复存档等），继续拒绝会让玩家永远无法移动。此时把玩家推出到
		// 最近的空位并同步，而不是无限回拉。
		if !positionClear(w, prevX, prevY, prevZ) {
			if ux, uy, uz, ok := unstickPlayerPosition(w, prevX, prevY, prevZ); ok {
				s.setPlayerPosition(ux, uy, uz, prevYaw, prevPitch)
				s.resetFallState()
				s.updateChunks(ux, uz)
			} else if hx, hy, hz, hyaw, hpitch, ok := s.lastClearPosition(w); ok {
				s.setPlayerPosition(hx, hy, hz, hyaw, hpitch)
				s.resetFallState()
				s.updateChunks(hx, hz)
			}
		}
		s.resyncPosition()
		return
	}
	if !s.acceptRiseChecked(w, prevX, prevY, x, y, z, moveCheck) {
		s.resyncPosition()
		return
	}
	// 旁观者无碰撞，也不应用潜行边缘保护：原版 isSpectator 时 noPhysics，
	// 按住潜行键不应把玩家钳制在方块边缘。
	if s.sneaking && !spectator {
		x, z = s.maybeBackOffFromEdge(w, prevX, prevY, prevZ, x, y, z)
	}
	s.lastMoveTime = now
	s.setPlayerPosition(x, y, z, yaw, pitch)
	s.recordPhysicsMove(prevX, prevY, prevZ, x, y, z, now)
	wasAirborne := s.airborne.Load()
	s.updateFallState(w, x, y, z)
	// 移动距离统计（原版 ServerPlayer.checkMovementStatistics）：必须在位置
	// 与着地/腾空/滑翔/进水状态更新之后、用本次位移计算，分类才与客户端
	// 上报的移动方式一致。
	s.awardMovementStatistics(w, prevX, prevY, prevZ, x, y, z)
	// 幽匿传感器：贴地步行（未潜行、非旁观）发出 step 振动（原版
	// Entity.checkMovementStatistics 的 GameEvent.STEP）。
	if !s.sneaking && !spectator && !wasAirborne && !s.airborne.Load() {
		s.server.notePlayerStep(s, x, y, z, prevX, prevZ)
	}
	// 游泳按水平位移发出 swim 振动；从水中移动到水面外时发出 splash。
	inWater := moveCheck.targetInWater
	if !moveCheck.waterKnown {
		inWater = feetInWater(w, x, y, z)
	}
	if inWater && !s.sneaking && !spectator {
		s.server.notePlayerSwim(s, x, y, z, prevX, prevZ)
	}
	if s.wasInWater && !inWater && !spectator {
		s.server.notePlayerLeaveWater(s, x, y, z)
	}
	s.wasInWater = inWater
	// 冰霜行者：上一位置站立（未腾空）时把脚下水源冻成霜冰（原版
	// FrostWalkerEnchantment.onEntityMoved 只在 onGround 时触发）。
	s.server.freezeFrostWalkerWater(s, w, x, y, z, !wasAirborne)
	if wasAirborne {
		// 本次移动包落地：落在黏液块上时记下反弹允许的上升量。
		s.noteSlimeBlockLanding(w, x, y, z)
	}
	moveDX := x - prevX
	moveDZ := z - prevZ
	s.addMovementExhaustion(math.Sqrt(moveDX*moveDX+moveDZ*moveDZ), y > prevY+0.5)
	// 灵魂疾行：在灵魂沙/灵魂土上移动时按位移消耗靴子耐久。
	s.applySoulSpeedWear(w, moveDX, moveDZ, x, y, z)
	s.server.broadcastPlayerMove(s)
	s.server.refreshPlayerPose(s)
	s.updateChunks(x, z)
	// 传送门进入计时/传送由 tickPortals 按服务器 tick 推进（下界传送门
	// 需站立 80 tick、离开后每 tick 衰减 4；末地/折跃门仍即时）。这里不再
	// 直接传送，避免移动包与 tick 并发重复切换维度。
}

// maxJumpRise 是一次腾空允许的累计上升（方块）。原版跳跃（初速度 0.42、
// 重力 0.08、每 tick 阻力 0.98）的弧顶约 1.2522 格；取 1.2 会把正常跳跃
// 的弧顶截断（最后几个位置包被回拉，客户端感觉“跳不高”），因此这里按弧顶
// 留出余量取 1.3。创造/旁观豁免；生存/冒险模式超过即视为飞行并回拉。
const maxJumpRise = 1.3

// 悬停/连续加速检测参数。
const (
	hoverVerticalEpsilon     = 0.02
	hoverMaxTicks            = 10
	moveAccelerationBurstCap = 3.0
	moveExcessBudgetLimit    = 1.75
)

// packetBudget 是简单的令牌桶（每会话）：限制高频数据包的处理速率。
// 仅由会话读循环访问，无需加锁。
type packetBudget struct {
	tokens float64
	last   time.Time
}

// allow 消耗一个令牌；rate 为每秒补充速率、burst 为桶容量（首包自动满桶）。
func (b *packetBudget) allow(now time.Time, rate, burst float64) bool {
	if b.last.IsZero() {
		b.last = now
		b.tokens = burst
	}
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = min(b.tokens+elapsed*rate, burst)
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// 高频包限流参数：正常客户端约 20–30 移动包/秒、聊天远低于 2 条/秒；
// 额度给突发（滞后追赶/粘贴）留出余量，超限静默丢弃。
// 容器点击/创造柜操作与 Tab 补全同样限流：防止包洪泛放大
// （每次点击触发槽位校验与广播，每次补全会构造命令树响应）。
const (
	chatRate        = 2.0
	chatBurst       = 10.0
	moveRate        = 60.0
	moveBurst       = 80.0
	actionRate      = 50.0
	actionBurst     = 100.0
	swingRate       = 20.0
	swingBurst      = 40.0
	tabRate         = 20.0
	tabBurst        = 40.0
	clientInfoRate  = 1.0
	clientInfoBurst = 3.0
	pingRate        = 20.0
	pingBurst       = 40.0
)

// acceptRise 校验悬空状态下的上升（简易飞行检测）：一次腾空累计上升
// 不得超过 maxJumpRise。创造/旁观豁免；落地或入水时清零（游泳/跳跃合法）。
// 黏液块落地后的反弹上升先用 slimeBounceRise 预算抵扣，不算作飞行。
// 鞘翅滑翔同样豁免：原版服务端不做悬空上升校验，滑翔爬升（抬头把水平
// 动量换成高度、烟花加速爬升）的高度变化完全由滑翔模型决定，不豁免会把
// 真实滑翔判成飞行并回拉（见 player_physics.go 的 elytraFallFlyingStep）。
// 注意：被回拉（resync）不清零——否则作弊者可“分段上升”绕过限制。
// moveCheckResult carries state already computed during acceptMoveAtChecked so
// acceptRiseChecked and handleMove can avoid duplicate stateMu locks and
// redundant feetInWater block lookups.
type moveCheckResult struct {
	accepted        bool
	targetInWater   bool
	waterKnown      bool
	hasLevitation   bool
	levitationKnown bool
	hasSlowFalling  bool
	jumpBoost       int32
	riseKnown       bool
}

func (s *session) acceptRise(w *world.World, prevX, prevY, x, y, z float64) bool {
	return s.acceptRiseChecked(w, prevX, prevY, x, y, z, moveCheckResult{})
}

func (s *session) acceptRiseChecked(w *world.World, prevX, prevY, x, y, z float64, check moveCheckResult) bool {
	switch s.gameModeID() {
	case uint8(config.GameModeCreative), uint8(config.GameModeSpectator):
		s.airRise = 0
		s.airHoverTicks = 0
		return true
	}
	if s.elytraGliding.Load() {
		s.airRise = 0
		s.airHoverTicks = 0
		return true
	}
	targetInWater := check.targetInWater
	if !check.waterKnown {
		targetInWater = feetInWater(w, x, y, z)
	}
	if targetInWater || feetInWater(w, prevX, prevY, z) || feetInBubbleColumn(w, x, y, z) {
		s.airRise = 0
		s.slimeBounceRise = 0
		s.airHoverTicks = 0
		return true
	}
	if feetOnClimbable(w, x, y, z) || playerInFallDamageResetting(w, x, y, z) ||
		boxInPowderSnow(w, playerBox(x, y, z)) {
		// 梯子/藤蔓/脚手架、蛛网、甜浆果丛与细雪可让客户端持续停留或缓降，
		// 不作为悬停/飞行判定。
		s.airRise = 0
		s.slimeBounceRise = 0
		s.airHoverTicks = 0
		return true
	}
	hasLevitation := check.hasLevitation
	if !check.levitationKnown {
		hasLevitation = s.effectLevel(registry.MobEffectLevitation) > 0
	}
	if hasLevitation {
		// 漂浮效果会让客户端持续上升；服务端不再按普通跳跃高度回拉。
		s.airRise = 0
		s.slimeBounceRise = 0
		s.airHoverTicks = 0
		return true
	}
	if supportedAt(w, x, y, z) {
		// 落到支撑面（落地/走上台阶）：本次腾空结束。
		s.airRise = 0
		s.slimeBounceRise = 0
		s.airHoverTicks = 0
		return true
	}
	// 腾空且没有悬浮豁免时，近零竖直位移的连续移动包视为悬停。原版跳跃弧
	// 只在弧顶有 1–2 个近零点，正常下落会立即清零；缓降效果本身可能接近
	// 零速下降，不参与该检测。
	deltaY := y - prevY
	hasSlowFalling := check.hasSlowFalling
	if !check.riseKnown {
		hasSlowFalling = s.effectLevel(registry.MobEffectSlowFalling) > 0
	}
	if !hasSlowFalling {
		if math.Abs(deltaY) <= hoverVerticalEpsilon && !s.landedOnEntity(x, y, z) {
			s.airHoverTicks++
			if s.airHoverTicks > hoverMaxTicks {
				return false
			}
		} else if deltaY < -hoverVerticalEpsilon {
			s.airHoverTicks = 0
		}
	} else {
		s.airHoverTicks = 0
	}
	if y <= prevY {
		// 悬空中的下降或水平移动：黏液块反弹的上升段已结束。
		s.slimeBounceRise = 0
		return true
	}
	rise := y - prevY
	// 黏液块反弹（原版 SlimeBlock.bounceUp）：先用落地时按落差记下的预算
	// 抵扣反弹上升，不把原版高弹当飞行；预算用完后再按普通跳跃上限校验。
	if s.slimeBounceRise > 0 {
		if used := math.Min(rise, s.slimeBounceRise); used > 0 {
			s.slimeBounceRise -= used
			rise -= used
		}
	}
	s.airRise += rise
	if check.riseKnown {
		return s.airRise <= maxJumpRise+0.35*float64(check.jumpBoost)
	}
	return s.airRise <= s.jumpRiseLimit()
}

// movementSpeedMultiplierFloor 是移动速度乘数的下限（1%）。
// movement_speed 属性、速度效果与潜行速度叠乘后都不会低于它。
const movementSpeedMultiplierFloor = 0.01

// movementSpeedMultiplier 返回 movement_speed 属性、速度/缓慢效果与潜行
// 速度对移动速度的乘数。属性按 最终值 / 0.1 换算（默认 0.1 -> 1 倍）；
// 速度每级 +20%，缓慢每级 -15%。潜行且站在地面上时再乘潜行速度
// （0.3 + 0.15×迅捷潜行等级）；腾空时（下落/击退/跳跃弧）客户端本就
// 可能快于地面潜行速度，不参与该乘数，否则逐 tick 速度校验会把合法
// 移动误判成作弊并回拉。属性值 <= 0 时直接取 1% 下限：原版允许 0 速度
// （无法移动），这里不给出零/负乘数，避免零预算回拉或乘数符号翻转。
// movementState reads speed/slowness/levitation effects and the movement_speed
// attribute under a single stateMu lock to avoid repeated lock acquisitions on
// every move packet.
func (s *session) movementState() (multiplier, attribute float64, hasLevitation bool) {
	multiplier, attribute, hasLevitation, _, _ = s.movementStateWithRise()
	return multiplier, attribute, hasLevitation
}

func (s *session) movementStateWithRise() (multiplier, attribute float64, hasLevitation, hasSlowFalling bool, jumpBoost int32) {
	s.stateMu.Lock()
	var speed, slowness float64
	if e := s.effects[registry.MobEffectSpeed]; e.active {
		speed = float64(e.amplifier + 1)
	}
	if e := s.effects[registry.MobEffectSlowness]; e.active {
		slowness = float64(e.amplifier + 1)
	}
	hasLevitation = s.effects[registry.MobEffectLevitation].active
	hasSlowFalling = s.effects[registry.MobEffectSlowFalling].active
	if e := s.effects[registry.MobEffectJumpBoost]; e.active {
		jumpBoost = int32(e.amplifier) + 1
	}
	attribute = s.attributeValueLocked(attrMovementSpeed)
	s.stateMu.Unlock()
	multiplier = 1 + 0.2*speed - 0.15*slowness
	if s.sneaking && !s.airborne.Load() {
		multiplier *= sneakSpeedMultiplier(s.swiftSneakLevel())
	}
	if s.isUsingItemForMovement() {
		// 原版使用物品（拉弓/弩/三叉戟/进食/格挡/望远镜/刷子/收纳袋）时
		// 移动速度降至 20%，服务端以此校验移动包。
		multiplier *= playerUsingItemSpeedMultiplier
	}
	if attribute <= 0 {
		return movementSpeedMultiplierFloor, attribute, hasLevitation, hasSlowFalling, jumpBoost
	}
	multiplier *= attribute / movementSpeedAttributeBaseline
	if multiplier < movementSpeedMultiplierFloor {
		return movementSpeedMultiplierFloor, attribute, hasLevitation, hasSlowFalling, jumpBoost
	}
	return multiplier, attribute, hasLevitation, hasSlowFalling, jumpBoost
}

func (s *session) movementSpeedMultiplier() float64 {
	multiplier, _, _ := s.movementState()
	return multiplier
}

// jumpRiseLimit 返回一次腾空允许的累计上升；跳跃提升每级增加约 0.35 格。
func (s *session) jumpRiseLimit() float64 {
	jumpBoost := float64(s.effectLevel(registry.MobEffectJumpBoost))
	return maxJumpRise + 0.35*jumpBoost
}

// feetOnClimbable 报告脚部/胸口是否处在可攀爬方块中。原版
// LivingEntity.onClimbable 检查碰撞盒与 minecraft:climbable 标签相交；
// 这里取脚部与上方一格，覆盖梯子/藤蔓/脚手架的正常攀爬。
func feetOnClimbable(w *world.World, x, y, z float64) bool {
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	for dy := 0; dy < 2; dy++ {
		if registry.BlockTagContains("minecraft:climbable", w.BlockAtNoLoad(bx, by+dy, bz)) {
			return true
		}
	}
	return false
}

// maybeBackOffFromEdge 按原版 Player.maybeBackOffFromEdge 的触发条件对潜行
// 玩家的水平移动做边缘钳制：原版只在 onGround 且未飞行时启用。gmcs 以
// “上一位置有支撑面、且服务器未记录腾空”近似 onGround；水中、气泡柱、
// 可攀爬方块与滑翔状态下水平移动由游泳/攀爬/滑翔控制，原版不会把它们
// 钳制在脚下支撑面的边缘（gmcs 之前对这些状态也调用 sneakClamp，导致
// 潜行游泳/空中平移被回拉成原地不动）。
// 仅由会话读循环调用。
func (s *session) maybeBackOffFromEdge(w *world.World, prevX, prevY, prevZ, x, y, z float64) (float64, float64) {
	// 原版 Player.maybeBackOffFromEdge 只在未飞行时启用；能力飞行由
	// Serverbound Player Abilities 维护（创造/旁观）。
	if s.flying.Load() {
		return x, z
	}
	if s.airborne.Load() || s.elytraGliding.Load() {
		return x, z
	}
	if !supportedAt(w, prevX, prevY, prevZ) {
		return x, z
	}
	if feetInWater(w, prevX, prevY, prevZ) || feetInBubbleColumn(w, prevX, prevY, prevZ) ||
		feetOnClimbable(w, prevX, prevY, prevZ) {
		return x, z
	}
	return sneakClamp(w, prevX, prevZ, x, y, z)
}

// sneakClamp 潜行边缘保护：目标位置没有支撑面时沿边缘滑动
// （先试只改 X、再试只改 Z），都不行则保持原位。
func sneakClamp(w *world.World, prevX, prevZ, x, y, z float64) (float64, float64) {
	if supportedAt(w, x, y, z) {
		return x, z
	}
	if supportedAt(w, x, y, prevZ) && positionClear(w, x, y, prevZ) {
		return x, prevZ
	}
	if supportedAt(w, prevX, y, z) && positionClear(w, prevX, y, z) {
		return prevX, z
	}
	return prevX, prevZ
}

// acceptMove 报告目标位置是否在允许的位移与速度范围内。
func (s *session) acceptMove(x, y, z float64, now time.Time) bool {
	px, py, pz, _, _ := s.playerPosition()
	var w *world.World
	if s.server != nil {
		w = s.playerWorld()
	}
	return s.acceptMoveAt(w, px, py, pz, x, y, z, now)
}

func (s *session) acceptMoveAt(w *world.World, px, py, pz, x, y, z float64, now time.Time) bool {
	return s.acceptMoveAtChecked(w, px, py, pz, x, y, z, now).accepted
}

func (s *session) acceptMoveAtChecked(w *world.World, px, py, pz, x, y, z float64, now time.Time) moveCheckResult {
	if s.server != nil {
		if !s.server.rules.playerMovementCheckEnabled() {
			return moveCheckResult{accepted: true}
		}
		if s.elytraGliding.Load() && !s.server.rules.elytraMovementCheckEnabled() {
			return moveCheckResult{accepted: true}
		}
	}
	dx, dy, dz := x-px, y-py, z-pz
	distanceSq := dx*dx + dy*dy + dz*dz
	if distanceSq > maxMoveDistance*maxMoveDistance {
		return moveCheckResult{accepted: false}
	}
	elapsedTicks := 1.0
	if !s.lastMoveTime.IsZero() {
		elapsedTicks = math.Max(1, now.Sub(s.lastMoveTime).Seconds()*20)
		if elapsedTicks > moveTicksReset {
			elapsedTicks = 1
		}
	}
	// 灵魂疾行在灵魂沙/灵魂土上提高移动速度（原版 movement_speed 修饰），
	// 不把合法的高速移动误判为超速。
	baseSpeed, attribute, hasLevitation, hasSlowFalling, jumpBoost := s.movementStateWithRise()
	speed := baseSpeed
	if w != nil {
		speed *= s.soulSpeedMovementMultiplierAt(w, x, y, z)
	}
	allowed := moveSpeedPerTick * speed * math.Sqrt(elapsedTicks)
	inWater := false
	targetInWater := false
	waterKnown := false
	if w != nil {
		targetInWater = feetInWater(w, x, y, z)
		waterKnown = true
		if targetInWater || feetInWater(w, px, py, pz) {
			// 水中：水平允许位移按原版 travelInWater 模型缩放（深海探索者每级
			// 降低 1/3 水中阻尼），垂直分量保持原上限——附魔只改水平阻尼，
			// 原版水中垂直速度仍是 ×0.8。
			waterSpeed := playerBaseMovementSpeed * baseSpeed
			level := depthStriderLevel(s.inventory.Get(item.SlotFeet))
			water := playerHorizontalSpeedPerTick(true, level, waterSpeed, s.sprinting)
			factor := water / landHorizontalSpeedPerTick(waterSpeed, s.sprinting)
			inWater = true
			hAllowed := allowed * factor
			if dx*dx+dz*dz > hAllowed*hAllowed || math.Abs(dy) > allowed {
				return moveCheckResult{
					accepted:        false,
					targetInWater:   targetInWater,
					waterKnown:      true,
					hasLevitation:   hasLevitation,
					levitationKnown: true,
					hasSlowFalling:  hasSlowFalling,
					jumpBoost:       jumpBoost,
					riseKnown:       true,
				}
			}
		} else if distanceSq > allowed*allowed {
			return moveCheckResult{
				accepted:        false,
				targetInWater:   targetInWater,
				waterKnown:      true,
				hasLevitation:   hasLevitation,
				levitationKnown: true,
				hasSlowFalling:  hasSlowFalling,
				jumpBoost:       jumpBoost,
				riseKnown:       true,
			}
		}
	} else if distanceSq > allowed*allowed {
		return moveCheckResult{
			accepted:        false,
			hasLevitation:   hasLevitation,
			levitationKnown: true,
			hasSlowFalling:  hasSlowFalling,
			jumpBoost:       jumpBoost,
			riseKnown:       true,
		}
	}
	accepted := s.acceptMoveAccelerationWith(dx, dz, elapsedTicks, inWater, baseSpeed, attribute, hasLevitation)
	return moveCheckResult{
		accepted:        accepted,
		targetInWater:   targetInWater,
		waterKnown:      waterKnown,
		hasLevitation:   hasLevitation,
		levitationKnown: true,
		hasSlowFalling:  hasSlowFalling,
		jumpBoost:       jumpBoost,
		riseKnown:       true,
	}
}

// acceptMoveAcceleration 对“每包都略高于合法水平速度”的连续小幅加速做
// 累计校验：仅在合法传送确认时重置累计；连续超过合法水平速度时累计超额，
// 超过 moveExcessBudgetLimit 后拒绝并回拉。正常行走/疾跑/游泳不会超过合法值。
func (s *session) acceptMoveAcceleration(dx, dz, elapsedTicks float64, inWater bool) bool {
	speedMultiplier, attribute, hasLevitation := s.movementState()
	return s.acceptMoveAccelerationWith(dx, dz, elapsedTicks, inWater, speedMultiplier, attribute, hasLevitation)
}

func (s *session) acceptMoveAccelerationWith(dx, dz, elapsedTicks float64, inWater bool, speedMultiplier, attribute float64, hasLevitation bool) bool {
	s.moveAccelMu.Lock()
	defer s.moveAccelMu.Unlock()
	switch s.gameModeID() {
	case uint8(config.GameModeCreative), uint8(config.GameModeSpectator):
		s.moveSpeedStreak, s.moveExcessBudget = 0, 0
		return true
	}
	if s.elytraGliding.Load() || s.flying.Load() || s.mountedVehicle.Load() != 0 ||
		s.sneaking || hasLevitation {
		s.moveSpeedStreak, s.moveExcessBudget = 0, 0
		return true
	}
	distance := math.Sqrt(dx*dx + dz*dz)
	horizontal := distance / elapsedTicks
	// 单包大幅位移（命令传送、延迟补偿、时间折算后的合法跨多 tick 移动）
	// 不纳入连续超额累计；按单包距离判断，避免高延迟/慢机器上 elapsedTicks
	// 增大后把合法的 4 格移动误判成连续加速。
	if distance > moveAccelerationBurstCap || horizontal > moveAccelerationBurstCap {
		s.moveSpeedStreak, s.moveExcessBudget = 0, 0
		return true
	}
	legal := s.legalHorizontalMoveSpeedWith(inWater, speedMultiplier, attribute)
	if horizontal <= legal {
		s.moveSpeedStreak = 0
		if s.moveExcessBudget > 0 {
			s.moveExcessBudget = math.Max(0, s.moveExcessBudget-0.15*elapsedTicks)
		}
		return true
	}
	if s.moveSpeedStreak > 0 {
		s.moveExcessBudget += (horizontal - legal) * elapsedTicks
		if s.moveExcessBudget > moveExcessBudgetLimit {
			return false
		}
	}
	s.moveSpeedStreak++
	return true
}

// legalHorizontalMoveSpeed 返回当前状态下每 tick 允许的水平速度近似上界：
// 陆地步行/疾跑终端速度（含速度/缓慢与潜行、使用物品倍率）或水中模型，
// 并留 1.5 倍 +0.1 的容差吸收跳跃弧、台阶与网络量化误差。
func (s *session) legalHorizontalMoveSpeed(inWater bool) float64 {
	speedMultiplier, attribute, _ := s.movementState()
	return s.legalHorizontalMoveSpeedWith(inWater, speedMultiplier, attribute)
}

func (s *session) legalHorizontalMoveSpeedWith(inWater bool, speedMultiplier, attribute float64) float64 {
	if attribute <= 0 {
		attribute = movementSpeedAttributeBaseline
	}
	var base float64
	if inWater {
		level := depthStriderLevel(s.inventory.Get(item.SlotFeet))
		base = playerHorizontalSpeedPerTick(true, level, attribute, s.sprinting)
	} else {
		base = landHorizontalSpeedPerTick(attribute, s.sprinting)
	}
	// movementSpeedMultiplier 已包含属性、效果、潜行与使用物品倍率；
	// 这里去掉属性比例避免重复乘，再叠加其余倍率。
	if attributeRatio := attribute / movementSpeedAttributeBaseline; attributeRatio > 0 {
		base *= speedMultiplier / attributeRatio
	}
	return base*1.5 + 0.1
}

// waterSpeedFactorAt 报告目标位置（或当前位置，覆盖进出水的那个位置包）
// 是否在水中，并返回水中水平速度相对陆地步行速度的比值：无附魔步行约
// 0.46、III 级步行约 1.02、III 级疾跑约 1.33（模型见 player_physics.go）。
// 这是服务端 anti-cheat 对原版客户端游泳效果的近似接入，不是服务端权威
// 游泳模拟——原版服务端（ServerGamePacketListenerImpl）不做这层缩放。
// 仅由会话读循环调用（读取 s.sprinting 与物品栏）。
func (s *session) waterSpeedFactorAt(x, y, z float64) (float64, bool) {
	if s.server == nil {
		return 0, false
	}
	w := s.playerWorld()
	if w == nil {
		return 0, false
	}
	px, py, pz, _, _ := s.playerPosition()
	return s.waterSpeedFactorAtWorld(w, px, py, pz, x, y, z, s.movementSpeedMultiplier())
}

func (s *session) waterSpeedFactorAtWorld(w *world.World, px, py, pz, x, y, z, speedMultiplier float64) (float64, bool) {
	if w == nil {
		return 0, false
	}
	if !feetInWater(w, x, y, z) && !feetInWater(w, px, py, pz) {
		return 0, false
	}
	speed := playerBaseMovementSpeed * speedMultiplier
	level := depthStriderLevel(s.inventory.Get(item.SlotFeet))
	water := playerHorizontalSpeedPerTick(true, level, speed, s.sprinting)
	return water / landHorizontalSpeedPerTick(speed, s.sprinting), true
}

// playerBox 返回玩家站立碰撞盒（宽 0.6、高 1.8，脚底在 y）。
func playerBox(x, y, z float64) world.Box {
	return playerBoxHeight(x, y, z, 1.8)
}

// playerBoxHeight 返回指定高度的玩家碰撞盒；爬行/游泳/滑翔姿态使用 0.6。
func playerBoxHeight(x, y, z, height float64) world.Box {
	return world.Box{
		MinX: x - 0.3, MinY: y, MinZ: z - 0.3,
		MaxX: x + 0.3, MaxY: y + height, MaxZ: z + 0.3,
	}
}

// moveClearance 是位置校验的容差（方块）。客户端位置是 float64，站在
// 方块顶面/侧面对齐时可能因浮点误差产生 1e-9 级别的重叠；不设容差会出现
// “明明站在地上却被判定穿墙、反复回拉”的偶发无法移动。
const moveClearance = 1e-3

// positionClear 报告玩家碰撞盒是否未嵌入方块碰撞形状。
// 用于检测穿墙（no-clip）式移动：客户端自身的碰撞不允许进入方块形状，
// 因此“终点嵌在形状里”只可能来自作弊或状态错乱。查询为形状级 AABB
// （支持半砖/台阶/栅栏/门等非完整碰撞体），相触不算相交。
// 碰撞盒按 moveClearance 内缩，容忍浮点误差。
func positionClear(w *world.World, x, y, z float64) bool {
	return positionClearHeight(w, x, y, z, 1.8)
}

// positionClearHeight 是带姿态高度的碰撞校验。原版爬行/游泳/滑翔时
// 碰撞盒高度为 0.6，不能继续用站立 1.8 的盒子拒绝低矮空间中的移动。
func positionClearHeight(w *world.World, x, y, z, height float64) bool {
	box := playerBoxHeight(x, y, z, height)
	box.MinX += moveClearance
	box.MinY += moveClearance
	box.MinZ += moveClearance
	box.MaxX -= moveClearance
	box.MaxY -= moveClearance
	box.MaxZ -= moveClearance
	return !w.Collides(box)
}

// movementCollisionHeight 返回目标位置应使用的碰撞盒高度。
//
// 原版碰撞盒高度只由姿态决定：站立 1.8、潜行 1.5、游泳/爬行/滑翔 0.6。
// 撞上头顶方块不会让实体自动进入爬行姿态（只有活板门/活塞等原版机制
// 才把玩家压成爬行），因此这里不能因为“目标位置 1.8 盒子被挡住、0.6
// 盒子可通过”就把站立玩家的校验高度降级为 0.6：否则普通站立玩家（或
// 作弊客户端）可以直接穿过 1 格/1.5 格高的通道。
func (s *session) movementCollisionHeight(w *world.World, x, y, z float64) float64 {
	height, _ := s.r2009MovementClearHeight(w, x, y, z)
	return height
}

func (s *session) r2009MovementClearHeight(w *world.World, x, y, z float64) (float64, bool) {
	pose := s.poseState.Load()
	if pose == uint32(playerPoseCrawling+1) || pose == uint32(playerPoseSwimming+1) || pose == uint32(playerPoseFallFlying+1) {
		return 0.6, positionClearHeight(w, x, y, z, 0.6)
	}
	if s.sneaking {
		// 潜行姿态高度 1.5；1.5 格净空不足以站立但可潜行通过。
		if positionClearHeight(w, x, y, z, 1.5) {
			return 1.5, true
		}
	}
	return 1.8, positionClearHeight(w, x, y, z, 1.8)
}

// supportedAt 报告玩家脚下是否有可站立的碰撞面（服务器端重力模拟）。
// 形状级判定：脚底 0.1 格以内存在水平相交的碰撞面顶面即视为支撑
// （半砖/台阶/雪层/栅栏顶面等均正确）。
func supportedAt(w *world.World, x, y, z float64) bool {
	_, _, ok := w.SurfaceBelow(playerBox(x, y, z), 0.1)
	return ok
}

// feetInWater 报告玩家碰撞盒是否与水相交（任何等级；落水重置下落高度）。
// 按流体顶面判定（fluidHeightForBox/boxInWater）：脚底高于水面时不算在水中，
// 因此悬在 1/9 高流动水上方或站在水面顶面上不会进入游泳/水中减速分支。
func feetInWater(w *world.World, x, y, z float64) bool {
	return boxInWater(w, playerBox(x, y, z))
}

var r2009BubbleColumnRange = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	id, ok := registry.BlockStateIDs["minecraft:bubble_column"]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	if r, ok := registry.BlockStateRangeOf(id); ok {
		return r, true
	}
	return registry.BlockStateRange{Start: id, End: id}, true
})

// feetInBubbleColumn 报告脚部是否位于气泡柱中；气泡柱可让玩家持续上升，
// 不能按普通跳跃高度判飞行。
func feetInBubbleColumn(w *world.World, x, y, z float64) bool {
	r, ok := r2009BubbleColumnRange()
	if !ok {
		return false
	}
	state := w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y+0.1)), int(math.Floor(z)))
	return state >= r.Start && state <= r.End
}

// noteTeleport 记录一个已发送、等待客户端确认的传送 ID。
func (s *session) noteTeleport(id int32) {
	s.teleportPending.Store(id)
	s.teleportSentAt.Store(time.Now().UnixNano())
}

// confirmTeleport 处理客户端确认；只有当前待确认 ID 会被接受。
func (s *session) confirmTeleport(id int32) bool {
	if !s.teleportPending.CompareAndSwap(id, 0) {
		return false
	}
	s.resetMoveAcceleration()
	return true
}

// resetMoveAcceleration 清零连续超速累计；读循环与 Tick/命令线程都可能
// 触发重置，因此由 moveAccelMu 保护。
func (s *session) resetMoveAcceleration() {
	s.moveAccelMu.Lock()
	s.moveSpeedStreak = 0
	s.moveExcessBudget = 0
	s.moveAccelMu.Unlock()
}

// teleportAwaitingConfirmation 报告是否还有未确认的服务器传送。
func (s *session) teleportAwaitingConfirmation() bool {
	return s.teleportPending.Load() != 0
}

// resyncPosition 把客户端拉回服务器记录的位置（拒绝越界或无效移动）。
// 仅在会话读循环中调用。
func (s *session) resyncPosition() {
	x, y, z, yaw, pitch := s.playerPosition()
	teleportID := s.teleportID.Add(1)
	s.noteTeleport(teleportID)
	s.resetFallState()
	packet := protocol.EncodeSynchronizePlayerPosition(teleportID, x, y, z, 0, 0, 0, yaw, pitch)
	if err := s.writePacket(packet); err != nil {
		_ = s.conn.Close()
		return
	}
	// 其他玩家看到的实体也要拉回同一位置。
	s.server.broadcastPlayerMove(s)
}

// fallDamageThreshold 是摔落伤害的下落阈值（原版：下落超过 3 格后
// 每多 1 格造成 1 点伤害）。
const fallDamageThreshold = 3.0

// updateFallState 以服务器端支撑面检测（脚底碰撞形状顶面）跟踪下落并结算
// 摔落伤害，不依赖客户端上报的着地标志。落点是水时不受伤害；
// 减伤按提供支撑面的方块计算（干草堆/床/粘液块/蜂蜜块/细雪）。
// 落在石笋尖（朝上 tip 的 pointed_dripstone）时改用原版石笋伤害公式
// （见 stalagmiteFallDamage）。落到玩家/生物/载具顶面（含实体堆叠）时不结算
// 摔落伤害（见 landedOnEntity）。鞘翅滑翔期间不累计下落距离，落地/落水/
// 攀爬/细雪/骑乘会取消滑翔（见 stopElytraGliding）。
// 贴着蜂蜜块侧面下滑期间不累计下落距离（见 honeySlide）。
// 创造/旁观模式由 applyDamage 直接忽略。仅由会话读循环调用。
func (s *session) loadFallStartY() float64 {
	s.physicsMu.Lock()
	v := s.fallStartY
	s.physicsMu.Unlock()
	return v
}

func (s *session) storeFallStartY(y float64) {
	s.physicsMu.Lock()
	s.fallStartY = y
	s.physicsMu.Unlock()
}

func (s *session) raiseFallStartY(y float64) {
	s.physicsMu.Lock()
	if y > s.fallStartY {
		s.fallStartY = y
	}
	s.physicsMu.Unlock()
}

func (s *session) updateFallState(w *world.World, x, y, z float64) {
	if s.elytraGliding.Load() {
		// 滑翔结束条件按原版：落水、可攀爬方块、细雪、骑乘都会结束滑翔。
		// 原版 canGlide 在 onGround/骑乘/细雪时返回 false，travelFallFlying 在
		// onClimbable 时直接 stopFallFlying；这些路径不结算撞击伤害。
		if feetInWater(w, x, y, z) || feetOnClimbable(w, x, y, z) ||
			boxInPowderSnow(w, playerBox(x, y, z)) || s.mountedVehicle.Load() != 0 {
			s.stopElytraGliding(y)
			return
		}
		_, _, supported := w.SurfaceBelow(playerBox(x, y, z), 0.1)
		if !s.wearingElytra() || supported {
			// 高速滑翔撞地：服务端无法复现客户端逐 tick fallDistance，用最近
			// 垂直速度做保守近似（见 elytraGlideImpact*），低速落地不受伤。
			s.physicsMu.Lock()
			impact := math.Abs(s.verticalVelocity)
			s.physicsMu.Unlock()
			s.stopElytraGliding(y)
			if supported && impact > elytraGlideImpactMinSpeed {
				damage := float32(math.Ceil((impact - elytraGlideImpactMinSpeed) * elytraGlideImpactDamageRate))
				if damage > elytraGlideImpactDamageMax {
					damage = elytraGlideImpactDamageMax
				}
				if damage > 0 {
					s.server.damagePlayer(s, damage, "kinetic energy", 0, s.server.fallDamageTypeID, nil)
				}
			}
			return
		}
		// 滑翔期间不累计普通摔落距离（原版 checkFallDistanceAccumulation
		// 每 tick 把 fallDistance 压回 1.0 格，低于 3 格安全摔落距离，因此
		// 正常滑翔落地不结算摔落伤害）；这里把下落起点始终贴在当前高度。
		s.airborne.Store(false)
		s.storeFallStartY(y)
		return
	}
	// 缓降效果期间不累计摔落伤害；效果结束后从当前高度重新开始坠落判定。
	if s.effectLevel(registry.MobEffectSlowFalling) > 0 {
		s.airborne.Store(false)
		s.storeFallStartY(y)
		return
	}
	// #minecraft:fall_damage_resetting 内的方块内效果会重置下落距离。
	// 原版该标签为 #minecraft:climbable + 蛛网 + 甜浆果丛（1.21.11
	// BlockTags.FALL_DAMAGE_RESETTING），Entity.move 在实体所在方块属于
	// 该标签时调用 resetFallDistance；gmcs 之前只覆盖可攀爬方块，跌进
	// 蛛网/甜浆果丛会继续累计落差并在落地时多结算摔落伤害。
	if playerInFallDamageResetting(w, x, y, z) {
		s.airborne.Store(false)
		s.storeFallStartY(y)
		return
	}
	// 气泡柱：原版 BubbleColumnBlock.getFluidState 返回水源，实体在柱内
	// 属于 isInWater，落水会清零下落距离。gmcs 的流体判定只认
	// minecraft:water 方块状态，气泡柱必须显式按水处理，否则从高处跌入
	// 气泡柱会在柱底结算摔落伤害。
	if s.airborne.Load() && feetInBubbleColumn(w, x, y, z) {
		s.airborne.Store(false)
		s.storeFallStartY(y)
		return
	}
	// 细雪：原版 PowderSnowBlock.entityInside 调用 Entity.makeStuckInBlock，
	// 后者执行 resetFallDistance，因此跌入细雪不结算摔落伤害。细雪没有碰撞
	// 形状，SurfaceBelow 看不到它，fallDamageMultipliers 的 0 倍率也就
	// 只在“落点方块本身是细雪”时才会命中；这里在腾空期间显式检测碰撞盒
	// 是否与细雪方块相交。
	if s.airborne.Load() && boxInPowderSnow(w, playerBox(x, y, z)) {
		s.airborne.Store(false)
		s.storeFallStartY(y)
		return
	}
	top, surface, supported := w.SurfaceBelow(playerBox(x, y, z), 0.1)
	if !supported {
		if feetInWater(w, x, y, z) {
			// 落水/游泳中断下落，避免把“高处落水再上岸”算成摔落。
			s.airborne.Store(false)
			s.elytraGliding.Store(false)
			s.storeFallStartY(y)
			return
		}
		if s.honeySlide(w, x, y, z) {
			// 蜂蜜块侧面下滑：原版 HoneyBlock.doSlideMovement 会
			// resetFallDistance，因此下滑期间下落起点始终贴在当前高度，
			// 滑到地面不掉血；离开蜂蜜块后从当时高度重新累计。
			s.airborne.Store(true)
			s.storeFallStartY(y)
			return
		}
		// pointed_dripstone 在方块形状表中没有碰撞盒，SurfaceBelow 看不到
		// 石笋尖；这里按原版 SHAPE_TIP_UP 顶面把它当作虚拟支撑面。
		if tipTop, tipState, ok := stalagmiteTipBelow(w, x, y, z); ok {
			top, surface, supported = tipTop, tipState, true
		}
	}
	if !supported {
		if !s.airborne.Load() {
			s.airborne.Store(true)
			s.storeFallStartY(y)
		} else if s.landedOnEntity(x, y, z) {
			// 落在实体（生物/船/矿车等）顶面：原版 Entity.checkFallDamage
			// 只在方块 onGround（落地）时结算摔落伤害，实体接触不产生
			// 方块支撑面，因此这里不结算摔落伤害（近似原版落到船/生物
			// 上免摔伤的可观察行为），并把下落起点贴到当前高度，避免从
			// 实体上滑落后把这段落差重复计入下一次落地。
			s.airborne.Store(false)
			s.storeFallStartY(y)
		} else {
			s.raiseFallStartY(y)
		}
		return
	}
	if !s.airborne.Load() {
		s.elytraGliding.Store(false)
		return
	}
	s.airborne.Store(false)
	fall := s.loadFallStartY() - top
	// 摔落距离统计（原版 Stats.FALL_ONE_CM）：ServerPlayer 在落地时按
	// Entity.fallDistance 累加。gmcs 在同一个落地分支用整段落差
	// （fallStartY - top）近似；落水/蛛网/甜浆果丛/细雪/缓降/实体接触等
	// 重置路径不会走到这里，因此都不计入。
	if fall > 0 {
		s.awardDistanceStat(protocol.CustomStatFallOneCm, fall)
	}
	// 踩踏农田（原版 FarmBlock.fallOn）：下落距离不足 0.5 时不触发。
	if fall > 0.5 {
		s.server.tryTrampleFarmland(s.dimensionID(), w, surface, top, x, z, fall)
	}
	damage := float32(0)
	if fall > fallDamageThreshold {
		damage = float32(math.Ceil(fall - fallDamageThreshold))
		damage *= s.server.fallDamageMultiplier(surface)
	}
	// 石笋尖（原版 PointedDripstoneBlock.fallOn）：落点是朝上 tip 的
	// pointed_dripstone 时，用尖顶高度已算好的落差套用石笋伤害公式。
	if isStalagmiteTip(surface) {
		damage = stalagmiteFallDamage(fall)
	}
	if damage > 0 {
		// minecraft:fall 的 death_message_type 是 fall_variants：原版死亡消息
		// 取自 FallLocation（death.fell.accident.generic = "%s fell from a
		// high place"），而不是近战模板“was slain by”。
		s.server.damagePlayerWithMessage(s, damage, "a fall", 0, s.server.fallDamageTypeID, nil,
			"%s fell from a high place")
	}
}

// 蜂蜜块侧面下滑的判定常量：取自 1.21.11 jar 的 HoneyBlock
// （反编译类 edr 的 isSlidingDown/doSlideMovement）。
const (
	// honeySlideMinFall 是触发下滑的最小下落速度（格/tick）。原版要求
	// deltaMovement.y/0.98+0.08 < -0.08，即下一 tick 的竖直位移快于
	// 0.08 格；verticalVelocity 记录的就是每 tick 实测位移，因此直接比 -0.08。
	honeySlideMinFall = 0.08
	// honeySlideBlockTopLead 是脚底相对方块顶面的余量：原版要求
	// entity.y <= pos.y + 0.9375 - 1e-7（脚底最多低于顶面 0.0625）。
	honeySlideBlockTopLead = 0.9375
	// honeySlideSideOffset 是“贴着侧面”的判定基准：原版要求
	// |方块中心 - 实体中心| > 0.4375 + 实体宽度/2。
	honeySlideSideOffset = 0.4375
	// honeySlideReach 近似原版 Entity.checkInsideBlocks 对碰撞盒的 1e-5 膨胀
	// （用膨胀后的盒子收集相交方块）。gmcs 的碰撞盒贴墙时不会真正进入方块格，
	// 这里取与 moveClearance 同量级的 1e-3 覆盖浮点误差。
	honeySlideReach = 1e-3
)

// fallDamageResettingTag 是落地时重置下落距离的方块标签。原版
// BlockTags.FALL_DAMAGE_RESETTING 的内容是 #minecraft:climbable（梯子/
// 藤蔓/脚手架等）、minecraft:cobweb 与 minecraft:sweet_berry_bush。
const fallDamageResettingTag = "minecraft:fall_damage_resetting"

// playerInFallDamageResetting 报告玩家脚部或胸部所在方块是否属于
// #minecraft:fall_damage_resetting。原版 Entity.move 取实体所在方块
// （脚部格）；这里与旧 playerInClimbable 一样同时检查脚部与上方一格，
// 覆盖梯子/藤蔓与一格高的蛛网/甜浆果丛。
func playerInFallDamageResetting(w *world.World, x, y, z float64) bool {
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	if registry.BlockTagContains(fallDamageResettingTag, w.BlockAtNoLoad(bx, by, bz)) {
		return true
	}
	return registry.BlockTagContains(fallDamageResettingTag, w.BlockAtNoLoad(bx, by+1, bz))
}

// honeySlide 报告玩家是否正在蜂蜜块侧面下滑（原版 HoneyBlock 贴墙下滑）。
// 条件：下落快于 0.08 格/tick、脚底不高于某蜂蜜块顶面 0.0625、且碰撞盒偏在
// 该蜂蜜块一侧（贴墙而不是踩在顶上）。原版下滑时重置 fallDistance；这里的
// 调用方（updateFallState）据此把下落起点贴到当前高度。
// 仅由会话读循环调用（与 updateFallState 同 goroutine）。
func (s *session) honeySlide(w *world.World, x, y, z float64) bool {
	s.physicsMu.Lock()
	falling := s.verticalVelocity < -honeySlideMinFall
	s.physicsMu.Unlock()
	if !falling {
		return false
	}
	honey, ok := registry.BlockStateIDs["minecraft:honey_block"]
	if !ok {
		return false
	}
	box := playerBox(x, y, z)
	// 原版用实体宽度算侧面偏移，玩家碰撞盒宽 0.6。
	offset := honeySlideSideOffset + (box.MaxX-box.MinX)/2
	x1, x2 := int(math.Floor(box.MinX-honeySlideReach)), int(math.Floor(box.MaxX+honeySlideReach))
	z1, z2 := int(math.Floor(box.MinZ-honeySlideReach)), int(math.Floor(box.MaxZ+honeySlideReach))
	// 只扫描与碰撞盒竖直相交的方块格（原版同样由 inside-blocks 集合限制）。
	y1, y2 := int(math.Floor(box.MinY)), int(math.Ceil(box.MaxY))-1
	for by := y1; by <= y2; by++ {
		if y > float64(by)+honeySlideBlockTopLead {
			continue
		}
		for bx := x1; bx <= x2; bx++ {
			for bz := z1; bz <= z2; bz++ {
				if w.BlockAtNoLoad(bx, by, bz) != honey {
					continue
				}
				if math.Abs(float64(bx)+0.5-x) > offset || math.Abs(float64(bz)+0.5-z) > offset {
					return true
				}
			}
		}
	}
	return false
}

// resetMovementState 清除传送/骑乘切换附近的移动预测状态，避免旧速度或
// 旧确认窗口把新位置误判为作弊。
const playerUsingItemSpeedMultiplier = 0.2

// isUsingItemForMovement 报告玩家是否处于原版“使用物品”状态（拉弓/弩/
// 三叉戟/长矛蓄力、进食/饮用、盾牌格挡、望远镜、刷子、收纳袋、望远镜）。
func (s *session) isUsingItemForMovement() bool {
	if s == nil {
		return false
	}
	if s.bowCharging || s.crossbowCharging || s.tridentCharging || s.spearCharging ||
		s.blocking.Load() {
		return true
	}
	s.useMu.Lock()
	defer s.useMu.Unlock()
	return s.eating || s.scoping || s.brushing || s.bundleUsing
}

func (s *session) resetMovementState() {
	s.lastMoveTime = time.Time{}
	s.airRise = 0
	s.airHoverTicks = 0
	s.resetMoveAcceleration()
	s.physicsMu.Lock()
	s.verticalVelocity = 0
	s.horizontalVelocityX = 0
	s.horizontalVelocityZ = 0
	s.elytraRocketTicks = 0
	s.lastPhysicsMove = time.Time{}
	s.physicsMu.Unlock()
}

// resetFallState 清除下落跟踪（传送/重生/拉回后调用，避免误判摔落伤害）。
// airborne 使用原子字段：/tp 指定目标玩家时会由命令执行者的 goroutine 调用。
// 腾空上升预算（airRise）不在此清零：它只在落地/入水时重置，
// 否则被回拉后“分段上升”可绕过飞行检测。
func (s *session) resetFallState() {
	s.airborne.Store(false)
}

// isFalling 报告玩家当前是否处于下落状态（用于跳跃暴击判定）。
// 仅由会话读循环调用（与 updateFallState 同 goroutine）。
func (s *session) isFalling() bool {
	return s.airborne.Load()
}

// addMovementExhaustion 依据位移与输入计算疲劳度（疾跑 0.1/格、跳跃 0.05/次）。
// 仅由会话读循环调用（sprinting 由读循环维护）。
func (s *session) addMovementExhaustion(distance float64, jumped bool) {
	exhaustion := float32(0)
	if s.sprinting {
		exhaustion += float32(distance) * playerExhaustionSprint
	}
	if jumped {
		exhaustion += playerExhaustionJump
	}
	if exhaustion > 0 {
		s.addExhaustion(exhaustion)
	}
}

// fallDamageMultiplier 返回落点方块对摔落伤害的倍率（默认 1；干草堆/蜂蜜块
// 0.2，床 0.5，粘液块/细雪完全免疫）。
func (s *Server) fallDamageMultiplier(landed uint16) float32 {
	if factor, ok := s.fallDamageMultipliers[landed]; ok {
		return factor
	}
	return 1
}

// resolveFallDamageBlocks 解析摔落伤害减免方块的倍率。
// 原版减免由方块类自己的 fallOn 实现（HayBlock/HoneyBlock/BedBlock/
// SlimeBlock/PowderSnowBlock），与方块状态无关：旋转过的干草堆（axis）、
// 任意朝向/part 的床都必须生效。旧实现只登记方块默认状态，非默认状态会
// 命中不到倍率而按全额摔落伤害结算，这里按方块状态区间展开。
func (s *Server) resolveFallDamageBlocks() {
	multipliers := make(map[uint16]float32)
	// 蜂蜜块 0.2 与干草堆同级：1.21.11 jar 的 HoneyBlock.fallOn 直接把
	// fallDistance 与 0.2F 传给 causeFallDamage（减免 80%），而不是像
	// 粘液块那样完全免疫。
	for name, factor := range map[string]float32{
		"minecraft:hay_block":   0.2,
		"minecraft:red_bed":     0.5,
		"minecraft:slime_block": 0,
		"minecraft:honey_block": 0.2,
		"minecraft:powder_snow": 0,
	} {
		state, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(state)
		if !ok {
			multipliers[state] = factor
			continue
		}
		for id := int(r.Start); id <= int(r.End); id++ {
			multipliers[uint16(id)] = factor
		}
	}
	s.fallDamageMultipliers = multipliers
}

// gameModeID 返回当前游戏模式。
func (s *session) gameModeID() uint8 {
	return uint8(s.gameMode.Load())
}

// setGameMode 设置游戏模式。离开可飞模式（创造/旁观）时必须清除
// 服务端飞行状态，否则原版 maybeBackOffFromEdge 的 flying 判断会让
// 生存/冒险玩家绕过潜行边缘保护。
func (s *session) setGameMode(mode uint8) {
	previous := uint8(s.gameMode.Swap(uint32(mode)))
	if mode != uint8(config.GameModeCreative) && mode != uint8(config.GameModeSpectator) {
		s.flying.Store(false)
	}
	if previous == uint8(config.GameModeSpectator) && mode != previous {
		s.resetCamera()
	}
}

// healthStatus 返回当前生命、饥饿度与饱食度。
func (s *session) healthStatus() (health float32, food int32, saturation float32) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.health, s.food, s.saturation
}

// clearEffectsForTotemLocked 清除全部状态效果并返回被移除的效果 ID。
// 原版 totem_of_undying 的 death_protection 组件先执行 clear_all_effects，
// 再由调用方施加再生/抗火；调用方必须持有 stateMu。
func (s *session) clearEffectsForTotemLocked() []int32 {
	var removed []int32
	for id := range s.effects {
		if !s.effects[id].active {
			continue
		}
		s.effects[id] = mobEffectInstance{}
		removed = append(removed, int32(id))
	}
	return removed
}

// applyDamage 扣减生命。处于死亡、无敌帧或创造/旁观模式时不生效。
// 护甲减伤、保护附魔与护甲耐久在无敌帧判定之后结算（与原版
// LivingEntity.hurtServer 的顺序一致）。
// 返回扣减后的状态与是否生效、是否因此死亡，以及未由本函数消费的图腾槽（-1 表示未使用或已原子消费）。
func (s *session) applyDamage(server *Server, amount float32, damageTypeID int32, now time.Time) (health float32, food int32, saturation float32, applied, died bool, totemSlot int) {
	if math.IsNaN(float64(amount)) || math.IsInf(float64(amount), 0) || amount < 0 {
		health, food, saturation = s.healthStatus()
		return health, food, saturation, false, false, -1
	}
	// 火焰抗性完全免疫火焰/岩浆/岩浆块伤害（原版 LivingEntity.hurt 的
	// isDamageSourceFire 分支）。
	if s.hasEffect(registry.MobEffectFireResistance) &&
		(damageTypeID == server.fireDamageTypeID || damageTypeID == server.lavaDamageTypeID ||
			damageTypeID == server.hotFloorDamageTypeID || damageTypeID == server.campfireDamageTypeID) {
		health, food, saturation = s.healthStatus()
		return health, food, saturation, false, false, -1
	}
	// 冰霜行者：burn_from_stepping（campfire / hot_floor）伤害免疫，对应
	// 附魔数据的 minecraft:damage_immunity effect；免疫时与原版一样不进入
	// 受伤流程（不广播受击动画、不设置无敌帧、不损耗护甲）。
	if s.frostWalkerDamageImmune(damageTypeID) {
		health, food, saturation = s.healthStatus()
		return health, food, saturation, false, false, -1
	}
	// bypasses_invulnerability（out_of_world / generic_kill 等）既无视无敌帧，
	// 也绕过创造/旁观模式的无敌状态（原版 LivingEntity.hurtServer 的
	// isInvulnerableTo 判定在同一位置检查该标签）。
	bypassInvulnerability := registry.DamageTypeInTag("minecraft:bypasses_invulnerability", damageTypeID)
	s.stateMu.Lock()
	if s.dead.Load() ||
		(!bypassInvulnerability && (s.gameMode.Load() == uint32(config.GameModeCreative) ||
			s.gameMode.Load() == uint32(config.GameModeSpectator))) {
		health, food, saturation = s.health, s.food, s.saturation
		s.stateMu.Unlock()
		return health, food, saturation, false, false, -1
	}
	if !bypassInvulnerability && !s.lastHurt.IsZero() && now.Sub(s.lastHurt) < playerHurtCooldown {
		health, food, saturation = s.health, s.food, s.saturation
		s.stateMu.Unlock()
		return health, food, saturation, false, false, -1
	}
	s.lastHurt = now
	var removedEffects []int32
	final, armorDamage := server.computePlayerDamage(s, amount, damageTypeID)
	// 原版 LivingEntity.getDamageAfterMagicAbsorb 之前会检查 bypasses_effects
	// （抗性提升等效果对 starving 之类伤害不生效）。
	if !registry.DamageTypeInTag("minecraft:bypasses_effects", damageTypeID) {
		final *= s.resistanceMultiplierLocked()
	}
	// 吸收效果先于生命值承受伤害（原版 LivingEntity.getAbsorptionAmount）。
	// 吸收值耗尽后剩余伤害才扣生命；吸收伤害不改变生命值。
	absorptionBefore := s.absorption
	if s.absorption > 0 && final > 0 {
		absorbed := min(s.absorption, final)
		s.absorption -= absorbed
		final -= absorbed
	}
	// 受伤会积累疲劳度（与原版一致：0.1）；0 伤害（雪球/鸡蛋等）不积累。
	wouldDie := s.health-final <= 0
	if final > 0 {
		s.exhaustion += playerExhaustionDamage
		s.health -= final
	}
	totemUsed := false
	consumedTotemSlot := -1
	if wouldDie && !bypassInvulnerability {
		// 在临界区内原子校验并消耗不死图腾（避免锁外预扫描与解锁后 Take 之间的 TOCTOU）。
		totemSlots := [2]int{item.SlotOffhand, s.selectedHotbarSlot()}
		for _, slot := range totemSlots {
			if !isItem(s.inventory.Get(slot), "minecraft:totem_of_undying") {
				continue
			}
			taken := s.inventory.Take(slot)
			if !isItem(taken, "minecraft:totem_of_undying") {
				if !taken.IsEmpty() {
					s.inventory.Set(slot, taken)
				}
				continue
			}
			if taken.Count > 1 {
				taken.Count--
				s.inventory.Set(slot, taken)
			}
			consumedTotemSlot = slot
			totemUsed = true
			break
		}
	}
	dead := s.health <= 0 && !totemUsed
	if totemUsed {
		// 不死图腾：原版 death_protection 先清除全部状态效果，再把生命设为 1
		// 并给予 5 点吸收；再生/抗火与音效动画在解锁后施加。
		removedEffects = s.clearEffectsForTotemLocked()
		s.health = 1
		s.absorption = 5
	} else if dead {
		s.health = 0
		s.dead.Store(true)
	}
	health, food, saturation = s.health, s.food, s.saturation
	absorptionChanged := s.absorption != absorptionBefore
	s.stateMu.Unlock()
	if absorptionChanged {
		server.syncPlayerAbsorption(s)
	}
	// 清空效果后补发 Remove Mob Effect，避免客户端继续显示已被图腾清除的效果。
	for _, id := range removedEffects {
		s.tryWrite(protocol.EncodeRemoveMobEffect(s.entityID, id))
	}
	if totemUsed {
		// 图腾已在临界区内原子消费：同步槽位并施加再生/抗火与动画音效。
		// 返回 totemSlot = -1，避免调用方再次无校验 Take。
		s.syncInventorySlot(consumedTotemSlot)
		if packet := s.applyEffect(registry.MobEffectRegeneration, 900, 1, false); packet != nil {
			s.tryWrite(packet)
		}
		if packet := s.applyEffect(registry.MobEffectFireResistance, 800, 0, false); packet != nil {
			s.tryWrite(packet)
		}
		s.tryWrite(protocol.EncodeEntityMetadataFloat(s.entityID, protocol.EntityMetadataPlayerAbsorptionIndex, 5))
		s.tryWrite(protocol.EncodeEntityEvent(s.entityID, 35))
		if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.totem.use"); ok {
			s.tryWrite(protocol.EncodeSoundEffect(id, protocol.SoundCategoryPlayer, 0, 0, 0, 1, 1, 0))
		}
	}
	if armorDamage > 0 {
		server.damagePlayerArmor(s, armorDamage)
	}
	return health, food, saturation, true, dead, -1
}

// selectedAdvancementTabID 返回会话当前选中的进度页签 ID（未选中为空）。
func (s *session) selectedAdvancementTabID() string {
	s.stateMu.Lock()
	tab := s.selectedAdvancementTab
	s.stateMu.Unlock()
	return tab
}

// setSelectedAdvancementTab 更新会话当前选中的进度页签 ID。
func (s *session) setSelectedAdvancementTab(tabID string) {
	s.stateMu.Lock()
	s.selectedAdvancementTab = tabID
	s.stateMu.Unlock()
}

// requestReconfiguration 发起运行时重配置：发送 Start Configuration（0x74）
// 并置位 awaitingConfigAck，等待客户端回复 Configuration Acknowledged（0x0F）。
func (s *session) requestReconfiguration() error {
	s.awaitingConfigAck.Store(true)
	if err := s.writePacket(protocol.EncodeStartConfiguration()); err != nil {
		s.awaitingConfigAck.Store(false)
		return err
	}
	return nil
}

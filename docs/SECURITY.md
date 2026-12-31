# 安全策略

我们非常重视项目的安全性。我们鼓励所有用户向我们报告他们发现的任何漏洞。如果您在 gmcs 项目中发现安全漏洞，请负责任的在[这里](https://github.com/xhdndmm/gmcs/security)进行报告。

## 安全加固记录

本文记录针对安全审计发现的服务端修复、可验证边界与仍存在的风险。
它不是“安全认证”声明，也不代表 gmcs 已经通过第三方渗透测试。

## 已修复问题

### 1. 慢客户端阻塞全局 Tick

- Play 阶段每个会话有独立的有界出站队列（`internal/server/session_output.go`）。
- Tick、广播、实体同步只入队，不再在 Tick 线程执行 `Write`/`Flush`。
- 队列满或写超时（5 秒）立即关闭该连接，慢客户端不能长期占住写锁。
- 底层 `Write` 与 `Flush` 前设置 `SetWriteDeadline`，避免大帧在
  `bufio.Writer` 内部提前写网络时无限阻塞。
- 主动断连使用队列末尾的 close 标记，由 writer 写完断连包后关闭；
  队列满时直接关闭，不等待慢客户端。

限制：登录/配置阶段仍是同步写，但有 5 秒写截止时间；该阶段不在 Tick 线程。

### 2. NaN/Inf 朝向污染玩家存档

- `ParsePlayerRotation`、`ParsePlayerPositionRotation` 同时校验 yaw、pitch
  的有限性。
- `setPlayerPosition` / `setPlayerRotation` 在会话层拒绝非有限姿态。
- `players.json` 序列化前执行 `sanitizePlayerRecord`：位置、朝向、生命、
  饱和度、疲劳度、吸收值中的 NaN/Inf 会被重置并记录警告，单条坏记录不会
  阻止整个存档文件保存。

### 3. 压缩缓冲池提前归还

- `CompressPacketFrame` 先把压缩数据复制到最终帧，再把 `bytes.Buffer`
  放回池中，避免其他 goroutine 复位并覆盖仍在读取的底层数组。
- 新增 `TestCompressPacketFrameConcurrentIntegrity` 并发校验帧内容。

### 4. Configuration 阶段无限占用连接槽

- 配置阶段有不可续期的绝对截止时间（60 秒），每次读超时取“空闲超时”和
  “阶段剩余时间”的较小值。
- 配置阶段最多接受 4096 个数据包。
- 每个 IP 同时处于握手/登录/配置阶段的连接最多 16 个；配置完成后释放该
  配额，正常游戏会话仍受 `max_connections` 限制。

### 5. 同 UUID 重连产生双会话

- `registerPlayer` 检测同 UUID 旧会话后，先把旧玩家实体从观察者处移除，
  发送 `multiplayer.disconnect.duplicate_login`，等待旧会话完成保存/清理，
  再让新会话恢复存档。
- 旧会话退出时如果在线表已指向新会话，不再广播 Player Info Remove 或
  “left the game”，避免把仍在线的新会话从其他客户端玩家列表移除。
- `savePlayerData` 在在线表已指向新会话时拒绝旧会话写入，避免延迟保存
  覆盖新会话进度。
- `TestDuplicateLoginReplacesOldSession` 覆盖旧连接关闭、新会话保留与命令
  仍可处理的流程。

### 6. SwingArm 广播放大

- SwingArm 使用独立令牌桶（20/s，突发 40），并拒绝死亡状态的挥臂。
- 限流后不会再把每个挥臂包一比一放大给 64 格内的所有玩家。
- 注意：Animate 广播仍按包发送，没有按 Tick 合并同一玩家的重复动画；
  限流是当前的主要防护。

### 7. NBT 深层嵌套导致栈溢出

- 客户端可控的网络 NBT（物品组件/文本组件）由 `protocol.SkipNBT` 递归跳过。
  恶意数据包可以构造数千层 Compound/List 嵌套，递归深度随包长增长，
  足以触发 goroutine 栈上限的不可恢复崩溃。
- 现在 `SkipNBT`/`skipNBTValue` 与原版 `NbtAccounter` 一致限制 512 层，
  超过即返回错误并由调用方按非法数据包处理。
- `TestSkipNBTDepthLimit` 与 `TestSkipNBTDeepList` 覆盖 512/513 层与
  10 万层输入。

### 8. 创造模式方块实体数据提权与命令方块权限

- 创造模式客户端通过方块实体数据组件注入命令方块/刷怪笼等敏感方块实体时，
  服务端校验方块实体类型、权限与 NBT 白名单，阻断 `block_entity_data` 提权。
- 命令方块执行者、数据包标签函数与默认函数执行源的权限级别上限为 2
  （`Level 2`），不能执行 `/op`、`/stop` 等高权限命令；显式授予的更高权限
  路径仍按既有权限系统校验。
- 回归：`TestSecurityCommandBlockLevel2BlocksOp`、
  `TestSecurityMacroLineCapScheduleDedupAndFunctionPermLevel`。

### 9. NBT / 区块 / 压缩数据资源耗尽

- 网络 NBT 与存档 `mcnbt` 解码限制嵌套深度、元素数量与总字节数，避免深层
  嵌套栈溢出及恶意长度导致的 CPU/OOM；方块实体槽位/物品数量与解码大小
  均设上限（`TestDecodeBlockEntitiesRejectsOversizedSlotCount`）。
- 区块读取校验扇区偏移与缓冲区边界，修复畸形区块数据导致的越界 panic
  （`TestLoadChunkPayloadOver64KiBAndInvalidSectorOffset`）。
- 协议解压缓冲采用渐进分配，避免小压缩包声明大解压长度造成约 2 MiB 级别
  的内存放大；既有 zlib 解压上限继续生效。
- 回归：`TestZlibDecompressLimit`、`TestChunkPayloadRoundTrip`、
  `TestDecodeChunkPayloadRejectsCorrupt`、`TestDecodeCompactSectionRejectsMalformed`。

### 10. Execute / 数据包 / 函数 / 计划任务资源上限

- `/execute` 嵌套深度与分叉数受 `maxExecuteNestingDepth`、
  `maxCommandForkCount` 限制；`execute run function` 同样复用函数递归深度
  上限，不能绕过限制造成栈溢出（`TestSecurityExecuteRunFunctionRecursionCapped`、
  `TestSecurityExecuteForkCountCapped`）。
- 数据包 `.zip` 加载限制条目数量、单文件/总解压大小，防止 zip bomb。
- 函数标签展开限制总行数，缓存菱形 DAG 展开结果，避免 2^N 指数级展开 OOM
  （`TestSecurityFlattenFunctionTagsDiamondDAG`）。
- 函数宏单行展开限制 32 KiB；`/schedule` 默认 `replace` 去重并限制队列长度
  （`TestSecurityMacroLineCapScheduleDedupAndFunctionPermLevel`）。

### 11. 红石 BFS 与计划刻资源上限

- 红石线传播改为带上限的增量 BFS，避免超大范围红石网络一次性遍历/分配
  造成 Tick 阻塞与内存峰值。
- 计划红石刻按目标 tick 分桶，并限制每区块待处理计划刻数量
  （`maxPendingRedstoneTicksPerChunk`，默认 4096），防止恶意高频红石刷爆
  全局计划刻队列（`TestSecurityRedstoneTickChunkCapAndBucketedTick`）。

### 12. 载具移动校验与协议包限流

- `MoveVehicle` 增加世界边界、穿墙碰撞、非飞行载具持续上升以及短间隔超速
  校验；多人共乘时驾驶者更新不再并发写入其他乘客的 `lastMoveTime`，修复
  数据竞争（`TestSecurityVehicleMoveBorderCollisionRiseAndRace`）。
- `ClientInformation` 视距切换与 `PingRequest` 使用独立令牌桶限流，避免
  恶意切换视距触发区块同步风暴或 Ping 回包/广播放大；Play 阶段高频繁重包
  同样受限（`TestSecurityClientInfoAndPlayPacketRateLimits`）。

### 13. 运维接口、公钥校验与管理面加固

- WebAdmin：玩家名等动态内容仅通过 `textContent` 渲染，修复 innerHTML XSS；
  `/api/config` 校验 difficulty 等字段，管理认证失败按 IP 限流并返回 429。
- 管理面（WebAdmin / MSMP 等）：认证失败与高频请求限流；MSMP JSON-RPC 批处理
  限制最大批次，服务端通知队列满时非阻塞丢弃，避免慢客户端拖住调用方。
- Agent HTTP API / RCON：补齐认证、来源/请求大小与速率限制及失败保护。
- 聊天会话公钥：当 `online_mode=true` 且启用 `enforce_secure_profile` 时，
  Mojang 玩家证书公钥缺失或拉取失败必须 fail-closed，拒绝未验证公钥会话。
- 配置/敏感文件默认权限收紧；UDP Query challenge 改为无状态时间窗令牌，
  伪造源 IP 洪泛不会清空合法客户端 challenge，避免放大/内存耗尽。
- 回归：`TestSecurityMSMPBatchLimitAndAsyncNotify`、`TestSecurityMgmtAuthRateLimit`、
  `TestSecurityWebAdminConfigDifficultyAndStop`、`TestSecurityWebAdminNoPlayerInnerHTML`、
  `TestSecurityChatKeySignatureFailClosedWhenEnforced`、
  `TestSecurityQueryChallengeStatelessNoClearDoS`。

### 14. dataStorage 并发与持久化上限

- `/data storage` 修改与 `saveDataStorage` 在锁内序列化，修复并发读写 map
  导致的 `concurrent map iteration and map write` panic/数据竞争。
- 存盘改用同目录临时文件 + fsync + 原子 rename，避免半写文件损坏；限制
  `maxDataStorageBytes`，超限写入被拒绝并回滚，不破坏既有数据。
- 回归：`TestSecurityDataStorageConcurrentSaveAndSizeLimit`。

### 15. 组件、协议与数据解析边界（第四轮）

- 文本组件/对话框组件递归深度受限：协议 `bundle_contents` 等嵌套组件、
  服务端 `tellraw` 解析限制嵌套深度（16 层），对话框内联 NBT 字符串及
  键名截断至 32767 字节，防止栈溢出/超大包。
- 协议解析拒绝非有限浮点：`MoveVehicle` 位置/旋转、`UseItem` 朝向、
  `UseItemOn` 非法手部值；`DecodeBool` 拒绝负偏移；`DecodeCustomClickAction`
  校验 UTF-8 ID 与 NBT 完整性。
- 数据/存档解析补界：`mcnbt`/SNBT 限制递归深度并正确转义 SNBT 键名；
  结构池元素嵌套上限 16 层；区域日志拒绝可溢出的 `writeOffset`；
  物品 `Damage`/`Repair` 避免 `int32` 溢出。
- 回归：`TestSecurityRound4ComponentNestingLimit`、
  `TestSecurityRound4MoveVehicleAndUseItemRejectNonFinite`、
  `TestSecurityRound4DecodeBoolAndCustomClickAction`、
  `TestSecurityRound4SNBTKeyEscapingAndDepthLimit`、
  `TestSecurityRound4PoolElementNestingLimit`、
  `TestSecurityRound4RegionJournalOffsetOverflow`、
  `TestSecurityRound4DamageAndRepairNoInt32Overflow`。

### 16. 快照、地图、命令与运维资源上限（第四轮）

- 世界快照：`SaveSnapshot` ID 仅允许安全文件名（拒绝路径分隔/`..`），
  内存快照深拷贝方块实体列表/蜂群数据并校验目标维度，防止跨维度还原与
  数据别名污染（`TestSecurityRound4SnapshotIDValidation`、
  `TestSecurityRound4MemorySnapshotDeepCopyAndDimensionCheck`）。
- 地图与动态内容：全局地图状态上限 4096，增量保存限制；聊天 RSA 公钥长度
  限定 2048–4096 位、公钥字节上限 1024；Prometheus 指标跳过 NaN/Inf 并记录
  GC STW 累计时间。
- 命令/世界资源限制：`/spreadplayers` 范围 10000、目标组 256、探测区块 128；
  `/forceload` 单维度 256 / 全局 512；自定义 BossBar 256 个且 ID ≤128 字节；
  `/stopwatch` 256 个且 ID ≤128 字节；`/tnt` 同时存在 ≤512 个、每 tick 爆炸
  ≤16 次；命令方块每 tick 预算限制；流体计划刻总数上限 262144。
- 运维与管理面：休眠唤醒/空闲卸载并发保护；登录/配置流程中的 UUID 封禁与
  白名单校验；RCON 每 IP 连接上限；配置文件读取限长；速率限制表满时优先
  淘汰健康桶而非已耗尽攻击者桶（`TestSecurityRound4RateLimiterEvictsHealthyBeforeExhausted`）；
  Velocity `ban-ip` 参数校验；配方书锁与数据包配方软链接/大小校验；
  RegionScheduler 生命周期/队列边界加固。

### 17. 容器、实体与交互边界（第四轮）

- 修复织布机/制图台/切石机/锻造台 Shift-click 复制漏洞：按目标槽位堆叠上限
  校验交换/合并数量（`TestSecurityRound4TellrawDepthLimit` 同批回归）。
- 资源包 URL 仅允许 `http/https`、SHA-1 必须为 40 位十六进制；服务器链接
  拒绝 `file://` 等非安全协议（`TestSecurityRound4ResourcePackAndServerLinksURLValidation`）。
- 容器点击/商人交易、落方块与流体更新增加边界与预算检查；对话框内联 NBT
  截断（`TestSecurityRound4DialogInlineNBTStringTruncation`）；会话生命周期
  与玩家交互路径补充参数校验。

### 18. 存档编码、数据存储与运维边界（第五轮）

- 区块编码：修复保存缓冲区尺寸计算，玩家头颅 profile 属性与超长物品自定义名
  不再造成编码越界/panic（`TestSecurityRound5ChunkPayloadPlayerHeadAndLongCustomNameNoPanic`）；
  原版 NBT `TAG_List` 解码校验声明元素数与剩余字节，防止 16M 元素空列表
  触发的内存放大（`TestSecurityRound5NBTListRemainingBytesCheck`）；
  `GenerateRegion` 校验宽高上限，拒绝超大区域请求
  （`TestSecurityRound5GenerateRegionBounds`）。
- 命令与数据：`execute on` 分支同样计入 fork 上限；`data_storage` SNBT 解析
  限制嵌套深度 64（`TestSecurityRound5DataStorageSNBTDepthLimit`）；
  容器点击使用 CAS 校验，附魔台/末影箱/讲台/熔炉及窗口槽位访问补边界检查，
  防止复制与越权写入。
- 文件与网络：数据包加载与 `codeofconduct` 目录拒绝符号链接，避免读取
  世界目录外文件（`TestSecurityRound5DatapackAndCodeOfConductRejectSymlinks`）；
  F40 阶段协议包限流；HTTP 服务补读写超时与 favicon 缓存上限；
  世界/关卡/地图/RAID 等保存路径统一原子写；配置文件读取增加大小限制。

### 19. 命令、世界与转换工具边界（第八轮）

- 命令与数据：`Passengers` 校验限制嵌套深度 8、单层 16、总计 64，避免递归实体
  构造/解析栈溢出；`/data` 容器槽位上限 256，防止恶意 `Slot` 触发无界分配；
  `/summon` 校验速度/跳跃参数有限正数；`tellraw` JSON NBT 限制深度 32、节点
  4096、大小 256 KiB；严格 JSON 解析限制嵌套深度 64；计分板队伍限制 1024 个、
  名称 64 字节、显示名 128 字节，防止管理面内存耗尽。
- 战斗/实体：经验球合并限制 `Count`（上限 32767 且防 `int32` 溢出）；长矛冲锋
  单次伤害上限 100；发射器合并物品按目标堆叠上限裁剪；刷怪笼限制附近同类实体数
  （6）与全局 `MaxMobs`，防止刷怪笼放大。
- 世界/协议：投射物目标方块射线检测拒绝非有限坐标、限制最大距离 64 格与
  DDA 步数 256；光照更新队列上限 16384、待处理更新器 64、同步光照步数预算
  16384，避免单次更新阻塞与内存膨胀；原版 NBT 列表/区块调色板与方块实体
  `Slot` 在 `mapconvert` 中限制上界与解压总量（区域 256 MiB），避免转换工具
  OOM/越界；下界/末地传送门目标高度裁剪到维度边界。
- 运维协议：MSMP 校验 `maxPlayers`（1–10000）、`motd`（≤1024 字节）、
  `permissionLevel`（1–4）等参数，拒绝非法批量/越权配置写入。

### 20. 第九至十一轮协议/组件/命令/世界边界加固与性能优化

- 物品组件与协议解码：限制旗帜层数、书页数/每页长度、原始组件数量（64）与
  单组件大小；嵌套物品/收纳袋/容器递归深度与 NBT 节点预算受限；拒绝写入
  `removed_components`；网络组件解码共享 NBT 节点预算防止深层/超长 NBT 放大；
  `mcnbt` 限制深度 512、元素数 2^24、节点预算 65536，并校验编码 List 元素类型一致。
- 协议/命令：`MoveVehicle`/`UseItem`/`UseItemOn`/`Interact` 拒绝非有限浮点与
  非法手部；`custom_click_action` 校验收到的标识符/UTF-8/截断 NBT；记分板限制
  256 个记分项、名称 64 字节、每个记分项 4096 条记录；战利品条件递归深度 32、
  NBT 子集深度 32、rolls/bonus/decay 试验 1024、堆叠上限 65536。
- 玩家/实体与资源预算：玩家交互动作使用令牌桶限流；移动超额预算累计超限后
  拉回/拒绝；非 OP 创造模式丢弃管理员专属物品被拒绝；脚手架连锁更新上限
  4096、霜冰登记表 2048 项、Sculk 待推进游标 1024 项/空闲 1200 tick 过期。
- 世界/碰撞/光照：碰撞与流体查询拒绝 NaN/Inf 与超大坐标（|coord| > 3e7+1024），
  单个盒跨度/位移/扫描范围限制 128 方块，避免整数溢出与超大范围遍历；光照
  更新器使用对象池并对延迟队列回收/释放，防止 BFS 队列与对象泄漏。
- 性能与兼容优化：实体移动/刷怪/龙晶体范围平方筛选、箭矢 AABB 预筛、流体
  水logged 状态表复用、载具速度/摩擦/气泡上限统一、区域调度器批量缓冲与
  并行寻路热路径优化；世界生成结构/地物/模板处理路径降低分配与重复拷贝。
- 本轮补丁未新增独立安全回归测试文件，既有安全/世界/协议测试与构建检查保持通过。

### 21. 第十二轮安全修复与世界生成 P0 残留修复

- 安全修复：
  - 会话输出队列并发 `enqueue`/`closeAfter` 加锁与生命周期保护，避免关闭后写入与数据竞争（`TestSecurityRound12SessionOutputConcurrent`）。
  - 物品栏 `ConsumeMatching`/`DamageMatching` 改为锁内原子校验物品 ID 与谓词后再扣除/损耗，避免并发换槽导致误吃/误损（`TestSecurityRound12InventoryAtomicOps`）。
  - 属性与附魔计算拒绝 NaN/Inf 及等级/数值乘法溢出；玩家记录保存前再次清洗非有限数值。
  - 展示实体数量/字段边界限制；村民八卦记录数量上限与 nil 安全；拴绳绑定限定服务器/维度范围；流体盒查询坐标拒绝有限性/越界（`TestSecurityRound12DisplayEntityLimits`、`TestSecurityRound12VillagerGossipCapAndNilSafe`、`TestSecurityRound12LeashServerScoped`、`TestSecurityRound12FluidBoxBounds`）。
- 世界生成 P0 残留：表面方块旋转/镜面属性（楼梯/门/栅栏/拼图朝向）、林地府邸镜面旋转、堡垒 processor 局部旋转、战利品单 roll 选择、矿洞 `faceSturdy` 支撑判定、树叶距离 BFS 隔离、表面构建空群系守卫、Java 半入整数舍入，以及原版方块实体类型规范化映射（`TestResidualP0*`、`TestBlockEntityFromVanillaCanonicalTypes`）。

## 仍存在的风险

- 默认 `online_mode=false` 的离线模式仍按用户名派生 UUID；启动时若离线
  模式配置了 `ops`/`permissions` 会输出显著警告。公网使用时应启用正版验证
  或置于可信代理之后，并限制 `ops`/`permissions`。
- 连接/预认证限制是进程内计数，多实例部署或经过代理时需要在入口层补充
  每 IP/每用户限流。
- `pprof` 默认关闭；开启后没有认证。`cmd/gmcs` 启动时直接拒绝非回环
  `pprof_address`（错误退出），即使绑定回环也只能本地访问，不能作为受认证
  的公网调试接口暴露。
- 没有对真实公网实例做渗透测试；本文件只记录代码层修复与测试结果。

## 验证

```bash
gofmt -l .
go vet ./...
go test ./... -count=1
go test -race ./... -count=1 -timeout=20m
```

最近一次全量验证（2026-12-20，Linux amd64 / Go 1.27.5）：上述单测与 `-race`
均通过（`internal/server` race 993.7s、`internal/world/vanilla` race 311.2s，
0 data race）；真实公网渗透、客户端联机与 2 小时 soak 仍未验证。

安全相关测试位于：

- `internal/protocol/entity_test.go`（非有限朝向）
- `internal/protocol/frame_test.go`（压缩帧并发完整性）
- `internal/server/security_test.go`（配置绝对超时、记录清理、慢客户端入队、
  挥臂额度、同 UUID 重连、命令方块权限、MSMP/管理认证限流、WebAdmin XSS、
  公钥 fail-closed、UDP Query challenge、execute 递归/分叉、函数标签/宏/计划
  任务、红石计划刻、载具移动与限流、dataStorage 并发/上限）
- `internal/world/storage_test.go`（区块扇区偏移、畸形方块实体与解压上限）
- `internal/server/world_agent_api_test.go`（Agent HTTP API 认证与并发）
- `internal/protocol/entity_test.go`、`internal/protocol/frame_test.go`（朝向与压缩帧）
- `internal/server/security_round4_test.go`、`internal/protocol/security_round4_test.go`、
  `internal/item/security_round4_test.go`、`internal/world/region_security_round4_test.go`、
  `internal/world/vanilla/data_security_round4_test.go`（第四轮安全回归）
- `internal/server/security_round5_test.go`、`internal/world/region_security_round5_test.go`、
  `internal/world/vanilla/data_security_round5_test.go`（第五轮安全回归）
- `internal/server/security_round12_test.go`（第十二轮并发/边界安全回归）
- `internal/world/vanilla/residual_p0_fixes_test.go`、`internal/world/vanilla_block_entity_test.go`（世界生成 P0 残留修复回归）

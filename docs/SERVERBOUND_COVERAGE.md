# Serverbound 包覆盖清单（gmcs 已接收部分）

> 适配版本：Minecraft Java 1.21.11（协议 774）
>
> 生成/核对：2026-12-20（HEAD `24be89bd`）
>
> 对应任务：`docs/TODO.md` §2.2.5 / §2.1 P2-4 的
> “列出所有‘已接收但未完整解析’的 serverbound 包”。
>
> 清单的唯一来源是代码：`internal/protocol/serverbound_audit_test.go` 的
> `serverboundPackets` 表。本文与该表必须一致，改动任一方都要同步另一方。

## 1. 范围与不声称的内容

- 本表只覆盖 **gmcs 已经声明包 ID 常量并实际接收处理** 的 serverbound 包，
  共 **64** 行：登录阶段 3、配置阶段 7、Play 阶段 54；按完整性分为
  full 44、partial 5、ignored 15。
- **不声称覆盖 1.21.11 官方全部 serverbound 包。** 仓库内没有官方的 serverbound
  包清单（`docs/PACKET_ORACLE.md` 是 clientbound 方向，数据源
  `generated/reports/packets.json` 也不在仓库里）。因此凡是 gmcs 没有声明
  serverbound 包 ID 常量的包（例如各类 cookie/插件消息/资源包响应等阶段包），
  本表既不列出、也不判断其是否被安全忽略。要纳入覆盖，必须先声明常量再补一行。
- 握手阶段（Handshake，包 ID 0）由 `protocol.ParseHandshake` 处理，但代码里没有
  以 `*Serverbound*` 命名的常量，因此不在本表内。
- 完整性判定只针对“字段是否被解析、解析结果是否被使用”，**不等于**与原版
  行为逐字节一致；与原版对拍仍需真实客户端/官方服务端验证。

## 2. 完整性定义

| 取值 | 含义 |
| --- | --- |
| `full` | 该包的官方字段全部解析（或有明确理由的丢弃），解析结果接入服务端逻辑。 |
| `partial` | 有字段未解析，或解析了但没有接入对应逻辑；原因写在该行“说明”里。 |
| `ignored` | 明确不处理该包（分发器 default 分支或 case 内显式丢弃），并说明为何可安全忽略。 |

## 3. 审计机制（可自动验证）

`internal/protocol/serverbound_audit_test.go` 用 `go/ast` 做静态审计，
`internal/server/session_serverbound_test.go` 做落地行为验证：

| 测试 | 断言 |
| --- | --- |
| `TestServerboundAuditTableMatchesConstants` | 扫描 `internal/protocol` 非测试文件中名字含 `Serverbound` 的常量，每个都必须在表里；表里每一行都通过 `serverboundConstantIDs` 引用真实常量，`id` 与常量值一致。 |
| `TestServerboundAuditDispatchCoverage` | 扫描 `internal/server/session_play.go`（Play）与 `session_lifecycle.go`（配置）的 `switch case` 标签：未标记 `ignored` 的行必须出现在对应 switch 中；其解析函数必须是 `internal/server` 非测试代码真实调用过的（`protocol.ParseXxx(...)`）。 |
| `TestServerboundAuditIgnoredRowsDocumented` | `ignored` 行不得声明处理函数，且必须写明为何可安全忽略。 |
| `TestServerboundAuditPartialRowsExplained` | `partial` 行必须写明缺失/未使用的字段与原因。 |
| `TestServerboundAuditVerifiedByTestsExist` | 每个 `verifiedBy` 里的测试函数都真实存在于 `internal/protocol` 或 `internal/server` 的 `*_test.go`。 |
| `TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | 真实连接上发送“明确忽略”的包、未知 ID 与格式非法的包后，会话仍存活并能处理后续位置包（不 panic、不断线）。 |

运行方式：

```bash
go test ./internal/protocol -run '^(TestServerboundAudit)' -count=1 -v
go test ./internal/protocol -run '^(TestServerboundLayout)' -count=1 -v
go test ./internal/server -run '^(TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive)$' -count=1 -v
```

## 4. 覆盖表

### 4.1 登录阶段（3）

| 常量 | ID | 解析函数 | 分发处理 | 完整性 | 依据测试 | 说明 |
| --- | ---: | --- | --- | --- | --- | --- |
| `LoginPacketIDStart` | 0x00 | `ParseLoginStart` | session.runLogin（validUsername / OfflineUUID） | full | `TestParseLoginStart` | 用户名 + 16 字节 UUID；离线模式忽略客户端 UUID，按用户名推导（与原版离线服务器一致）。 |
| `LoginServerboundPacketIDEncryptionResponse` | 0x01 | `ParseEncryptionResponse` | session.runOnlineAuthentication（RSA PKCS#1 v1.5 解密 + 令牌比对） | full | `TestParseEncryptionResponse` | 两个长度前缀字节数组（共享密钥、验证令牌）；长度由帧大小与解密后 16 字节校验约束。 |
| `LoginServerboundPacketIDAcknowledged` | 0x03 | `ParseLoginAcknowledged` | session.runLogin（切换到配置阶段） | full | `TestParseLoginAcknowledged` | 空负载确认包；尾部有多余字节即视为格式错误（原版解码同样拒绝）。 |

### 4.2 配置阶段（7）

| 常量 | ID | 解析函数 | 分发处理 | 完整性 | 依据测试 | 说明 |
| --- | ---: | --- | --- | --- | --- | --- |
| `ConfigPacketIDClientInformation` | 0x00 | `ParseClientInformation` | session.setClientInfo | full | `TestParseClientInformation`、`TestF35ProtoClientViewDistanceClamp` | 字段全部解析（配置/Play 共用，见 0x0D 行）；配置阶段调用 setClientInfo，视距在进入世界时参与区块窗口计算。locale/chat_mode/particle_status 仅保存。 |
| `ConfigServerboundPacketIDCookieResponse` | 0x01 | `ParseCookieResponse` | session.handleCookieResponse | full | `TestParseCookieResponse`、`TestServerboundLayoutCookieResponse`、`TestCookieResponseStoresPayload` | Identifier key + Prefixed Optional 负载（bool + VarInt 长度 + 字节，长度上限 5120）；只有服务端登记过的 key 会保存，未知 key/超长/截断负载丢弃。 |
| `ConfigServerboundPacketIDPluginMessage` | 0x02 | `ParseCustomPayload` | session.handleCustomPayload | full | `TestF33ProtoParseCustomPayload`、`TestF33ProtoBrandFromConfigPayload` | Identifier 通道 + 剩余字节负载；通道按原版 Identifier 语法校验，负载上限 32767。原版服务端监听器对 Custom Payload 为空处理，gmcs 只保存 minecraft:brand，其余通道丢弃。 |
| `ConfigPacketIDFinishConfiguration` | 0x03 | `ParseFinishConfigurationAck` | session.awaitConfigurationFinished | full | `TestParseFinishConfigurationAck` | 空负载确认包，尾部多余字节被拒绝；成功后连接进入 Play 阶段。 |
| `ConfigPacketIDKeepAlive` | 0x04 | `ParseConfigurationKeepAlive` | — | ignored | `TestServerboundLayoutConfigurationPackets`、`TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | 配置阶段不发送 Keep Alive（阶段在单次往返内结束），服务端也不等待该包；分发器 default 分支丢弃，不 panic、不断线，丢弃不会造成状态差异。 |
| `ConfigPacketIDPong` | 0x05 | `ParseConfigurationPong` | — | ignored | `TestServerboundLayoutConfigurationPackets`、`TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | 配置阶段不发送 Ping，因此没有对应 Pong 请求；分发器 default 分支丢弃，不 panic、不断线，丢弃不会造成状态差异。 |
| `ConfigServerboundPacketIDKnownPacks` | 0x07 | `ParseKnownPacksResponse` | session.runConfiguration（containsCorePack → sendRegistries） | full | `TestParseKnownPacksResponse`、`TestServerboundLayoutAllocationLimits` | 已知数据包三元组列表；数量上限 64（超限直接报错，不做按声明长度的分配），尾部字节被拒绝。 |

### 4.3 Play 阶段（54）

| 常量 | ID | 解析函数 | 分发处理 | 完整性 | 依据测试 | 说明 |
| --- | ---: | --- | --- | --- | --- | --- |
| `PlayServerboundPacketIDConfirmTeleportation` | 0x00 | `ParseConfirmTeleportation` | session.confirmTeleport | full | `TestParseConfirmTeleportation`、`TestServerboundLayoutConfirmTeleportation` | teleport id 是唯一字段，尾部多余字节被拒绝；与 session.teleportID 比对，过期确认仅记录。 |
| `PlayServerboundPacketIDQueryBlockNBT` | 0x01 | `ParseQueryBlockNBT` | — | ignored | `TestF39C2SParseQueryBlockNBT` | 1.21.11 的 Query Block NBT（F3+I 调试查询）：transaction id + BlockPos。gmcs 没有该包的分发分支，default 丢弃（不 panic、不断线）；只影响调试查询的响应，不改变世界或玩家状态。 |
| `PlayServerboundPacketIDBundleItemSelected` | 0x02 | `ParseSelectBundleItem` | server.handleSelectBundleItem（窗口槽位映射到物品栏槽位后） | full | `TestF33ProtoParseSelectBundleItem`、`TestF33ProtoBundleItemSelectedPacket` | 窗口槽位 + bundle_contents 下标两个 VarInt；按原版 BundleContents.Mutable.toggleSelectedItem语义结算（同下标/越界清除选择）。专用窗口（铁砧/工作台等）的槽位映射暂不支持，见 handleSelectBundleItemPacket。 |
| `PlayServerboundPacketIDSetDifficulty` | 0x03 | `ParseSetDifficulty` | — | ignored | `TestF39C2SParseSetDifficulty` | 1.21.11 的 Set Difficulty：单个 VarInt（0–3）。gmcs 的难度由服务端配置/命令维护，不采纳客户端改难度请求，play switch 没有该分支，default 丢弃不会改变权威难度。 |
| `PlayServerboundPacketIDChangeGameMode` | 0x04 | `ParseChangeGameMode` | server.handleChangeGameModePacket | full | `TestParseChangeGameMode` | F3+F4 游戏模式切换器；GameType 枚举 0–3 已校验，越界拒绝。 |
| `PlayServerboundPacketIDChatAck` | 0x05 | `ParseChatAck` | session.applyChatAckOffset | full | `TestF33ProtoParseChatAck`、`TestF33ProtoChatAckOffset` | 单个 VarInt 确认偏移，交给 LastSeenMessagesValidator.applyOffset；非法偏移按原版断开（chat_validation_failed）。 |
| `PlayServerboundPacketIDChatCommand` | 0x06 | `ParseChatCommand` | server.handleCommand | full | `TestParseChatCommand`、`TestServerboundLayoutAllocationLimits` | 无签名变体只有命令文本字段（长度非 0 且不超过 maxChatCommandLength）。 |
| `PlayServerboundPacketIDChatCommandSigned` | 0x07 | `ParseSignedChatCommand` | session.applySignedChatCommandLastSeen + server.handleCommand | partial | `TestF35ProtoParseSignedChatCommand`、`TestF35ProtoSignedChatCommandSeenMessages` | 命令文本、时间戳、盐、参数签名与 LastSeenMessages.Update（偏移/确认位图/校验和）全部解析，确认窗口在命令执行前落地（失败按原版 chat_validation_failed 断开）；命令参数签名仍未校验（docs/TODO.md §2.2.5 记录的已知限制）。 |
| `PlayServerboundPacketIDChatMessage` | 0x08 | `ParseSignedChatMessage` | session.applyChatLastSeenUpdate + session.resolveChatMessage → server.broadcastChatMessage | full | `TestParseSignedChatMessage`、`TestServerboundLayoutAllocationLimits` | 文本（≤256 字符）、时间戳、盐、可选 256 字节签名与消息确认窗口全部解析并参与校验。 |
| `PlayServerboundPacketIDChatSessionUpdate` | 0x09 | `ParseChatSessionUpdate` | session.acceptChatSession → server.broadcastPacketExcluding | full | `TestParseChatSessionUpdate` | 会话 UUID、过期时间、公钥与 Mojang 签名全部解析；公钥/签名长度上限 4096 字节防内存滥用。 |
| `PlayServerboundPacketIDChunkBatchReceived` | 0x0A | `ParseChunkBatchReceived` | session.desiredChunksPerTick（区块流控预算） | full | `TestChunkBatchPackets` | 唯一字段为客户端期望的每 tick 区块数（f32）；负数与 NaN 拒绝，接入 50ms 窗口发送预算。 |
| `PlayServerboundPacketIDClientCommand` | 0x0B | `ParsePlayClientCommand` | server.respawnPlayer（action 0 = 重生）/ session.sendStats（action 1 = 请求统计） | full | `TestParsePlayClientCommand`、`TestF35StatsRequestStatisticsResponds` | 包只有一个 action VarInt；1.21.11 的 Action 只有 0（Perform respawn）与 1（Request stats），两者都已接入：0 走重生，1 按原版 ServerGamePacketListenerImpl 的 REQUEST_STATS 分支回送 Award Statistics（0x03）。 |
| `PlayServerboundPacketIDClientTickEnd` | 0x0C | — | — | ignored | `TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | 客户端每 tick 结束通知。play switch 无对应分支，default 丢弃；读循环在每个包到达后推进进食/窗口有效性检查，不依赖该包内容，因此丢弃不产生状态差异，也不会 panic 或断线。 |
| `PlayServerboundPacketIDClientInformation` | 0x0D | `ParseClientInformation` | session.setClientInfo（+ 皮肤层/主手元数据广播 + 视距重排） | full | `TestParseClientInformation`、`TestF35ProtoClientViewDistanceClamp`、`TestF35ProtoClientViewDistanceChunkWindow` | 字段全部解析且尾部校验；skin_parts 与 main_hand 变化会广播对应实体元数据（索引 16/15）。view_distance 按原版 ChunkMap.b 取 clamp(client, 2, server) 作为区块发送视距，变化时立即重排区块队列；locale/chat_mode/particle_status 仅保存，不参与服务端判定。 |
| `PlayServerboundPacketIDTabComplete` | 0x0E | `ParseTabCompleteRequest` | server.handleTabComplete | full | `TestParseTabCompleteRequest` | transaction id 与待补全文本两个字段；受 tab 令牌桶限流。 |
| `PlayServerboundPacketIDConfigurationAcknowledged` | 0x0F | `ParseConfigurationAcknowledged` | — | ignored | `TestF39C2SParseConfigurationAcknowledged` | 1.21.11 的 Configuration Acknowledged：空负载，客户端确认服务端发起的重配置。gmcs 不发送 Start Configuration，因而不存在等待该确认的状态，default 丢弃不 panic、不断线。 |
| `PlayServerboundPacketIDContainerButtonClick` | 0x10 | `ParseContainerButtonClick` | server.handleStonecutterButton / handleEnchantingButton / handleLoomButton / handleLecternButton | full | `TestServerboundLayoutContainerButtonClick` | 窗口 ID + 按钮编号；只处理窗口匹配的点击，新增包 ID 与尾部字节校验。 |
| `PlayServerboundPacketIDContainerClick` | 0x11 | `ParseContainerClick` | server.handleContainerClick | partial | `TestServerboundLayoutContainerClick` | changed_slots 与光标物品提示不解析：服务端以自身权威状态重算并回发槽位，客户端提示只用于它的本地反同步；state_id 解析后未使用（原版仅用于抑制冗余槽位更新）。不解析它们的另一个原因是这些槽位可能带任意数据组件，强制解析会拒绝合法包。 |
| `PlayServerboundPacketIDContainerClose` | 0x12 | `ParseContainerClose` | server.closeContainer/closeCrafting/closeStonecutter/closeSmithing/closeAnvil/closeLoom/closeCartography/closeLectern/closeGrindstone/closeEnchanting/closeEnderChest | full | `TestServerboundLayoutContainerClose` | 窗口 ID 是唯一字段；只有与当前窗口匹配时才关闭，尾部字节被拒绝。 |
| `PlayServerboundPacketIDSetSlotState` | 0x13 | `ParseSetSlotState` | — | ignored | `TestF39C2SParseSetSlotState` | 1.21.11 的 Set Slot State：slot id + window id 两个 VarInt 与一个状态布尔。gmcs 尚未实现需要该槽位状态的 UI 逻辑，play switch 没有分支，default 丢弃不改变权威物品栏。 |
| `PlayServerboundPacketIDCookieResponse` | 0x14 | `ParseCookieResponse` | session.handleCookieResponse | full | `TestParseCookieResponse`、`TestServerboundLayoutCookieResponse`、`TestCookieResponseStoresPayload` | Identifier key + Prefixed Optional 负载（bool + VarInt 长度 + 字节，长度上限 5120）；只有服务端登记过的 key 会保存，未知 key/超长/截断负载丢弃。 |
| `PlayServerboundPacketIDCustomPayload` | 0x15 | `ParseCustomPayload` | session.handleCustomPayload | full | `TestF33ProtoParseCustomPayload`、`TestF33ProtoBrandFromPlayPayload` | Identifier 通道 + 剩余字节负载；原版 handleCustomPayload 为空处理，gmcs 只保存 minecraft:brand 并丢弃其余通道。Play 阶段与配置阶段共用解析，负载上限 32767。 |
| `PlayServerboundPacketIDQueryEntityNBT` | 0x18 | `ParseQueryEntityNBT` | — | ignored | `TestF39C2SParseQueryEntityNBT` | 1.21.11 的 Query Entity NBT（F3+I 调试查询）：transaction id + entity id。gmcs 没有该查询的回包路径，default 丢弃只让调试查询无响应，不改变实体或玩家状态。 |
| `PlayServerboundPacketIDInteract` | 0x19 | `ParseInteractDetails` | server.handleAttack / server.handleInteract | full | `TestParseInteractDetails` | 实体 ID、动作、交互位置（仅 interact_at）、手（0/1 校验）与潜行标志；攻击动作无手字段。 |
| `PlayServerboundPacketIDKeepAlive` | 0x1B | `ParsePlayKeepAlive` | session.playReadLoop（pendingKeepAlive 匹配，否则 disconnect.timeout） | full | `TestParsePlayKeepAlive` | id 全解析；与待回应 id 不一致或未请求时按原版断开。 |
| `PlayServerboundPacketIDLockDifficulty` | 0x1C | `ParseLockDifficulty` | — | ignored | `TestF39C2SParseLockDifficulty` | 1.21.11 的 Lock Difficulty：单个布尔，原版用于锁定/解锁难度。gmcs 未提供难度锁 UI，服务端难度保持配置值，play switch 没有分支，default 丢弃不改变已实现状态。 |
| `PlayServerboundPacketIDPlayerPosition` | 0x1D | `ParsePlayerPosition` | session.handleMove + session.setPlayerOnGround | full | `TestParsePlayerMovement` | 三个 double + flags 字节（bit0 = 着地）；NaN/Inf 坐标拒绝。 |
| `PlayServerboundPacketIDPlayerPositionRotation` | 0x1E | `ParsePlayerPositionRotation` | session.handleMove | full | `TestParsePlayerMovement` | 三个 double + yaw/pitch + flags 字节（bit0 = 着地）；NaN/Inf 拒绝。 |
| `PlayServerboundPacketIDPlayerRotation` | 0x1F | `ParsePlayerRotation` | session.setPlayerRotation + setPlayerOnGround + server.broadcastPlayerMove | full | `TestParsePlayerMovement` | yaw/pitch 与末尾 flags 字节（bit0 = 着地）全部解析；rotation-only 包同样更新着地状态。 |
| `PlayServerboundPacketIDPlayerMovementFlags` | 0x20 | `ParsePlayerMovementFlags` | session.setPlayerMovementFlags | full | `TestF35ProtoParsePlayerMovementFlags`、`TestF35ProtoPlayerMovementFlagsState` | 单字节 MovementFlags：bit0 着地、bit1 水平碰撞（原版 ServerboundMovePlayerPacket$StatusOnly，与 0x1D–0x1F 的 flags 布局一致）；两个位都写入会话状态，尾部多余字节被拒绝。 |
| `PlayServerboundPacketIDMoveVehicle` | 0x21 | `ParseMoveVehicle` | server.handleMoveVehicle | full | `TestMoveVehicleRoundTrip`、`TestServerboundLayoutVehiclePackets` | 位置（3×double）、朝向（2×float）与着地标志；尾部字节被拒绝。 |
| `PlayServerboundPacketIDPaddleBoat` | 0x22 | `ParsePaddleBoat` | server.handlePaddleBoat | full | `TestPaddleBoatRoundTrip`、`TestServerboundLayoutVehiclePackets` | 左右桨布尔（无 entity ID，船由骑乘状态定位）；尾部字节被拒绝。 |
| `PlayServerboundPacketIDPickItemFromBlock` | 0x23 | `ParsePickItemFromBlock` | — | ignored | `TestF39C2SParsePickItemFromBlock` | 1.21.11 的 Pick Item From Block：BlockPos + includeData 布尔（创造模式中键选取）。gmcs 未实现该快捷操作的回包，default 丢弃只影响客户端本地选取，不改变权威物品栏。 |
| `PlayServerboundPacketIDPickItemFromEntity` | 0x24 | `ParsePickItemFromEntity` | — | ignored | `TestF39C2SParsePickItemFromEntity` | 1.21.11 的 Pick Item From Entity：entity id VarInt + includeData 布尔（创造模式中键选取）。gmcs 未实现该快捷操作的回包，default 丢弃只影响客户端本地选取，不改变权威物品栏。 |
| `PlayServerboundPacketIDPingRequest` | 0x25 | `ParsePingRequest` | session.handlePingRequest | full | `TestF33ProtoParsePingRequest`、`TestF33ProtoPingRequestPong` | 单个 int64 时间戳；原版把同值放进 Clientbound Pong Response（0x3C）回送，用于客户端延迟显示。 |
| `PlayServerboundPacketIDPlaceRecipe` | 0x26 | `ParsePlaceRecipe` | server.handlePlaceRecipe | full | `TestServerboundLayoutPlaceRecipe` | 窗口 ID、配方显示编号与 makeAll（只接受 0/1）；新增包 ID 与尾部校验。 |
| `PlayServerboundPacketIDPlayerAbilities` | 0x27 | `ParsePlayerAbilities` | session.handlePlayerAbilities | full | `TestF33ProtoParsePlayerAbilities`、`TestF33ProtoPlayerAbilitiesFlightToggle` | 单字节飞行标志；原版 flying = packet.isFlying() && mayfly，只有创造/旁观生效，其余模式丢弃，不回声。 |
| `PlayServerboundPacketIDPlayerAction` | 0x28 | `ParsePlayerAction` | server.handlePlayerAction | full | `TestParsePlayerAction` | 状态、方块位置、面与 sequence（sequence 经 markBlockChangedAck 回 Block Changed Ack）。 |
| `PlayServerboundPacketIDPlayerInput` | 0x2A | `ParsePlayerInput` | session.playReadLoop（潜行/疾跑/载具输入/鞘翅起跳） | full | `TestServerboundLayoutPlayerInput` | 输入位标志单字节（前进/后退/左/右/跳跃/潜行/疾跑）；缺少该字节即报错。 |
| `PlayServerboundPacketIDPlayerLoaded` | 0x2B | — | — | ignored | `TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | gmcs 声明了该常量但 play switch 没有对应分支，default 丢弃（不 panic、不断线）；仓库内没有留下该包的官方字段参考，本表不声称其内容，作为已知缺口记录；玩家加入流程不等待客户端加载完成信号，丢弃不会造成已实现功能的状态差异。 |
| `PlayServerboundPacketIDPong` | 0x2C | `ParsePlayPong` | — | ignored | `TestF39C2SParsePlayPong` | 1.21.11 的 Pong（0x2C）：单个 i32，回应服务端 Play Ping（clientbound 0x3B）。gmcs 不在 Play 阶段发送 Ping，没有待匹配的请求，default 丢弃不 panic、不断线。 |
| `PlayServerboundPacketIDRecipeBookChangeSettings` | 0x2D | `ParseRecipeBookChangeSettings` | session.setRecipeBookSettings | full | `TestServerboundLayoutRecipeBookSettings` | 配方书 ID + 开关/过滤两个布尔（纯客户端 UI 偏好）；解析后仅记录，不参与玩法判定。 |
| `PlayServerboundPacketIDRecipeBookSeenRecipe` | 0x2E | — | — | ignored | `TestServerboundLayoutRecipeBookSettings`、`TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | play switch 中有对应的 case，但只做 `_ = packet`（不解析、不建状态）：gmcs 发送 Recipe Book Add 时不置高亮标志（Flags=0），也没有“新配方”通知需要取消，因此查看记录落地不产生任何可观察差异；解析函数 ParseRecipeBookSeenRecipe 仍保留并已有布局测试。丢弃不会 panic 或断线。 |
| `PlayServerboundPacketIDRenameItem` | 0x2F | `ParseRenameItem` | server.handleRenameItem | full | `TestParseRenameItem`、`TestServerboundLayoutRenameItem` | 单个字符串字段，尾部字节被拒绝；名称长度上限属客户端输入框约束，服务端未额外强制。 |
| `PlayServerboundPacketIDAdvancementTab` | 0x31 | `ParseAdvancementTab` | — | ignored | `TestF39C2SParseAdvancementTab` | 1.21.11 的 Advancement Tab（原版 ServerboundSeenAdvancementsPacket）：action + 可选页签 Identifier。gmcs 不按该包维护进度界面状态，play switch 没有分支，default 丢弃不改变已保存的进度数据。 |
| `PlayServerboundPacketIDSelectTrade` | 0x32 | `ParseSelectTrade` | server.handleSelectTrade | full | `TestServerboundLayoutSelectTrade` | 报价下标是唯一字段；尾部字节被拒绝。 |
| `PlayServerboundPacketIDSetBeacon` | 0x33 | `ParseSetBeaconEffect` | server.handleSetBeaconEffect | full | `TestParseSetBeaconEffect`、`TestBeaconButtonClickPacketSelectsEffect` | 主/副效果各为 Prefixed Optional VarInt；两个 Optional 与尾部字节均校验，效果 ID/基座等级由信标逻辑复核。 |
| `PlayServerboundPacketIDSetCarriedItem` | 0x34 | `ParseSetCarriedItem` | server.handleSetCarriedItem | full | `TestParseSetCarriedItem` | 快捷栏槽位 0–8，越界拒绝。 |
| `PlayServerboundPacketIDSetCreativeSlot` | 0x37 | `ParseSetCreativeSlot` | server.handleSetCreativeSlot | partial | `TestParseSetCreativeSlot`、`TestServerboundLayoutAllocationLimits` | 槽位、数量、物品 ID 与可安全解析的数据组件已解析；带无法安全解析的组件或removed-components 的堆栈整体拒绝（不静默降级为默认物品），因此带附魔/耐久等组件的创造模式物品无法通过该包设置，记为已知限制。 |
| `PlayServerboundPacketIDSignUpdate` | 0x3B | `ParseSignUpdate` | server.handleSignUpdate | full | `TestF31SignParseSignUpdateLayout` | BlockPos（打包 int64）、isFrontText 布尔、4 行各 ≤384 个 UTF-16 code unit（readUtf(384)）；四行之后拒绝尾随字节。提交时服务端另行校验编辑者 UUID、蜡封与交互距离（见 handleSignUpdate）。 |
| `PlayServerboundPacketIDSwingArm` | 0x3C | `ParseSwingArm` | server.broadcastSwing | full | `TestParseSwingArm`、`TestServerboundLayoutSwingArmHand`、`TestSwingArmOffHandBroadcastsOffhandAnimation` | hand 字段解析并校验 0/1；广播按 hand 保留手臂：主手 → Animate 动画 0，副手 → Animate 动画 3（server.broadcastSwing 与测试均覆盖两种 hand）。 |
| `PlayServerboundPacketIDSpectate` | 0x3D | `ParseSpectate` | session.handleSpectate → server.findSpectateTarget | partial | `TestF35ProtoParseSpectate`、`TestF35ProtoSpectateTargetValidation` | 16 字节目标 UUID；仅旁观模式生效，目标按 UUID 在在线玩家/生物/载具中解析，找不到静默忽略。原版 ServerLevel.getEntity(UUID) 还能命中掉落物、箭矢、展示实体等，gmcs 只覆盖旁观菜单实际会发送的实体类别。 |
| `PlayServerboundPacketIDUseItemOn` | 0x3F | `ParseUseItemOn` | server.handleUseItemOn | full | `TestParseUseItemOn` | 手、方块位置、面、光标坐标、inside_block、sequence 全部解析；world_border_hit 读入后丢弃（放置判定以服务端权威状态为准）。 |
| `PlayServerboundPacketIDUseItem` | 0x40 | `ParseUseItem` | server.handleUseItem（+ markBlockChangedAck） | partial | `TestParseUseItem` | hand（0/1 校验并选择主/副手槽位）、sequence 与 rotation 全部解析；sequence 接入 Block Changed Ack，yaw/pitch 解析后不参与服务端判定（没有对应校验路径）。 |

## 5. 已知缺口（partial 汇总）

当前共有 **5** 个 partial 行；其余非 ignored 行为 full。


### 5.1 PlayServerboundPacketIDChatCommandSigned（0x07 / play）

- 解析：`ParseSignedChatCommand`
- 处理：session.applySignedChatCommandLastSeen + server.handleCommand
- 说明：命令文本、时间戳、盐、参数签名与 LastSeenMessages.Update（偏移/确认位图/校验和）全部解析，确认窗口在命令执行前落地（失败按原版 chat_validation_failed 断开）；命令参数签名仍未校验（docs/TODO.md §2.2.5 记录的已知限制）。
- 依据测试：`TestF35ProtoParseSignedChatCommand`、`TestF35ProtoSignedChatCommandSeenMessages`

### 5.2 PlayServerboundPacketIDContainerClick（0x11 / play）

- 解析：`ParseContainerClick`
- 处理：server.handleContainerClick
- 说明：changed_slots 与光标物品提示不解析：服务端以自身权威状态重算并回发槽位，客户端提示只用于它的本地反同步；state_id 解析后未使用（原版仅用于抑制冗余槽位更新）。不解析它们的另一个原因是这些槽位可能带任意数据组件，强制解析会拒绝合法包。
- 依据测试：`TestServerboundLayoutContainerClick`

### 5.3 PlayServerboundPacketIDSetCreativeSlot（0x37 / play）

- 解析：`ParseSetCreativeSlot`
- 处理：server.handleSetCreativeSlot
- 说明：槽位、数量、物品 ID 与可安全解析的数据组件已解析；带无法安全解析的组件或removed-components 的堆栈整体拒绝（不静默降级为默认物品），因此带附魔/耐久等组件的创造模式物品无法通过该包设置，记为已知限制。
- 依据测试：`TestParseSetCreativeSlot`、`TestServerboundLayoutAllocationLimits`

### 5.4 PlayServerboundPacketIDSpectate（0x3D / play）

- 解析：`ParseSpectate`
- 处理：session.handleSpectate → server.findSpectateTarget
- 说明：16 字节目标 UUID；仅旁观模式生效，目标按 UUID 在在线玩家/生物/载具中解析，找不到静默忽略。原版 ServerLevel.getEntity(UUID) 还能命中掉落物、箭矢、展示实体等，gmcs 只覆盖旁观菜单实际会发送的实体类别。
- 依据测试：`TestF35ProtoParseSpectate`、`TestF35ProtoSpectateTargetValidation`

### 5.5 PlayServerboundPacketIDUseItem（0x40 / play）

- 解析：`ParseUseItem`
- 处理：server.handleUseItem（+ markBlockChangedAck）
- 说明：hand（0/1 校验并选择主/副手槽位）、sequence 与 rotation 全部解析；sequence 接入 Block Changed Ack，yaw/pitch 解析后不参与服务端判定（没有对应校验路径）。
- 依据测试：`TestParseUseItem`

#### 已修复的历史缺口（保留结论）

- `PlayServerboundPacketIDPlayerMovementFlags`（0x20）已由 `ParsePlayerMovementFlags`
  解析并接入 `session.setPlayerMovementFlags`（着地/水平碰撞），不再是 ignored；
  回归 `TestF35ProtoPlayerMovementFlagsState`。
- `ParsePlayerRotation` 已解析末尾 flags 并更新着地状态。
- `ParseSwingArm` 已校验 hand 0/1 并分别广播主动画/副手动画。
- `ParsePlayClientCommand` 的 action 0（重生）与 1（请求统计）均已接入；
  1.21.11 的 Action 只有这两个值。
- `ServerboundChatCommandSigned`（0x07）已解析时间戳/盐/参数签名/确认窗口，
  但命令参数签名仍未校验，因此保持 partial（见 §5）。

## 6. 明确忽略的包与原因

这些包 gmcs 收到后直接丢弃（Play/配置分发的 `default` 分支或 case 内显式忽略）。
丢弃是安全的：读循环只做 `DecodeVarInt` 取包 ID，无视内容，忽略只会走到
`default`/`case` 的丢弃分支，**不会 panic、不会断线、不会排队等待**，
服务端状态全部由服务端权威维护，没有任何逻辑在等待这些包。

| 常量 | ID | 阶段 | 忽略原因 |
| --- | ---: | --- | --- |

| `ConfigPacketIDKeepAlive` | 0x04 | config | 配置阶段不发送 Keep Alive（阶段在单次往返内结束），服务端也不等待该包；分发器 default 分支丢弃，不 panic、不断线，丢弃不会造成状态差异。 |
| `ConfigPacketIDPong` | 0x05 | config | 配置阶段不发送 Ping，因此没有对应 Pong 请求；分发器 default 分支丢弃，不 panic、不断线，丢弃不会造成状态差异。 |
| `PlayServerboundPacketIDQueryBlockNBT` | 0x01 | play | 1.21.11 的 Query Block NBT（F3+I 调试查询）：transaction id + BlockPos。gmcs 没有该包的分发分支，default 丢弃（不 panic、不断线）；只影响调试查询的响应，不改变世界或玩家状态。 |
| `PlayServerboundPacketIDSetDifficulty` | 0x03 | play | 1.21.11 的 Set Difficulty：单个 VarInt（0–3）。gmcs 的难度由服务端配置/命令维护，不采纳客户端改难度请求，play switch 没有该分支，default 丢弃不会改变权威难度。 |
| `PlayServerboundPacketIDClientTickEnd` | 0x0C | play | 客户端每 tick 结束通知。play switch 无对应分支，default 丢弃；读循环在每个包到达后推进进食/窗口有效性检查，不依赖该包内容，因此丢弃不产生状态差异，也不会 panic 或断线。 |
| `PlayServerboundPacketIDConfigurationAcknowledged` | 0x0F | play | 1.21.11 的 Configuration Acknowledged：空负载，客户端确认服务端发起的重配置。gmcs 不发送 Start Configuration，因而不存在等待该确认的状态，default 丢弃不 panic、不断线。 |
| `PlayServerboundPacketIDSetSlotState` | 0x13 | play | 1.21.11 的 Set Slot State：slot id + window id 两个 VarInt 与一个状态布尔。gmcs 尚未实现需要该槽位状态的 UI 逻辑，play switch 没有分支，default 丢弃不改变权威物品栏。 |
| `PlayServerboundPacketIDQueryEntityNBT` | 0x18 | play | 1.21.11 的 Query Entity NBT（F3+I 调试查询）：transaction id + entity id。gmcs 没有该查询的回包路径，default 丢弃只让调试查询无响应，不改变实体或玩家状态。 |
| `PlayServerboundPacketIDLockDifficulty` | 0x1C | play | 1.21.11 的 Lock Difficulty：单个布尔，原版用于锁定/解锁难度。gmcs 未提供难度锁 UI，服务端难度保持配置值，play switch 没有分支，default 丢弃不改变已实现状态。 |
| `PlayServerboundPacketIDPickItemFromBlock` | 0x23 | play | 1.21.11 的 Pick Item From Block：BlockPos + includeData 布尔（创造模式中键选取）。gmcs 未实现该快捷操作的回包，default 丢弃只影响客户端本地选取，不改变权威物品栏。 |
| `PlayServerboundPacketIDPickItemFromEntity` | 0x24 | play | 1.21.11 的 Pick Item From Entity：entity id VarInt + includeData 布尔（创造模式中键选取）。gmcs 未实现该快捷操作的回包，default 丢弃只影响客户端本地选取，不改变权威物品栏。 |
| `PlayServerboundPacketIDPlayerLoaded` | 0x2B | play | gmcs 声明了该常量但 play switch 没有对应分支，default 丢弃（不 panic、不断线）；仓库内没有留下该包的官方字段参考，本表不声称其内容，作为已知缺口记录；玩家加入流程不等待客户端加载完成信号，丢弃不会造成已实现功能的状态差异。 |
| `PlayServerboundPacketIDPong` | 0x2C | play | 1.21.11 的 Pong（0x2C）：单个 i32，回应服务端 Play Ping（clientbound 0x3B）。gmcs 不在 Play 阶段发送 Ping，没有待匹配的请求，default 丢弃不 panic、不断线。 |
| `PlayServerboundPacketIDRecipeBookSeenRecipe` | 0x2E | play | play switch 中有对应的 case，但只做 `_ = packet`（不解析、不建状态）：gmcs 发送 Recipe Book Add 时不置高亮标志（Flags=0），也没有“新配方”通知需要取消，因此查看记录落地不产生任何可观察差异；解析函数 ParseRecipeBookSeenRecipe 仍保留并已有布局测试。丢弃不会 panic 或断线。 |
| `PlayServerboundPacketIDAdvancementTab` | 0x31 | play | 1.21.11 的 Advancement Tab（原版 ServerboundSeenAdvancementsPacket）：action + 可选页签 Identifier。gmcs 不按该包维护进度界面状态，play switch 没有分支，default 丢弃不改变已保存的进度数据。 |

**未知 ID**：任何不在上表、也不在覆盖表里的包 ID 都会被 Play/配置分发的
`default` 分支丢弃；`session_serverbound_test.go` 里的
`TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` 会发送 0x7E（未声明的
未知 ID）以及若干“明确忽略”的包，然后断言会话仍能处理后续位置包、玩家仍在
服务器上——即不 panic、不断线。

## 7. 解析校验原则与历史修复

审计要求每个解析函数校验包 ID（若参数包含）、字段长度与尾部多余字节，枚举字段
只接受原版枚举值。2026-12-10 一轮修复了 `ParseContainerButtonClick`、
`ParsePlaceRecipe`、`ParseRecipeBookChangeSettings`、`ParseRecipeBookSeenRecipe`、
`ParseRenameItem`、`ParseConfirmTeleportation`、`ParseSelectTrade`、
`ParseContainerClose`、`ParseMoveVehicle`、`ParsePaddleBoat` 的包 ID/尾部校验，
以及 `ParseSwingArm` 的 hand 枚举校验；之后新增/修改的解析函数必须配套布局测试，
由上述静态审计与 `TestServerboundLayout*` 守卫。

这些校验只拒绝“原版解码阶段同样会失败”的畸形包；对真实客户端发送的规范布局
没有行为变化。

## 8. 维护方式

1. 新增 serverbound 包：先在 `internal/protocol` 声明 `*Serverbound*` 常量，
   再在 `serverboundPackets` 表里加一行并补布局测试，最后同步本表。
   `TestServerboundAuditTableMatchesConstants` 会阻止“声明了但没登记”。
2. 补齐某个 partial 缺口：改动解析函数/接入点 + 回归测试，把该行改成 `full`
   并更新“说明”和本文 §5。
3. 新增忽略决定：把该行标成 `ignored`，写清忽略原因（必须能让读者判断丢失的
   信息不会影响服务端权威状态）。

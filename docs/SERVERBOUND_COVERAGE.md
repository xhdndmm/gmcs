# Serverbound 包覆盖清单（gmcs 已接收部分）

> 适配版本：Minecraft Java 1.21.11（协议 774）
>
> 生成/核对：2026-12-10（HEAD `e4fc2c7`）
>
> 对应任务：`docs/TODO.md` §2.2.5 / §2.1 P2-4 的
> “列出所有‘已接收但未完整解析’的 serverbound 包”。
>
> 清单的唯一来源是代码：`internal/protocol/serverbound_audit_test.go` 的
> `serverboundPackets` 表。本文与该表必须一致，改动任一方都要同步另一方。

## 1. 范围与不声称的内容

- 本表只覆盖 **gmcs 已经声明包 ID 常量并实际接收处理** 的 serverbound 包，
  共 43 行：登录阶段 3、配置阶段 5、Play 阶段 35。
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
| `TestServerboundAuditDispatchCoverage` | 扫描 `internal/server/session_part3.go`（Play）与 `session_part2.go`（配置）的 `switch case` 标签：未标记 `ignored` 的行必须出现在对应 switch 中；其解析函数必须是 `internal/server` 非测试代码真实调用过的（`protocol.ParseXxx(...)`）。 |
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
| `LoginPacketIDStart` | 0x00 | `ParseLoginStart` | `session.runLogin`（`validUsername` / `OfflineUUID`） | full | `TestParseLoginStart` | 用户名 + 16 字节 UUID；离线模式忽略客户端 UUID，按用户名推导。 |
| `LoginServerboundPacketIDEncryptionResponse` | 0x01 | `ParseEncryptionResponse` | `session.runOnlineAuthentication`（RSA PKCS#1 v1.5 解密 + 令牌比对） | full | `TestParseEncryptionResponse` | 两个长度前缀字节数组（共享密钥、验证令牌）。 |
| `LoginServerboundPacketIDAcknowledged` | 0x03 | `ParseLoginAcknowledged` | `session.runLogin`（切到配置阶段） | full | `TestParseLoginAcknowledged` | 空负载确认；尾部多余字节即格式错误。 |

### 4.2 配置阶段（5）

| 常量 | ID | 解析函数 | 分发处理 | 完整性 | 依据测试 | 说明 |
| --- | ---: | --- | --- | --- | --- | --- |
| `ConfigPacketIDClientInformation` | 0x00 | `ParseClientInformation` | `session.setClientInfo` | full | `TestParseClientInformation` | 与 Play 0x0D 共用解析；皮肤层与主手会广播给其他玩家，locale/chat_mode/particle_status 仅保存。 |
| `ConfigPacketIDFinishConfiguration` | 0x03 | `ParseFinishConfigurationAck` | `session.awaitConfigurationFinished` | full | `TestParseFinishConfigurationAck` | 空负载确认，成功后进入 Play。 |
| `ConfigPacketIDKeepAlive` | 0x04 | `ParseConfigurationKeepAlive` | —（default 丢弃） | ignored | `TestServerboundLayoutConfigurationPackets` | 配置阶段不发送 Keep Alive，见 §6。 |
| `ConfigPacketIDPong` | 0x05 | `ParseConfigurationPong` | —（default 丢弃） | ignored | `TestServerboundLayoutConfigurationPackets` | 配置阶段不发送 Ping，没有对应请求，见 §6。 |
| `ConfigServerboundPacketIDKnownPacks` | 0x07 | `ParseKnownPacksResponse` | `session.runConfiguration`（`containsCorePack` → `sendRegistries`） | full | `TestParseKnownPacksResponse`、`TestServerboundLayoutAllocationLimits` | 数量上限 64（超限不按声明长度分配），尾部字节拒绝。 |

### 4.3 Play 阶段（35）

| 常量 | ID | 解析函数 | 分发处理 | 完整性 | 依据测试 | 说明 |
| --- | ---: | --- | --- | --- | --- | --- |
| `PlayServerboundPacketIDConfirmTeleportation` | 0x00 | `ParseConfirmTeleportation` | `session.confirmTeleport` | full | `TestParseConfirmTeleportation`、`TestServerboundLayoutConfirmTeleportation` | teleport id 唯一字段；尾部多余字节拒绝。 |
| `PlayServerboundPacketIDChangeGameMode` | 0x04 | `ParseChangeGameMode` | `server.handleChangeGameModePacket` | full | `TestParseChangeGameMode` | F3+F4 游戏模式切换；枚举 0–3 校验。 |
| `PlayServerboundPacketIDChatCommand` | 0x06 | `ParseChatCommand` | `server.handleCommand` | full | `TestParseChatCommand` | 只有命令文本字段（非空、≤ `maxChatCommandLength`）。 |
| `PlayServerboundPacketIDChatCommandSigned` | 0x07 | `ParseChatCommand` | `server.handleCommand` | partial | `TestParseChatCommand` | 只取命令文本；时间戳/盐/参数签名/消息确认未解析，命令签名未校验（见 5.1）。 |
| `PlayServerboundPacketIDChatMessage` | 0x08 | `ParseSignedChatMessage` | `session.applyChatLastSeenUpdate` + `session.resolveChatMessage` → `server.broadcastChatMessage` | full | `TestParseSignedChatMessage` | 文本（≤256 字符）、时间戳、盐、可选 256 字节签名、消息确认窗口全部解析并校验。 |
| `PlayServerboundPacketIDChatSessionUpdate` | 0x09 | `ParseChatSessionUpdate` | `session.acceptChatSession` → `server.broadcastPacketExcluding` | full | `TestParseChatSessionUpdate` | 会话 UUID/过期时间/公钥/签名；公钥与签名长度上限 4096。 |
| `PlayServerboundPacketIDChunkBatchReceived` | 0x0A | `ParseChunkBatchReceived` | `session.desiredChunksPerTick`（区块流控预算） | full | `TestChunkBatchPackets` | 客户端期望的每 tick 区块数（f32）；负数/NaN 拒绝，接入 50ms 窗口预算。 |
| `PlayServerboundPacketIDClientCommand` | 0x0B | `ParsePlayClientCommand` | `server.respawnPlayer`（action 0）、`session.sendStats`（action 1） | partial | `TestParsePlayClientCommand` | action 0 重生、1 请求统计；2–6 丢弃（见 5.3）。 |
| `PlayServerboundPacketIDClientTickEnd` | 0x0C | — | —（default 丢弃） | ignored | `TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | 客户端每 tick 结束通知，见 §6。 |
| `PlayServerboundPacketIDClientInformation` | 0x0D | `ParseClientInformation` | `session.setClientInfo`（+ 皮肤层/主手元数据广播 + 视距重排） | full | `TestParseClientInformation`、`TestF35ProtoClientViewDistance*` | 字段全解析；`view_distance` 接入区块窗口，`main_hand`/皮肤层广播。 |
| `PlayServerboundPacketIDTabComplete` | 0x0E | `ParseTabCompleteRequest` | `server.handleTabComplete` | full | `TestParseTabCompleteRequest` | transaction id + 文本；受令牌桶限流。 |
| `PlayServerboundPacketIDContainerButtonClick` | 0x10 | `ParseContainerButtonClick` | `server.handleStonecutterButton` / `handleEnchantingButton` / `handleLoomButton` / `handleLecternButton` | full | `TestServerboundLayoutContainerButtonClick` | 窗口 ID + 按钮编号；只处理窗口匹配的点击。 |
| `PlayServerboundPacketIDContainerClick` | 0x11 | `ParseContainerClick` | `server.handleContainerClick` | partial | `TestServerboundLayoutContainerClick` | `changed_slots`/光标物品/`state_id` 未使用（见 5.4）。 |
| `PlayServerboundPacketIDContainerClose` | 0x12 | `ParseContainerClose` | `server.closeContainer` / `closeCrafting` / `closeStonecutter` / `closeSmithing` / `closeAnvil` / `closeLoom` / `closeCartography` / `closeLectern` / `closeGrindstone` / `closeEnchanting` / `closeEnderChest` | full | `TestServerboundLayoutContainerClose` | 窗口 ID 唯一字段；仅窗口匹配时关闭。 |
| `PlayServerboundPacketIDInteract` | 0x19 | `ParseInteractDetails` | `server.handleAttack` / `server.handleInteract` | full | `TestParseInteractDetails` | 实体 ID、动作、交互位置、手（0/1）、潜行标志。 |
| `PlayServerboundPacketIDKeepAlive` | 0x1B | `ParsePlayKeepAlive` | `session.playReadLoop`（`pendingKeepAlive` 匹配，否则 `disconnect.timeout`） | full | `TestParsePlayKeepAlive` | id 全解析。 |
| `PlayServerboundPacketIDPlayerPosition` | 0x1D | `ParsePlayerPosition` | `session.handleMove` + `setPlayerOnGround` | full | `TestParsePlayerMovement` | 3×double + flags（bit0 着地）；NaN/Inf 拒绝。 |
| `PlayServerboundPacketIDPlayerPositionRotation` | 0x1E | `ParsePlayerPositionRotation` | `session.handleMove` | full | `TestParsePlayerMovement` | 3×double + yaw/pitch + flags（bit0 着地）。 |
| `PlayServerboundPacketIDPlayerRotation` | 0x1F | `ParsePlayerRotation` | `session.setPlayerRotation` + `setPlayerOnGround` + `server.broadcastPlayerMove` | full | `TestParsePlayerMovement` | yaw/pitch + 末尾 flags bit0 着地全部解析并接入。 |
| `PlayServerboundPacketIDPlayerMovementFlags` | 0x20 | `ParsePlayerMovementFlags` | `session.setPlayerMovementFlags` | full | `TestF35ProtoPlayerMovementFlagsState` | 保存 onGround 与水平碰撞位；尾部字节拒绝。 |
| `PlayServerboundPacketIDMoveVehicle` | 0x21 | `ParseMoveVehicle` | `server.handleMoveVehicle` | full | `TestMoveVehicleRoundTrip`、`TestServerboundLayoutVehiclePackets` | 3×double + 2×float + 着地；尾部字节拒绝。 |
| `PlayServerboundPacketIDPaddleBoat` | 0x22 | `ParsePaddleBoat` | `server.handlePaddleBoat` | full | `TestPaddleBoatRoundTrip`、`TestServerboundLayoutVehiclePackets`、`TestPaddleBoatServerboundWithoutEntityID` | 只左右桨两个布尔（无 entity ID，船由玩家骑乘状态定位）；尾部字节拒绝。 |
| `PlayServerboundPacketIDPlaceRecipe` | 0x26 | `ParsePlaceRecipe` | `server.handlePlaceRecipe` | full | `TestServerboundLayoutPlaceRecipe` | 窗口 ID、配方显示编号、`makeAll`（仅 0/1）。 |
| `PlayServerboundPacketIDPlayerAction` | 0x28 | `ParsePlayerAction` | `server.handlePlayerAction` | full | `TestParsePlayerAction` | 状态、位置、面、`sequence`（回 Block Changed Ack）。 |
| `PlayServerboundPacketIDPlayerInput` | 0x2A | `ParsePlayerInput` | `session.playReadLoop`（潜行/疾跑/载具输入/鞘翅起跳） | full | `TestServerboundLayoutPlayerInput` | 输入位标志单字节，缺失即报错。 |
| `PlayServerboundPacketIDPlayerLoaded` | 0x2B | — | —（default 丢弃） | ignored | `TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | 见 §6。 |
| `PlayServerboundPacketIDRecipeBookChangeSettings` | 0x2D | `ParseRecipeBookChangeSettings` | `session.setRecipeBookSettings` | full | `TestServerboundLayoutRecipeBookSettings` | 配方书 ID + 开关/过滤；纯 UI 偏好，只记录。 |
| `PlayServerboundPacketIDRecipeBookSeenRecipe` | 0x2E | `ParseRecipeBookSeenRecipe` | —（case 内 `_ = packet`） | ignored | `TestServerboundLayoutRecipeBookSettings`、`TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` | 见 §6。 |
| `PlayServerboundPacketIDRenameItem` | 0x2F | `ParseRenameItem` | `server.handleRenameItem` | full | `TestParseRenameItem`、`TestServerboundLayoutRenameItem` | 单个字符串；尾部字节拒绝；名称长度上限属客户端输入框约束。 |
| `PlayServerboundPacketIDSelectTrade` | 0x32 | `ParseSelectTrade` | `server.handleSelectTrade` | full | `TestServerboundLayoutSelectTrade` | 报价下标唯一字段；尾部字节拒绝。 |
| `PlayServerboundPacketIDSetCarriedItem` | 0x34 | `ParseSetCarriedItem` | `server.handleSetCarriedItem` | full | `TestParseSetCarriedItem` | 槽位 0–8，越界拒绝。 |
| `PlayServerboundPacketIDSetCreativeSlot` | 0x37 | `ParseSetCreativeSlot` | `server.handleSetCreativeSlot` | partial | `TestParseSetCreativeSlot`、`TestServerboundLayoutAllocationLimits` | 只保留可安全解析的数据组件（见 5.6）。 |
| `PlayServerboundPacketIDSwingArm` | 0x3C | `ParseSwingArm` | `server.broadcastSwing` | full | `TestParseSwingArm`、`TestServerboundLayoutSwingArmHand` | hand 0 广播主动画、1 广播副手动画（3）。 |
| `PlayServerboundPacketIDUseItemOn` | 0x3F | `ParseUseItemOn` | `server.handleUseItemOn` | full | `TestParseUseItemOn` | 全部字段解析；`world_border_hit` 读入后丢弃，放置以服务端权威状态为准。 |
| `PlayServerboundPacketIDUseItem` | 0x40 | `ParseUseItem` | `server.handleUseItem`（+ `markBlockChangedAck`） | partial | `TestParseUseItem` | `hand`/`sequence`/`rotation` 全解析；`yaw`/`pitch` 未参与判定（见 5.8）。 |

## 5. 已知缺口（partial 汇总）

### 5.1 带签名的聊天命令（0x07）

`ParseChatCommand` 只取开头的命令文本；0x07 变体的时间戳、盐、参数签名与消息
确认字段未解析，命令签名未校验。这与 `docs/TODO.md` §2.2.5 记录的
“命令参数签名未校验”一致，属已知限制而非本次新增。

### 5.2 客户端信息 `main_hand`（0x0D / 配置 0x00）

已修复：主手 `HumanoidArm` 通过玩家实体元数据随 Add Entity/状态同步广播，皮肤层也通过索引 16 广播。`locale`、`chat_mode`、`particle_status` 仍只保存不参与服务端判定；这些是客户端偏好，没有对应服务端权威逻辑，不构成功能缺口。

### 5.3 Client Command 的 action 1–6（0x0B）

action 0（重生）与 action 1（请求统计）已接入；action 2–6 在原版只打开成就/统计等客户端界面，不改变世界或玩家状态，当前忽略不会造成服务端状态差异。

### 5.4 Container Click 的 `changed_slots`/光标物品/`state_id`（0x11）

服务端以自身权威状态重算点击结果并回发槽位，客户端的 `changed_slots` 与光标
物品只用于它自己的本地反同步；`state_id` 在原版只用于抑制冗余槽位更新。
另一个不解析的原因是这些槽位可能携带任意数据组件，强制解析会拒绝合法包。
因此这仍然是 `partial`，不是“已完整解析”。

### 5.5 Player Rotation 的 flags 字节（0x1F）

已修复：`ParsePlayerRotation` 解析末尾 flags，bit0 通过 `setPlayerOnGround` 更新着地状态，与位置包一致。

### 5.6 创造模式槽位的数据组件（0x37）

只保留能安全解析/原样转发的组件；带无法安全解析的组件或 removed-components 的
堆栈整体拒绝，而不是静默降级成默认物品。因此带附魔/耐久等组件的创造模式物品
无法通过该包设置。

### 5.7 Swing Arm 的 hand（0x3C）

已修复：hand 0 广播主动画，hand 1 广播副手动画（`EncodeAnimate(entityID, 3)`）。

### 5.8 Use Item 的 yaw/pitch（0x40）

`hand`、`sequence`、`yaw`、`pitch` 全部解析，`hand` 用于选择主/副手槽位，
`sequence` 接入 Block Changed Ack；`yaw`/`pitch` 目前没有对应的服务端校验路径，
解析后不使用。

## 6. 明确忽略的包与原因

这些包 gmcs 收到后直接丢弃（Play/配置分发的 `default` 分支或 case 内显式忽略）。
丢弃是安全的：读循环只做 `DecodeVarInt` 取包 ID，无视内容，忽略只会走到
`default`/`case` 的丢弃分支，**不会 panic、不会断线、不会排队等待**，
服务端状态全部由服务端权威维护，没有任何逻辑在等待这些包。

| 常量 | ID | 阶段 | 忽略原因 |
| --- | ---: | --- | --- |
| `PlayServerboundPacketIDClientTickEnd` | 0x0C | Play | 客户端每 tick 结束通知。gmcs 不按该包内容计时：读循环在**每个**包到达后统一推进进食进度与窗口有效性检查，因此丢弃不产生状态差异。 |
| `PlayServerboundPacketIDPlayerMovementFlags` | 0x20 | Play | gmcs 声明了常量但 play switch 没有分支；仓库内没有该包的官方字段参考，本表不声称其内容（记为已知缺口）。移动/输入状态由 0x1D–0x1F 与 0x2A 提供，丢弃不影响已实现功能。 |
| `PlayServerboundPacketIDPlayerLoaded` | 0x2B | Play | 同上：常量存在但无分支，仓库内没有官方字段参考（记为已知缺口）；玩家加入流程不等待客户端的加载完成信号。 |
| `PlayServerboundPacketIDRecipeBookSeenRecipe` | 0x2E | Play | 有 `case`，但只做 `_ = packet`。gmcs 发送 Recipe Book Add 时不置高亮标志（Flags=0），没有“新配方”通知需要按查看记录取消，落地不产生可观察差异。解析函数仍保留并有布局测试。 |
| `ConfigPacketIDKeepAlive` | 0x04 | 配置 | 配置阶段不发送 Keep Alive（阶段在单次往返内完成），服务端不等待该包。 |
| `ConfigPacketIDPong` | 0x05 | 配置 | 配置阶段不发送 Ping，因此没有对应 Pong 请求。 |

**未知 ID**：任何不在上表、也不在覆盖表里的包 ID 都会被 Play/配置分发的
`default` 分支丢弃；`session_serverbound_test.go` 里的
`TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive` 会发送 0x7E（未声明的
未知 ID）以及若干“明确忽略”的包，然后断言会话仍能处理后续位置包、玩家仍在
服务器上——即不 panic、不断线。

## 7. 本次一并收紧的解析校验

审计时逐项阅读解析函数，发现以下 serverbound 解析缺少包 ID/长度校验或手枚举
校验，已做最小修复（都有回归测试，见 §3 的表）：

| 解析函数 | 修复 |
| --- | --- |
| `ParseContainerButtonClick` | 新增包 ID 校验（旧实现完全跳过）、尾部多余字节校验。 |
| `ParsePlaceRecipe` | 新增包 ID 校验、尾部多余字节校验。 |
| `ParseRecipeBookChangeSettings` | 新增包 ID 校验、尾部多余字节校验。 |
| `ParseRecipeBookSeenRecipe` | 新增包 ID 校验、尾部多余字节校验。 |
| `ParseRenameItem` | 新增尾部多余字节校验（单字段包）。 |
| `ParseConfirmTeleportation` | 新增尾部多余字节校验。 |
| `ParseSelectTrade` | 新增尾部多余字节校验。 |
| `ParseContainerClose` | 新增尾部多余字节校验。 |
| `ParseMoveVehicle` | 新增尾部多余字节校验。 |
| `ParsePaddleBoat` | 新增尾部多余字节校验。 |
| `ParseSwingArm` | 新增 `hand` 枚举校验（原版 InteractionHand 只有 0/1）。 |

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

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 本文件是 serverbound 包覆盖清单的静态审计：
//
//  1. serverboundPackets 逐行记录 gmcs 已声明/已接收的 serverbound 包、解析函数、
//     分发处理点、解析完整性与依据测试（对应 docs/SERVERBOUND_COVERAGE.md）；
//  2. 用 go/ast 扫描 internal/protocol 非测试文件，断言每个名字含 "Serverbound"
//     的包 ID 常量都在表里（不遗漏、不凭空编造）；
//  3. 用 go/ast 扫描 internal/server/session_lifecycle.go 与 session_play.go 的
//     switch case 标签，断言未标记 ignored 的行确实有分发处理，且解析函数
//     确实被 internal/server 的非测试代码调用；
//  4. 断言 ignored 行没有处理函数，并给出“为何可安全忽略”的说明；
//  5. 断言 verifiedBy 中的测试函数真实存在于两个包的 *_test.go。
//
// 本清单只覆盖 gmcs 已声明/已接收的包，不声称覆盖 1.21.11 全部 serverbound 包。

// serverboundPacket 是清单中的一行。
type serverboundPacket struct {
	// constName 是 internal/protocol 里的包 ID 常量名。
	constName string
	// id 是该常量的协议值（与常量声明逐行比对）。
	id int32
	// stage 是协议阶段：handshake、login、config 或 play。
	stage string
	// parse 是解析函数名（不含包前缀）；ignored 行可为空。
	parse string
	// handler 是分发处理点；ignored 行为空。
	handler string
	// completeness 是解析完整性：full、partial 或 ignored。
	completeness string
	// note 说明被忽略/未使用字段的真实原因；ignored 行必须说明为何可安全忽略。
	note string
	// verifiedBy 是覆盖该行的测试函数名（可跨 internal/protocol 与 internal/server）。
	verifiedBy []string
}

// serverboundPackets 是 gmcs 的 serverbound 包覆盖清单。
var serverboundPackets = []serverboundPacket{
	{
		constName: "ConfigPacketIDClientInformation", id: 0x00, stage: "config",
		parse: "ParseClientInformation", handler: "session.setClientInfo", completeness: "full",
		note:       "字段全部解析（配置/Play 共用，见 0x0D 行）；配置阶段调用 setClientInfo，视距在进入世界时参与区块窗口计算。locale/chat_mode/particle_status 仅保存。",
		verifiedBy: []string{"TestParseClientInformation", "TestF35ProtoClientViewDistanceClamp"},
	},
	{
		constName: "ConfigPacketIDFinishConfiguration", id: 0x03, stage: "config",
		parse: "ParseFinishConfigurationAck", handler: "session.awaitConfigurationFinished", completeness: "full",
		note:       "空负载确认包，尾部多余字节被拒绝；成功后连接进入 Play 阶段。",
		verifiedBy: []string{"TestParseFinishConfigurationAck"},
	},
	{
		constName: "ConfigPacketIDKeepAlive", id: 0x04, stage: "config",
		parse: "ParseConfigurationKeepAlive", completeness: "ignored",
		note: "配置阶段不发送 Keep Alive（阶段在单次往返内结束），服务端也不等待该包；" +
			"分发器 default 分支丢弃，不 panic、不断线，丢弃不会造成状态差异。",
		verifiedBy: []string{"TestServerboundLayoutConfigurationPackets", "TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive"},
	},
	{
		constName: "ConfigPacketIDPong", id: 0x05, stage: "config",
		parse: "ParseConfigurationPong", completeness: "ignored",
		note: "配置阶段不发送 Ping，因此没有对应 Pong 请求；分发器 default 分支丢弃，" +
			"不 panic、不断线，丢弃不会造成状态差异。",
		verifiedBy: []string{"TestServerboundLayoutConfigurationPackets", "TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive"},
	},
	{
		constName: "ConfigServerboundPacketIDKnownPacks", id: 0x07, stage: "config",
		parse: "ParseKnownPacksResponse", handler: "session.runConfiguration（containsCorePack → sendRegistries）", completeness: "full",
		note:       "已知数据包三元组列表；数量上限 64（超限直接报错，不做按声明长度的分配），尾部字节被拒绝。",
		verifiedBy: []string{"TestParseKnownPacksResponse", "TestServerboundLayoutAllocationLimits"},
	},
	{
		constName: "ConfigServerboundPacketIDCookieResponse", id: 0x01, stage: "config",
		parse: "ParseCookieResponse", handler: "session.handleCookieResponse", completeness: "full",
		note:       "Identifier key + Prefixed Optional 负载（bool + VarInt 长度 + 字节，长度上限 5120）；只有服务端登记过的 key 会保存，未知 key/超长/截断负载丢弃。",
		verifiedBy: []string{"TestParseCookieResponse", "TestServerboundLayoutCookieResponse", "TestCookieResponseStoresPayload"},
	},
	{
		constName: "ConfigServerboundPacketIDPluginMessage", id: 0x02, stage: "config",
		parse: "ParseCustomPayload", handler: "session.handleCustomPayload", completeness: "full",
		note: "Identifier 通道 + 剩余字节负载；通道按原版 Identifier 语法校验，负载上限 32767。" +
			"原版服务端监听器对 Custom Payload 为空处理，gmcs 只保存 minecraft:brand，其余通道丢弃。",
		verifiedBy: []string{"TestF33ProtoParseCustomPayload", "TestF33ProtoBrandFromConfigPayload"},
	},
	{
		constName: "ConfigServerboundPacketIDAcceptCodeOfConduct", id: 0x09, stage: "config",
		parse: "ParseAcceptCodeOfConduct", completeness: "ignored",
		note:       "空负载确认包；当前服务端配置流程未下发 code_of_conduct，分发器 default 分支丢弃且不 panic、不断线；解析器保留供协议测试与后续接入。",
		verifiedBy: []string{"TestParseAcceptCodeOfConduct"},
	},
	{
		constName: "LoginPacketIDStart", id: 0x00, stage: "login",
		parse: "ParseLoginStart", handler: "session.runLogin（validUsername / OfflineUUID）", completeness: "full",
		note:       "用户名 + 16 字节 UUID；离线模式忽略客户端 UUID，按用户名推导（与原版离线服务器一致）。",
		verifiedBy: []string{"TestParseLoginStart"},
	},
	{
		constName: "LoginServerboundPacketIDEncryptionResponse", id: 0x01, stage: "login",
		parse: "ParseEncryptionResponse", handler: "session.runOnlineAuthentication（RSA PKCS#1 v1.5 解密 + 令牌比对）", completeness: "full",
		note:       "两个长度前缀字节数组（共享密钥、验证令牌）；长度由帧大小与解密后 16 字节校验约束。",
		verifiedBy: []string{"TestParseEncryptionResponse"},
	},
	{
		constName: "LoginServerboundPacketIDCustomQueryAnswer", id: 0x02, stage: "login",
		parse: "ParseLoginPluginResponse", handler: "session.runVelocityForwarding（Velocity 现代转发 HMAC-SHA256 校验）", completeness: "full",
		note:       "message_id (VarInt) + successful (Bool) + 可选载荷；用于 velocity:player_info 代理透传。",
		verifiedBy: []string{"TestLoginPluginRequestAndResponseRoundTrip", "TestVelocityPlayerInfoRoundTripAndHMACVerification"},
	},
	{
		constName: "LoginServerboundPacketIDAcknowledged", id: 0x03, stage: "login",
		parse: "ParseLoginAcknowledged", handler: "session.runLogin（切换到配置阶段）", completeness: "full",
		note:       "空负载确认包；尾部有多余字节即视为格式错误（原版解码同样拒绝）。",
		verifiedBy: []string{"TestParseLoginAcknowledged"},
	},
	{
		constName: "PlayServerboundPacketIDConfirmTeleportation", id: 0x00, stage: "play",
		parse: "ParseConfirmTeleportation", handler: "session.confirmTeleport", completeness: "full",
		note:       "teleport id 是唯一字段，尾部多余字节被拒绝；与 session.teleportID 比对，过期确认仅记录。",
		verifiedBy: []string{"TestParseConfirmTeleportation", "TestServerboundLayoutConfirmTeleportation"},
	},
	{
		constName: "PlayServerboundPacketIDQueryBlockNBT", id: 0x01, stage: "play",
		parse: "ParseQueryBlockNBT", handler: "session.handleQueryBlockNBT", completeness: "full",
		note: "1.21.11 的 Query Block NBT（F3+I 调试查询）：2 级及以上管理员查询已加载区块方块实体 NBT，" +
			"以 Tag Query Response（clientbound 0x79）回送；不存在或未加载返回 TAG_End，非管理员静默忽略。",
		verifiedBy: []string{"TestF39C2SParseQueryBlockNBT", "TestNBTQueryBlockAndEntityResponse"},
	},
	{
		constName: "PlayServerboundPacketIDBundleItemSelected", id: 0x02, stage: "play",
		parse: "ParseSelectBundleItem", handler: "server.handleSelectBundleItem（窗口槽位映射到物品栏槽位后）", completeness: "full",
		note: "窗口槽位 + bundle_contents 下标两个 VarInt；按原版 BundleContents.Mutable.toggleSelectedItem" +
			"语义结算（同下标/越界清除选择）。专用窗口（铁砧/工作台等）的槽位映射暂不支持，见 handleSelectBundleItemPacket。",
		verifiedBy: []string{"TestF33ProtoParseSelectBundleItem", "TestF33ProtoBundleItemSelectedPacket"},
	},
	{
		constName: "PlayServerboundPacketIDSetDifficulty", id: 0x03, stage: "play",
		parse: "ParseSetDifficulty", handler: "session.handleSetDifficulty", completeness: "full",
		note:       "1.21.11 的 Set Difficulty：单个 VarInt（0–3）；2 级及以上管理员且难度未锁定时修改世界难度并广播 Change Difficulty。",
		verifiedBy: []string{"TestF39C2SParseSetDifficulty", "TestF40C2SDifficultyFollowsOperatorAndLock", "TestF40C2SDifficultyRequiresOperator"},
	},
	{
		constName: "PlayServerboundPacketIDChangeGameMode", id: 0x04, stage: "play",
		parse: "ParseChangeGameMode", handler: "server.handleChangeGameModePacket", completeness: "full",
		note:       "F3+F4 游戏模式切换器；GameType 枚举 0–3 已校验，越界拒绝。",
		verifiedBy: []string{"TestParseChangeGameMode"},
	},
	{
		constName: "PlayServerboundPacketIDChatAck", id: 0x05, stage: "play",
		parse: "ParseChatAck", handler: "session.applyChatAckOffset", completeness: "full",
		note:       "单个 VarInt 确认偏移，交给 LastSeenMessagesValidator.applyOffset；非法偏移按原版断开（chat_validation_failed）。",
		verifiedBy: []string{"TestF33ProtoParseChatAck", "TestF33ProtoChatAckOffset"},
	},
	{
		constName: "PlayServerboundPacketIDChatCommand", id: 0x06, stage: "play",
		parse: "ParseChatCommand", handler: "server.handleCommand", completeness: "full",
		note:       "无签名变体只有命令文本字段（长度非 0 且不超过 maxChatCommandLength）。",
		verifiedBy: []string{"TestParseChatCommand", "TestServerboundLayoutAllocationLimits"},
	},
	{
		constName: "PlayServerboundPacketIDChatCommandSigned", id: 0x07, stage: "play",
		parse: "ParseSignedChatCommand", handler: "session.applySignedChatCommandLastSeenEntries + session.verifySignedChatCommand + server.handleCommand", completeness: "full",
		note: "命令文本、时间戳、盐、参数签名与 LastSeenMessages.Update（偏移/确认位图/校验和）全部解析，" +
			"确认窗口落地后按会话消息签名链逐项校验命令参数签名，非法签名拒绝并断开。",
		verifiedBy: []string{"TestF35ProtoParseSignedChatCommand", "TestMarshalSignedChatCommandRoundTrip", "TestF35ProtoSignedChatCommandSeenMessages", "TestSignedCommandArgumentSignatureVerification"},
	},
	{
		constName: "PlayServerboundPacketIDChatMessage", id: 0x08, stage: "play",
		parse: "ParseSignedChatMessage", handler: "session.applyChatLastSeenUpdate + session.resolveChatMessage → server.broadcastChatMessage", completeness: "full",
		note:       "文本（≤256 字符）、时间戳、盐、可选 256 字节签名与消息确认窗口全部解析并参与校验。",
		verifiedBy: []string{"TestParseSignedChatMessage", "TestServerboundLayoutAllocationLimits"},
	},
	{
		constName: "PlayServerboundPacketIDChatSessionUpdate", id: 0x09, stage: "play",
		parse: "ParseChatSessionUpdate", handler: "session.acceptChatSession → server.broadcastPacketExcluding", completeness: "full",
		note:       "会话 UUID、过期时间、公钥与 Mojang 签名全部解析；公钥/签名长度上限 4096 字节防内存滥用。",
		verifiedBy: []string{"TestParseChatSessionUpdate"},
	},
	{
		constName: "PlayServerboundPacketIDChunkBatchReceived", id: 0x0A, stage: "play",
		parse: "ParseChunkBatchReceived", handler: "session.desiredChunksPerTick（区块流控预算）", completeness: "full",
		note:       "唯一字段为客户端期望的每 tick 区块数（f32）；负数与 NaN 拒绝，接入 50ms 窗口发送预算。",
		verifiedBy: []string{"TestChunkBatchPackets"},
	},
	{
		constName: "PlayServerboundPacketIDClientCommand", id: 0x0B, stage: "play",
		parse: "ParsePlayClientCommand", handler: "server.respawnPlayer（action 0 = 重生）/ session.sendStats（action 1 = 请求统计）", completeness: "full",
		note: "包只有一个 action VarInt；1.21.11 的 Action 只有 0（Perform respawn）与 1（Request stats），" +
			"两者都已接入：0 走重生，1 按原版 ServerGamePacketListenerImpl 的 REQUEST_STATS 分支回送 Award Statistics（0x03）。",
		verifiedBy: []string{"TestParsePlayClientCommand", "TestF35StatsRequestStatisticsResponds"},
	},
	{
		constName: "PlayServerboundPacketIDClientTickEnd", id: 0x0C, stage: "play", completeness: "ignored",
		note: "客户端每 tick 结束通知。play switch 无对应分支，default 丢弃；读循环在每个包到达后" +
			"推进进食/窗口有效性检查，不依赖该包内容，因此丢弃不产生状态差异，也不会 panic 或断线。",
		verifiedBy: []string{"TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive"},
	},
	{
		constName: "PlayServerboundPacketIDClientInformation", id: 0x0D, stage: "play",
		parse: "ParseClientInformation", handler: "session.setClientInfo（+ 皮肤层/主手元数据广播 + 视距重排）", completeness: "full",
		note: "字段全部解析且尾部校验；skin_parts 与 main_hand 变化会广播对应实体元数据（索引 16/15）。" +
			"view_distance 按原版 ChunkMap.b 取 clamp(client, 2, server) 作为区块发送视距，变化时立即重排区块队列；" +
			"locale/chat_mode/particle_status 仅保存，不参与服务端判定。",
		verifiedBy: []string{"TestParseClientInformation", "TestF35ProtoClientViewDistanceClamp", "TestF35ProtoClientViewDistanceChunkWindow"},
	},
	{
		constName: "PlayServerboundPacketIDTabComplete", id: 0x0E, stage: "play",
		parse: "ParseTabCompleteRequest", handler: "server.handleTabComplete", completeness: "full",
		note:       "transaction id 与待补全文本两个字段；受 tab 令牌桶限流。",
		verifiedBy: []string{"TestParseTabCompleteRequest"},
	},
	{
		constName: "PlayServerboundPacketIDConfigurationAcknowledged", id: 0x0F, stage: "play",
		parse: "ParseConfigurationAcknowledged", handler: "session.handleConfigurationAcknowledged", completeness: "full",
		note:       "1.21.11 的 Configuration Acknowledged：空负载；服务端发送 Start Configuration（0x74）后接收确认并进入 runConfiguration，未请求重配置时校验空负载后安全忽略。",
		verifiedBy: []string{"TestF39C2SParseConfigurationAcknowledged", "TestServerboundConfigurationAcknowledgedReconfigures"},
	},
	{
		constName: "PlayServerboundPacketIDContainerButtonClick", id: 0x10, stage: "play",
		parse: "ParseContainerButtonClick", handler: "server.handleStonecutterButton / handleEnchantingButton / handleLoomButton / handleLecternButton", completeness: "full",
		note:       "窗口 ID + 按钮编号；只处理窗口匹配的点击，新增包 ID 与尾部字节校验。",
		verifiedBy: []string{"TestServerboundLayoutContainerButtonClick"},
	},
	{
		constName: "PlayServerboundPacketIDContainerClick", id: 0x11, stage: "play",
		parse: "ParseContainerClick", handler: "server.handleContainerClick", completeness: "partial",
		note: "changed_slots 与光标物品提示不解析：服务端以自身权威状态重算并回发槽位，" +
			"客户端提示只用于它的本地反同步；state_id 解析后未使用（原版仅用于抑制冗余槽位更新）。" +
			"不解析它们的另一个原因是这些槽位可能带任意数据组件，强制解析会拒绝合法包。",
		verifiedBy: []string{"TestServerboundLayoutContainerClick"},
	},
	{
		constName: "PlayServerboundPacketIDContainerClose", id: 0x12, stage: "play",
		parse: "ParseContainerClose", handler: "server.closeContainer/closeCrafting/closeStonecutter/closeSmithing/closeAnvil/closeLoom/closeCartography/closeLectern/closeGrindstone/closeEnchanting/closeEnderChest", completeness: "full",
		note:       "窗口 ID 是唯一字段；只有与当前窗口匹配时才关闭，尾部字节被拒绝。",
		verifiedBy: []string{"TestServerboundLayoutContainerClose"},
	},
	{
		constName: "PlayServerboundPacketIDSetSlotState", id: 0x13, stage: "play",
		parse: "ParseSetSlotState", handler: "session.handleSetSlotState", completeness: "full",
		note:       "1.21.11 的 Set Slot State：slot id + window id + state；校验旁观模式、窗口 ID、槽位 0–8 与空槽限制后更新合成器禁用位掩码并广播 Container Set Data。",
		verifiedBy: []string{"TestF39C2SParseSetSlotState", "TestServerboundSetSlotStateSyncsCrafter"},
	},
	{
		constName: "PlayServerboundPacketIDCookieResponse", id: 0x14, stage: "play",
		parse: "ParseCookieResponse", handler: "session.handleCookieResponse", completeness: "full",
		note:       "Identifier key + Prefixed Optional 负载（bool + VarInt 长度 + 字节，长度上限 5120）；只有服务端登记过的 key 会保存，未知 key/超长/截断负载丢弃。",
		verifiedBy: []string{"TestParseCookieResponse", "TestServerboundLayoutCookieResponse", "TestCookieResponseStoresPayload"},
	},
	{
		constName: "PlayServerboundPacketIDCustomPayload", id: 0x15, stage: "play",
		parse: "ParseCustomPayload", handler: "session.handleCustomPayload", completeness: "full",
		note: "Identifier 通道 + 剩余字节负载；原版 handleCustomPayload 为空处理，gmcs 只保存 minecraft:brand 并丢弃其余通道。" +
			"Play 阶段与配置阶段共用解析，负载上限 32767。",
		verifiedBy: []string{"TestF33ProtoParseCustomPayload", "TestF33ProtoBrandFromPlayPayload"},
	},
	{
		constName: "PlayServerboundPacketIDQueryEntityNBT", id: 0x18, stage: "play",
		parse: "ParseQueryEntityNBT", handler: "session.handleQueryEntityNBT", completeness: "full",
		note: "1.21.11 的 Query Entity NBT（F3+I 调试查询）：2 级及以上管理员查询同维度实体 NBT，" +
			"以 Tag Query Response（clientbound 0x79）回送；不存在返回 TAG_End，非管理员静默忽略。",
		verifiedBy: []string{"TestF39C2SParseQueryEntityNBT", "TestNBTQueryBlockAndEntityResponse"},
	},
	{
		constName: "PlayServerboundPacketIDInteract", id: 0x19, stage: "play",
		parse: "ParseInteractDetails", handler: "server.handleAttack / server.handleInteract", completeness: "full",
		note:       "实体 ID、动作、交互位置（仅 interact_at）、手（0/1 校验）与潜行标志；攻击动作无手字段。",
		verifiedBy: []string{"TestParseInteractDetails"},
	},
	{
		constName: "PlayServerboundPacketIDKeepAlive", id: 0x1B, stage: "play",
		parse: "ParsePlayKeepAlive", handler: "session.playReadLoop（pendingKeepAlive 匹配，否则 disconnect.timeout）", completeness: "full",
		note:       "id 全解析；与待回应 id 不一致或未请求时按原版断开。",
		verifiedBy: []string{"TestParsePlayKeepAlive"},
	},
	{
		constName: "PlayServerboundPacketIDLockDifficulty", id: 0x1C, stage: "play",
		parse: "ParseLockDifficulty", handler: "session.handleLockDifficulty", completeness: "full",
		note:       "1.21.11 的 Lock Difficulty：单个布尔；2 级及以上管理员可切换锁定状态并广播 Change Difficulty。",
		verifiedBy: []string{"TestF39C2SParseLockDifficulty", "TestF40C2SDifficultyFollowsOperatorAndLock", "TestF40C2SDifficultyRequiresOperator"},
	},
	{
		constName: "PlayServerboundPacketIDPlayerPosition", id: 0x1D, stage: "play",
		parse: "ParsePlayerPosition", handler: "session.handleMove + session.setPlayerOnGround", completeness: "full",
		note:       "三个 double + flags 字节（bit0 = 着地）；NaN/Inf 坐标拒绝。",
		verifiedBy: []string{"TestParsePlayerMovement"},
	},
	{
		constName: "PlayServerboundPacketIDPlayerPositionRotation", id: 0x1E, stage: "play",
		parse: "ParsePlayerPositionRotation", handler: "session.handleMove", completeness: "full",
		note:       "三个 double + yaw/pitch + flags 字节（bit0 = 着地）；NaN/Inf 拒绝。",
		verifiedBy: []string{"TestParsePlayerMovement"},
	},
	{
		constName: "PlayServerboundPacketIDPlayerRotation", id: 0x1F, stage: "play",
		parse: "ParsePlayerRotation", handler: "session.setPlayerRotation + setPlayerOnGround + server.broadcastPlayerMove", completeness: "full",
		note:       "yaw/pitch 与末尾 flags 字节（bit0 = 着地）全部解析；rotation-only 包同样更新着地状态。",
		verifiedBy: []string{"TestParsePlayerMovement"},
	},
	{
		constName: "PlayServerboundPacketIDPlayerMovementFlags", id: 0x20, stage: "play",
		parse: "ParsePlayerMovementFlags", handler: "session.setPlayerMovementFlags", completeness: "full",
		note: "单字节 MovementFlags：bit0 着地、bit1 水平碰撞（原版 ServerboundMovePlayerPacket$StatusOnly，" +
			"与 0x1D–0x1F 的 flags 布局一致）；两个位都写入会话状态，尾部多余字节被拒绝。",
		verifiedBy: []string{"TestF35ProtoParsePlayerMovementFlags", "TestF35ProtoPlayerMovementFlagsState"},
	},
	{
		constName: "PlayServerboundPacketIDMoveVehicle", id: 0x21, stage: "play",
		parse: "ParseMoveVehicle", handler: "server.handleMoveVehicle", completeness: "full",
		note:       "位置（3×double）、朝向（2×float）与着地标志；尾部字节被拒绝。",
		verifiedBy: []string{"TestMoveVehicleRoundTrip", "TestServerboundLayoutVehiclePackets"},
	},
	{
		constName: "PlayServerboundPacketIDPaddleBoat", id: 0x22, stage: "play",
		parse: "ParsePaddleBoat", handler: "server.handlePaddleBoat", completeness: "full",
		note:       "左右桨布尔（无 entity ID，船由骑乘状态定位）；尾部字节被拒绝。",
		verifiedBy: []string{"TestPaddleBoatRoundTrip", "TestServerboundLayoutVehiclePackets"},
	},
	{
		constName: "PlayServerboundPacketIDPickItemFromBlock", id: 0x23, stage: "play",
		parse: "ParsePickItemFromBlock", handler: "session.handlePickItemFromBlock", completeness: "partial",
		note:       "1.21.11 的 Pick Item From Block：校验交互距离与已加载区块，将方块映射为物品后切换快捷栏或创造模式写入；includeData 的方块实体数据组件复制暂未实现。",
		verifiedBy: []string{"TestF39C2SParsePickItemFromBlock", "TestServerboundPickItemFromBlock"},
	},
	{
		constName: "PlayServerboundPacketIDPickItemFromEntity", id: 0x24, stage: "play",
		parse: "ParsePickItemFromEntity", handler: "session.handlePickItemFromEntity", completeness: "partial",
		note:       "1.21.11 的 Pick Item From Entity：校验同维度实体与交互距离，映射生物刷怪蛋/载具/展示框/画作物品并同步快捷栏；includeData 实体 NBT 复制暂未实现。",
		verifiedBy: []string{"TestF39C2SParsePickItemFromEntity", "TestServerboundPickItemFromEntity"},
	},
	{
		constName: "PlayServerboundPacketIDPingRequest", id: 0x25, stage: "play",
		parse: "ParsePingRequest", handler: "session.handlePingRequest", completeness: "full",
		note:       "单个 int64 时间戳；原版把同值放进 Clientbound Pong Response（0x3C）回送，用于客户端延迟显示。",
		verifiedBy: []string{"TestF33ProtoParsePingRequest", "TestF33ProtoPingRequestPong"},
	},
	{
		constName: "PlayServerboundPacketIDPlaceRecipe", id: 0x26, stage: "play",
		parse: "ParsePlaceRecipe", handler: "server.handlePlaceRecipe", completeness: "full",
		note:       "窗口 ID、配方显示编号与 makeAll（只接受 0/1）；新增包 ID 与尾部校验。",
		verifiedBy: []string{"TestServerboundLayoutPlaceRecipe"},
	},
	{
		constName: "PlayServerboundPacketIDPlayerAbilities", id: 0x27, stage: "play",
		parse: "ParsePlayerAbilities", handler: "session.handlePlayerAbilities", completeness: "full",
		note:       "单字节飞行标志；原版 flying = packet.isFlying() && mayfly，只有创造/旁观生效，其余模式丢弃，不回声。",
		verifiedBy: []string{"TestF33ProtoParsePlayerAbilities", "TestF33ProtoPlayerAbilitiesFlightToggle"},
	},
	{
		constName: "PlayServerboundPacketIDPlayerAction", id: 0x28, stage: "play",
		parse: "ParsePlayerAction", handler: "server.handlePlayerAction", completeness: "full",
		note:       "状态、方块位置、面与 sequence（sequence 经 markBlockChangedAck 回 Block Changed Ack）。",
		verifiedBy: []string{"TestParsePlayerAction"},
	},
	{
		constName: "PlayServerboundPacketIDPlayerInput", id: 0x2A, stage: "play",
		parse: "ParsePlayerInput", handler: "session.playReadLoop（潜行/疾跑/载具输入/鞘翅起跳）", completeness: "full",
		note:       "输入位标志单字节（前进/后退/左/右/跳跃/潜行/疾跑）；缺少该字节即报错。",
		verifiedBy: []string{"TestServerboundLayoutPlayerInput"},
	},
	{
		constName: "PlayServerboundPacketIDPlayerLoaded", id: 0x2B, stage: "play", completeness: "ignored",
		note: "gmcs 声明了该常量但 play switch 没有对应分支，default 丢弃（不 panic、不断线）；" +
			"仓库内没有留下该包的官方字段参考，本表不声称其内容，作为已知缺口记录；" +
			"玩家加入流程不等待客户端加载完成信号，丢弃不会造成已实现功能的状态差异。",
		verifiedBy: []string{"TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive"},
	},
	{
		constName: "PlayServerboundPacketIDPong", id: 0x2C, stage: "play",
		parse: "ParsePlayPong", handler: "session.handlePingResponse", completeness: "full",
		note:       "1.21.11 的 Pong（0x2C）：单个 i32，回应服务端 Play Ping（clientbound 0x3B）并更新会话延迟统计；不匹配的 Pong 静默忽略。",
		verifiedBy: []string{"TestF39C2SParsePlayPong", "TestServerboundPlayPongUpdatesLatency"},
	},
	{
		constName: "PlayServerboundPacketIDRecipeBookChangeSettings", id: 0x2D, stage: "play",
		parse: "ParseRecipeBookChangeSettings", handler: "session.setRecipeBookSettings", completeness: "full",
		note:       "配方书 ID + 开关/过滤两个布尔（纯客户端 UI 偏好）；解析后仅记录，不参与玩法判定。",
		verifiedBy: []string{"TestServerboundLayoutRecipeBookSettings"},
	},
	{
		constName: "PlayServerboundPacketIDRecipeBookSeenRecipe", id: 0x2E, stage: "play", completeness: "ignored",
		note: "play switch 中有对应的 case，但只做 `_ = packet`（不解析、不建状态）：" +
			"gmcs 发送 Recipe Book Add 时不置高亮标志（Flags=0），也没有“新配方”通知需要取消，" +
			"因此查看记录落地不产生任何可观察差异；解析函数 ParseRecipeBookSeenRecipe 仍保留并已有布局测试。" +
			"丢弃不会 panic 或断线。",
		verifiedBy: []string{"TestServerboundLayoutRecipeBookSettings", "TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive"},
	},
	{
		constName: "PlayServerboundPacketIDRenameItem", id: 0x2F, stage: "play",
		parse: "ParseRenameItem", handler: "server.handleRenameItem", completeness: "full",
		note:       "单个字符串字段，尾部字节被拒绝；名称长度上限属客户端输入框约束，服务端未额外强制。",
		verifiedBy: []string{"TestParseRenameItem", "TestServerboundLayoutRenameItem"},
	},
	{
		constName: "PlayServerboundPacketIDAdvancementTab", id: 0x31, stage: "play",
		parse: "ParseAdvancementTab", handler: "session.handleAdvancementTab", completeness: "full",
		note:       "1.21.11 的 Advancement Tab（0x31）：校验 action（0/1）与 Identifier；有效根进度页签保存选中状态并回送 Select Advancements Tab（0x53），关闭或无效页签清空选中状态。",
		verifiedBy: []string{"TestF39C2SParseAdvancementTab", "TestServerboundAdvancementTabSelectsAndClears"},
	},
	{
		constName: "PlayServerboundPacketIDSelectTrade", id: 0x32, stage: "play",
		parse: "ParseSelectTrade", handler: "server.handleSelectTrade", completeness: "full",
		note:       "报价下标是唯一字段；尾部字节被拒绝。",
		verifiedBy: []string{"TestServerboundLayoutSelectTrade"},
	},
	{
		constName: "PlayServerboundPacketIDSetBeacon", id: 0x33, stage: "play",
		parse: "ParseSetBeaconEffect", handler: "server.handleSetBeaconEffect", completeness: "full",
		note:       "主/副效果各为 Prefixed Optional VarInt；两个 Optional 与尾部字节均校验，效果 ID/基座等级由信标逻辑复核。",
		verifiedBy: []string{"TestParseSetBeaconEffect", "TestBeaconButtonClickPacketSelectsEffect"},
	},
	{
		constName: "PlayServerboundPacketIDSetCarriedItem", id: 0x34, stage: "play",
		parse: "ParseSetCarriedItem", handler: "server.handleSetCarriedItem", completeness: "full",
		note:       "快捷栏槽位 0–8，越界拒绝。",
		verifiedBy: []string{"TestParseSetCarriedItem"},
	},
	{
		constName: "PlayServerboundPacketIDSetCreativeSlot", id: 0x37, stage: "play",
		parse: "ParseSetCreativeSlot", handler: "server.handleSetCreativeSlot", completeness: "partial",
		note: "槽位、数量、物品 ID 与可安全解析的数据组件已解析；带无法安全解析的组件或" +
			"removed-components 的堆栈整体拒绝（不静默降级为默认物品），因此带附魔/耐久等组件的" +
			"创造模式物品无法通过该包设置，记为已知限制。",
		verifiedBy: []string{"TestParseSetCreativeSlot", "TestServerboundLayoutAllocationLimits"},
	},
	{
		constName: "PlayServerboundPacketIDSignUpdate", id: 0x3B, stage: "play",
		parse: "ParseSignUpdate", handler: "server.handleSignUpdate", completeness: "full",
		note:       "BlockPos（打包 int64）、isFrontText 布尔、4 行各 ≤384 个 UTF-16 code unit（readUtf(384)）；四行之后拒绝尾随字节。提交时服务端另行校验编辑者 UUID、蜡封与交互距离（见 handleSignUpdate）。",
		verifiedBy: []string{"TestF31SignParseSignUpdateLayout"},
	},
	{
		constName: "PlayServerboundPacketIDSwingArm", id: 0x3C, stage: "play",
		parse: "ParseSwingArm", handler: "server.broadcastSwing", completeness: "full",
		note: "hand 字段解析并校验 0/1；广播按 hand 保留手臂：主手 → Animate 动画 0，" +
			"副手 → Animate 动画 3（server.broadcastSwing 与测试均覆盖两种 hand）。",
		verifiedBy: []string{"TestParseSwingArm", "TestServerboundLayoutSwingArmHand", "TestSwingArmOffHandBroadcastsOffhandAnimation"},
	},
	{
		constName: "PlayServerboundPacketIDSpectate", id: 0x3D, stage: "play",
		parse: "ParseSpectate", handler: "session.handleSpectate → server.findSpectateTarget", completeness: "partial",
		note: "16 字节目标 UUID；仅旁观模式生效，目标按 UUID 在在线玩家/生物/载具中解析，找不到静默忽略。" +
			"原版 ServerLevel.getEntity(UUID) 还能命中掉落物、箭矢、展示实体等，gmcs 只覆盖旁观菜单实际会发送的实体类别。",
		verifiedBy: []string{"TestF35ProtoParseSpectate", "TestF35ProtoSpectateTargetValidation"},
	},
	{
		constName: "PlayServerboundPacketIDUseItemOn", id: 0x3F, stage: "play",
		parse: "ParseUseItemOn", handler: "server.handleUseItemOn", completeness: "full",
		note:       "手、方块位置、面、光标坐标、inside_block、sequence 全部解析；world_border_hit 读入后丢弃（放置判定以服务端权威状态为准）。",
		verifiedBy: []string{"TestParseUseItemOn"},
	},
	{
		constName: "PlayServerboundPacketIDUseItem", id: 0x40, stage: "play",
		parse: "ParseUseItem", handler: "server.handleUseItem（+ markBlockChangedAck）", completeness: "partial",
		note: "hand（0/1 校验并选择主/副手槽位）、sequence 与 rotation 全部解析；sequence 接入 " +
			"Block Changed Ack，yaw/pitch 解析后不参与服务端判定（没有对应校验路径）。",
		verifiedBy: []string{"TestParseUseItem"},
	},
	{
		constName: "PlayServerboundPacketIDCustomClickAction", id: 0x41, stage: "play",
		parse: "ParseCustomClickAction", handler: "server.handleCustomClickAction", completeness: "full",
		note:       "解析自定义点击动作 Identifier 与可选匿名 NBT 载荷，并路由至 Dialogs 处理入口。",
		verifiedBy: []string{"TestDialogPacketsEncodeAndDecode"},
	},
}

// serverboundConstantIDs 引用真实常量，用于断言表中 id 与常量声明一致。
var serverboundConstantIDs = map[string]int32{
	"ConfigPacketIDClientInformation":                  ConfigPacketIDClientInformation,
	"ConfigPacketIDFinishConfiguration":                ConfigPacketIDFinishConfiguration,
	"ConfigPacketIDKeepAlive":                          ConfigPacketIDKeepAlive,
	"ConfigPacketIDPong":                               ConfigPacketIDPong,
	"ConfigServerboundPacketIDKnownPacks":              ConfigServerboundPacketIDKnownPacks,
	"ConfigServerboundPacketIDCookieResponse":          ConfigServerboundPacketIDCookieResponse,
	"ConfigServerboundPacketIDPluginMessage":           ConfigServerboundPacketIDPluginMessage,
	"ConfigServerboundPacketIDAcceptCodeOfConduct":     ConfigServerboundPacketIDAcceptCodeOfConduct,
	"LoginPacketIDStart":                               LoginPacketIDStart,
	"LoginServerboundPacketIDEncryptionResponse":       LoginServerboundPacketIDEncryptionResponse,
	"LoginServerboundPacketIDCustomQueryAnswer":        LoginServerboundPacketIDCustomQueryAnswer,
	"LoginServerboundPacketIDAcknowledged":             LoginServerboundPacketIDAcknowledged,
	"PlayServerboundPacketIDConfirmTeleportation":      PlayServerboundPacketIDConfirmTeleportation,
	"PlayServerboundPacketIDQueryBlockNBT":             PlayServerboundPacketIDQueryBlockNBT,
	"PlayServerboundPacketIDBundleItemSelected":        PlayServerboundPacketIDBundleItemSelected,
	"PlayServerboundPacketIDSetDifficulty":             PlayServerboundPacketIDSetDifficulty,
	"PlayServerboundPacketIDChangeGameMode":            PlayServerboundPacketIDChangeGameMode,
	"PlayServerboundPacketIDChatAck":                   PlayServerboundPacketIDChatAck,
	"PlayServerboundPacketIDChatCommand":               PlayServerboundPacketIDChatCommand,
	"PlayServerboundPacketIDChatCommandSigned":         PlayServerboundPacketIDChatCommandSigned,
	"PlayServerboundPacketIDChatMessage":               PlayServerboundPacketIDChatMessage,
	"PlayServerboundPacketIDChatSessionUpdate":         PlayServerboundPacketIDChatSessionUpdate,
	"PlayServerboundPacketIDChunkBatchReceived":        PlayServerboundPacketIDChunkBatchReceived,
	"PlayServerboundPacketIDClientCommand":             PlayServerboundPacketIDClientCommand,
	"PlayServerboundPacketIDClientTickEnd":             PlayServerboundPacketIDClientTickEnd,
	"PlayServerboundPacketIDClientInformation":         PlayServerboundPacketIDClientInformation,
	"PlayServerboundPacketIDTabComplete":               PlayServerboundPacketIDTabComplete,
	"PlayServerboundPacketIDConfigurationAcknowledged": PlayServerboundPacketIDConfigurationAcknowledged,
	"PlayServerboundPacketIDContainerButtonClick":      PlayServerboundPacketIDContainerButtonClick,
	"PlayServerboundPacketIDContainerClick":            PlayServerboundPacketIDContainerClick,
	"PlayServerboundPacketIDContainerClose":            PlayServerboundPacketIDContainerClose,
	"PlayServerboundPacketIDSetSlotState":              PlayServerboundPacketIDSetSlotState,
	"PlayServerboundPacketIDCookieResponse":            PlayServerboundPacketIDCookieResponse,
	"PlayServerboundPacketIDCustomPayload":             PlayServerboundPacketIDCustomPayload,
	"PlayServerboundPacketIDQueryEntityNBT":            PlayServerboundPacketIDQueryEntityNBT,
	"PlayServerboundPacketIDInteract":                  PlayServerboundPacketIDInteract,
	"PlayServerboundPacketIDKeepAlive":                 PlayServerboundPacketIDKeepAlive,
	"PlayServerboundPacketIDLockDifficulty":            PlayServerboundPacketIDLockDifficulty,
	"PlayServerboundPacketIDPlayerPosition":            PlayServerboundPacketIDPlayerPosition,
	"PlayServerboundPacketIDPlayerPositionRotation":    PlayServerboundPacketIDPlayerPositionRotation,
	"PlayServerboundPacketIDPlayerRotation":            PlayServerboundPacketIDPlayerRotation,
	"PlayServerboundPacketIDPlayerMovementFlags":       PlayServerboundPacketIDPlayerMovementFlags,
	"PlayServerboundPacketIDMoveVehicle":               PlayServerboundPacketIDMoveVehicle,
	"PlayServerboundPacketIDPaddleBoat":                PlayServerboundPacketIDPaddleBoat,
	"PlayServerboundPacketIDPickItemFromBlock":         PlayServerboundPacketIDPickItemFromBlock,
	"PlayServerboundPacketIDPickItemFromEntity":        PlayServerboundPacketIDPickItemFromEntity,
	"PlayServerboundPacketIDPingRequest":               PlayServerboundPacketIDPingRequest,
	"PlayServerboundPacketIDPlaceRecipe":               PlayServerboundPacketIDPlaceRecipe,
	"PlayServerboundPacketIDPlayerAbilities":           PlayServerboundPacketIDPlayerAbilities,
	"PlayServerboundPacketIDPlayerAction":              PlayServerboundPacketIDPlayerAction,
	"PlayServerboundPacketIDPlayerInput":               PlayServerboundPacketIDPlayerInput,
	"PlayServerboundPacketIDPlayerLoaded":              PlayServerboundPacketIDPlayerLoaded,
	"PlayServerboundPacketIDPong":                      PlayServerboundPacketIDPong,
	"PlayServerboundPacketIDRecipeBookChangeSettings":  PlayServerboundPacketIDRecipeBookChangeSettings,
	"PlayServerboundPacketIDRecipeBookSeenRecipe":      PlayServerboundPacketIDRecipeBookSeenRecipe,
	"PlayServerboundPacketIDRenameItem":                PlayServerboundPacketIDRenameItem,
	"PlayServerboundPacketIDAdvancementTab":            PlayServerboundPacketIDAdvancementTab,
	"PlayServerboundPacketIDSelectTrade":               PlayServerboundPacketIDSelectTrade,
	"PlayServerboundPacketIDSetBeacon":                 PlayServerboundPacketIDSetBeacon,
	"PlayServerboundPacketIDSetCarriedItem":            PlayServerboundPacketIDSetCarriedItem,
	"PlayServerboundPacketIDSetCreativeSlot":           PlayServerboundPacketIDSetCreativeSlot,
	"PlayServerboundPacketIDSignUpdate":                PlayServerboundPacketIDSignUpdate,
	"PlayServerboundPacketIDSwingArm":                  PlayServerboundPacketIDSwingArm,
	"PlayServerboundPacketIDSpectate":                  PlayServerboundPacketIDSpectate,
	"PlayServerboundPacketIDUseItemOn":                 PlayServerboundPacketIDUseItemOn,
	"PlayServerboundPacketIDUseItem":                   PlayServerboundPacketIDUseItem,
	"PlayServerboundPacketIDCustomClickAction":         PlayServerboundPacketIDCustomClickAction,
}

// TestServerboundAuditTableMatchesConstants 断言清单与常量声明一一对应：
// 每个名字含 "Serverbound" 的包 ID 常量都在表里，表里的每一行都引用真实常量，
// 且 id 与常量值一致。
func TestServerboundAuditTableMatchesConstants(t *testing.T) {
	declared := declaredServerboundIDs(t)
	t.Logf("清单 %d 行，internal/protocol 声明 %d 个名字含 Serverbound 的包 ID 常量", len(serverboundPackets), len(declared))

	rows := make(map[string]serverboundPacket, len(serverboundPackets))
	for _, row := range serverboundPackets {
		if _, dup := rows[row.constName]; dup {
			t.Fatalf("清单中 %s 重复出现", row.constName)
		}
		rows[row.constName] = row

		value, ok := serverboundConstantIDs[row.constName]
		if !ok {
			t.Fatalf("%s 没有在 serverboundConstantIDs 中引用真实常量", row.constName)
		}
		if value != row.id {
			t.Fatalf("%s 表中 id=%#x，常量值=%#x", row.constName, row.id, value)
		}
		switch row.completeness {
		case "full", "partial", "ignored":
		default:
			t.Fatalf("%s 的 completeness=%q 非法（只允许 full/partial/ignored）", row.constName, row.completeness)
		}
		switch row.stage {
		case "login", "config", "play":
		default:
			t.Fatalf("%s 的 stage=%q 非法", row.constName, row.stage)
		}
	}

	for name, value := range serverboundConstantIDs {
		if _, ok := rows[name]; !ok {
			t.Fatalf("serverboundConstantIDs 中的 %s 未出现在清单里", name)
		}
		// 名字含 "Serverbound" 的常量由下面的 AST 扫描逐行核对；其余阶段常量
		// （配置/登录）名字不含该词，靠这里的 map 引用常量本身完成编译期校对。
		if declaredValue, ok := declared[name]; ok && declaredValue != value {
			t.Fatalf("%s 常量值=%#x，映射表=%#x", name, declaredValue, value)
		}
	}
	for name, value := range declared {
		row, ok := rows[name]
		if !ok {
			t.Fatalf("protocol 声明了 serverbound 常量 %s (%#x) 但清单没有记录", name, value)
		}
		if row.id != value {
			t.Fatalf("%s 表中 id=%#x，声明值=%#x", name, row.id, value)
		}
	}
}

// TestServerboundAuditDispatchCoverage 断言未标记 ignored 的行确实有分发处理点：
// 解析函数被 internal/server 的非测试代码调用；play 阶段的包出现在
// session_play.go 的 switch case 中，config 阶段出现在 session_lifecycle.go 中。
func TestServerboundAuditDispatchCoverage(t *testing.T) {
	playCases := switchCaseConstants(t, filepath.Join("..", "server", "session_play.go"))
	configCases := switchCaseConstants(t, filepath.Join("..", "server", "session_lifecycle.go"))
	parsed := calledProtocolFunctions(t, filepath.Join("..", "server"))

	for _, row := range serverboundPackets {
		if row.completeness == "ignored" {
			if row.handler != "" {
				t.Fatalf("ignored 行 %s 不应声明处理函数（声明为 %q）", row.constName, row.handler)
			}
			continue
		}
		if row.handler == "" {
			t.Fatalf("%s 未标记 ignored 但没有处理函数", row.constName)
		}
		if row.parse == "" {
			t.Fatalf("%s 未标记 ignored 但没有解析函数", row.constName)
		}
		if !parsed[row.parse] {
			t.Fatalf("%s 的解析函数 protocol.%s 没有被 internal/server 的非测试代码调用", row.constName, row.parse)
		}
		switch row.stage {
		case "play":
			if !playCases[row.constName] {
				t.Fatalf("%s 是 play 阶段包，但 session_play.go 的 switch 没有该 case", row.constName)
			}
		case "config":
			if !configCases[row.constName] {
				t.Fatalf("%s 是 config 阶段包，但 session_lifecycle.go 的 switch 没有该 case", row.constName)
			}
		}
	}
}

// TestServerboundAuditIgnoredRowsDocumented 断言 ignored 行都写清了可安全忽略的原因。
func TestServerboundAuditIgnoredRowsDocumented(t *testing.T) {
	ignored := 0
	for _, row := range serverboundPackets {
		if row.completeness != "ignored" {
			continue
		}
		ignored++
		if len([]rune(row.note)) < 30 {
			t.Fatalf("ignored 行 %s 的说明过短，必须写清为何可以安全忽略：%q", row.constName, row.note)
		}
	}
	if ignored == 0 {
		t.Fatal("清单里应当有明确忽略的包（例如 Client Tick End）；请检查表是否被误删")
	}
}

// TestServerboundAuditPartialRowsExplained 断言 partial 行说明了缺失/未使用的字段。
func TestServerboundAuditPartialRowsExplained(t *testing.T) {
	partial := 0
	for _, row := range serverboundPackets {
		if row.completeness != "partial" {
			continue
		}
		partial++
		if len([]rune(row.note)) < 20 {
			t.Fatalf("partial 行 %s 必须说明未解析/未使用字段与原因：%q", row.constName, row.note)
		}
	}
	if partial == 0 {
		t.Fatal("清单里应当有 partial 行（例如带签名的命令/窗口点击）；请检查表是否被误删")
	}
}

// TestServerboundAuditVerifiedByTestsExist 断言每一行的依据测试都真实存在。
func TestServerboundAuditVerifiedByTestsExist(t *testing.T) {
	tests := make(map[string]string)
	addTests := func(dir string) {
		files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
		if err != nil {
			t.Fatalf("扫描 %s 失败：%v", dir, err)
		}
		for _, path := range files {
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatalf("解析 %s 失败：%v", path, err)
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
					continue
				}
				tests[fn.Name.Name] = path
			}
		}
	}
	addTests(".")
	addTests(filepath.Join("..", "server"))

	for _, row := range serverboundPackets {
		if len(row.verifiedBy) == 0 {
			t.Fatalf("%s 没有记录任何依据测试", row.constName)
		}
		for _, name := range row.verifiedBy {
			if _, ok := tests[name]; !ok {
				t.Fatalf("%s 的依据测试 %s 不存在于 internal/protocol 或 internal/server 的 *_test.go", row.constName, name)
			}
		}
	}
}

// declaredServerboundIDs 用 go/ast 收集 internal/protocol 非测试文件里名字含
// "Serverbound" 的常量及其整数值。
func declaredServerboundIDs(t *testing.T) map[string]int32 {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("扫描 internal/protocol 失败：%v", err)
	}
	declared := make(map[string]int32)
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", path, err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range value.Names {
					if !strings.Contains(name.Name, "Serverbound") {
						continue
					}
					if i >= len(value.Values) {
						t.Fatalf("%s 是隐式赋值的常量，审计需要显式整数字面量", name.Name)
					}
					lit, ok := value.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.INT {
						t.Fatalf("%s 的常量值不是整数字面量", name.Name)
					}
					parsed, err := strconv.ParseInt(lit.Value, 0, 32)
					if err != nil {
						t.Fatalf("%s 的常量值 %q 无法解析：%v", name.Name, lit.Value, err)
					}
					declared[name.Name] = int32(parsed)
				}
			}
		}
	}
	if len(declared) == 0 {
		t.Fatal("没有在 internal/protocol 找到任何 serverbound 包 ID 常量")
	}
	return declared
}

// switchCaseConstants 收集文件中所有 switch case 标签引用的
// protocol.<常量名>，返回常量名集合。
func switchCaseConstants(t *testing.T, path string) map[string]bool {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("解析 %s 失败：%v", path, err)
	}
	found := make(map[string]bool)
	ast.Inspect(file, func(node ast.Node) bool {
		clause, ok := node.(*ast.CaseClause)
		if !ok {
			return true
		}
		for _, expr := range clause.List {
			selector, ok := expr.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			pkg, ok := selector.X.(*ast.Ident)
			if ok && pkg.Name == "protocol" {
				found[selector.Sel.Name] = true
			}
		}
		return true
	})
	if len(found) == 0 {
		t.Fatalf("%s 中没有找到任何 switch case 标签", path)
	}
	return found
}

// calledProtocolFunctions 收集目录内非测试代码里调用的 protocol.<函数名>。
func calledProtocolFunctions(t *testing.T, dir string) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("扫描 %s 失败：%v", dir, err)
	}
	called := make(map[string]bool)
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", path, err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := selector.X.(*ast.Ident)
			if ok && pkg.Name == "protocol" {
				called[selector.Sel.Name] = true
			}
			return true
		})
	}
	if len(called) == 0 {
		t.Fatalf("%s 中没有找到任何 protocol.<函数> 调用", dir)
	}
	return called
}

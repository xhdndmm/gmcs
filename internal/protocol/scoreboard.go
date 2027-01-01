//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 1.21.11 客户端记分板包。ID 由官方 GameProtocols 顺序核对：
// Set Display Objective 0x60、Set Objective 0x68、Set Score 0x6C、
// Reset Score 0x4D。
const (
	PlayPacketIDSetDisplayObjective = 0x60
	PlayPacketIDSetObjective        = 0x68
	PlayPacketIDSetScore            = 0x6C
	PlayPacketIDResetScore          = 0x4D

	// 显示槽顺序来自官方 DisplaySlot 枚举。
	ScoreboardSlotList      = 0
	ScoreboardSlotSidebar   = 1
	ScoreboardSlotBelowName = 2
	// 3..18 是 sidebar.team.<color>，顺序为 ChatFormatting 颜色顺序。
	ScoreboardSlotTeamBlack       = 3
	ScoreboardSlotTeamDarkBlue    = 4
	ScoreboardSlotTeamDarkGreen   = 5
	ScoreboardSlotTeamDarkAqua    = 6
	ScoreboardSlotTeamDarkRed     = 7
	ScoreboardSlotTeamDarkPurple  = 8
	ScoreboardSlotTeamGold        = 9
	ScoreboardSlotTeamGray        = 10
	ScoreboardSlotTeamDarkGray    = 11
	ScoreboardSlotTeamBlue        = 12
	ScoreboardSlotTeamGreen       = 13
	ScoreboardSlotTeamAqua        = 14
	ScoreboardSlotTeamRed         = 15
	ScoreboardSlotTeamLightPurple = 16
	ScoreboardSlotTeamYellow      = 17
	ScoreboardSlotTeamWhite       = 18

	// Objective method：0 add、1 remove、2 change。
	ObjectiveMethodAdd    = 0
	ObjectiveMethodRemove = 1
	ObjectiveMethodChange = 2
)

// EncodeSetObjective 编码 Set Objective，渲染类型固定为 integer。
func EncodeSetObjective(name, display string, method byte) []byte {
	return EncodeSetObjectiveWithRenderType(name, display, method, 0)
}

// EncodeSetObjectiveWithRenderType 编码 Set Objective。renderType 0=integer、
// 1=hearts；可选 number format 为首选格式，客户端在缺失时使用默认格式。
func EncodeSetObjectiveWithRenderType(name, display string, method byte, renderType int32) []byte {
	size := 1 + varIntLen(int32(len(name))) + len(name) + 1
	includeDisplay := method == ObjectiveMethodAdd || method == ObjectiveMethodChange
	if includeDisplay {
		if len(display) > 0xFFFF {
			display = truncateUTF8(display, 0xFFFF)
		}
		size += 3 + len(display) + varIntLen(renderType) + 1
	}
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDSetObjective))
	packet = AppendString(packet, name)
	packet = append(packet, method)
	if includeDisplay {
		packet = append(packet, nbtTagString, byte(len(display)>>8), byte(len(display)))
		packet = append(packet, display...)
		packet = AppendVarInt(packet, renderType)
		packet = AppendBool(packet, false) // Optional number format
	}
	return packet
}

// EncodeSetObjectiveWithRenderTypeComponent 与
// EncodeSetObjectiveWithRenderType 相同，但显示名使用已经编码好的文本组件
// （网络 NBT），用于 /scoreboard objectives add ... {"text":"Test Score"}
// 这类 JSON 文本组件显示名。
func EncodeSetObjectiveWithRenderTypeComponent(name string, display []byte, method byte, renderType int32) []byte {
	size := 1 + varIntLen(int32(len(name))) + len(name) + 1
	includeDisplay := method == ObjectiveMethodAdd || method == ObjectiveMethodChange
	if includeDisplay {
		size += len(display) + varIntLen(renderType) + 1
	}
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDSetObjective))
	packet = AppendString(packet, name)
	packet = append(packet, method)
	if includeDisplay {
		packet = append(packet, display...)
		packet = AppendVarInt(packet, renderType)
		packet = AppendBool(packet, false) // Optional number format
	}
	return packet
}

// EncodeSetDisplayObjective 编码 Set Display Objective。
func EncodeSetDisplayObjective(slot int32, objective string) []byte {
	size := 1 + varIntLen(slot) + varIntLen(int32(len(objective))) + len(objective)
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDSetDisplayObjective))
	packet = AppendVarInt(packet, slot)
	return AppendString(packet, objective)
}

// EncodeSetScore 编码 Set Score；不发送可选显示名与数字格式。
func EncodeSetScore(owner, objective string, score int32) []byte {
	size := 1 + varIntLen(int32(len(owner))) + len(owner) +
		varIntLen(int32(len(objective))) + len(objective) +
		varIntLen(score) + 2
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDSetScore))
	packet = AppendString(packet, owner)
	packet = AppendString(packet, objective)
	packet = AppendVarInt(packet, score)
	packet = AppendBool(packet, false) // Optional display component
	packet = AppendBool(packet, false) // Optional number format
	return packet
}

// EncodeResetScore 编码 Reset Score；hasObjective=false 表示清除该目标的
// 所有记分项。
func EncodeResetScore(owner, objective string, hasObjective bool) []byte {
	size := 1 + varIntLen(int32(len(owner))) + len(owner) + 1
	if hasObjective {
		size += varIntLen(int32(len(objective))) + len(objective)
	}
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDResetScore))
	packet = AppendString(packet, owner)
	packet = AppendBool(packet, hasObjective)
	if hasObjective {
		packet = AppendString(packet, objective)
	}
	return packet
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 1.21.11 客户端 Set Player Team 包（GameProtocols 中 set_player_team = 0x6B）。
// 参数顺序按 ClientboundSetPlayerTeamPacket.Parameters 编码：
// display name、options byte、nametag visibility byte、collision rule byte、
// color VarInt、prefix、suffix。method 0/3/4 末尾带玩家名列表。
const (
	PlayPacketIDSetPlayerTeam = 0x6B

	TeamMethodAdd    = 0
	TeamMethodRemove = 1
	TeamMethodChange = 2
	TeamMethodJoin   = 3
	TeamMethodLeave  = 4

	// TeamOptionFriendlyFire / TeamOptionSeeFriendlyInvisibles 对应
	// PlayerTeam.packOptions 的 bit 0/1。
	TeamOptionFriendlyFire          = 1
	TeamOptionSeeFriendlyInvisibles = 2
)

// TeamParameters 是 Set Player Team 的可选队伍参数。
type TeamParameters struct {
	DisplayName       string
	Options           byte
	NametagVisibility byte
	CollisionRule     byte
	Color             int32
	Prefix            string
	Suffix            string
}

// EncodeSetPlayerTeam 编码 Set Player Team。players 只在 method 为
// add/join/leave 时写出。
func EncodeSetPlayerTeam(name string, method byte, parameters TeamParameters, players []string) []byte {
	size := 1 + varIntLen(int32(len(name))) + len(name) + 1
	if method == TeamMethodAdd || method == TeamMethodChange {
		displayLen := len(parameters.DisplayName)
		if displayLen > 0xFFFF {
			displayLen = 0xFFFF
		}
		prefixLen := len(parameters.Prefix)
		if prefixLen > 0xFFFF {
			prefixLen = 0xFFFF
		}
		suffixLen := len(parameters.Suffix)
		if suffixLen > 0xFFFF {
			suffixLen = 0xFFFF
		}
		size += (3 + displayLen) + 3 + varIntLen(parameters.Color) + (3 + prefixLen) + (3 + suffixLen)
	}
	if method == TeamMethodAdd || method == TeamMethodJoin || method == TeamMethodLeave {
		size += varIntLen(int32(len(players)))
		for _, player := range players {
			size += varIntLen(int32(len(player))) + len(player)
		}
	}
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDSetPlayerTeam)
	packet = AppendString(packet, name)
	packet = append(packet, method)
	if method == TeamMethodAdd || method == TeamMethodChange {
		packet = AppendNBTString(packet, parameters.DisplayName)
		packet = append(packet, parameters.Options)
		packet = append(packet, parameters.NametagVisibility)
		packet = append(packet, parameters.CollisionRule)
		packet = AppendVarInt(packet, parameters.Color)
		packet = AppendNBTString(packet, parameters.Prefix)
		packet = AppendNBTString(packet, parameters.Suffix)
	}
	if method == TeamMethodAdd || method == TeamMethodJoin || method == TeamMethodLeave {
		packet = AppendVarInt(packet, int32(len(players)))
		for _, player := range players {
			packet = AppendString(packet, player)
		}
	}
	return packet
}

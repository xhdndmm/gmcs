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
	includeParams := method == TeamMethodAdd || method == TeamMethodChange
	includePlayers := method == TeamMethodAdd || method == TeamMethodJoin || method == TeamMethodLeave
	displayName := parameters.DisplayName
	prefix := parameters.Prefix
	suffix := parameters.Suffix
	if includeParams {
		if len(displayName) > 0xFFFF {
			displayName = truncateUTF8(displayName, 0xFFFF)
		}
		if len(prefix) > 0xFFFF {
			prefix = truncateUTF8(prefix, 0xFFFF)
		}
		if len(suffix) > 0xFFFF {
			suffix = truncateUTF8(suffix, 0xFFFF)
		}
		size += (3 + len(displayName)) + 3 + varIntLen(parameters.Color) + (3 + len(prefix)) + (3 + len(suffix))
	}
	if includePlayers {
		size += varIntLen(int32(len(players)))
		for _, player := range players {
			size += varIntLen(int32(len(player))) + len(player)
		}
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDSetPlayerTeam
	off := r1501PutString(packet, 1, name)
	packet[off] = method
	off++
	if includeParams {
		off = r1501PutNBTString(packet, off, displayName)
		packet[off] = parameters.Options
		packet[off+1] = parameters.NametagVisibility
		packet[off+2] = parameters.CollisionRule
		off += 3
		off = r1501PutVarInt(packet, off, parameters.Color)
		off = r1501PutNBTString(packet, off, prefix)
		off = r1501PutNBTString(packet, off, suffix)
	}
	if includePlayers {
		off = r1501PutVarInt(packet, off, int32(len(players)))
		for _, player := range players {
			off = r1501PutString(packet, off, player)
		}
	}
	return packet
}

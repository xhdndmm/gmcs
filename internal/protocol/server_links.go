//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 1.21.11（协议 774）Server Links 的包 ID。
//
// 官方类：ClientboundServerLinksPacket。配置阶段与 Play 阶段的字段布局相同，
// 仅包 ID 不同。每个条目是 Either<KnownLinkType, Component>（bool 选择分支）
// + URL 字符串：
//   - 已知类型：true + VarInt（KnownLinkType 的 id）；
//   - 自定义名称：false + 网络 NBT 文本组件 + URL。
const (
	// ConfigPacketIDServerLinks 是配置阶段的 Server Links（clientbound）。
	ConfigPacketIDServerLinks = 0x10
	// PlayPacketIDServerLinks 是 Play 阶段的 Server Links（clientbound）。
	PlayPacketIDServerLinks = 0x87
)

// ServerLinkCustomType 表示 ServerLink 使用 Label 自定义名称而不是已知类型。
const ServerLinkCustomType int32 = -1

// 原版 ServerLinks.KnownLinkType 的 id（反编译 1.21.11 的枚举声明顺序）。
const (
	ServerLinkBugReport           int32 = 0
	ServerLinkCommunityGuidelines int32 = 1
	ServerLinkSupport             int32 = 2
	ServerLinkStatus              int32 = 3
	ServerLinkFeedback            int32 = 4
	ServerLinkCommunity           int32 = 5
	ServerLinkWebsite             int32 = 6
	ServerLinkForums              int32 = 7
	ServerLinkNews                int32 = 8
	ServerLinkAnnouncements       int32 = 9
)

// ServerLink 是一条服务器链接。
//
// KnownType >= 0 时使用已知类型（客户端本地化显示名称，Label 忽略）；
// KnownType == ServerLinkCustomType 时使用 Label 作为文本组件内容。
// URL 是客户端点击后打开的地址。
type ServerLink struct {
	KnownType int32
	Label     string
	URL       string
}

// EncodeServerLinks 编码 Play 阶段的 Server Links 包。
func EncodeServerLinks(links []ServerLink) []byte {
	return encodeServerLinks(PlayPacketIDServerLinks, links)
}

// EncodeConfigurationServerLinks 编码配置阶段的 Server Links 包。
// 字段布局与 Play 阶段相同，仅包 ID 不同。
func EncodeConfigurationServerLinks(links []ServerLink) []byte {
	return encodeServerLinks(ConfigPacketIDServerLinks, links)
}

func encodeServerLinks(packetID int32, links []ServerLink) []byte {
	if len(links) == 0 {
		if packetID < 0x80 {
			return []byte{byte(packetID), 0x00}
		}
		packet := make([]byte, 0, varIntLen(packetID)+1)
		packet = AppendVarInt(packet, packetID)
		return append(packet, 0x00)
	}
	size := varIntLen(packetID) + varIntLen(int32(len(links)))
	for i := range links {
		link := &links[i]
		if link.KnownType >= 0 {
			if link.KnownType < 0x80 {
				size += 2
			} else {
				size += 1 + varIntLen(link.KnownType)
			}
		} else {
			labelLen := len(link.Label)
			if labelLen > 0xFFFF {
				labelLen = 0xFFFF
			}
			size += 1 + 1 + 2 + labelLen
		}
		size += varIntLen(int32(len(link.URL))) + len(link.URL)
	}
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, packetID)
	packet = AppendVarInt(packet, int32(len(links)))
	for i := range links {
		link := &links[i]
		if link.KnownType >= 0 {
			if link.KnownType < 0x80 {
				packet = append(packet, 0x01, byte(link.KnownType))
			} else {
				packet = append(packet, 0x01) // Either.left：已知类型
				packet = AppendVarInt(packet, link.KnownType)
			}
		} else {
			packet = append(packet, 0x00) // Either.right：自定义文本组件
			packet = AppendNBTString(packet, link.Label)
		}
		packet = AppendString(packet, link.URL)
	}
	return packet
}

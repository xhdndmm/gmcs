//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"net/url"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// serverLinkTypeIDs 把配置名映射到原版 ServerLinks.KnownLinkType 的 id。
// 名称与反编译枚举一致（小写）；客户端据此显示本地化名称。
var serverLinkTypeIDs = map[string]int32{
	"bug_report":           protocol.ServerLinkBugReport,
	"community_guidelines": protocol.ServerLinkCommunityGuidelines,
	"support":              protocol.ServerLinkSupport,
	"status":               protocol.ServerLinkStatus,
	"feedback":             protocol.ServerLinkFeedback,
	"community":            protocol.ServerLinkCommunity,
	"website":              protocol.ServerLinkWebsite,
	"forums":               protocol.ServerLinkForums,
	"news":                 protocol.ServerLinkNews,
	"announcements":        protocol.ServerLinkAnnouncements,
}

const (
	maxServerLinks        = 64
	maxServerLinkLabelLen = 256
	maxServerLinkURLLen   = 2048
)

// serverLinkEntries 把配置转换为协议层条目。未知类型与空字段返回错误：
// 配置错误应在启动时暴露，而不是向客户端发送无法解析的 Server Links。
func serverLinkEntries(links []config.ServerLink) ([]protocol.ServerLink, error) {
	if len(links) == 0 {
		return nil, nil
	}
	if len(links) > maxServerLinks {
		return nil, fmt.Errorf("server_links: too many links (%d > %d)", len(links), maxServerLinks)
	}
	entries := make([]protocol.ServerLink, 0, len(links))
	for i, link := range links {
		entry := protocol.ServerLink{URL: link.URL}
		switch {
		case link.Type == "" && link.Label == "":
			return nil, fmt.Errorf("server_links[%d]: type or label is required", i)
		case link.Type == "":
			if len(link.Label) > maxServerLinkLabelLen || hasControlChar(link.Label) {
				return nil, fmt.Errorf("server_links[%d]: invalid label", i)
			}
			entry.KnownType = protocol.ServerLinkCustomType
			entry.Label = link.Label
		default:
			typeID, ok := serverLinkTypeIDs[link.Type]
			if !ok {
				return nil, fmt.Errorf("server_links[%d]: unknown type %q", i, link.Type)
			}
			entry.KnownType = typeID
		}
		if entry.URL == "" {
			return nil, fmt.Errorf("server_links[%d]: URL is required", i)
		}
		if len(entry.URL) > maxServerLinkURLLen || hasControlChar(entry.URL) {
			return nil, fmt.Errorf("server_links[%d]: invalid URL", i)
		}
		parsedURL, err := url.Parse(entry.URL)
		if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
			return nil, fmt.Errorf("server_links[%d]: URL must use http or https with a valid host", i)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// serverLinksPacket 返回 Play 阶段的 Server Links 包；未配置时返回 nil。
func (s *Server) serverLinksPacket() []byte {
	if s == nil || len(s.serverLinks) == 0 {
		return nil
	}
	return protocol.EncodeServerLinks(s.serverLinks)
}

// sendServerLinks 向玩家发送 Play 阶段的 Server Links 包。配置阶段由
// runConfiguration 自动发送；玩家进入世界后修改链接或需要重发时调用。
func (s *Server) sendServerLinks(player *session) {
	if s == nil || player == nil {
		return
	}
	if packet := s.serverLinksPacket(); packet != nil {
		player.tryWrite(packet)
	}
}

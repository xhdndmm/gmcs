//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"

	"gmcs/internal/protocol"
)

// minecraftVersion 是 gmcs 实现的 Minecraft Java Edition 版本。
// 协议号来自配置（默认与 supportedProtocolVersion 一致）。
const minecraftVersion = "1.21.11"

// handleVersionCommand 实现 /version：显示服务端名称、Minecraft 版本与协议号。
func (s *Server) handleVersionCommand(player *session) {
	if s == nil || player == nil {
		return
	}
	name := s.config.VersionName
	if name == "" {
		name = "gmcs"
	}
	protocolVersion := s.config.ProtocolVersion
	if protocolVersion == 0 {
		protocolVersion = supportedProtocolVersion
	}
	var buf [128]byte
	b := append(buf[:0], "服务端："...)
	b = append(b, name...)
	b = append(b, "\nMinecraft 版本："...)
	b = append(b, minecraftVersion...)
	b = append(b, "\n协议号："...)
	b = strconv.AppendInt(b, int64(protocolVersion), 10)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

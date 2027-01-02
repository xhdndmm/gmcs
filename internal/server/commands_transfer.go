//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"

	"gmcs/internal/protocol"
)

// transferDefaultPort 是 /transfer 未指定端口时的默认值（与原版一致）。
const transferDefaultPort = 25565

func r2007ParsePort(s string) (int, bool) {
	if len(s) == 0 {
		return 0, false
	}
	if s[0] == '+' || len(s) > 5 {
		parsed, err := strconv.Atoi(s)
		if err != nil || parsed < 1 || parsed > 65535 {
			return 0, false
		}
		return parsed, true
	}
	port := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		port = port*10 + int(c-'0')
	}
	if port < 1 || port > 65535 {
		return 0, false
	}
	return port, true
}

// handleTransferCommand 实现 /transfer <host> [port]：向执行命令的玩家发送
// Transfer 包，要求客户端断开当前服务器并连接目标地址。
func (s *Server) handleTransferCommand(player *session, argument string) {
	var fieldBuf [4]string
	fields := r2007FieldsASCII(argument, fieldBuf[:])
	if len(fields) < 1 || len(fields) > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/transfer <主机> [端口]"))
		return
	}
	host := fields[0]
	if len(host) > 255 {
		player.tryWrite(protocol.EncodeSystemChat("主机地址过长（最多 255 字节）。"))
		return
	}
	for i := 0; i < len(host); i++ {
		if host[i] < 0x20 || host[i] == 0x7f {
			player.tryWrite(protocol.EncodeSystemChat("主机地址包含无效控制字符。"))
			return
		}
	}
	port := transferDefaultPort
	if len(fields) == 2 {
		parsed, ok := r2007ParsePort(fields[1])
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("端口无效：" + fields[1] + "（应为 1–65535）"))
			return
		}
		port = parsed
	}
	player.tryWrite(protocol.EncodeTransfer(host, int32(port)))
}

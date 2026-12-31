//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// transferDefaultPort 是 /transfer 未指定端口时的默认值（与原版一致）。
const transferDefaultPort = 25565

// handleTransferCommand 实现 /transfer <host> [port]：向执行命令的玩家发送
// Transfer 包，要求客户端断开当前服务器并连接目标地址。
func (s *Server) handleTransferCommand(player *session, argument string) {
	fields := strings.Fields(argument)
	if len(fields) < 1 || len(fields) > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/transfer <主机> [端口]"))
		return
	}
	host := strings.TrimSpace(fields[0])
	if host == "" {
		player.tryWrite(protocol.EncodeSystemChat("主机地址不能为空。"))
		return
	}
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
		parsed, err := strconv.Atoi(fields[1])
		if err != nil || parsed < 1 || parsed > 65535 {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("端口无效：%s（应为 1–65535）", fields[1])))
			return
		}
		port = parsed
	}
	player.tryWrite(protocol.EncodeTransfer(host, int32(port)))
}

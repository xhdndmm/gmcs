//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// decodeTransferPacket 从会话写入的帧中取出唯一的 Transfer 包并解析字段。
func decodeTransferPacket(t *testing.T, data []byte) (host string, port int32) {
	t.Helper()
	packet := []byte(sessionOutputText(t, data))
	id, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("解码包 ID 失败：%v", err)
	}
	if id != protocol.PlayPacketIDTransfer {
		t.Fatalf("包 ID = %#x, want transfer %#x", id, protocol.PlayPacketIDTransfer)
	}
	length, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || length < 0 || offset+n+int(length) > len(packet) {
		t.Fatalf("主机字符串长度无效：len=%d err=%v", length, err)
	}
	offset += n
	host = string(packet[offset : offset+int(length)])
	offset += int(length)
	port, n, err = protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解码端口失败：%v", err)
	}
	if offset+n != len(packet) {
		t.Fatalf("Transfer 包还有 %d 字节剩余", len(packet)-offset-n)
	}
	return host, port
}

// TestTransferCommand 验证 /transfer 的权限、默认/显式端口与参数校验。
func TestTransferCommand(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	instance.players = make(map[[16]byte]*session)
	var buffer bytes.Buffer
	admin := &session{server: instance, writer: &buffer, name: "Admin"}

	instance.handleCommand(admin, "/transfer play.example.com")
	host, port := decodeTransferPacket(t, buffer.Bytes())
	if host != "play.example.com" || port != transferDefaultPort {
		t.Fatalf("transfer = %q:%d, want play.example.com:%d", host, port, transferDefaultPort)
	}

	buffer.Reset()
	instance.handleCommand(admin, "/transfer play.example.com 25566")
	host, port = decodeTransferPacket(t, buffer.Bytes())
	if host != "play.example.com" || port != 25566 {
		t.Fatalf("transfer = %q:%d, want play.example.com:25566", host, port)
	}

	for _, command := range []string{"/transfer", "/transfer play.example.com 0", "/transfer play.example.com 65536", "/transfer play.example.com abc"} {
		buffer.Reset()
		instance.handleCommand(admin, command)
		if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "用法") && !strings.Contains(output, "端口无效") {
			t.Fatalf("%s output = %q", command, output)
		}
	}

	guest := &session{server: instance, writer: &buffer, name: "Guest"}
	buffer.Reset()
	instance.handleCommand(guest, "/transfer play.example.com")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "需要权限等级 3") {
		t.Fatalf("guest /transfer output = %q", output)
	}
	spec, ok := commandByName("transfer")
	if !ok || spec.Level != 3 || spec.Node != "gmcs.command.transfer" {
		t.Fatalf("transfer command spec = %#v, ok = %v", spec, ok)
	}
}

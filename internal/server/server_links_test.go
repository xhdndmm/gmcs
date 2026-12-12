//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// TestServerLinkEntriesValidation 验证配置到协议条目的转换：已知类型、
// 自定义名称与错误输入。
func TestServerLinkEntriesValidation(t *testing.T) {
	entries, err := serverLinkEntries([]config.ServerLink{
		{Type: "bug_report", URL: "https://example.com/bugs"},
		{Label: "Community", URL: "https://example.com/community"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []protocol.ServerLink{
		{KnownType: protocol.ServerLinkBugReport, URL: "https://example.com/bugs"},
		{KnownType: protocol.ServerLinkCustomType, Label: "Community", URL: "https://example.com/community"},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %+v", entries, want)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Fatalf("entries[%d] = %+v, want %+v", i, entries[i], want[i])
		}
	}

	invalid := [][]config.ServerLink{
		{{Type: "unknown", URL: "https://example.com"}},
		{{Label: "No URL"}},
		{{URL: "https://example.com"}},
	}
	for _, links := range invalid {
		if _, err := serverLinkEntries(links); err == nil {
			t.Fatalf("非法 Server Links 配置应返回错误：%+v", links)
		}
	}
}

// TestConfiguredServerLinksConfigurationAndPlay 验证配置的 Server Links 在
// 配置阶段自动发送（joinAt 按 0x10 校验顺序），并且 Play 阶段 API 可重发。
func TestConfiguredServerLinksConfigurationAndPlay(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ServerLinks = []config.ServerLink{
		{Type: "bug_report", URL: "https://example.com/bugs"},
		{Label: "Community", URL: "https://example.com/community"},
	}
	instance, conn := joinServer(t, cfg, "Linked")
	player := findSession(t, instance, "Linked")

	instance.sendServerLinks(player)
	var packet []byte
	for {
		id, payload := readCompressedPacket(t, conn)
		if id == protocol.PlayPacketIDServerLinks {
			packet = payload
			break
		}
	}
	want := protocol.EncodeServerLinks([]protocol.ServerLink{
		{KnownType: protocol.ServerLinkBugReport, URL: "https://example.com/bugs"},
		{KnownType: protocol.ServerLinkCustomType, Label: "Community", URL: "https://example.com/community"},
	})
	if !bytes.Equal(packet, want) {
		t.Fatalf("Play Server Links 包不符\n got=%x\nwant=%x", packet, want)
	}
}

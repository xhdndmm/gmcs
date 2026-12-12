//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"testing"
)

// TestEncodeServerLinksWireFormat 锁定 Server Links 的字节布局：
// VarInt 条目数；已知类型是 bool true + VarInt，自定义名称是 bool false +
// 网络 NBT 文本组件；随后是 URL 字符串。
func TestEncodeServerLinksWireFormat(t *testing.T) {
	links := []ServerLink{
		{KnownType: ServerLinkBugReport, URL: "https://example.com/bugs"},
		{KnownType: ServerLinkCustomType, Label: "Community", URL: "https://example.com/community"},
	}
	got := EncodeServerLinks(links)
	want := AppendVarInt(nil, PlayPacketIDServerLinks)
	want = AppendVarInt(want, 2)
	want = append(want, 1) // Either.left：已知类型
	want = AppendVarInt(want, ServerLinkBugReport)
	want = AppendString(want, "https://example.com/bugs")
	want = append(want, 0) // Either.right：自定义文本组件
	want = AppendNBTString(want, "Community")
	want = AppendString(want, "https://example.com/community")
	if !bytes.Equal(got, want) {
		t.Fatalf("Server Links 编码不符\n got=%x\nwant=%x", got, want)
	}

	configPacket := EncodeConfigurationServerLinks(links)
	if id, _, err := DecodeVarInt(configPacket); err != nil || id != ConfigPacketIDServerLinks {
		t.Fatalf("配置阶段包 ID = %#x (err=%v), want %#x", id, err, ConfigPacketIDServerLinks)
	}
}

// TestEncodeServerLinksEmpty 验证空列表仍写出包 ID 与条目数 0。
func TestEncodeServerLinksEmpty(t *testing.T) {
	packet := EncodeServerLinks(nil)
	want := AppendVarInt(nil, PlayPacketIDServerLinks)
	want = AppendVarInt(want, 0)
	if !bytes.Equal(packet, want) {
		t.Fatalf("空 Server Links = %x, want %x", packet, want)
	}
}

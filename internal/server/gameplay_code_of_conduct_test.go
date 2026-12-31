//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/protocol"
)

func TestCodeOfConductDirAndProtocol(t *testing.T) {
	s := newHopperTestServer(t)

	// 1. 缺失 codeofconduct 目录时视为未启用。
	if text, ok, err := s.codeOfConductForLocale("zh_cn"); err != nil || ok || text != "" {
		t.Fatalf("缺失目录时 = (%q, %v, %v), want empty/false/nil", text, ok, err)
	}

	// 2. 写入多语言行为准则并验证精确匹配与 en_us 回退。
	dir := filepath.Join(s.config.WorldDir, "codeofconduct")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "en_us.txt"), []byte("Be respectful."), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zh_cn.txt"), []byte("请友善交流。"), 0o644); err != nil {
		t.Fatal(err)
	}

	zh, ok, err := s.codeOfConductForLocale("zh-CN")
	if err != nil || !ok || zh != "请友善交流。" {
		t.Fatalf("zh-CN 匹配 = (%q, %v, %v), want 请友善交流。", zh, ok, err)
	}
	fallback, ok, err := s.codeOfConductForLocale("ja_jp")
	if err != nil || !ok || fallback != "Be respectful." {
		t.Fatalf("ja_jp 回退 = (%q, %v, %v), want Be respectful.", fallback, ok, err)
	}

	// 3. 验证配置阶段 Code of Conduct 协议编码与接受包解析。
	pkt := protocol.EncodeCodeOfConduct(zh)
	id, n, err := protocol.DecodeVarInt(pkt)
	if err != nil || id != protocol.ConfigPacketIDCodeOfConduct {
		t.Fatalf("packet id = 0x%X, err=%v, want 0x%X", id, err, protocol.ConfigPacketIDCodeOfConduct)
	}
	strLen, n2, err := protocol.DecodeVarInt(pkt[n:])
	if err != nil || int(strLen) != len(pkt[n+n2:]) {
		t.Fatalf("decoded string len = %d, err=%v, rem=%d", strLen, err, len(pkt[n+n2:]))
	}
	if decoded := string(pkt[n+n2:]); decoded != zh {
		t.Fatalf("decoded text = %q, want %q", decoded, zh)
	}

	accept := protocol.AppendVarInt(nil, protocol.ConfigServerboundPacketIDAcceptCodeOfConduct)
	if err := protocol.ParseAcceptCodeOfConduct(accept); err != nil {
		t.Fatalf("ParseAcceptCodeOfConduct valid: %v", err)
	}
	if err := protocol.ParseAcceptCodeOfConduct(append(accept, 0x01)); err == nil {
		t.Fatalf("ParseAcceptCodeOfConduct trailing byte should fail")
	}
}

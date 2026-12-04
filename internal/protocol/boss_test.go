//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"testing"
)

func decodeBossPrefix(t *testing.T, packet []byte) (id int32, uuid [16]byte, action int32, offset int) {
	t.Helper()
	var err error
	id, offset, err = DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDBossEvent {
		t.Fatalf("包 ID = %d (err=%v), want %d", id, err, PlayPacketIDBossEvent)
	}
	if len(packet)-offset < 16 {
		t.Fatalf("UUID 不足 16 字节")
	}
	copy(uuid[:], packet[offset:offset+16])
	offset += 16
	var size int
	action, size, err = DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析 action: %v", err)
	}
	return id, uuid, action, offset + size
}

// TestEncodeBossBarAdd 验证 Boss Event add 的字段布局（title 为 NBT 文本组件）。
func TestEncodeBossBarAdd(t *testing.T) {
	uuid := [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	packet := EncodeBossBarAddString(uuid, "Wither", 0.75, BossBarColorPurple, BossBarOverlayProgress, BossBarFlagDarkenSky)
	_, gotUUID, action, offset := decodeBossPrefix(t, packet)
	if gotUUID != uuid || action != BossBarActionAdd {
		t.Fatalf("UUID/action = %v/%d, want %v/%d", gotUUID, action, uuid, BossBarActionAdd)
	}
	// 网络 NBT String Tag: tag=8 + u16 长度 + 内容。
	if packet[offset] != 0x08 {
		t.Fatalf("title tag = %#x, want 0x08", packet[offset])
	}
	offset++
	if len(packet)-offset < 2 {
		t.Fatal("title 长度不足")
	}
	titleLen := int(packet[offset])<<8 | int(packet[offset+1])
	offset += 2 + titleLen
	health, offset, err := DecodeFloat32(packet, offset)
	if err != nil || health != 0.75 {
		t.Fatalf("health = %v (err=%v), want 0.75", health, err)
	}
	color, size, err := DecodeVarInt(packet[offset:])
	if err != nil || color != BossBarColorPurple {
		t.Fatalf("color = %d (err=%v), want %d", color, err, BossBarColorPurple)
	}
	offset += size
	overlay, size, err := DecodeVarInt(packet[offset:])
	if err != nil || overlay != BossBarOverlayProgress {
		t.Fatalf("overlay = %d (err=%v), want %d", overlay, err, BossBarOverlayProgress)
	}
	offset += size
	if offset >= len(packet) || packet[offset] != BossBarFlagDarkenSky {
		t.Fatalf("flags = %v, want %d", packet[offset:], BossBarFlagDarkenSky)
	}
	if offset+1 != len(packet) {
		t.Fatalf("包尾多余 %d 字节", len(packet)-offset-1)
	}
}

// TestEncodeBossBarUpdates 验证 remove/health/style/properties/title 的 action 与负载。
func TestEncodeBossBarUpdates(t *testing.T) {
	uuid := [16]byte{9, 8, 7}
	remove := EncodeBossBarRemove(uuid)
	if _, _, action, offset := decodeBossPrefix(t, remove); action != BossBarActionRemove || offset != len(remove) {
		t.Fatalf("remove action=%d offset=%d len=%d", action, offset, len(remove))
	}
	health := EncodeBossBarHealth(uuid, 1.5)
	if _, _, action, offset := decodeBossPrefix(t, health); action != BossBarActionHealth {
		t.Fatalf("health action=%d", action)
	} else if value, _, err := DecodeFloat32(health, offset); err != nil || value != 1 {
		t.Fatalf("health = %v (err=%v), want clamp 1", value, err)
	}
	style := EncodeBossBarStyle(uuid, BossBarColorRed, BossBarOverlayNotched10)
	if _, _, action, offset := decodeBossPrefix(t, style); action != BossBarActionStyle {
		t.Fatalf("style action=%d", action)
	} else if color, size, err := DecodeVarInt(style[offset:]); err != nil || color != BossBarColorRed {
		t.Fatalf("color=%d err=%v", color, err)
	} else if overlay, _, err := DecodeVarInt(style[offset+size:]); err != nil || overlay != BossBarOverlayNotched10 {
		t.Fatalf("overlay=%d err=%v", overlay, err)
	}
	flags := EncodeBossBarProperties(uuid, BossBarFlagPlayBossMusic)
	if _, _, action, offset := decodeBossPrefix(t, flags); action != BossBarActionProperties || flags[offset] != BossBarFlagPlayBossMusic {
		t.Fatalf("properties action=%d flags=%v", action, flags[offset:])
	}
	title := EncodeBossBarTitle(uuid, AppendNBTTranslatable(nil, "entity.minecraft.wither"))
	if _, _, action, offset := decodeBossPrefix(t, title); action != BossBarActionTitle {
		t.Fatalf("title action=%d", action)
	} else if _, err := SkipNBT(title, offset); err != nil {
		t.Fatalf("title NBT: %v", err)
	}
}

// TestEncodeBossBarTitleNBT 验证 translate 标题是合法 Compound，而不是字符串。
func TestEncodeBossBarTitleNBT(t *testing.T) {
	packet := EncodeBossBarAddTranslatable([16]byte{1}, "entity.minecraft.wither", 1, BossBarColorPurple, 0, 0)
	_, _, _, offset := decodeBossPrefix(t, packet)
	if packet[offset] != nbtTagCompound {
		t.Fatalf("title tag = %#x, want compound", packet[offset])
	}
	if !bytes.Contains(packet[offset:], []byte("entity.minecraft.wither")) {
		t.Fatal("translate key 缺失")
	}
	if _, err := SkipNBT(packet, offset); err != nil {
		t.Fatalf("title NBT: %v", err)
	}
}

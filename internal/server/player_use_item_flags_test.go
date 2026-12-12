//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"compress/zlib"
	"io"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// 使用物品（拉弓/弩蓄力/三叉戟蓄力）的 living flags 可见性回归测试：
// 开始使用与望远镜共用同一套元数据（索引 8、主手 bit0 / 副手 bit1），
// 向本人与附近玩家广播；释放/切换/取消时清除。
//
// 未验证项：原版客户端的物品动作动画由客户端本地预测；“其他玩家看到拉弓”
// 只按 living flags 元数据近似，未与真实客户端做协议级对拍。

// writtenPackets 解析测试会话写入的帧（WritePacketWithCompression 的输出），
// 返回每个数据包的负载；压缩帧先解压。仅用于 writer 为内存缓冲的离线会话。
func writtenPackets(t *testing.T, data []byte) [][]byte {
	t.Helper()
	var packets [][]byte
	for len(data) > 0 {
		frameLen, n, err := protocol.DecodeVarInt(data)
		if err != nil || frameLen < 0 || int(frameLen) > len(data)-n {
			t.Fatalf("帧长度无效：len=%d err=%v", frameLen, err)
		}
		body := data[n : n+int(frameLen)]
		data = data[n+int(frameLen):]
		declared, m, err := protocol.DecodeVarInt(body)
		if err != nil {
			t.Fatalf("解析数据长度失败：%v", err)
		}
		if declared == 0 {
			packets = append(packets, body[m:])
			continue
		}
		reader, err := zlib.NewReader(bytes.NewReader(body[m:]))
		if err != nil {
			t.Fatalf("zlib reader: %v", err)
		}
		raw, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatalf("zlib read: %v", err)
		}
		packets = append(packets, raw)
	}
	return packets
}

// lastLivingFlagsPacket 返回包列表中最后一个针对 entityID 的 living flags
// 元数据值（索引 8、类型 0 = byte）。found=false 表示没有这样的包。
func lastLivingFlagsPacket(t *testing.T, packets [][]byte, entityID int32) (byte, bool) {
	t.Helper()
	value, found := byte(0), false
	for _, packet := range packets {
		packetID, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
			continue
		}
		id, n, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil || id != entityID {
			continue
		}
		offset += n
		if offset >= len(packet) || packet[offset] != entityMetadataLivingFlagsIndex {
			continue
		}
		offset++
		metaType, typeBytes, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil || metaType != 0 {
			continue
		}
		offset += typeBytes
		if offset >= len(packet) {
			continue
		}
		value, found = packet[offset], true
	}
	return value, found
}

// newLivingFlagsTest 构造离线服务器与两名已完成进入世界的相邻玩家：
// 返回的 buffer 分别接收各自会话的写入（自己与附近玩家都要收到标志位）。
func newLivingFlagsTest(t *testing.T) (*Server, *session, *bytes.Buffer, *session, *bytes.Buffer) {
	t.Helper()
	instance := newHopperTestServer(t)
	var selfBuffer, otherBuffer bytes.Buffer
	self := newOfflineTestSession(t, instance, "Bowman", 21, &selfBuffer)
	self.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	other := newOfflineTestSession(t, instance, "Watcher", 22, &otherBuffer)
	other.setPlayerPosition(2.5, 100, 0.5, 0, 0)
	return instance, self, &selfBuffer, other, &otherBuffer
}

// TestUseItemLivingFlagsForChargingWeapons 验证主手/副手拉弓、弩蓄力与三叉戟
// 蓄力都会置对应手的 USING_ITEM 位，释放后清 0；本人与附近玩家都收到包。
func TestUseItemLivingFlagsForChargingWeapons(t *testing.T) {
	cases := []struct {
		name string
		item string
		hand int32
		flag byte
	}{
		{name: "bow-main", item: "minecraft:bow", hand: 0, flag: livingFlagUsingItemMainHand},
		{name: "crossbow-offhand", item: "minecraft:crossbow", hand: 1, flag: livingFlagUsingItemOffhand},
		{name: "trident-main", item: "minecraft:trident", hand: 0, flag: livingFlagUsingItemMainHand},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance, self, selfBuffer, _, otherBuffer := newLivingFlagsTest(t)
			slot := self.selectedHotbarSlot()
			if tc.hand == 1 {
				slot = item.SlotOffhand
			}
			self.inventory.Set(slot, item.Stack{ItemID: mustItemID(t, tc.item), Count: 1})

			instance.handleUseItem(self, tc.hand)

			if got := self.livingFlags(); got != tc.flag {
				t.Fatalf("使用中 flags = %#x, want %#x", got, tc.flag)
			}
			for label, buffer := range map[string]*bytes.Buffer{"自己": selfBuffer, "附近玩家": otherBuffer} {
				value, ok := lastLivingFlagsPacket(t, writtenPackets(t, buffer.Bytes()), self.entityID)
				if !ok {
					t.Fatalf("%s没有收到 living flags 元数据", label)
				}
				if value != tc.flag {
					t.Fatalf("%s收到的 living flags = %#x, want %#x", label, value, tc.flag)
				}
			}

			// 释放使用键：蓄力取消，标志位清 0（同样广播给本人与附近玩家）。
			instance.releaseUseItem(self)
			if got := self.livingFlags(); got != 0 {
				t.Fatalf("释放后 flags = %#x, want 0", got)
			}
			for label, buffer := range map[string]*bytes.Buffer{"自己": selfBuffer, "附近玩家": otherBuffer} {
				value, ok := lastLivingFlagsPacket(t, writtenPackets(t, buffer.Bytes()), self.entityID)
				if !ok {
					t.Fatalf("%s没有收到清除标志位的数据包", label)
				}
				if value != 0 {
					t.Fatalf("%s最后一次 living flags = %#x, want 0", label, value)
				}
			}
		})
	}
}

// TestUseItemLivingFlagsClearedOnSwitch 验证切换到其它物品（取消使用状态）
// 时清除标志位。
func TestUseItemLivingFlagsClearedOnSwitch(t *testing.T) {
	instance, self, selfBuffer, _, _ := newLivingFlagsTest(t)
	slot := self.selectedHotbarSlot()
	self.inventory.Set(slot, item.Stack{ItemID: mustItemID(t, "minecraft:bow"), Count: 1})
	instance.handleUseItem(self, 0)
	if got := self.livingFlags(); got != livingFlagUsingItemMainHand {
		t.Fatalf("拉弓 flags = %#x, want %#x", got, livingFlagUsingItemMainHand)
	}

	self.inventory.Set(slot, item.Empty())
	instance.handleUseItem(self, 0)

	if got := self.livingFlags(); got != 0 {
		t.Fatalf("切换为空手后 flags = %#x, want 0", got)
	}
	if value, ok := lastLivingFlagsPacket(t, writtenPackets(t, selfBuffer.Bytes()), self.entityID); !ok || value != 0 {
		t.Fatalf("切换物品后最后一次 living flags = %#x (found=%v), want 0", value, ok)
	}
}

// TestLivingFlagsCombineBothHands 验证双手同时使用物品时两个位各自独立：
// 主手拉弓 + 副手望远镜 → 0x03，停止望远镜后只剩主手位，取消后归零。
func TestLivingFlagsCombineBothHands(t *testing.T) {
	instance, self, _, _, _ := newLivingFlagsTest(t)
	self.bowCharging = true
	self.bowSlot = self.selectedHotbarSlot()
	spyglass := item.Stack{ItemID: mustItemID(t, spyglassItemName), Count: 1}

	instance.useSpyglass(self, item.SlotOffhand, spyglass)
	if got, want := self.livingFlags(), livingFlagUsingItemMainHand|livingFlagUsingItemOffhand; got != want {
		t.Fatalf("双手使用中 flags = %#x, want %#x", got, want)
	}

	instance.stopSpyglass(self)
	if got := self.livingFlags(); got != livingFlagUsingItemMainHand {
		t.Fatalf("停止望远镜后 flags = %#x, want %#x", got, livingFlagUsingItemMainHand)
	}

	self.cancelUseItem()
	if got := self.livingFlags(); got != 0 {
		t.Fatalf("取消使用后 flags = %#x, want 0", got)
	}
}

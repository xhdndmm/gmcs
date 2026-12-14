//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// TestEncodeMerchantOffersVarIntFields 按 1.21.11 ClientboundMerchantOffersPacket
// 的字段顺序解析整个包：窗口号、报价数量、逐条报价、villagerLevel（VarInt）、
// villagerXp（VarInt）、showProgress、canRestock，并断言没有多余字节。
// 旧实现把 level/xp 写成定长 int32，客户端读取 VarInt 时错位并断线。
func TestEncodeMerchantOffersVarIntFields(t *testing.T) {
	tests := []struct {
		name         string
		windowID     int32
		offers       [][]byte
		level        int32
		xp           int32
		showProgress bool
		canRestock   bool
	}{
		{
			name:         "single offer",
			windowID:     3,
			offers:       [][]byte{{0x01, 0x02, 0x03}},
			level:        2,
			xp:           100,
			showProgress: true,
			canRestock:   false,
		},
		{
			// 多字节 VarInt（level/xp ≥ 128）与空报价列表同时覆盖。
			name:         "empty offers with wide varints",
			windowID:     300,
			offers:       nil,
			level:        200,
			xp:           300,
			showProgress: false,
			canRestock:   true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			packet := EncodeMerchantOffers(test.windowID, test.offers, test.level, test.xp,
				test.showProgress, test.canRestock)
			packetID, offset, err := DecodeVarInt(packet)
			if err != nil || packetID != PlayPacketIDMerchantOffers {
				t.Fatalf("packet id = %#x (err=%v), want %#x", packetID, err, PlayPacketIDMerchantOffers)
			}
			windowID, offset, err := decodeVarIntAt(packet, offset)
			if err != nil || windowID != test.windowID {
				t.Fatalf("window id = %d (err=%v), want %d", windowID, err, test.windowID)
			}
			count, offset, err := decodeVarIntAt(packet, offset)
			if err != nil || count != int32(len(test.offers)) {
				t.Fatalf("offer count = %d (err=%v), want %d", count, err, len(test.offers))
			}
			for i, offer := range test.offers {
				if offset+len(offer) > len(packet) || string(packet[offset:offset+len(offer)]) != string(offer) {
					t.Fatalf("offer %d 字节不匹配", i)
				}
				offset += len(offer)
			}
			level, offset, err := decodeVarIntAt(packet, offset)
			if err != nil || level != test.level {
				t.Fatalf("villager level = %d (err=%v), want %d", level, err, test.level)
			}
			xp, offset, err := decodeVarIntAt(packet, offset)
			if err != nil || xp != test.xp {
				t.Fatalf("villager xp = %d (err=%v), want %d", xp, err, test.xp)
			}
			if offset >= len(packet) {
				t.Fatal("showProgress 缺失")
			}
			wantShowProgress := byte(0)
			if test.showProgress {
				wantShowProgress = 1
			}
			if packet[offset] != wantShowProgress {
				t.Fatalf("showProgress = %d, want %d", packet[offset], wantShowProgress)
			}
			offset++
			if offset >= len(packet) {
				t.Fatal("canRestock 缺失")
			}
			wantCanRestock := byte(0)
			if test.canRestock {
				wantCanRestock = 1
			}
			if packet[offset] != wantCanRestock {
				t.Fatalf("canRestock = %d, want %d", packet[offset], wantCanRestock)
			}
			offset++
			if offset != len(packet) {
				t.Fatalf("包尾多出 %d 字节，want 无多余字节", len(packet)-offset)
			}
		})
	}
}

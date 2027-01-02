//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "fmt"

// PlayPacketIDMerchantOffers 是 Clientbound Merchant Offers（1.21.11，0x32）。
const PlayPacketIDMerchantOffers = 0x32

// PlayServerboundPacketIDSelectTrade 是 Serverbound Select Trade（0x32）。
const PlayServerboundPacketIDSelectTrade = 0x32

// EncodeMerchantOffers 编码 Merchant Offers 包。
// offers 中每个元素已经按原版 MerchantOffer 流格式编码（购买/出售/可选
// 第二购买项/使用次数等），本函数只负责窗口号、报价数量与村庄等级字段。
// 1.21.11 ClientboundMerchantOffersPacket 中 villagerLevel 与 villagerXp
// 都是 VarInt（不是定长 int32）。
func EncodeMerchantOffers(windowID int32, offers [][]byte, villagerLevel, villagerXP int32, showProgress, canRestock bool) []byte {
	size := varIntLen(PlayPacketIDMerchantOffers) +
		varIntLen(windowID) +
		varIntLen(int32(len(offers))) +
		varIntLen(villagerLevel) +
		varIntLen(villagerXP) + 2
	for _, offer := range offers {
		size += len(offer)
	}
	packet := make([]byte, 0, size)
	packet = AppendVarInt(packet, int32(PlayPacketIDMerchantOffers))
	packet = AppendVarInt(packet, windowID)
	packet = AppendVarInt(packet, int32(len(offers)))
	for _, offer := range offers {
		packet = append(packet, offer...)
	}
	packet = AppendVarInt(packet, villagerLevel)
	packet = AppendVarInt(packet, villagerXP)
	packet = AppendBool(packet, showProgress)
	packet = AppendBool(packet, canRestock)
	return packet
}

// ParseSelectTrade 解析 Select Trade 包：客户端选中的报价下标。
func ParseSelectTrade(packet []byte) (int32, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDSelectTrade {
		return 0, fmt.Errorf("invalid select trade packet")
	}
	value, offset, err := decodeVarIntAt(packet, offset)
	if err != nil {
		return 0, fmt.Errorf("select trade index: %w", err)
	}
	if value < 0 {
		return 0, fmt.Errorf("select trade index %d must be non-negative", value)
	}
	if offset != len(packet) {
		return 0, fmt.Errorf("select trade packet has %d trailing bytes", len(packet)-offset)
	}
	return value, nil
}

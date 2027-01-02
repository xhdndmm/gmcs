//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"errors"
	"fmt"
)

var (
	r2001ErrInvalidTagQuery  = errors.New("invalid tag query response packet")
	r2001ErrMissingTagQuery  = errors.New("tag query response missing nbt payload")
	r2001ErrTagQueryTooLarge = errors.New("tag query response payload too large")
)

// PlayPacketIDTagQuery 是 1.21.11（协议 774）Play 阶段的 Tag Query Response
// （clientbound minecraft:tag_query，包 ID 0x79 = 121），回应客户端的
// Query Block NBT（0x01）与 Query Entity NBT（0x18）F3+I 调试查询。
const PlayPacketIDTagQuery = 0x79

const maxTagQueryPayloadBytes = 1 << 20

// EncodeTagQueryResponse 编码 Tag Query Response（clientbound 0x79）：
// VarInt transactionID + 网络格式 NBT（空/无结果时为单个 TAG_End 0x00）。
func EncodeTagQueryResponse(transactionID int32, nbtPayload []byte) []byte {
	payloadLen := len(nbtPayload)
	if payloadLen == 0 {
		payloadLen = 1
	}
	out := make([]byte, 0, 1+varIntLen(transactionID)+payloadLen)
	out = append(out, PlayPacketIDTagQuery)
	out = AppendVarInt(out, transactionID)
	if len(nbtPayload) == 0 {
		return append(out, 0x00)
	}
	return append(out, nbtPayload...)
}

// ParseTagQueryResponse 解析 Tag Query Response（clientbound 0x79），返回
// 事务 ID 与网络格式 NBT 负载字节（至少 1 字节）。
func ParseTagQueryResponse(packet []byte) (transactionID int32, nbtPayload []byte, err error) {
	packetID, offset, err := decodeVarIntAt(packet, 0)
	if err != nil || packetID != PlayPacketIDTagQuery {
		return 0, nil, r2001ErrInvalidTagQuery
	}
	transactionID, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		return 0, nil, fmt.Errorf("tag query response transaction id: %w", err)
	}
	if offset >= len(packet) {
		return 0, nil, r2001ErrMissingTagQuery
	}
	if len(packet)-offset > maxTagQueryPayloadBytes {
		return 0, nil, r2001ErrTagQueryTooLarge
	}
	nbtPayload = make([]byte, len(packet)-offset)
	copy(nbtPayload, packet[offset:])
	return transactionID, nbtPayload, nil
}

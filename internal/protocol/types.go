//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
	"math"
)

// 本文件提供网络协议中固定长度标量的大端编解码辅助函数。

func r1501PutVarInt(dst []byte, offset int, value int32) int {
	u := uint32(value)
	for u >= 0x80 {
		chunk := u & 0x7f
		if chunk > math.MaxUint8 {
			return offset
		}
		dst[offset] = byte(chunk) | 0x80
		u >>= 7
		offset++
	}
	tail := u & 0x7f
	if tail > math.MaxUint8 {
		return offset
	}
	dst[offset] = byte(tail)
	return offset + 1
}

func r1501PutString(dst []byte, offset int, value string) int {
	offset = r1501PutVarInt(dst, offset, int32(len(value)))
	return offset + copy(dst[offset:], value)
}

func r1501PutNBTString(dst []byte, offset int, value string) int {
	if len(value) > 0xFFFF {
		value = truncateUTF8(value, 0xFFFF)
	}
	dst[offset] = nbtTagString
	dst[offset+1] = byte(len(value) >> 8)
	dst[offset+2] = byte(len(value))
	offset += 3
	return offset + copy(dst[offset:], value)
}

func AppendInt32(dst []byte, value int32) []byte {
	return binary.BigEndian.AppendUint32(dst, uint32(value))
}

func AppendInt64(dst []byte, value int64) []byte {
	return binary.BigEndian.AppendUint64(dst, uint64(value))
}

// AppendInt16 追加一个大端 int16。
func AppendInt16(dst []byte, value int16) []byte {
	return binary.BigEndian.AppendUint16(dst, uint16(value))
}

func AppendBool(dst []byte, value bool) []byte {
	if value {
		return append(dst, 0x01)
	}
	return append(dst, 0x00)
}

func AppendFloat32(dst []byte, value float32) []byte {
	return AppendInt32(dst, int32(math.Float32bits(value)))
}

func AppendFloat64(dst []byte, value float64) []byte {
	return AppendInt64(dst, int64(math.Float64bits(value)))
}

func DecodeInt32(data []byte, offset int) (int32, int, error) {
	if offset < 0 || len(data)-offset < 4 {
		return 0, offset, fmt.Errorf("expected 4 bytes for int32")
	}
	return int32(binary.BigEndian.Uint32(data[offset:])), offset + 4, nil
}

// DecodeInt16 解码一个大端 int16。
func DecodeInt16(data []byte, offset int) (int16, int, error) {
	if offset < 0 || len(data)-offset < 2 {
		return 0, offset, fmt.Errorf("expected 2 bytes for int16")
	}
	return int16(binary.BigEndian.Uint16(data[offset:])), offset + 2, nil
}

func DecodeInt64(data []byte, offset int) (int64, int, error) {
	if offset < 0 || len(data)-offset < 8 {
		return 0, offset, fmt.Errorf("expected 8 bytes for int64")
	}
	return int64(binary.BigEndian.Uint64(data[offset:])), offset + 8, nil
}

func DecodeBool(data []byte, offset int) (bool, int, error) {
	if offset < 0 || offset >= len(data) {
		return false, offset, fmt.Errorf("expected 1 byte for bool")
	}
	return data[offset] != 0, offset + 1, nil
}

// DecodeFloat32 解码一个 float32。
func DecodeFloat32(data []byte, offset int) (float32, int, error) {
	value, offset, err := DecodeInt32(data, offset)
	if err != nil {
		return 0, offset, err
	}
	return math.Float32frombits(uint32(value)), offset, nil
}

// DecodeFloat64 解码一个 float64。
func DecodeFloat64(data []byte, offset int) (float64, int, error) {
	value, offset, err := DecodeInt64(data, offset)
	if err != nil {
		return 0, offset, err
	}
	return math.Float64frombits(uint64(value)), offset, nil
}

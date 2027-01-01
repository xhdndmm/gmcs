//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sync"
)

// NBT 标签类型；与 Minecraft NbtIo 一致。
const (
	tagEnd       byte = 0
	tagByte      byte = 1
	tagShort     byte = 2
	tagInt       byte = 3
	tagLong      byte = 4
	tagFloat     byte = 5
	tagDouble    byte = 6
	tagByteArray byte = 7
	tagString    byte = 8
	tagList      byte = 9
	tagCompound  byte = 10
	tagIntArray  byte = 11
	tagLongArray byte = 12
)

const (
	maxNBTDepth    = 512
	maxNBTElements = 1 << 20
	maxNBTPayload  = 64 << 20
	maxPooledNBT   = 1 << 20
)

var nbtEncodeBufferPool = sync.Pool{New: func() any {
	return bytes.NewBuffer(make([]byte, 0, 8192))
}}

type compound map[string]any

func decodeNBT(raw []byte) (compound, error) {
	decoder := nbtDecoder{data: raw}
	if err := decoder.countNode(); err != nil {
		return nil, err
	}
	tag, err := decoder.byte()
	if err != nil {
		return nil, err
	}
	if tag != tagCompound {
		return nil, fmt.Errorf("NBT 根标签类型 %d，期望 compound", tag)
	}
	if _, err := decoder.string(); err != nil {
		return nil, err
	}
	return decoder.compound(0)
}

type nbtDecoder struct {
	data   []byte
	offset int
	nodes  int
}

func (d *nbtDecoder) countNode() error {
	d.nodes++
	if d.nodes > maxNBTElements {
		return fmt.Errorf("NBT 节点总数超过上限 %d", maxNBTElements)
	}
	return nil
}

func (d *nbtDecoder) remaining() int { return len(d.data) - d.offset }

func (d *nbtDecoder) read(n int) ([]byte, error) {
	if n < 0 || d.remaining() < n {
		return nil, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", n, d.remaining())
	}
	value := d.data[d.offset : d.offset+n]
	d.offset += n
	return value, nil
}

func (d *nbtDecoder) byte() (byte, error) {
	value, err := d.read(1)
	if err != nil {
		return 0, err
	}
	return value[0], nil
}

func (d *nbtDecoder) int32() (int32, error) {
	value, err := d.read(4)
	if err != nil {
		return 0, err
	}
	return int32(binary.BigEndian.Uint32(value)), nil
}

func (d *nbtDecoder) int64() (int64, error) {
	value, err := d.read(8)
	if err != nil {
		return 0, err
	}
	return int64(binary.BigEndian.Uint64(value)), nil
}

func (d *nbtDecoder) float32() (float32, error) {
	value, err := d.read(4)
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(binary.BigEndian.Uint32(value)), nil
}

func (d *nbtDecoder) float64() (float64, error) {
	value, err := d.read(8)
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(binary.BigEndian.Uint64(value)), nil
}

func (d *nbtDecoder) string() (string, error) {
	length, err := d.read(2)
	if err != nil {
		return "", err
	}
	value, err := d.read(int(binary.BigEndian.Uint16(length)))
	if err != nil {
		return "", err
	}
	return string(value), nil
}

func internNBTKey(value []byte) string {
	switch string(value) {
	case "Name":
		return "Name"
	case "Properties":
		return "Properties"
	case "Y":
		return "Y"
	case "palette":
		return "palette"
	case "data":
		return "data"
	case "block_states":
		return "block_states"
	case "biomes":
		return "biomes"
	case "sections":
		return "sections"
	case "DataVersion":
		return "DataVersion"
	case "xPos":
		return "xPos"
	case "yPos":
		return "yPos"
	case "zPos":
		return "zPos"
	case "Status":
		return "Status"
	case "LastUpdate":
		return "LastUpdate"
	case "InhabitedTime":
		return "InhabitedTime"
	case "block_entities":
		return "block_entities"
	case "entities":
		return "entities"
	case "Heightmaps":
		return "Heightmaps"
	case "MOTION_BLOCKING":
		return "MOTION_BLOCKING"
	case "WORLD_SURFACE":
		return "WORLD_SURFACE"
	case "isLightOn":
		return "isLightOn"
	case "structures":
		return "structures"
	case "starts":
		return "starts"
	case "id":
		return "id"
	case "x":
		return "x"
	case "y":
		return "y"
	case "z":
		return "z"
	case "Items":
		return "Items"
	case "Slot":
		return "Slot"
	case "count":
		return "count"
	case "Count":
		return "Count"
	}
	return string(value)
}

func (d *nbtDecoder) keyString() (string, error) {
	length, err := d.read(2)
	if err != nil {
		return "", err
	}
	value, err := d.read(int(binary.BigEndian.Uint16(length)))
	if err != nil {
		return "", err
	}
	return internNBTKey(value), nil
}

func (d *nbtDecoder) compound(depth int) (compound, error) {
	if depth > maxNBTDepth {
		return nil, fmt.Errorf("NBT 嵌套过深")
	}
	result := make(compound, 8)
	for {
		tag, err := d.byte()
		if err != nil {
			return nil, err
		}
		if tag == tagEnd {
			return result, nil
		}
		name, err := d.keyString()
		if err != nil {
			return nil, err
		}
		value, err := d.value(tag, depth+1)
		if err != nil {
			return nil, fmt.Errorf("字段 %q: %w", name, err)
		}
		result[name] = value
	}
}

func (d *nbtDecoder) list(depth int) ([]any, error) {
	tag, err := d.byte()
	if err != nil {
		return nil, err
	}
	length, err := d.int32()
	if err != nil {
		return nil, err
	}
	if length < 0 || length > maxNBTElements {
		return nil, fmt.Errorf("NBT 列表长度非法：%d", length)
	}
	if tag == tagEnd && length > 0 {
		return nil, fmt.Errorf("NBT 列表包含非法 TAG_End 元素，长度 %d", length)
	}
	// 每个元素至少占 1 字节；先按剩余输入拒绝伪造的超大长度，
	// 避免在解压炸弹/损坏文件上预分配巨量 []any。
	if int64(length) > int64(d.remaining()) {
		return nil, fmt.Errorf("NBT 列表长度 %d 超过剩余数据", length)
	}
	values := make([]any, 0, length)
	for i := int32(0); i < length; i++ {
		value, err := d.value(tag, depth+1)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func (d *nbtDecoder) value(tag byte, depth int) (any, error) {
	if depth > maxNBTDepth {
		return nil, fmt.Errorf("NBT 嵌套过深")
	}
	if err := d.countNode(); err != nil {
		return nil, err
	}
	switch tag {
	case tagByte:
		value, err := d.byte()
		return int8(value), err
	case tagShort:
		value, err := d.read(2)
		if err != nil {
			return nil, err
		}
		return int16(binary.BigEndian.Uint16(value)), nil
	case tagInt:
		return d.int32()
	case tagLong:
		return d.int64()
	case tagFloat:
		return d.float32()
	case tagDouble:
		return d.float64()
	case tagByteArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int(length) > d.remaining() {
			return nil, fmt.Errorf("byte array 长度非法：%d", length)
		}
		return d.read(int(length))
	case tagString:
		return d.string()
	case tagList:
		return d.list(depth)
	case tagCompound:
		return d.compound(depth)
	case tagIntArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int(length) > d.remaining()/4 {
			return nil, fmt.Errorf("int array 长度非法：%d", length)
		}
		n := int(length)
		raw, err := d.read(n * 4)
		if err != nil {
			return nil, err
		}
		values := make([]int32, n)
		for i := 0; i < n; i++ {
			off := i * 4
			values[i] = int32(binary.BigEndian.Uint32(raw[off : off+4]))
		}
		return values, nil
	case tagLongArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int(length) > d.remaining()/8 {
			return nil, fmt.Errorf("long array 长度非法：%d", length)
		}
		n := int(length)
		raw, err := d.read(n * 8)
		if err != nil {
			return nil, err
		}
		values := make([]int64, n)
		for i := 0; i < n; i++ {
			off := i * 8
			values[i] = int64(binary.BigEndian.Uint64(raw[off : off+8]))
		}
		return values, nil
	default:
		return nil, fmt.Errorf("未知 NBT 标签类型 %d", tag)
	}
}

// encodeNBT 写出未压缩的根 compound（空名称）。
func encodeNBT(root compound) ([]byte, error) {
	buffer := nbtEncodeBufferPool.Get().(*bytes.Buffer)
	buffer.Reset()
	buffer.WriteByte(tagCompound)
	var err error
	if err = writeNBTString(buffer, ""); err == nil {
		err = writeCompound(buffer, root, 0)
	}
	var out []byte
	if err == nil {
		out = make([]byte, buffer.Len())
		copy(out, buffer.Bytes())
	}
	if buffer.Cap() <= maxPooledNBT {
		nbtEncodeBufferPool.Put(buffer)
	}
	return out, err
}

func writeCompound(buffer *bytes.Buffer, value compound, depth int) error {
	if depth > maxNBTDepth {
		return fmt.Errorf("NBT 嵌套过深")
	}
	for name, field := range value {
		tag, err := nbtTagOf(field)
		if err != nil {
			return fmt.Errorf("字段 %q: %w", name, err)
		}
		buffer.WriteByte(tag)
		if err := writeNBTString(buffer, name); err != nil {
			return fmt.Errorf("字段 %q: %w", name, err)
		}
		if err := writeNBTValue(buffer, field, depth+1); err != nil {
			return fmt.Errorf("字段 %q: %w", name, err)
		}
	}
	buffer.WriteByte(tagEnd)
	return nil
}

func nbtTagOf(value any) (byte, error) {
	switch value.(type) {
	case int8:
		return tagByte, nil
	case int16:
		return tagShort, nil
	case int, int32:
		return tagInt, nil
	case int64:
		return tagLong, nil
	case float32:
		return tagFloat, nil
	case float64:
		return tagDouble, nil
	case []byte:
		return tagByteArray, nil
	case string:
		return tagString, nil
	case []any:
		return tagList, nil
	case compound:
		return tagCompound, nil
	case []int32:
		return tagIntArray, nil
	case []int64:
		return tagLongArray, nil
	default:
		return 0, fmt.Errorf("无法编码 NBT 类型 %T", value)
	}
}

func writeNBTValue(buffer *bytes.Buffer, value any, depth int) error {
	switch field := value.(type) {
	case int8:
		buffer.WriteByte(byte(field))
	case int16:
		var raw [2]byte
		binary.BigEndian.PutUint16(raw[:], uint16(field))
		buffer.Write(raw[:])
	case int:
		var raw [4]byte
		binary.BigEndian.PutUint32(raw[:], uint32(int32(field)))
		buffer.Write(raw[:])
	case int32:
		var raw [4]byte
		binary.BigEndian.PutUint32(raw[:], uint32(field))
		buffer.Write(raw[:])
	case int64:
		var raw [8]byte
		binary.BigEndian.PutUint64(raw[:], uint64(field))
		buffer.Write(raw[:])
	case float32:
		var raw [4]byte
		binary.BigEndian.PutUint32(raw[:], math.Float32bits(field))
		buffer.Write(raw[:])
	case float64:
		var raw [8]byte
		binary.BigEndian.PutUint64(raw[:], math.Float64bits(field))
		buffer.Write(raw[:])
	case []byte:
		var raw [4]byte
		binary.BigEndian.PutUint32(raw[:], uint32(len(field)))
		buffer.Write(raw[:])
		buffer.Write(field)
	case string:
		return writeNBTString(buffer, field)
	case []any:
		return writeNBTList(buffer, field, depth)
	case compound:
		return writeCompound(buffer, field, depth)
	case []int32:
		buffer.Grow(4 + len(field)*4)
		var scratch [1024]byte
		binary.BigEndian.PutUint32(scratch[:4], uint32(len(field)))
		buffer.Write(scratch[:4])
		for i := 0; i < len(field); {
			n := len(field) - i
			if n > 256 {
				n = 256
			}
			for j := 0; j < n; j++ {
				binary.BigEndian.PutUint32(scratch[j*4:j*4+4], uint32(field[i+j]))
			}
			buffer.Write(scratch[:n*4])
			i += n
		}
	case []int64:
		buffer.Grow(4 + len(field)*8)
		var scratch [1024]byte
		binary.BigEndian.PutUint32(scratch[:4], uint32(len(field)))
		buffer.Write(scratch[:4])
		for i := 0; i < len(field); {
			n := len(field) - i
			if n > 128 {
				n = 128
			}
			for j := 0; j < n; j++ {
				binary.BigEndian.PutUint64(scratch[j*8:j*8+8], uint64(field[i+j]))
			}
			buffer.Write(scratch[:n*8])
			i += n
		}
	default:
		return fmt.Errorf("无法编码 NBT 类型 %T", value)
	}
	return nil
}

func writeNBTList(buffer *bytes.Buffer, list []any, depth int) error {
	if len(list) == 0 {
		buffer.WriteByte(tagEnd)
		var raw [4]byte
		buffer.Write(raw[:])
		return nil
	}
	tag, err := nbtTagOf(list[0])
	if err != nil {
		return err
	}
	buffer.WriteByte(tag)
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], uint32(len(list)))
	buffer.Write(raw[:])
	for _, item := range list {
		itemTag, err := nbtTagOf(item)
		if err != nil {
			return err
		}
		if itemTag != tag {
			return fmt.Errorf("NBT 列表元素类型不一致：%d/%d", tag, itemTag)
		}
		if err := writeNBTValue(buffer, item, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func writeNBTString(buffer *bytes.Buffer, value string) error {
	if len(value) > math.MaxUint16 {
		return fmt.Errorf("NBT 字符串过长：%d 字节（上限 %d）", len(value), math.MaxUint16)
	}
	var raw [2]byte
	binary.BigEndian.PutUint16(raw[:], uint16(len(value)))
	buffer.Write(raw[:])
	buffer.WriteString(value)
	return nil
}

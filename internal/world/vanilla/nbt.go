//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sync"
)

// NBT 标签类型（与原版 NbtIo 一致）。
const (
	nbtTagEnd       byte = 0
	nbtTagByte      byte = 1
	nbtTagShort     byte = 2
	nbtTagInt       byte = 3
	nbtTagLong      byte = 4
	nbtTagFloat     byte = 5
	nbtTagDouble    byte = 6
	nbtTagByteArray byte = 7
	nbtTagString    byte = 8
	nbtTagList      byte = 9
	nbtTagCompound  byte = 10
	nbtTagIntArray  byte = 11
	nbtTagLongArray byte = 12
)

const (
	nbtMaxDepth             = 512
	nbtMaxElements          = 1 << 24
	nbtMaxDecompressedBytes = 16 << 20 // 16 MiB 结构模板解压上限
)

// nbtCompound 是 NBT 复合标签的通用表示。
type nbtCompound map[string]any

var (
	nbtGzipReaderPool  sync.Pool
	r1703NBTBufferPool sync.Pool
)

func r1703InternNBTString(b []byte) string {
	switch len(b) {
	case 2:
		switch string(b) {
		case "id":
			return "id"
		case "up":
			return "up"
		}
	case 3:
		switch string(b) {
		case "pos":
			return "pos"
		case "nbt":
			return "nbt"
		case "Age":
			return "Age"
		}
	case 4:
		switch string(b) {
		case "Name":
			return "Name"
		case "size":
			return "size"
		case "mode":
			return "mode"
		case "half":
			return "half"
		case "type":
			return "type"
		case "true":
			return "true"
		case "east":
			return "east"
		case "west":
			return "west"
		case "down":
			return "down"
		}
	case 5:
		switch string(b) {
		case "state":
			return "state"
		case "false":
			return "false"
		case "north":
			return "north"
		case "south":
			return "south"
		case "shape":
			return "shape"
		case "Items":
			return "Items"
		}
	case 6:
		switch string(b) {
		case "blocks":
			return "blocks"
		case "facing":
			return "facing"
		}
	case 7:
		switch string(b) {
		case "palette":
			return "palette"
		}
	case 8:
		switch string(b) {
		case "entities":
			return "entities"
		case "metadata":
			return "metadata"
		}
	case 9:
		switch string(b) {
		case "LootTable":
			return "LootTable"
		}
	case 10:
		switch string(b) {
		case "Properties":
			return "Properties"
		}
	case 11:
		switch string(b) {
		case "DataVersion":
			return "DataVersion"
		case "waterlogged":
			return "waterlogged"
		}
	case 13:
		switch string(b) {
		case "LootTableSeed":
			return "LootTableSeed"
		}
	case 15:
		switch string(b) {
		case "minecraft:chest":
			return "minecraft:chest"
		}
	case 18:
		switch string(b) {
		case "minecraft:villager":
			return "minecraft:villager"
		}
	case 22:
		switch string(b) {
		case "minecraft:stone_bricks":
			return "minecraft:stone_bricks"
		}
	}
	return string(b)
}

// decodeNBT 解码未压缩或 gzip 压缩的 NBT 根复合标签。
// 结构模板文件是 gzip 压缩的 NBT；这里同时接受裸 NBT 便于测试。
func decodeNBT(raw []byte) (nbtCompound, error) {
	var pooledBuf *bytes.Buffer
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		br := bytes.NewReader(raw)
		var reader *gzip.Reader
		if pooled := nbtGzipReaderPool.Get(); pooled != nil {
			reader = pooled.(*gzip.Reader)
			if err := reader.Reset(br); err != nil {
				nbtGzipReaderPool.Put(reader)
				return nil, fmt.Errorf("解压 NBT 失败：%w", err)
			}
		} else {
			var err error
			reader, err = gzip.NewReader(br)
			if err != nil {
				return nil, fmt.Errorf("解压 NBT 失败：%w", err)
			}
		}
		if p := r1703NBTBufferPool.Get(); p != nil {
			pooledBuf = p.(*bytes.Buffer)
			pooledBuf.Reset()
		} else {
			pooledBuf = &bytes.Buffer{}
		}
		initCap := len(raw) * 2
		if initCap < 1024 {
			initCap = 1024
		}
		if initCap > nbtMaxDecompressedBytes+1 {
			initCap = nbtMaxDecompressedBytes + 1
		}
		if pooledBuf.Cap() < initCap {
			pooledBuf.Grow(initCap)
		}
		_, err := io.Copy(pooledBuf, io.LimitReader(reader, nbtMaxDecompressedBytes+1))
		closeErr := reader.Close()
		nbtGzipReaderPool.Put(reader)
		if err != nil {
			if pooledBuf.Cap() <= 256<<10 {
				r1703NBTBufferPool.Put(pooledBuf)
			}
			return nil, fmt.Errorf("读取 NBT 失败：%w", err)
		}
		if closeErr != nil {
			if pooledBuf.Cap() <= 256<<10 {
				r1703NBTBufferPool.Put(pooledBuf)
			}
			return nil, fmt.Errorf("读取 NBT 失败：%w", closeErr)
		}
		payload := pooledBuf.Bytes()
		if len(payload) > nbtMaxDecompressedBytes {
			if pooledBuf.Cap() <= 256<<10 {
				r1703NBTBufferPool.Put(pooledBuf)
			}
			return nil, fmt.Errorf("NBT 解压后体积超过上限 %d 字节", nbtMaxDecompressedBytes)
		}
		raw = payload
		defer func() {
			if pooledBuf.Cap() <= 256<<10 {
				r1703NBTBufferPool.Put(pooledBuf)
			}
		}()
	}
	decoder := nbtDecoder{data: raw, fromPool: pooledBuf != nil}
	tag, err := decoder.byte()
	if err != nil {
		return nil, err
	}
	if tag != nbtTagCompound {
		return nil, fmt.Errorf("NBT 根标签类型 %d，期望 compound", tag)
	}
	if _, err := decoder.string(); err != nil {
		return nil, err
	}
	root, err := decoder.compound(0)
	if err != nil {
		return nil, err
	}
	return root, nil
}

type nbtDecoder struct {
	data     []byte
	offset   int
	elements int
	fromPool bool
}

func (d *nbtDecoder) remaining() int { return len(d.data) - d.offset }

func (d *nbtDecoder) read(n int) ([]byte, error) {
	if n < 0 || len(d.data)-d.offset < n {
		return nil, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", n, d.remaining())
	}
	value := d.data[d.offset : d.offset+n]
	d.offset += n
	return value, nil
}

func (d *nbtDecoder) byte() (byte, error) {
	if d.offset >= len(d.data) {
		return 0, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", 1, d.remaining())
	}
	v := d.data[d.offset]
	d.offset++
	return v, nil
}

func (d *nbtDecoder) int32() (int32, error) {
	if len(d.data)-d.offset < 4 {
		return 0, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", 4, d.remaining())
	}
	v := int32(binary.BigEndian.Uint32(d.data[d.offset:]))
	d.offset += 4
	return v, nil
}

func (d *nbtDecoder) int64() (int64, error) {
	if len(d.data)-d.offset < 8 {
		return 0, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", 8, d.remaining())
	}
	v := int64(binary.BigEndian.Uint64(d.data[d.offset:]))
	d.offset += 8
	return v, nil
}

func (d *nbtDecoder) float64() (float64, error) {
	if len(d.data)-d.offset < 8 {
		return 0, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", 8, d.remaining())
	}
	v := math.Float64frombits(binary.BigEndian.Uint64(d.data[d.offset:]))
	d.offset += 8
	return v, nil
}

func (d *nbtDecoder) float32() (float32, error) {
	if len(d.data)-d.offset < 4 {
		return 0, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", 4, d.remaining())
	}
	v := math.Float32frombits(binary.BigEndian.Uint32(d.data[d.offset:]))
	d.offset += 4
	return v, nil
}

func (d *nbtDecoder) string() (string, error) {
	if len(d.data)-d.offset < 2 {
		return "", fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", 2, d.remaining())
	}
	size := int(binary.BigEndian.Uint16(d.data[d.offset:]))
	d.offset += 2
	if len(d.data)-d.offset < size {
		return "", fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", size, d.remaining())
	}
	s := r1703InternNBTString(d.data[d.offset : d.offset+size])
	d.offset += size
	return s, nil
}

func (d *nbtDecoder) compound(depth int) (nbtCompound, error) {
	if depth > nbtMaxDepth {
		return nil, fmt.Errorf("NBT 嵌套过深")
	}
	result := make(nbtCompound, 4)
	for {
		tag, err := d.byte()
		if err != nil {
			return nil, err
		}
		if tag == nbtTagEnd {
			return result, nil
		}
		name, err := d.string()
		if err != nil {
			return nil, err
		}
		value, err := d.value(tag, depth+1)
		if err != nil {
			return nil, fmt.Errorf("字段 %q：%w", name, err)
		}
		result[name] = value
	}
}

var nbtSmallInt32 = func() [256]any {
	var t [256]any
	for i := range t {
		t[i] = int32(i)
	}
	return t
}()

func (d *nbtDecoder) list(depth int) ([]any, error) {
	tag, err := d.byte()
	if err != nil {
		return nil, err
	}
	length, err := d.int32()
	if err != nil {
		return nil, err
	}
	if length < 0 || length > nbtMaxElements {
		return nil, fmt.Errorf("NBT 列表长度非法：%d", length)
	}
	if int64(d.elements)+int64(length) > nbtMaxElements {
		return nil, fmt.Errorf("NBT 累计元素数量超过上限 %d", nbtMaxElements)
	}
	d.elements += int(length)
	if tag == nbtTagEnd && length > 0 {
		return nil, fmt.Errorf("NBT 列表包含非法 TAG_End 元素，长度 %d", length)
	}
	var minElemSize int64 = 1
	switch tag {
	case nbtTagShort, nbtTagString:
		minElemSize = 2
	case nbtTagInt, nbtTagFloat:
		minElemSize = 4
	case nbtTagLong, nbtTagDouble:
		minElemSize = 8
	}
	if int64(length)*minElemSize > int64(d.remaining()) {
		return nil, fmt.Errorf("NBT 列表长度 %d 超过剩余字节 %d", length, d.remaining())
	}
	initCap := int(length)
	if initCap > 1024 {
		initCap = 1024
	}
	values := make([]any, 0, initCap)
	switch tag {
	case nbtTagCompound:
		nextDepth := depth + 1
		if nextDepth > nbtMaxDepth {
			return nil, fmt.Errorf("NBT 嵌套过深")
		}
		for i := int32(0); i < length; i++ {
			value, err := d.compound(nextDepth)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		return values, nil
	case nbtTagInt:
		if depth+1 > nbtMaxDepth {
			return nil, fmt.Errorf("NBT 嵌套过深")
		}
		for i := int32(0); i < length; i++ {
			v, err := d.int32()
			if err != nil {
				return nil, err
			}
			if uint32(v) < 256 {
				values = append(values, nbtSmallInt32[v])
			} else {
				values = append(values, v)
			}
		}
		return values, nil
	case nbtTagString:
		if depth+1 > nbtMaxDepth {
			return nil, fmt.Errorf("NBT 嵌套过深")
		}
		for i := int32(0); i < length; i++ {
			v, err := d.string()
			if err != nil {
				return nil, err
			}
			values = append(values, v)
		}
		return values, nil
	case nbtTagDouble:
		if depth+1 > nbtMaxDepth {
			return nil, fmt.Errorf("NBT 嵌套过深")
		}
		for i := int32(0); i < length; i++ {
			v, err := d.float64()
			if err != nil {
				return nil, err
			}
			values = append(values, v)
		}
		return values, nil
	case nbtTagFloat:
		if depth+1 > nbtMaxDepth {
			return nil, fmt.Errorf("NBT 嵌套过深")
		}
		for i := int32(0); i < length; i++ {
			v, err := d.float32()
			if err != nil {
				return nil, err
			}
			values = append(values, v)
		}
		return values, nil
	}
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
	if depth > nbtMaxDepth {
		return nil, fmt.Errorf("NBT 嵌套过深")
	}
	switch tag {
	case nbtTagByte:
		value, err := d.byte()
		return int8(value), err
	case nbtTagShort:
		if d.offset+2 > len(d.data) {
			return nil, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", 2, d.remaining())
		}
		v := int16(binary.BigEndian.Uint16(d.data[d.offset:]))
		d.offset += 2
		return v, nil
	case nbtTagInt:
		v, err := d.int32()
		if err == nil && uint32(v) < 256 {
			return nbtSmallInt32[v], nil
		}
		return v, err
	case nbtTagLong:
		return d.int64()
	case nbtTagFloat:
		return d.float32()
	case nbtTagDouble:
		return d.float64()
	case nbtTagByteArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int(length) > d.remaining() {
			return nil, fmt.Errorf("NBT byte array 长度非法：%d", length)
		}
		raw, err := d.read(int(length))
		if err != nil {
			return nil, err
		}
		if d.fromPool {
			cp := make([]byte, len(raw))
			copy(cp, raw)
			return cp, nil
		}
		return raw, nil
	case nbtTagString:
		return d.string()
	case nbtTagList:
		return d.list(depth)
	case nbtTagCompound:
		return d.compound(depth)
	case nbtTagIntArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int(length) > d.remaining()/4 {
			return nil, fmt.Errorf("NBT int array 长度非法：%d", length)
		}
		n := int(length)
		buf := d.data[d.offset : d.offset+n*4]
		d.offset += n * 4
		values := make([]int32, n)
		for i := 0; i < n; i++ {
			values[i] = int32(binary.BigEndian.Uint32(buf[i*4:]))
		}
		return values, nil
	case nbtTagLongArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int(length) > d.remaining()/8 {
			return nil, fmt.Errorf("NBT long array 长度非法：%d", length)
		}
		n := int(length)
		buf := d.data[d.offset : d.offset+n*8]
		d.offset += n * 8
		values := make([]int64, n)
		for i := 0; i < n; i++ {
			values[i] = int64(binary.BigEndian.Uint64(buf[i*8:]))
		}
		return values, nil
	default:
		return nil, fmt.Errorf("未知 NBT 标签类型 %d", tag)
	}
}

// nbtInts 读取 int/long/byte array 为 int 列表。
func nbtInts(value any) ([]int, bool) {
	switch list := value.(type) {
	case []any:
		result := make([]int, 0, len(list))
		for _, item := range list {
			result = append(result, nbtIntValue(item))
		}
		return result, true
	case []int32:
		result := make([]int, len(list))
		for i, item := range list {
			result[i] = int(item)
		}
		return result, true
	case []int64:
		result := make([]int, len(list))
		for i, item := range list {
			result[i] = int(item)
		}
		return result, true
	}
	return nil, false
}

func nbtStringValue(value any) (string, bool) {
	text, ok := value.(string)
	return text, ok
}

func nbtCompoundValue(value any) (nbtCompound, bool) {
	compound, ok := value.(nbtCompound)
	return compound, ok
}

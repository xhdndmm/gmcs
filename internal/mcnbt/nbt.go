//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// Package mcnbt 实现 Minecraft Java Edition 使用的 NBT 二进制格式的
// 最小通用编解码器（含 gzip 包装），供原版 level.dat / scoreboard.dat
// 兼容读写使用。支持全部 13 种标签类型、复合标签与列表，带深度与长度
// 上限，拒绝畸形输入（NBT bomb / 截断 / 超长数组）。
package mcnbt

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sync"
)

const maxPooledBufCap = 256 << 10

var (
	bufPool = sync.Pool{
		New: func() any { return new(bytes.Buffer) },
	}
	gzipWriterPool = sync.Pool{
		New: func() any { return gzip.NewWriter(io.Discard) },
	}
	gzipReaderPool sync.Pool
)

func getBuf(hint int) *bytes.Buffer {
	buf := bufPool.Get().(*bytes.Buffer)
	buf.Reset()
	if hint > 0 {
		buf.Grow(min(hint, 4096))
	}
	return buf
}

func putBuf(buf *bytes.Buffer) {
	if buf.Cap() <= maxPooledBufCap {
		buf.Reset()
		bufPool.Put(buf)
	}
}

// 标签类型常量（与原版 NbtIo 一致）。
const (
	TagEnd       byte = 0
	TagByte      byte = 1
	TagShort     byte = 2
	TagInt       byte = 3
	TagLong      byte = 4
	TagFloat     byte = 5
	TagDouble    byte = 6
	TagByteArray byte = 7
	TagString    byte = 8
	TagList      byte = 9
	TagCompound  byte = 10
	TagIntArray  byte = 11
	TagLongArray byte = 12
)

const (
	MaxDepth        = 512
	MaxElements     = 1 << 24
	DefaultMaxNodes = 1 << 16
)

// Compound 是 NBT 复合标签。值的 Go 类型映射：
//
//	TagByte      -> int8
//	TagShort     -> int16
//	TagInt       -> int32
//	TagLong      -> int64
//	TagFloat     -> float32
//	TagDouble    -> float64
//	TagByteArray -> []byte
//	TagString    -> string
//	TagList      -> []any（元素类型已丢失；编码时按首个元素推断，空列表写 TagEnd）
//	TagCompound  -> Compound
//	TagIntArray  -> []int32
//	TagLongArray -> []int64
type Compound map[string]any

// Decode 解码未压缩或 gzip 压缩的 NBT 根复合标签。
func Decode(raw []byte) (Compound, error) {
	pooledGzip := false
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		br := bytes.NewReader(raw)
		var (
			reader *gzip.Reader
			err    error
		)
		if pooled := gzipReaderPool.Get(); pooled != nil {
			reader = pooled.(*gzip.Reader)
			err = reader.Reset(br)
		} else {
			reader, err = gzip.NewReader(br)
		}
		if err != nil {
			if reader != nil {
				gzipReaderPool.Put(reader)
			}
			return nil, fmt.Errorf("解压 NBT 失败：%w", err)
		}
		defer func() {
			_ = reader.Close()
			gzipReaderPool.Put(reader)
		}()
		// 限制解压后大小，避免压缩炸弹耗尽内存（64 MiB 足够 level.dat/
		// scoreboard.dat，结构模板也远小于此）。
		buf := getBuf(0)
		defer putBuf(buf)
		lr := io.LimitedReader{R: reader, N: 64<<20 + 1}
		if _, err := buf.ReadFrom(&lr); err != nil {
			return nil, fmt.Errorf("读取 NBT 失败：%w", err)
		}
		if buf.Len() > 64<<20 {
			return nil, errors.New("NBT 解压后超过 64 MiB 上限")
		}
		raw = buf.Bytes()
		pooledGzip = true
	}
	dec := decoder{data: raw, maxNodes: DefaultMaxNodes, pooledData: len(raw) > 0 && pooledGzip}
	tag, err := dec.byte()
	if err != nil {
		return nil, err
	}
	if tag != TagCompound {
		return nil, fmt.Errorf("NBT 根标签类型 %d，期望 compound", tag)
	}
	if _, err := dec.str(); err != nil {
		return nil, err
	}
	root, err := dec.compound(0)
	if err != nil {
		return nil, err
	}
	return root, nil
}

// Encode 把根复合标签编码为 gzip 压缩的 NBT 字节（与原版文件一致）。
func Encode(root Compound) ([]byte, error) {
	if root == nil {
		root = Compound{}
	}
	payload := getBuf(len(root)*16 + 16)
	defer putBuf(payload)
	payload.WriteByte(TagCompound)
	if err := writeString(payload, ""); err != nil {
		return nil, err
	}
	if err := encodeCompound(payload, root, 0); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Grow(payload.Len()/2 + 32)
	writer := gzipWriterPool.Get().(*gzip.Writer)
	writer.Reset(&out)
	_, writeErr := writer.Write(payload.Bytes())
	closeErr := writer.Close()
	writer.Reset(io.Discard)
	gzipWriterPool.Put(writer)
	if writeErr != nil {
		return nil, writeErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return out.Bytes(), nil
}

// EncodeRaw 编码未压缩的 NBT 根复合标签（测试/嵌入场景）。
func EncodeRaw(root Compound) ([]byte, error) {
	if root == nil {
		root = Compound{}
	}
	buf := getBuf(len(root)*16 + 16)
	defer putBuf(buf)
	buf.WriteByte(TagCompound)
	if err := writeString(buf, ""); err != nil {
		return nil, err
	}
	if err := encodeCompound(buf, root, 0); err != nil {
		return nil, err
	}
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out, nil
}

// EncodeNetwork 编码 1.20.2+ 网络格式 NBT 根复合标签（匿名 TAG_Compound，
// 省略 2 字节根名称长度）。当 root 为 nil 时输出单个 TagEnd（0x00），
// 对应原版 ByteBuf.writeNbt(null)（如 Tag Query 查无结果）。
func EncodeNetwork(root Compound) ([]byte, error) {
	if root == nil {
		return []byte{TagEnd}, nil
	}
	buf := getBuf(len(root)*16 + 16)
	defer putBuf(buf)
	buf.WriteByte(TagCompound)
	if err := encodeCompound(buf, root, 0); err != nil {
		return nil, err
	}
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out, nil
}

// DecodeNetwork 解码 1.20.2+ 网络格式 NBT（匿名 TAG_Compound 或单个 TagEnd）。
// 当负载为单个 TagEnd（0x00）时返回 (nil, nil)。
func DecodeNetwork(raw []byte) (Compound, error) {
	if len(raw) == 0 {
		return nil, errors.New("网络 NBT 为空")
	}
	if raw[0] == TagEnd {
		if len(raw) != 1 {
			return nil, fmt.Errorf("空网络 NBT 后存在 %d 字节尾部数据", len(raw)-1)
		}
		return nil, nil
	}
	if raw[0] != TagCompound {
		return nil, fmt.Errorf("网络 NBT 根标签类型 %d，期望 compound", raw[0])
	}
	dec := decoder{data: raw, offset: 1, maxNodes: DefaultMaxNodes}
	root, err := dec.compound(0)
	if err != nil {
		return nil, err
	}
	if dec.remaining() != 0 {
		return nil, fmt.Errorf("网络 NBT 后存在 %d 字节尾部数据", dec.remaining())
	}
	return root, nil
}

type decoder struct {
	data       []byte
	offset     int
	maxNodes   int
	nodes      int
	pooledData bool
}

func (d *decoder) countNode() error {
	if d.maxNodes > 0 {
		d.nodes++
		if d.nodes > d.maxNodes {
			return errors.New("NBT 节点数超过上限")
		}
	}
	return nil
}

// DecodeLimited 在总字节数与总节点数预算内解码标准 NBT（供客户端网络数据路径使用）。
func DecodeLimited(data []byte, maxBytes, maxNodes int) (Compound, error) {
	if maxNodes <= 0 {
		return nil, errors.New("NBT 节点数上限必须为正数")
	}
	if maxBytes > 0 && len(data) > maxBytes {
		return nil, fmt.Errorf("NBT 载荷过大：%d > %d", len(data), maxBytes)
	}
	d := &decoder{data: data, maxNodes: maxNodes}
	tag, err := d.byte()
	if err != nil {
		return nil, err
	}
	if tag != TagCompound {
		return nil, fmt.Errorf("期望根复合标签，实际为 %d", tag)
	}
	if _, err := d.str(); err != nil {
		return nil, err
	}
	return d.compound(0)
}

func (d *decoder) remaining() int { return len(d.data) - d.offset }

func (d *decoder) read(n int) ([]byte, error) {
	if n < 0 || d.remaining() < n {
		return nil, fmt.Errorf("NBT 截断：需要 %d 字节，剩余 %d", n, d.remaining())
	}
	value := d.data[d.offset : d.offset+n]
	d.offset += n
	return value, nil
}

func (d *decoder) byte() (byte, error) {
	if d.offset >= len(d.data) {
		return 0, fmt.Errorf("NBT 截断：需要 1 字节，剩余 %d", d.remaining())
	}
	v := d.data[d.offset]
	d.offset++
	return v, nil
}

func (d *decoder) int32() (int32, error) {
	v, err := d.read(4)
	if err != nil {
		return 0, err
	}
	return int32(binary.BigEndian.Uint32(v)), nil
}

func (d *decoder) int64() (int64, error) {
	v, err := d.read(8)
	if err != nil {
		return 0, err
	}
	return int64(binary.BigEndian.Uint64(v)), nil
}

func (d *decoder) str() (string, error) {
	length, err := d.read(2)
	if err != nil {
		return "", err
	}
	size := int(binary.BigEndian.Uint16(length))
	value, err := d.read(size)
	if err != nil {
		return "", err
	}
	return string(value), nil
}

func (d *decoder) compound(depth int) (Compound, error) {
	if depth > MaxDepth {
		return nil, errors.New("NBT 嵌套过深")
	}
	result := Compound{}
	for {
		tag, err := d.byte()
		if err != nil {
			return nil, err
		}
		if tag == TagEnd {
			return result, nil
		}
		name, err := d.str()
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

func (d *decoder) list(depth int) ([]any, error) {
	tag, err := d.byte()
	if err != nil {
		return nil, err
	}
	length, err := d.int32()
	if err != nil {
		return nil, err
	}
	if length < 0 || length > MaxElements {
		return nil, fmt.Errorf("NBT 列表长度非法：%d", length)
	}
	if tag == TagEnd && length > 0 {
		return nil, errors.New("NBT 空元素类型的非空列表")
	}
	if int(length) > d.remaining() {
		return nil, io.ErrUnexpectedEOF
	}
	initCap := int(length)
	if initCap > 1024 {
		initCap = 1024
	}
	values := make([]any, 0, initCap)
	for i := int32(0); i < length; i++ {
		value, err := d.value(tag, depth+1)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func (d *decoder) value(tag byte, depth int) (any, error) {
	if depth > MaxDepth {
		return nil, errors.New("NBT 嵌套过深")
	}
	if err := d.countNode(); err != nil {
		return nil, err
	}
	switch tag {
	case TagByte:
		v, err := d.byte()
		return int8(v), err
	case TagShort:
		v, err := d.read(2)
		if err != nil {
			return nil, err
		}
		return int16(binary.BigEndian.Uint16(v)), nil
	case TagInt:
		return d.int32()
	case TagLong:
		return d.int64()
	case TagFloat:
		v, err := d.read(4)
		if err != nil {
			return nil, err
		}
		return math.Float32frombits(binary.BigEndian.Uint32(v)), nil
	case TagDouble:
		v, err := d.read(8)
		if err != nil {
			return nil, err
		}
		return math.Float64frombits(binary.BigEndian.Uint64(v)), nil
	case TagByteArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int(length) > d.remaining() {
			return nil, fmt.Errorf("NBT byte array 长度非法：%d", length)
		}
		src, err := d.read(int(length))
		if err != nil {
			return nil, err
		}
		if d.pooledData {
			copied := make([]byte, len(src))
			copy(copied, src)
			return copied, nil
		}
		return src, nil
	case TagString:
		return d.str()
	case TagList:
		return d.list(depth)
	case TagCompound:
		return d.compound(depth)
	case TagIntArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int64(length) > int64(d.remaining()/4) {
			return nil, fmt.Errorf("NBT int array 长度非法：%d", length)
		}
		src, err := d.read(int(length) * 4)
		if err != nil {
			return nil, err
		}
		values := make([]int32, length)
		for i := range values {
			values[i] = int32(binary.BigEndian.Uint32(src[i*4:]))
		}
		return values, nil
	case TagLongArray:
		length, err := d.int32()
		if err != nil {
			return nil, err
		}
		if length < 0 || int64(length) > int64(d.remaining()/8) {
			return nil, fmt.Errorf("NBT long array 长度非法：%d", length)
		}
		src, err := d.read(int(length) * 8)
		if err != nil {
			return nil, err
		}
		values := make([]int64, length)
		for i := range values {
			values[i] = int64(binary.BigEndian.Uint64(src[i*8:]))
		}
		return values, nil
	default:
		return nil, fmt.Errorf("未知 NBT 标签类型 %d", tag)
	}
}

func writeString(buf *bytes.Buffer, value string) error {
	if len(value) > math.MaxUint16 {
		return fmt.Errorf("NBT 字符串过长：%d", len(value))
	}
	var size [2]byte
	binary.BigEndian.PutUint16(size[:], uint16(len(value)))
	buf.Write(size[:])
	buf.WriteString(value)
	return nil
}

func writeTagHeader(buf *bytes.Buffer, tag byte, name string) error {
	if err := buf.WriteByte(tag); err != nil {
		return err
	}
	return writeString(buf, name)
}

var zeroLen [4]byte

func valueTag(value any) (byte, error) {
	switch value.(type) {
	case int8, bool:
		return TagByte, nil
	case int16:
		return TagShort, nil
	case int32, int:
		return TagInt, nil
	case int64:
		return TagLong, nil
	case float32:
		return TagFloat, nil
	case float64:
		return TagDouble, nil
	case []byte:
		return TagByteArray, nil
	case string:
		return TagString, nil
	case []string, []any, []Compound:
		return TagList, nil
	case Compound, map[string]any:
		return TagCompound, nil
	case []int32:
		return TagIntArray, nil
	case []int64:
		return TagLongArray, nil
	default:
		return 0, fmt.Errorf("不支持的 NBT 值类型 %T", value)
	}
}

func encodeValue(buf *bytes.Buffer, value any, depth int) (byte, error) {
	if depth > MaxDepth {
		return 0, errors.New("NBT 嵌套过深")
	}
	switch v := value.(type) {
	case int8:
		buf.WriteByte(byte(v))
		return TagByte, nil
	case bool:
		if v {
			buf.WriteByte(1)
		} else {
			buf.WriteByte(0)
		}
		return TagByte, nil
	case int16:
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(v))
		buf.Write(b[:])
		return TagShort, nil
	case int32:
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(v))
		buf.Write(b[:])
		return TagInt, nil
	case int:
		if v < math.MinInt32 || v > math.MaxInt32 {
			return 0, fmt.Errorf("NBT int 溢出：%d", v)
		}
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(int32(v)))
		buf.Write(b[:])
		return TagInt, nil
	case int64:
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(v))
		buf.Write(b[:])
		return TagLong, nil
	case float32:
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], math.Float32bits(v))
		buf.Write(b[:])
		return TagFloat, nil
	case float64:
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], math.Float64bits(v))
		buf.Write(b[:])
		return TagDouble, nil
	case []byte:
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(len(v)))
		buf.Write(b[:])
		buf.Write(v)
		return TagByteArray, nil
	case string:
		if err := writeString(buf, v); err != nil {
			return 0, err
		}
		return TagString, nil
	case []string:
		if len(v) == 0 {
			buf.WriteByte(TagEnd)
			buf.Write(zeroLen[:])
			return TagList, nil
		}
		buf.WriteByte(TagString)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(len(v)))
		buf.Write(b[:])
		for _, item := range v {
			if err := writeString(buf, item); err != nil {
				return 0, err
			}
		}
		return TagList, nil
	case []any:
		if len(v) == 0 {
			buf.WriteByte(TagEnd)
			buf.Write(zeroLen[:])
			return TagList, nil
		}
		elemTag, err := valueTag(v[0])
		if err != nil {
			return 0, err
		}
		buf.WriteByte(elemTag)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(len(v)))
		buf.Write(b[:])
		for _, item := range v {
			elem, err := encodeValue(buf, item, depth+1)
			if err != nil {
				return 0, err
			}
			if elem != elemTag {
				return 0, fmt.Errorf("NBT 列表元素类型不一致：%d vs %d", elemTag, elem)
			}
		}
		return TagList, nil
	case Compound:
		if err := encodeCompound(buf, v, depth+1); err != nil {
			return 0, err
		}
		return TagCompound, nil
	case map[string]any:
		if err := encodeCompound(buf, Compound(v), depth+1); err != nil {
			return 0, err
		}
		return TagCompound, nil
	case []Compound:
		if len(v) == 0 {
			buf.WriteByte(TagEnd)
			buf.Write(zeroLen[:])
			return TagList, nil
		}
		if depth+1 > MaxDepth {
			return 0, errors.New("NBT 嵌套过深")
		}
		buf.WriteByte(TagCompound)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(len(v)))
		buf.Write(b[:])
		for i := range v {
			if err := encodeCompound(buf, v[i], depth+2); err != nil {
				return 0, err
			}
		}
		return TagList, nil
	case []int32:
		buf.Grow(4 + len(v)*4)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(len(v)))
		buf.Write(b[:])
		var chunk [64]byte
		for i := 0; i < len(v); i += 16 {
			end := min(i+16, len(v))
			off := 0
			for _, item := range v[i:end] {
				binary.BigEndian.PutUint32(chunk[off:], uint32(item))
				off += 4
			}
			buf.Write(chunk[:off])
		}
		return TagIntArray, nil
	case []int64:
		buf.Grow(4 + len(v)*8)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(len(v)))
		buf.Write(b[:])
		var chunk [64]byte
		for i := 0; i < len(v); i += 8 {
			end := min(i+8, len(v))
			off := 0
			for _, item := range v[i:end] {
				binary.BigEndian.PutUint64(chunk[off:], uint64(item))
				off += 8
			}
			buf.Write(chunk[:off])
		}
		return TagLongArray, nil
	default:
		return 0, fmt.Errorf("不支持的 NBT 值类型 %T", value)
	}
}

func encodeCompoundEntry(buf *bytes.Buffer, key string, value any, depth int) error {
	if len(key) > math.MaxUint16 {
		return fmt.Errorf("NBT 字段名过长：%d", len(key))
	}
	if value == nil {
		return nil
	}
	tag, err := valueTag(value)
	if err != nil {
		return fmt.Errorf("字段 %q：%w", key, err)
	}
	if err := writeTagHeader(buf, tag, key); err != nil {
		return err
	}
	if _, err := encodeValue(buf, value, depth); err != nil {
		return fmt.Errorf("字段 %q：%w", key, err)
	}
	return nil
}

func encodeCompound(buf *bytes.Buffer, compound Compound, depth int) error {
	if depth > MaxDepth {
		return errors.New("NBT 嵌套过深")
	}
	n := len(compound)
	if n == 0 {
		buf.WriteByte(TagEnd)
		return nil
	}
	if n == 1 {
		for key, value := range compound {
			if err := encodeCompoundEntry(buf, key, value, depth); err != nil {
				return err
			}
		}
		buf.WriteByte(TagEnd)
		return nil
	}
	// 按 key 排序保证同一状态编码稳定；<=16 键无需堆分配排序切片。
	var stackKeys [16]string
	var keys []string
	if n <= len(stackKeys) {
		keys = stackKeys[:0]
		for key := range compound {
			keys = append(keys, key)
		}
	} else {
		keys = make([]string, 0, n)
		for key := range compound {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		if err := encodeCompoundEntry(buf, key, compound[key], depth); err != nil {
			return err
		}
	}
	buf.WriteByte(TagEnd)
	return nil
}

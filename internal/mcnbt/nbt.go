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
	encBufPool = sync.Pool{
		New: func() any {
			b := make([]byte, 0, 256)
			return &b
		},
	}
	gzipWriterPool = sync.Pool{
		New: func() any { return gzip.NewWriter(io.Discard) },
	}
	gzipReaderPool sync.Pool
)

func getEncBuf(hint int) *[]byte {
	bp := encBufPool.Get().(*[]byte)
	b := (*bp)[:0]
	if hint > 0 {
		h := min(hint, 4096)
		if cap(b) < h {
			b = slices.Grow(b, h)
		}
	}
	*bp = b
	return bp
}

func putEncBuf(bp *[]byte, b []byte) {
	if cap(b) <= maxPooledBufCap {
		*bp = b[:0]
		encBufPool.Put(bp)
	}
}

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
	bp := getEncBuf(len(root)*16 + 16)
	payload := append(*bp, TagCompound, 0, 0)
	var err error
	payload, err = encodeCompound(payload, root, 0)
	defer putEncBuf(bp, payload)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Grow(len(payload)/2 + 32)
	writer := gzipWriterPool.Get().(*gzip.Writer)
	writer.Reset(&out)
	_, writeErr := writer.Write(payload)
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
	bp := getEncBuf(len(root)*16 + 16)
	payload := append(*bp, TagCompound, 0, 0)
	var err error
	payload, err = encodeCompound(payload, root, 0)
	defer putEncBuf(bp, payload)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(payload))
	copy(out, payload)
	return out, nil
}

// EncodeNetwork 编码 1.20.2+ 网络格式 NBT 根复合标签（匿名 TAG_Compound，
// 省略 2 字节根名称长度）。当 root 为 nil 时输出单个 TagEnd（0x00），
// 对应原版 ByteBuf.writeNbt(null)（如 Tag Query 查无结果）。
func EncodeNetwork(root Compound) ([]byte, error) {
	if root == nil {
		return []byte{TagEnd}, nil
	}
	bp := getEncBuf(len(root)*16 + 16)
	payload := append(*bp, TagCompound)
	var err error
	payload, err = encodeCompound(payload, root, 0)
	defer putEncBuf(bp, payload)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(payload))
	copy(out, payload)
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
		src = src[:len(values)*4]
		for i := range values {
			off := i * 4
			values[i] = int32(binary.BigEndian.Uint32(src[off : off+4]))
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
		src = src[:len(values)*8]
		for i := range values {
			off := i * 8
			values[i] = int64(binary.BigEndian.Uint64(src[off : off+8]))
		}
		return values, nil
	default:
		return nil, fmt.Errorf("未知 NBT 标签类型 %d", tag)
	}
}

func appendNBTString(dst []byte, value string) ([]byte, error) {
	if len(value) > math.MaxUint16 {
		return nil, fmt.Errorf("NBT 字符串过长：%d", len(value))
	}
	n := len(value)
	dst = append(dst, byte(n>>8), byte(n))
	return append(dst, value...), nil
}

func appendTagHeader(dst []byte, tag byte, name string) ([]byte, error) {
	if len(name) > math.MaxUint16 {
		return nil, fmt.Errorf("NBT 字段名过长：%d", len(name))
	}
	n := len(name)
	dst = append(dst, tag, byte(n>>8), byte(n))
	return append(dst, name...), nil
}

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

func appendInt32Slice(dst []byte, v []int32) []byte {
	base := len(dst)
	need := 4 + len(v)*4
	if cap(dst)-base < need {
		dst = slices.Grow(dst, need)
	}
	dst = dst[:base+need]
	binary.BigEndian.PutUint32(dst[base:base+4], uint32(len(v)))
	off := base + 4
	for _, item := range v {
		binary.BigEndian.PutUint32(dst[off:off+4], uint32(item))
		off += 4
	}
	return dst
}

func appendInt64Slice(dst []byte, v []int64) []byte {
	base := len(dst)
	need := 4 + len(v)*8
	if cap(dst)-base < need {
		dst = slices.Grow(dst, need)
	}
	dst = dst[:base+need]
	binary.BigEndian.PutUint32(dst[base:base+4], uint32(len(v)))
	off := base + 4
	for _, item := range v {
		binary.BigEndian.PutUint64(dst[off:off+8], uint64(item))
		off += 8
	}
	return dst
}

func appendStringList(dst []byte, v []string) ([]byte, error) {
	if len(v) == 0 {
		return append(dst, TagEnd, 0, 0, 0, 0), nil
	}
	dst = append(dst, TagString)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(v)))
	for _, item := range v {
		var err error
		dst, err = appendNBTString(dst, item)
		if err != nil {
			return nil, err
		}
	}
	return dst, nil
}

func appendAnyList(dst []byte, v []any, depth int) ([]byte, error) {
	if len(v) == 0 {
		return append(dst, TagEnd, 0, 0, 0, 0), nil
	}
	elemTag, err := valueTag(v[0])
	if err != nil {
		return nil, err
	}
	dst = append(dst, elemTag)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(v)))
	for _, item := range v {
		var elem byte
		dst, elem, err = encodeValue(dst, item, depth+1)
		if err != nil {
			return nil, err
		}
		if elem != elemTag {
			return nil, fmt.Errorf("NBT 列表元素类型不一致：%d vs %d", elemTag, elem)
		}
	}
	return dst, nil
}

func appendCompoundList(dst []byte, v []Compound, depth int) ([]byte, error) {
	if len(v) == 0 {
		return append(dst, TagEnd, 0, 0, 0, 0), nil
	}
	if depth+1 > MaxDepth {
		return nil, errors.New("NBT 嵌套过深")
	}
	dst = append(dst, TagCompound)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(v)))
	for i := range v {
		var err error
		dst, err = encodeCompound(dst, v[i], depth+2)
		if err != nil {
			return nil, err
		}
	}
	return dst, nil
}

func encodeValue(dst []byte, value any, depth int) ([]byte, byte, error) {
	if depth > MaxDepth {
		return nil, 0, errors.New("NBT 嵌套过深")
	}
	switch v := value.(type) {
	case int8:
		return append(dst, byte(v)), TagByte, nil
	case bool:
		if v {
			return append(dst, 1), TagByte, nil
		}
		return append(dst, 0), TagByte, nil
	case int16:
		return binary.BigEndian.AppendUint16(dst, uint16(v)), TagShort, nil
	case int32:
		return binary.BigEndian.AppendUint32(dst, uint32(v)), TagInt, nil
	case int:
		if v < math.MinInt32 || v > math.MaxInt32 {
			return nil, 0, fmt.Errorf("NBT int 溢出：%d", v)
		}
		return binary.BigEndian.AppendUint32(dst, uint32(int32(v))), TagInt, nil
	case int64:
		return binary.BigEndian.AppendUint64(dst, uint64(v)), TagLong, nil
	case float32:
		return binary.BigEndian.AppendUint32(dst, math.Float32bits(v)), TagFloat, nil
	case float64:
		return binary.BigEndian.AppendUint64(dst, math.Float64bits(v)), TagDouble, nil
	case []byte:
		dst = binary.BigEndian.AppendUint32(dst, uint32(len(v)))
		return append(dst, v...), TagByteArray, nil
	case string:
		var err error
		dst, err = appendNBTString(dst, v)
		if err != nil {
			return nil, 0, err
		}
		return dst, TagString, nil
	case []string:
		var err error
		dst, err = appendStringList(dst, v)
		if err != nil {
			return nil, 0, err
		}
		return dst, TagList, nil
	case []any:
		var err error
		dst, err = appendAnyList(dst, v, depth)
		if err != nil {
			return nil, 0, err
		}
		return dst, TagList, nil
	case Compound:
		var err error
		dst, err = encodeCompound(dst, v, depth+1)
		if err != nil {
			return nil, 0, err
		}
		return dst, TagCompound, nil
	case map[string]any:
		var err error
		dst, err = encodeCompound(dst, Compound(v), depth+1)
		if err != nil {
			return nil, 0, err
		}
		return dst, TagCompound, nil
	case []Compound:
		var err error
		dst, err = appendCompoundList(dst, v, depth)
		if err != nil {
			return nil, 0, err
		}
		return dst, TagList, nil
	case []int32:
		return appendInt32Slice(dst, v), TagIntArray, nil
	case []int64:
		return appendInt64Slice(dst, v), TagLongArray, nil
	default:
		return nil, 0, fmt.Errorf("不支持的 NBT 值类型 %T", value)
	}
}

func encodeCompoundEntry(dst []byte, key string, value any, depth int) ([]byte, error) {
	if len(key) > math.MaxUint16 {
		return nil, fmt.Errorf("NBT 字段名过长：%d", len(key))
	}
	if value == nil {
		return dst, nil
	}
	if depth > MaxDepth {
		return nil, fmt.Errorf("字段 %q：%w", key, errors.New("NBT 嵌套过深"))
	}
	n := len(key)
	switch v := value.(type) {
	case int8:
		dst = append(dst, TagByte, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return append(dst, byte(v)), nil
	case bool:
		dst = append(dst, TagByte, byte(n>>8), byte(n))
		dst = append(dst, key...)
		if v {
			return append(dst, 1), nil
		}
		return append(dst, 0), nil
	case int16:
		dst = append(dst, TagShort, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return binary.BigEndian.AppendUint16(dst, uint16(v)), nil
	case int32:
		dst = append(dst, TagInt, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return binary.BigEndian.AppendUint32(dst, uint32(v)), nil
	case int:
		if v < math.MinInt32 || v > math.MaxInt32 {
			return nil, fmt.Errorf("字段 %q：NBT int 溢出：%d", key, v)
		}
		dst = append(dst, TagInt, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return binary.BigEndian.AppendUint32(dst, uint32(int32(v))), nil
	case int64:
		dst = append(dst, TagLong, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return binary.BigEndian.AppendUint64(dst, uint64(v)), nil
	case float32:
		dst = append(dst, TagFloat, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return binary.BigEndian.AppendUint32(dst, math.Float32bits(v)), nil
	case float64:
		dst = append(dst, TagDouble, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return binary.BigEndian.AppendUint64(dst, math.Float64bits(v)), nil
	case []byte:
		dst = append(dst, TagByteArray, byte(n>>8), byte(n))
		dst = append(dst, key...)
		dst = binary.BigEndian.AppendUint32(dst, uint32(len(v)))
		return append(dst, v...), nil
	case string:
		if len(v) > math.MaxUint16 {
			return nil, fmt.Errorf("字段 %q：NBT 字符串过长：%d", key, len(v))
		}
		dst = append(dst, TagString, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return appendNBTString(dst, v)
	case []string:
		dst = append(dst, TagList, byte(n>>8), byte(n))
		dst = append(dst, key...)
		var err error
		dst, err = appendStringList(dst, v)
		if err != nil {
			return nil, fmt.Errorf("字段 %q：%w", key, err)
		}
		return dst, nil
	case []any:
		dst = append(dst, TagList, byte(n>>8), byte(n))
		dst = append(dst, key...)
		var err error
		dst, err = appendAnyList(dst, v, depth)
		if err != nil {
			return nil, fmt.Errorf("字段 %q：%w", key, err)
		}
		return dst, nil
	case []Compound:
		dst = append(dst, TagList, byte(n>>8), byte(n))
		dst = append(dst, key...)
		var err error
		dst, err = appendCompoundList(dst, v, depth)
		if err != nil {
			return nil, fmt.Errorf("字段 %q：%w", key, err)
		}
		return dst, nil
	case Compound:
		dst = append(dst, TagCompound, byte(n>>8), byte(n))
		dst = append(dst, key...)
		var err error
		dst, err = encodeCompound(dst, v, depth+1)
		if err != nil {
			return nil, fmt.Errorf("字段 %q：%w", key, err)
		}
		return dst, nil
	case map[string]any:
		dst = append(dst, TagCompound, byte(n>>8), byte(n))
		dst = append(dst, key...)
		var err error
		dst, err = encodeCompound(dst, Compound(v), depth+1)
		if err != nil {
			return nil, fmt.Errorf("字段 %q：%w", key, err)
		}
		return dst, nil
	case []int32:
		dst = append(dst, TagIntArray, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return appendInt32Slice(dst, v), nil
	case []int64:
		dst = append(dst, TagLongArray, byte(n>>8), byte(n))
		dst = append(dst, key...)
		return appendInt64Slice(dst, v), nil
	default:
		return nil, fmt.Errorf("字段 %q：不支持的 NBT 值类型 %T", key, value)
	}
}

type compoundEntry struct {
	key   string
	value any
}

func encodeCompound(dst []byte, compound Compound, depth int) ([]byte, error) {
	if depth > MaxDepth {
		return nil, errors.New("NBT 嵌套过深")
	}
	n := len(compound)
	if n == 0 {
		return append(dst, TagEnd), nil
	}
	if n == 1 {
		for key, value := range compound {
			var err error
			dst, err = encodeCompoundEntry(dst, key, value, depth)
			if err != nil {
				return nil, err
			}
		}
		return append(dst, TagEnd), nil
	}
	// 按 key 排序保证同一状态编码稳定；<=32 键无需堆分配排序切片，
	// 并同时缓存 value 避免排序后第二次 map 查找。
	var stackEntries [32]compoundEntry
	var entries []compoundEntry
	if n <= len(stackEntries) {
		entries = stackEntries[:0]
		for key, value := range compound {
			entries = append(entries, compoundEntry{key: key, value: value})
		}
		for i := 1; i < len(entries); i++ {
			cur := entries[i]
			j := i - 1
			for j >= 0 && entries[j].key > cur.key {
				entries[j+1] = entries[j]
				j--
			}
			entries[j+1] = cur
		}
	} else {
		entries = make([]compoundEntry, 0, n)
		for key, value := range compound {
			entries = append(entries, compoundEntry{key: key, value: value})
		}
		slices.SortFunc(entries, func(a, b compoundEntry) int {
			if a.key < b.key {
				return -1
			}
			if a.key > b.key {
				return 1
			}
			return 0
		})
	}
	for i := range entries {
		var err error
		dst, err = encodeCompoundEntry(dst, entries[i].key, entries[i].value, depth)
		if err != nil {
			return nil, err
		}
	}
	return append(dst, TagEnd), nil
}

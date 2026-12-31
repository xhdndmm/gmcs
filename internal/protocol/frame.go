//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

const MaxPacketSize = 2 << 20

var ErrMalformedVarInt = errors.New("malformed VarInt")

func ReadVarInt(reader io.ByteReader) (int32, error) {
	var value uint32
	for index := 0; index < 5; index++ {
		current, err := reader.ReadByte()
		if err != nil {
			return 0, err
		}
		if index == 4 && current&0xf0 != 0 {
			return 0, ErrMalformedVarInt
		}
		value |= uint32(current&0x7f) << (7 * index)
		if current&0x80 == 0 {
			return int32(value), nil
		}
	}
	return 0, ErrMalformedVarInt
}

// AppendVarInt 追加 VarInt 编码。
//
// VarInt 每个字节只使用低 7 位：循环条件用常量上界（encoded > 0x7f），
// 且每次 byte 转换前都显式取低 7 位（byte(x & 0x7f)），
// 使转换不可能溢出，也让静态分析能够验证上界（避免整数截断误报）。
func AppendVarInt(dst []byte, value int32) []byte {
	encoded := uint32(value)
	if encoded <= 0x7f {
		return append(dst, byte(encoded))
	}
	for encoded > 0x7f {
		dst = append(dst, byte(encoded&0x7f)|0x80)
		encoded >>= 7
	}
	return append(dst, byte(encoded&0x7f))
}

func DecodeVarInt(data []byte) (int32, int, error) {
	if len(data) > 0 && data[0] < 0x80 {
		return int32(data[0]), 1, nil
	}
	var value uint32
	for index := 0; index < 5; index++ {
		if index >= len(data) {
			return 0, 0, ErrMalformedVarInt
		}
		current := data[index]
		if index == 4 && current&0xf0 != 0 {
			return 0, 0, ErrMalformedVarInt
		}
		value |= uint32(current&0x7f) << (7 * index)
		if current&0x80 == 0 {
			return int32(value), index + 1, nil
		}
	}
	return 0, 0, ErrMalformedVarInt
}

func ReadPacket(reader io.Reader) ([]byte, error) {
	return readFrame(reader)
}

type pooledDecompressor struct {
	br     bytes.Reader
	reader io.ReadCloser
	buf    bytes.Buffer
}

const maxPooledReadFrame = 64 * 1024

var (
	readFrameScratchPool = sync.Pool{
		New: func() any {
			b := make([]byte, 0, 4096)
			return &b
		},
	}
	decompressScratchPool = sync.Pool{
		New: func() any {
			b := make([]byte, 0, 4096)
			return &b
		},
	}
	byteReaderPool = sync.Pool{
		New: func() any { return new(byteReader) },
	}
)

func ReadPacketWithCompression(reader io.Reader, threshold int32) ([]byte, error) {
	if threshold < 0 {
		return nil, fmt.Errorf("compression threshold must not be negative")
	}
	buffered, ok := reader.(io.ByteReader)
	var pooledBR *byteReader
	if !ok {
		pooledBR = byteReaderPool.Get().(*byteReader)
		pooledBR.reader = reader
		buffered = pooledBR
	}
	length, err := ReadVarInt(buffered)
	if pooledBR != nil {
		pooledBR.reader = nil
		byteReaderPool.Put(pooledBR)
	}
	if err != nil {
		return nil, fmt.Errorf("read packet length: %w", err)
	}
	if length < 0 || length > MaxPacketSize {
		return nil, fmt.Errorf("packet length %d is outside the allowed range", length)
	}
	var (
		frame   []byte
		scratch *[]byte
	)
	if length <= maxPooledReadFrame {
		scratch = readFrameScratchPool.Get().(*[]byte)
		if cap(*scratch) < int(length) {
			*scratch = make([]byte, int(length))
		} else {
			*scratch = (*scratch)[:int(length)]
		}
		frame = *scratch
	} else {
		frame = make([]byte, int(length))
	}
	if _, err := io.ReadFull(reader, frame); err != nil {
		if scratch != nil {
			readFrameScratchPool.Put(scratch)
		}
		return nil, fmt.Errorf("read packet body: %w", err)
	}
	dataLength, offset, err := DecodeVarInt(frame)
	if err != nil {
		if scratch != nil {
			readFrameScratchPool.Put(scratch)
		}
		return nil, fmt.Errorf("read uncompressed packet length: %w", err)
	}
	if dataLength == 0 {
		body := frame[offset:]
		if int64(len(body)) >= int64(threshold) {
			if scratch != nil {
				readFrameScratchPool.Put(scratch)
			}
			return nil, fmt.Errorf("uncompressed packet length %d meets compression threshold %d", len(body), threshold)
		}
		if scratch != nil {
			// 拷贝出独立切片后归还读帧缓冲区，避免调用方持有池内内存。
			packet := make([]byte, len(body))
			copy(packet, body)
			readFrameScratchPool.Put(scratch)
			return packet, nil
		}
		return body, nil
	}
	if dataLength < 0 || dataLength > MaxPacketSize || dataLength < threshold {
		if scratch != nil {
			readFrameScratchPool.Put(scratch)
		}
		return nil, fmt.Errorf("invalid uncompressed packet length %d for threshold %d", dataLength, threshold)
	}
	// 渐进解压读取：不直接按客户端声明的 dataLength 预分配高达 2 MiB 的切片，
	// 防止小畸形压缩帧反复触发大块堆分配与 GC 放大；读完后再严格校验长度一致。
	compressed := frame[offset:]
	pd, err := acquirePacketDecompressor(compressed)
	if err != nil {
		if scratch != nil {
			readFrameScratchPool.Put(scratch)
		}
		return nil, fmt.Errorf("create packet decompressor: %w", err)
	}
	const maxInitialDecompressAlloc = 16 * 1024
	target := int(dataLength)
	initCap := target
	if initCap > maxInitialDecompressAlloc {
		initCap = maxInitialDecompressAlloc
	}
	if scaled := len(compressed) * 8; scaled < initCap {
		initCap = scaled
	}
	if initCap < 256 && target > 256 {
		initCap = 256
	} else if initCap < 0 {
		initCap = 0
	}
	var (
		ds       *[]byte
		out      []byte
		extraHit bool
		n        int
		readErr  error
	)
	if target <= maxPooledReadFrame {
		ds = decompressScratchPool.Get().(*[]byte)
		if cap(*ds) < initCap {
			*ds = make([]byte, initCap)
		} else {
			*ds = (*ds)[:cap(*ds)]
		}
		out = *ds
	} else {
		out = make([]byte, initCap)
	}
	if len(out) > target {
		out = out[:target]
	}
	for {
		if n == target {
			var extra [1]byte
			k, err := pd.reader.Read(extra[:])
			if k > 0 {
				extraHit = true
				break
			}
			if err != nil {
				if err != io.EOF {
					readErr = err
				}
				break
			}
			continue
		}
		if n == len(out) {
			nextCap := len(out) * 2
			if nextCap < 256 {
				nextCap = 256
			}
			if nextCap > target {
				nextCap = target
			}
			grown := make([]byte, nextCap)
			copy(grown, out[:n])
			out = grown
			if ds != nil {
				*ds = out
			}
		}
		k, err := pd.reader.Read(out[n:])
		n += k
		if err != nil {
			if err != io.EOF {
				readErr = err
			}
			break
		}
	}
	if readErr == nil {
		if extraHit {
			readErr = fmt.Errorf("decompressed packet is longer than declared length %d", dataLength)
		} else if n < target {
			readErr = fmt.Errorf("decompressed packet is shorter than declared length %d: got %d", dataLength, n)
		}
	}
	closeErr := pd.reader.Close()
	pd.br.Reset(nil)
	packetDecompressPool.Put(pd)
	if scratch != nil {
		readFrameScratchPool.Put(scratch)
	}
	var packet []byte
	if readErr == nil && closeErr == nil {
		if ds != nil {
			packet = make([]byte, n)
			copy(packet, out[:n])
		} else {
			packet = out[:n]
		}
	}
	if ds != nil && cap(*ds) <= maxPooledReadFrame {
		decompressScratchPool.Put(ds)
	}
	if readErr != nil {
		return nil, fmt.Errorf("decompress packet: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close packet decompressor: %w", closeErr)
	}
	return packet, nil
}

// packetDecompressPool 复用 zlib 解压器与 bytes.Reader。
var packetDecompressPool sync.Pool

// acquirePacketDecompressor 从池中取得解压器并重置到给定压缩切片。
func acquirePacketDecompressor(data []byte) (*pooledDecompressor, error) {
	if pooled := packetDecompressPool.Get(); pooled != nil {
		pd := pooled.(*pooledDecompressor)
		pd.br.Reset(data)
		if resetter, ok := pd.reader.(zlib.Resetter); ok {
			if err := resetter.Reset(&pd.br, nil); err != nil {
				pd.br.Reset(nil)
				packetDecompressPool.Put(pd)
				return nil, err
			}
			return pd, nil
		}
	}
	pd := &pooledDecompressor{}
	pd.br.Reset(data)
	r, err := zlib.NewReader(&pd.br)
	if err != nil {
		return nil, err
	}
	pd.reader = r
	return pd, nil
}

func readFrame(reader io.Reader) ([]byte, error) {
	buffered, ok := reader.(io.ByteReader)
	var pooledBR *byteReader
	if !ok {
		pooledBR = byteReaderPool.Get().(*byteReader)
		pooledBR.reader = reader
		buffered = pooledBR
	}
	length, err := ReadVarInt(buffered)
	if pooledBR != nil {
		pooledBR.reader = nil
		byteReaderPool.Put(pooledBR)
	}
	if err != nil {
		return nil, fmt.Errorf("read packet length: %w", err)
	}
	if length < 0 || length > MaxPacketSize {
		return nil, fmt.Errorf("packet length %d is outside the allowed range", length)
	}
	packet := make([]byte, int(length))
	if _, err := io.ReadFull(reader, packet); err != nil {
		return nil, fmt.Errorf("read packet body: %w", err)
	}
	return packet, nil
}

func WritePacket(writer io.Writer, packet []byte) error {
	if len(packet) > MaxPacketSize {
		return fmt.Errorf("packet length %d exceeds the maximum %d", len(packet), MaxPacketSize)
	}
	return writeFrame(writer, packet)
}

// 压缩路径的对象池。zlib.Writer 每次创建都会分配并清零窗口与哈希表
// （数百 KB 级别），bytes.Buffer 也会随包增长反复分配；对区块流式发送
// 这类大包复用两者可以显著降低分配与 GC 压力。
var (
	compressBufferPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}
	compressWriterPool = sync.Pool{New: func() any {
		w, _ := zlib.NewWriterLevel(io.Discard, zlib.BestSpeed)
		return w
	}}
	varintPrefixPool = sync.Pool{New: func() any { return new([10]byte) }}
)

func WritePacketWithCompression(writer io.Writer, packet []byte, threshold int32) error {
	if threshold < 0 {
		return fmt.Errorf("compression threshold must not be negative")
	}
	if len(packet) > MaxPacketSize {
		return fmt.Errorf("packet length %d exceeds the maximum %d", len(packet), MaxPacketSize)
	}
	// 同步写路径直接写出帧前缀与负载，不构造中间 frame 切片：
	// 前缀最多 10 字节（两个 VarInt），在栈上编码；压缩负载复用池化
	// bytes.Buffer/zlib.Writer，写完后立即归还，避免每次发送分配一帧。
	prefixPtr := varintPrefixPool.Get().(*[10]byte)
	if int64(len(packet)) < int64(threshold) {
		payloadLength := 1 + len(packet)
		encoded := AppendVarInt(prefixPtr[:0], int32(payloadLength))
		encoded = AppendVarInt(encoded, 0)
		err := writeAll(writer, encoded)
		varintPrefixPool.Put(prefixPtr)
		if err != nil {
			return err
		}
		return writeAll(writer, packet)
	}

	buffer := compressBufferPool.Get().(*bytes.Buffer)
	buffer.Reset()
	compressor := compressWriterPool.Get().(*zlib.Writer)
	compressor.Reset(buffer)
	_, err := compressor.Write(packet)
	if err == nil {
		err = compressor.Close()
	}
	compressWriterPool.Put(compressor)
	if err != nil {
		compressBufferPool.Put(buffer)
		varintPrefixPool.Put(prefixPtr)
		return fmt.Errorf("compress packet: %w", err)
	}
	compressed := buffer.Bytes()
	payloadLength := varIntLen(int32(len(packet))) + len(compressed)
	encoded := AppendVarInt(prefixPtr[:0], int32(payloadLength))
	encoded = AppendVarInt(encoded, int32(len(packet)))
	err = writeAll(writer, encoded)
	varintPrefixPool.Put(prefixPtr)
	if err == nil {
		err = writeAll(writer, compressed)
	}
	compressBufferPool.Put(buffer)
	return err
}

const (
	// maxCompressedHeaderLen 是压缩帧前缀的最大字节数：
	// 帧长度 VarInt（最多 5 字节）+ 数据长度 VarInt（最多 5 字节）。
	maxCompressedHeaderLen = 10
	// maxPooledFrameCap 限制归还到 pooledFramePool 的单帧缓冲容量，
	// 避免偶发超大帧长期占住对象池内存。
	maxPooledFrameCap = 128 * 1024
)

// frameSliceWriter 将 zlib 压缩输出直接追加到预留前缀空位后的目标切片中，
// 消除中间 bytes.Buffer 与压缩后的整帧二次拷贝。
type frameSliceWriter struct {
	buf []byte
}

func (w *frameSliceWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	return len(p), nil
}

// estimateCompressedCap 为零拷贝压缩帧估算合理的初始容量，减少大包扩容。
func estimateCompressedCap(rawLen int) int {
	est := rawLen/3 + 64
	if est < 512 {
		est = 512
	}
	if est > rawLen+64 {
		est = rawLen + 64
	}
	return est
}

// compressPacketIntoWriter 直接将完整帧（帧长度 VarInt + 数据长度 VarInt + 负载）
// 原地写入 w.buf（复用其容量或按需分配），在偏移 maxCompressedHeaderLen 处直接输出
// zlib 字节流再回填前缀，全程零负载拷贝且不产生额外 io.Writer 堆逃逸。
func compressPacketIntoWriter(w *frameSliceWriter, packet []byte, threshold int32) (start int, err error) {
	if threshold < 0 {
		return 0, fmt.Errorf("compression threshold must not be negative")
	}
	if len(packet) > MaxPacketSize {
		return 0, fmt.Errorf("packet length %d exceeds the maximum %d", len(packet), MaxPacketSize)
	}
	if int64(len(packet)) < int64(threshold) {
		payloadLength := 1 + len(packet)
		total := varIntLen(int32(payloadLength)) + payloadLength
		if cap(w.buf) < total {
			w.buf = make([]byte, 0, total)
		} else {
			w.buf = w.buf[:0]
		}
		w.buf = AppendVarInt(w.buf, int32(payloadLength))
		w.buf = AppendVarInt(w.buf, 0)
		w.buf = append(w.buf, packet...)
		return 0, nil
	}

	wantCap := maxCompressedHeaderLen + estimateCompressedCap(len(packet))
	if cap(w.buf) < wantCap {
		w.buf = make([]byte, maxCompressedHeaderLen, wantCap)
	} else {
		w.buf = w.buf[:maxCompressedHeaderLen]
	}

	compressor := compressWriterPool.Get().(*zlib.Writer)
	compressor.Reset(w)
	_, err = compressor.Write(packet)
	if err == nil {
		err = compressor.Close()
	}
	compressWriterPool.Put(compressor)
	if err != nil {
		return 0, fmt.Errorf("compress packet: %w", err)
	}

	compressedLen := len(w.buf) - maxCompressedHeaderLen
	dataLenSize := varIntLen(int32(len(packet)))
	payloadLength := dataLenSize + compressedLen
	headerLen := varIntLen(int32(payloadLength)) + dataLenSize
	start = maxCompressedHeaderLen - headerLen
	hdr := AppendVarInt(w.buf[start:start], int32(payloadLength))
	_ = AppendVarInt(hdr, int32(len(packet)))
	return start, nil
}

// PooledFrame 是带原子引用计数的零拷贝共享压缩帧。
// 多个网络连接与区块帧缓存可并发读取 Bytes()；所有持有者 Release() 后，
// 底层切片自动归还到 pooledFramePool，实现热路径零拷贝且零帧分配。
type PooledFrame struct {
	writer frameSliceWriter
	start  int
	refs   atomic.Int32
	pinned atomic.Bool
}

var pooledFramePool = sync.Pool{
	New: func() any { return new(PooledFrame) },
}

// Bytes 返回只读的完整网络帧切片；调用方必须仍持有有效引用。
func (f *PooledFrame) Bytes() []byte {
	if f == nil {
		return nil
	}
	return f.writer.buf[f.start:]
}

// Retain 增加一次引用并返回自身，供扇出到多个会话发送队列时使用。
func (f *PooledFrame) Retain() *PooledFrame {
	if f == nil {
		return nil
	}
	f.refs.Add(1)
	return f
}

// Pin 标记该帧已暴露给不参与引用计数的外部 []byte 持有者；
// 引用归零后不会将底层切片放回对象池，避免悬空复用。
func (f *PooledFrame) Pin() {
	if f != nil {
		f.pinned.Store(true)
	}
}

// Release 减少一次引用；当引用归零且未被 Pin 时，将底层缓冲归还对象池。
func (f *PooledFrame) Release() {
	if f == nil {
		return
	}
	if f.refs.Add(-1) != 0 {
		return
	}
	if f.pinned.Load() {
		return
	}
	if cap(f.writer.buf) > maxPooledFrameCap {
		f.writer.buf = nil
	} else {
		f.writer.buf = f.writer.buf[:0]
	}
	f.start = 0
	pooledFramePool.Put(f)
}

// CompressPacketFramePooled 直接在池化缓冲中零拷贝构造完整压缩帧，返回引用计数为 1
// 的 *PooledFrame；调用方（及其扇出目标）用完后必须配对调用 Release。
func CompressPacketFramePooled(packet []byte, threshold int32) (*PooledFrame, error) {
	pf := pooledFramePool.Get().(*PooledFrame)
	pf.pinned.Store(false)
	start, err := compressPacketIntoWriter(&pf.writer, packet, threshold)
	if err != nil {
		if cap(pf.writer.buf) > maxPooledFrameCap {
			pf.writer.buf = nil
		} else {
			pf.writer.buf = pf.writer.buf[:0]
		}
		pf.start = 0
		pooledFramePool.Put(pf)
		return nil, err
	}
	pf.start = start
	pf.refs.Store(1)
	return pf, nil
}

var frameSliceWriterPool = sync.Pool{
	New: func() any { return new(frameSliceWriter) },
}

// CompressPacketFrame 构造 WritePacketWithCompression 将写出的完整帧字节
// （帧长度 varint + 数据长度 varint + 包数据/压缩数据）。直接在预留 10 字节
// 头部空位的目标切片中压缩并回填 VarInt 前缀，零负载拷贝；返回切片只读共享。
func CompressPacketFrame(packet []byte, threshold int32) ([]byte, error) {
	w := frameSliceWriterPool.Get().(*frameSliceWriter)
	w.buf = nil
	start, err := compressPacketIntoWriter(w, packet, threshold)
	out := w.buf
	w.buf = nil
	frameSliceWriterPool.Put(w)
	if err != nil {
		return nil, err
	}
	return out[start:], nil
}

// varIntLen 返回非负 int32 的 VarInt 编码字节数。
func varIntLen(value int32) int {
	switch encoded := uint32(value); {
	case encoded < 1<<7:
		return 1
	case encoded < 1<<14:
		return 2
	case encoded < 1<<21:
		return 3
	case encoded < 1<<28:
		return 4
	default:
		return 5
	}
}

// writeAll 写出全部字节，处理短写。
// WriteFrameBytes 写出 CompressPacketFrame 返回的完整帧（处理短写）。
// 共享广播包（只读）可跨连接直接写出，无需重复压缩。
func WriteFrameBytes(writer io.Writer, frame []byte) error {
	return writeAll(writer, frame)
}

func writeAll(writer io.Writer, data []byte) error {
	for len(data) > 0 {
		written, err := writer.Write(data)
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
		data = data[written:]
	}
	return nil
}

func writeFrame(writer io.Writer, packet []byte) error {
	if len(packet) > MaxPacketSize {
		return fmt.Errorf("packet length %d exceeds the maximum %d", len(packet), MaxPacketSize)
	}
	prefixPtr := varintPrefixPool.Get().(*[10]byte)
	encoded := AppendVarInt(prefixPtr[:0], int32(len(packet)))
	err := writeAll(writer, encoded)
	varintPrefixPool.Put(prefixPtr)
	if err != nil {
		return err
	}
	return writeAll(writer, packet)
}

type byteReader struct {
	reader io.Reader
	buffer [1]byte
}

func newByteReader(reader io.Reader) *byteReader {
	return &byteReader{reader: reader}
}

func (r *byteReader) ReadByte() (byte, error) {
	_, err := io.ReadFull(r.reader, r.buffer[:])
	return r.buffer[0], err
}

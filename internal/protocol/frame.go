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
	for encoded > 0x7f {
		dst = append(dst, byte(encoded&0x7f)|0x80)
		encoded >>= 7
	}
	return append(dst, byte(encoded&0x7f))
}

func DecodeVarInt(data []byte) (int32, int, error) {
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

func ReadPacketWithCompression(reader io.Reader, threshold int32) ([]byte, error) {
	if threshold < 0 {
		return nil, fmt.Errorf("compression threshold must not be negative")
	}
	frame, err := readFrame(reader)
	if err != nil {
		return nil, err
	}
	dataLength, offset, err := DecodeVarInt(frame)
	if err != nil {
		return nil, fmt.Errorf("read uncompressed packet length: %w", err)
	}
	if dataLength == 0 {
		packet := frame[offset:]
		if int64(len(packet)) >= int64(threshold) {
			return nil, fmt.Errorf("uncompressed packet length %d meets compression threshold %d", len(packet), threshold)
		}
		return packet, nil
	}
	if dataLength < 0 || dataLength > MaxPacketSize || dataLength < threshold {
		return nil, fmt.Errorf("invalid uncompressed packet length %d for threshold %d", dataLength, threshold)
	}
	// 解压长度已在包头声明：按声明长度精确分配并读取，避免 io.ReadAll
	// 的扩容复制；解压器本身从池中复用（flate 状态约 40 KiB/次，
	// 高频移动包下每包新建会制造大量 GC 压力）。
	decompressor, err := acquirePacketDecompressor(bytes.NewReader(frame[offset:]))
	if err != nil {
		return nil, fmt.Errorf("create packet decompressor: %w", err)
	}
	packet := make([]byte, int(dataLength))
	_, readErr := io.ReadFull(decompressor, packet)
	if readErr == nil {
		// 声明长度之后不允许还有解压数据；多读一个字节探测 EOF。
		var extra [1]byte
		for probe := 0; probe < 4; probe++ {
			n, probeErr := decompressor.Read(extra[:])
			if n > 0 {
				readErr = fmt.Errorf("decompressed packet is longer than declared length %d", dataLength)
				break
			}
			if probeErr == io.EOF {
				break
			}
			if probeErr != nil {
				readErr = probeErr
				break
			}
		}
	}
	closeErr := decompressor.Close()
	packetDecompressPool.Put(decompressor)
	if readErr != nil {
		return nil, fmt.Errorf("decompress packet: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close packet decompressor: %w", closeErr)
	}
	return packet, nil
}

// packetDecompressPool 复用 zlib 解压器。未预先构造：zlib.NewReader 在
// 创建时需要读取合法头部，空 reader 无法作为池的初始值；首次使用后回池。
var packetDecompressPool sync.Pool

// acquirePacketDecompressor 从池中取得解压器并重置到给定 reader。
func acquirePacketDecompressor(reader io.Reader) (io.ReadCloser, error) {
	if pooled := packetDecompressPool.Get(); pooled != nil {
		decompressor := pooled.(io.ReadCloser)
		if resetter, ok := decompressor.(zlib.Resetter); ok {
			if err := resetter.Reset(reader, nil); err != nil {
				return nil, err
			}
			return decompressor, nil
		}
	}
	return zlib.NewReader(reader)
}

func readFrame(reader io.Reader) ([]byte, error) {
	buffered, ok := reader.(io.ByteReader)
	if !ok {
		buffered = newByteReader(reader)
	}
	length, err := ReadVarInt(buffered)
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
	compressWriterPool = sync.Pool{New: func() any { return zlib.NewWriter(io.Discard) }}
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
	var prefix [10]byte
	if int64(len(packet)) < int64(threshold) {
		payloadLength := 1 + len(packet)
		encoded := AppendVarInt(prefix[:0], int32(payloadLength))
		encoded = AppendVarInt(encoded, 0)
		if err := writeAll(writer, encoded); err != nil {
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
		return fmt.Errorf("compress packet: %w", err)
	}
	compressed := buffer.Bytes()
	payloadLength := varIntLen(int32(len(packet))) + len(compressed)
	encoded := AppendVarInt(prefix[:0], int32(payloadLength))
	encoded = AppendVarInt(encoded, int32(len(packet)))
	if err := writeAll(writer, encoded); err == nil {
		err = writeAll(writer, compressed)
	}
	compressBufferPool.Put(buffer)
	return err
}

// CompressPacketFrame 构造 WritePacketWithCompression 将写出的完整帧字节
// （帧长度 varint + 数据长度 varint + 包数据/压缩数据）。内容与玩家无关的
// 广播包（区块数据、注册表）可构造一次、跨连接共享，免去重复压缩与拷贝；
// 返回的切片只读共享，并发写出安全。
func CompressPacketFrame(packet []byte, threshold int32) ([]byte, error) {
	if threshold < 0 {
		return nil, fmt.Errorf("compression threshold must not be negative")
	}
	if len(packet) > MaxPacketSize {
		return nil, fmt.Errorf("packet length %d exceeds the maximum %d", len(packet), MaxPacketSize)
	}
	if int64(len(packet)) < int64(threshold) {
		// 帧 = varint(0) + 包数据；帧长度前缀 = varint(5+len(packet))。
		// 一次精确分配写完整个帧，避免中间 payload 切片。
		payloadLength := 1 + len(packet) // dataLength=0 的 varint 占 1 字节
		frame := make([]byte, 0, varIntLen(int32(payloadLength))+payloadLength)
		frame = AppendVarInt(frame, int32(payloadLength))
		frame = AppendVarInt(frame, 0)
		return append(frame, packet...), nil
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
		return nil, fmt.Errorf("compress packet: %w", err)
	}

	// 帧格式：帧长度 varint | 数据长度 varint | 压缩数据。
	// compressed 仍指向池化 buffer 的底层数组；必须先把数据复制到返回帧，
	// 之后才能归还 buffer，否则其他 goroutine 会复用并覆盖该内存。
	compressed := buffer.Bytes()
	payloadLength := varIntLen(int32(len(packet))) + len(compressed)
	frame := make([]byte, 0, varIntLen(int32(payloadLength))+payloadLength)
	frame = AppendVarInt(frame, int32(payloadLength))
	frame = AppendVarInt(frame, int32(len(packet)))
	frame = append(frame, compressed...)
	compressBufferPool.Put(buffer)
	return frame, nil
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
	frame := AppendVarInt(make([]byte, 0, 5+len(packet)), int32(len(packet)))
	frame = append(frame, packet...)
	for len(frame) > 0 {
		written, err := writer.Write(frame)
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
		frame = frame[written:]
	}
	return nil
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

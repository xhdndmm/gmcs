//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"compress/zlib"
	"errors"
	"runtime"
	"sync"
	"testing"
)

func TestVarIntRoundTrip(t *testing.T) {
	for _, value := range []int32{0, 1, 127, 128, 255, 2147483647, -1, -2147483648} {
		encoded := AppendVarInt(nil, value)
		decoded, size, err := DecodeVarInt(encoded)
		if err != nil {
			t.Fatalf("DecodeVarInt(%d): %v", value, err)
		}
		if decoded != value || size != len(encoded) {
			t.Fatalf("round trip = (%d, %d), want (%d, %d)", decoded, size, value, len(encoded))
		}
	}
}

// TestAppendVarIntEncoding 固定边界值的 VarInt 字节序列，
// 防止后续改动（例如为静态分析调整掩码与上界判断）改变编码输出。
func TestAppendVarIntEncoding(t *testing.T) {
	for _, test := range []struct {
		value int32
		want  []byte
	}{
		{value: 0, want: []byte{0x00}},
		{value: 1, want: []byte{0x01}},
		{value: 127, want: []byte{0x7f}},
		{value: 128, want: []byte{0x80, 0x01}},
		{value: 255, want: []byte{0xff, 0x01}},
		{value: 300, want: []byte{0xac, 0x02}},
		{value: 2147483647, want: []byte{0xff, 0xff, 0xff, 0xff, 0x07}},
		{value: -1, want: []byte{0xff, 0xff, 0xff, 0xff, 0x0f}},
		{value: -2147483648, want: []byte{0x80, 0x80, 0x80, 0x80, 0x08}},
	} {
		got := AppendVarInt(nil, test.value)
		if !bytes.Equal(got, test.want) {
			t.Fatalf("AppendVarInt(%d) = % x, want % x", test.value, got, test.want)
		}
	}
}

func TestDecodeVarIntRejectsMalformedAndIncompleteValues(t *testing.T) {
	for _, encoded := range [][]byte{{0x80}, {0xff, 0xff, 0xff, 0xff, 0x10}, {0x80, 0x80, 0x80, 0x80, 0x80, 0x00}} {
		if _, _, err := DecodeVarInt(encoded); !errors.Is(err, ErrMalformedVarInt) {
			t.Fatalf("DecodeVarInt(%v) error = %v, want ErrMalformedVarInt", encoded, err)
		}
	}
}

func TestPacketRoundTrip(t *testing.T) {
	want := []byte{0x00, 0x01, 0x02, 0x03}
	var framed bytes.Buffer
	if err := WritePacket(&framed, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPacket(&framed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadPacket() = %v, want %v", got, want)
	}
}

func TestPacketCompressionRoundTrip(t *testing.T) {
	for _, test := range []struct {
		name      string
		packet    []byte
		threshold int32
	}{
		{name: "compressed", packet: []byte{1, 2, 3, 4}, threshold: 2},
		{name: "below threshold", packet: []byte{1}, threshold: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			var framed bytes.Buffer
			if err := WritePacketWithCompression(&framed, test.packet, test.threshold); err != nil {
				t.Fatal(err)
			}
			got, err := ReadPacketWithCompression(&framed, test.threshold)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, test.packet) {
				t.Fatalf("ReadPacketWithCompression() = %v, want %v", got, test.packet)
			}
		})
	}
}

func TestReadPacketWithCompressionRejectsThresholdViolation(t *testing.T) {
	var framed bytes.Buffer
	if err := WritePacket(&framed, []byte{0, 1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPacketWithCompression(&framed, 3); err == nil {
		t.Fatal("expected uncompressed packet at threshold to be rejected")
	}
}

func TestReadPacketRejectsOversizedFrame(t *testing.T) {
	frame := AppendVarInt(nil, MaxPacketSize+1)
	if _, err := ReadPacket(bytes.NewReader(frame)); err == nil {
		t.Fatal("expected oversized frame error")
	}
}

func TestDecodeVarInt(t *testing.T) {
	for _, test := range []struct {
		encoded []byte
		want    int32
		size    int
	}{
		{encoded: []byte{0x00}, want: 0, size: 1},
		{encoded: []byte{0xac, 0x02}, want: 300, size: 2},
	} {
		got, size, err := DecodeVarInt(test.encoded)
		if err != nil || got != test.want || size != test.size {
			t.Fatalf("DecodeVarInt(%v) = (%d, %d, %v), want (%d, %d, nil)", test.encoded, got, size, err, test.want, test.size)
		}
	}
}

// TestWritePacketWithCompressionRoundtrip 验证压缩路径（含对象池复用）的
// 输出可被正确解压还原，且重复调用结果一致。
func TestWritePacketWithCompressionRoundtrip(t *testing.T) {
	packet := make([]byte, 4096)
	for i := range packet {
		packet[i] = byte(i * 31)
	}
	for round := 0; round < 3; round++ {
		var buffer bytes.Buffer
		if err := WritePacketWithCompression(&buffer, packet, 256); err != nil {
			t.Fatal(err)
		}
		decoded, err := ReadPacketWithCompression(&buffer, 256)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if !bytes.Equal(decoded, packet) {
			t.Fatalf("round %d: 解码内容不一致", round)
		}
	}

	// 小包（低于阈值）走未压缩路径。
	small := []byte{1, 2, 3}
	var buffer bytes.Buffer
	if err := WritePacketWithCompression(&buffer, small, 256); err != nil {
		t.Fatal(err)
	}
	decoded, err := ReadPacketWithCompression(&buffer, 256)
	if err != nil || !bytes.Equal(decoded, small) {
		t.Fatalf("small packet: %v %x", err, decoded)
	}
}

func TestCompressPacketFrameConcurrentIntegrity(t *testing.T) {
	// 该测试在修复“压缩 buffer 归还后仍被 append 读取”的竞争前，
	// 普通并发运行就会出现帧内容损坏；-race 下会直接报告数据竞争。
	const workers = 16
	const iterations = 200
	done := make(chan error, workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			packet := make([]byte, 512)
			for i := range packet {
				packet[i] = byte(worker*31 + i)
			}
			for i := 0; i < iterations; i++ {
				frame, err := CompressPacketFrame(packet, 1)
				if err != nil {
					done <- err
					return
				}
				decoded, err := ReadPacketWithCompression(bytes.NewReader(frame), 1)
				if err != nil {
					done <- err
					return
				}
				if !bytes.Equal(decoded, packet) {
					done <- errors.New("compressed frame content corrupted")
					return
				}
			}
			done <- nil
		}(worker)
	}
	for i := 0; i < workers; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

// TestReadPacketWithCompressionRejectsLengthMismatch 验证按声明长度精确读取
// 后仍能拒绝“解压结果比声明更长/更短”的恶意或损坏帧。
func TestReadPacketWithCompressionRejectsLengthMismatch(t *testing.T) {
	packet := []byte("gmcs-compression-length-check")
	makeFrame := func(declared int32) []byte {
		var compressed bytes.Buffer
		writer := zlib.NewWriter(&compressed)
		if _, err := writer.Write(packet); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		payload := AppendVarInt(nil, declared)
		payload = append(payload, compressed.Bytes()...)
		frame := AppendVarInt(nil, int32(len(payload)))
		return append(frame, payload...)
	}
	if _, err := ReadPacketWithCompression(bytes.NewReader(makeFrame(int32(len(packet)-1))), 1); err == nil {
		t.Fatal("声明长度小于实际解压长度时应报错")
	}
	if _, err := ReadPacketWithCompression(bytes.NewReader(makeFrame(int32(len(packet)+1))), 1); err == nil {
		t.Fatal("声明长度大于实际解压长度时应报错")
	}
	if got, err := ReadPacketWithCompression(bytes.NewReader(makeFrame(int32(len(packet)))), 1); err != nil || !bytes.Equal(got, packet) {
		t.Fatalf("正确长度解码失败: %v", err)
	}
}

// TestReadPacketWithCompressionRejectsDecompressionBomb 验证压缩炸弹不会
// 按压缩流的实际展开大小分配内存：声明长度只有 1 字节时必须拒绝，而不是
// 解压出 1 MiB 后再比较。
func TestReadPacketWithCompressionRejectsDecompressionBomb(t *testing.T) {
	payload := make([]byte, 1<<20) // 全零，zlib 压缩后很小
	var compressed bytes.Buffer
	writer := zlib.NewWriter(&compressed)
	if _, err := writer.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	// 数据长度声明为 1，实际解压出 1 MiB。
	body := AppendVarInt(nil, 1)
	body = append(body, compressed.Bytes()...)
	frame := AppendVarInt(nil, int32(len(body)))
	frame = append(frame, body...)
	if _, err := ReadPacketWithCompression(bytes.NewReader(frame), 1); err == nil {
		t.Fatal("压缩炸弹的声明长度不匹配时应报错")
	}
}

// TestReadPacketRejectsTruncatedFrame 验证帧长度大于实际数据时返回错误，
// 而不是阻塞或读取越界。
func TestReadPacketRejectsTruncatedFrame(t *testing.T) {
	frame := AppendVarInt(nil, 10)
	frame = append(frame, 1, 2, 3)
	if _, err := ReadPacket(bytes.NewReader(frame)); err == nil {
		t.Fatal("截断帧应返回错误")
	}
}

// TestCompressPacketFrameRejectsOversizedPacket 验证发送侧也拒绝超大包。
func TestCompressPacketFrameRejectsOversizedPacket(t *testing.T) {
	packet := make([]byte, MaxPacketSize+1)
	if _, err := CompressPacketFrame(packet, 1); err == nil {
		t.Fatal("超过 MaxPacketSize 的包应被拒绝")
	}
}

// TestCompressPacketFramePooledRoundtripAndConcurrentReuse 验证零拷贝池化帧与
// WritePacketWithCompression 逐字节一致，且并发 Retain/Release 无数据竞争。
func TestCompressPacketFramePooledRoundtripAndConcurrentReuse(t *testing.T) {
	for _, size := range []int{0, 16, 255, 256, 4096, 65536} {
		packet := make([]byte, size)
		for i := range packet {
			packet[i] = byte((i * 29) ^ (i >> 2))
		}
		var want bytes.Buffer
		if err := WritePacketWithCompression(&want, packet, 256); err != nil {
			t.Fatalf("size=%d WritePacketWithCompression: %v", size, err)
		}
		pf, err := CompressPacketFramePooled(packet, 256)
		if err != nil {
			t.Fatalf("size=%d CompressPacketFramePooled: %v", size, err)
		}
		if !bytes.Equal(pf.Bytes(), want.Bytes()) {
			pf.Release()
			t.Fatalf("size=%d pooled frame bytes mismatch (got %d, want %d)", size, len(pf.Bytes()), want.Len())
		}
		// 并发扇出到 8 个消费者读取并释放。
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			held := pf.Retain()
			wg.Add(1)
			go func(f *PooledFrame) {
				defer wg.Done()
				defer f.Release()
				got, err := ReadPacketWithCompression(bytes.NewReader(f.Bytes()), 256)
				if err != nil {
					t.Errorf("size=%d ReadPacketWithCompression: %v", size, err)
					return
				}
				if !bytes.Equal(got, packet) {
					t.Errorf("size=%d roundtrip payload mismatch", size)
				}
			}(held)
		}
		pf.Release()
		wg.Wait()
	}
}

// TestReadPacketWithCompressionDoesNotPreallocateMaxSize 验证声明最大解压长度的
// 小型畸形压缩帧不会预分配 2 MiB 缓冲区，避免低带宽内存/GC 放大。
func TestReadPacketWithCompressionDoesNotPreallocateMaxSize(t *testing.T) {
	// 构造合法 zlib 头 + 非法 deflate 体，包头声明解压长度为 MaxPacketSize（2 MiB）。
	var body []byte
	body = AppendVarInt(body, MaxPacketSize)
	body = append(body, 0x78, 0x9c, 0xff, 0xff, 0xff, 0xff)
	var frame []byte
	frame = AppendVarInt(frame, int32(len(body)))
	frame = append(frame, body...)

	// 预热解压器池，排除首次初始化分配。
	_, _ = ReadPacketWithCompression(bytes.NewReader(frame), 1)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := ReadPacketWithCompression(bytes.NewReader(frame), 1)
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("畸形压缩帧应返回错误")
	}
	delta := after.TotalAlloc - before.TotalAlloc
	if delta >= 512*1024 {
		t.Fatalf("小型畸形压缩帧触发过大堆分配：%d bytes（期望远小于 2 MiB）", delta)
	}
}

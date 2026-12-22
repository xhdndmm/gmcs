//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"
	"time"
)

// BenchmarkSavePayloadsCoalesced16 衡量同一区域 16 个区块合并为一次
// SavePayloads（对应异步保存 coalesce 窗口把一段时间内的 dirty 区块一起
// 落盘的收益）。
func BenchmarkSavePayloadsCoalesced16(b *testing.B) {
	dir := b.TempDir()
	payloads := make(map[ChunkPos][]byte, 16)
	for x := 0; x < 16; x++ {
		chunk := NewChunk(x, 0)
		chunk.SetBlockState(1, WorldMinY+100, 1, SandBlock)
		payloads[ChunkPos{X: x, Z: 0}] = compressedPayload(b, chunk)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := SavePayloads(dir, payloads); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSavePayloadsSeparate16 衡量相同 16 个区块逐个调用 SavePayloads
// 的写放大（每个区块都重写一次同一区域文件）。
func BenchmarkSavePayloadsSeparate16(b *testing.B) {
	dir := b.TempDir()
	payloads := make([]map[ChunkPos][]byte, 16)
	for x := 0; x < 16; x++ {
		chunk := NewChunk(x, 0)
		chunk.SetBlockState(1, WorldMinY+100, 1, SandBlock)
		payloads[x] = map[ChunkPos][]byte{{X: x, Z: 0}: compressedPayload(b, chunk)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for _, single := range payloads {
			if err := SavePayloads(dir, single); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkAsyncFlushEnqueue 衡量自动保存调用方提交异步保存的延迟（不含
// 后台写盘；coalesce 窗口设为 1h 避免 worker 在计时期间开始写盘，Close 会
// 通过 asyncStop 立即中断等待）。
func BenchmarkAsyncFlushEnqueue(b *testing.B) {
	w, err := Open(b.TempDir(), FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	w.asyncCoalesce = time.Hour
	chunk, err := w.Chunk(0, 0)
	if err != nil {
		b.Fatal(err)
	}
	chunk.SetBlockState(0, 100, 0, StoneBlock)
	w.MarkDirty(chunk)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		w.QueueFlushAsync()
	}
	b.StopTimer()
}

// BenchmarkFlushDirtyChunkSync 衡量同一区块同步落盘（调用方阻塞到磁盘
// 写完）的延迟，用于与异步入队延迟对比。
func BenchmarkFlushDirtyChunkSync(b *testing.B) {
	w, err := Open(b.TempDir(), FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	chunk, err := w.Chunk(0, 0)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		chunk.SetBlockState(0, 100, 0, StoneBlock)
		w.MarkDirty(chunk)
		if err := w.Flush(); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
}

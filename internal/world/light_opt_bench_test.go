//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func BenchmarkComputeLocalLightFlat(b *testing.B) {
	chunk := FlatGenerator{}.GenerateChunk(0, 0)
	// Place a torch to exercise block light BFS too.
	chunk.SetBlockState(8, 64, 8, TorchBlock)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		chunk.computeLocalLight()
	}
}

func BenchmarkLoadChunkPayloadDecode(b *testing.B) {
	chunk := FlatGenerator{}.GenerateChunk(0, 0)
	chunk.EnsureLight()
	payload := encodeChunkPayload(chunk)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := decodeChunkPayload(payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncodeChunkPayloadReuse(b *testing.B) {
	chunk := FlatGenerator{}.GenerateChunk(0, 0)
	chunk.EnsureLight()
	buf := make([]byte, 0, 128<<10)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		benchSink = encodeChunkPayloadInto(chunk, buf[:0])
	}
}

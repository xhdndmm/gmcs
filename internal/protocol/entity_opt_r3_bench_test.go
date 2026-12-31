//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func BenchmarkAppendAddEntityOptR3(b *testing.B) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	buf := make([]byte, 0, 80)
	b.ReportAllocs()
	for b.Loop() {
		buf = AppendAddEntity(buf[:0], 1, uuid, 150, 1.5, 64, 2.5, 0.01, 0, -0.02, 90, 0)
		if len(buf) == 0 {
			b.Fatal("empty")
		}
	}
}

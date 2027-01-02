package item

import "testing"

func BenchmarkR2001PotDecorations(b *testing.B) {
	var s Stack
	s.SetPotDecorations([]int32{101, 102, 103, 104})
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.PotDecorations()
	}
}

func BenchmarkR2001SetPotDecorations(b *testing.B) {
	decs := []int32{101, 102, 103, 104}
	var s Stack
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.SetPotDecorations(decs)
	}
}

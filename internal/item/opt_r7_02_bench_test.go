package item

import "testing"

func benchProfileSample() PlayerProfile {
	return PlayerProfile{
		Name: "Steve",
		UUID: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		Properties: []ProfileProperty{
			{
				Name:      "textures",
				Value:     "eyJ0ZXh0dXJlcyI6eyJTS0lOIjp7InVybCI6Imh0dHA6Ly90ZXh0dXJlcy5taW5lY3JhZnQubmV0L3RleHR1cmUvYWJjZGVmIn19fQ==",
				Signature: "sig1234567890",
			},
		},
	}
}

func BenchmarkOptR702_AppendProfilePayload(b *testing.B) {
	profile := benchProfileSample()
	buf := make([]byte, 0, 256)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf = AppendProfilePayload(buf[:0], profile)
	}
}

func BenchmarkOptR702_ParseProfilePayload(b *testing.B) {
	payload := AppendProfilePayload(nil, benchProfileSample())
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = ParseProfilePayload(payload)
	}
}

func BenchmarkOptR702_WithPlayerProfile(b *testing.B) {
	profile := benchProfileSample()
	base := Stack{ItemID: 1, Count: 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = base.WithPlayerProfile(profile)
	}
}

func BenchmarkOptR702_SetPotDecorations(b *testing.B) {
	base := Stack{ItemID: 1, Count: 1, Components: []RawComponent{{ID: 10, Data: []byte{1, 2, 3, 4}}}}
	decos := []int32{101, 102, 103, 104}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s := base
		s.SetPotDecorations(decos)
	}
}

func BenchmarkOptR702_PotDecorations(b *testing.B) {
	s := Stack{ItemID: 1, Count: 1}
	s.SetPotDecorations([]int32{101, 102, 103, 104})
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.PotDecorations()
	}
}

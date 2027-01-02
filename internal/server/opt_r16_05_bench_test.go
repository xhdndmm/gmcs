//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/protocol"
)

func BenchmarkR1605ExtractSignedCommandArg(b *testing.B) {
	cmds := [4]string{
		"/say hello world",
		"/MINECRAFT:MSG Steve secret message",
		"/me waves enthusiastically",
		"/tp 0 64 0",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = r1605ExtractSignedCommandArg(cmds[i&3])
	}
}

func BenchmarkR1605ChatLastSeenApplyUpdateEmpty(b *testing.B) {
	v := newChatLastSeenValidator(protocol.ChatLastSeenWindow)
	msg := protocol.SignedChatMessage{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := v.applyUpdate(msg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1605ValidUsername(b *testing.B) {
	names := [4]string{
		"Steve_1234",
		"Alex",
		"Notch_The_First",
		"Bad Name!",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = validUsername(names[i&3])
	}
}

func BenchmarkR1605ExperienceLevel(b *testing.B) {
	totals := [4]int32{100, 1000, 10000, 500000}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = experienceLevel(totals[i&3])
	}
}

func BenchmarkR1605EncodeDecodeShoulderParrotRecord(b *testing.B) {
	snap := &shoulderParrotSnapshot{
		uuid:   [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		health: 6,
		yaw:    90,
		pitch:  15,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rec := encodeShoulderParrotRecord(snap)
		_ = decodeShoulderParrotRecord(rec)
	}
}

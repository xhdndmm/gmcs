package server

import (
	"strconv"
	"testing"
)

func BenchmarkOptR1309_FieldsEffect(b *testing.B) {
	arg := "give @a minecraft:speed 60 2 true"
	var fieldBuf [8]string
	for b.Loop() {
		fields := r1202FieldsASCII(arg, fieldBuf[:])
		if len(fields) != 6 || !r1005EqualFoldASCII(fields[0], "give") {
			b.Fatal("unexpected parse")
		}
	}
}

func BenchmarkOptR1309_FieldsFillBiome(b *testing.B) {
	arg := "0 64 0 15 64 15 minecraft:plains"
	var fieldBuf [8]string
	for b.Loop() {
		fields := r1202FieldsASCII(arg, fieldBuf[:])
		if len(fields) != 7 {
			b.Fatal("unexpected parse")
		}
	}
}

func BenchmarkOptR1309_TrimCommandBlock(b *testing.B) {
	raw := "  /say hello world  "
	for b.Loop() {
		cmd := r1202TrimSpaceASCII(raw)
		if len(cmd) > 0 && cmd[0] == '/' {
			cmd = r1202TrimSpaceASCII(cmd[1:])
		}
		if cmd != "say hello world" {
			b.Fatal("unexpected trim")
		}
	}
}

func BenchmarkOptR1309_RideMessage(b *testing.B) {
	var msgBuf [64]byte
	for b.Loop() {
		out := append(msgBuf[:0], "已让 "...)
		out = strconv.AppendInt(out, 3, 10)
		out = append(out, " 名玩家下坐骑。"...)
		_ = string(out)
	}
}

package server

import (
	"encoding/binary"
	"hash/fnv"
	"testing"
)

func TestR2003FNVMatchesStdlib(t *testing.T) {
	vals := []uint64{0, 1, 42, 0xdeadbeefcafebabe, 0xffffffffffffffff}
	h1 := r2003FNVOffset64
	h2 := fnv.New64a()
	var buf [8]byte
	for _, v := range vals {
		h1 = r2003FNVWriteU64(h1, v)
		binary.LittleEndian.PutUint64(buf[:], v)
		_, _ = h2.Write(buf[:])
	}
	if h1 != h2.Sum64() {
		t.Fatalf("r2003 FNV-1a mismatch: got %x want %x", h1, h2.Sum64())
	}
}

func TestR2003ASCIIHelpers(t *testing.T) {
	if got := r2003LowerASCII("minecraft:stone"); got != "minecraft:stone" {
		t.Fatalf("unexpected lower: %q", got)
	}
	if got := r2003LowerASCII("MiNeCrAfT:StOnE"); got != "minecraft:stone" {
		t.Fatalf("unexpected lower: %q", got)
	}
	if got := r2003TrimSpaceASCII("  hello \t\n"); got != "hello" {
		t.Fatalf("unexpected trim: %q", got)
	}
	if !r2003ContainsFoldASCII("Minecraft Server 1.21.11", "server") {
		t.Fatal("expected contains fold true")
	}
	if r2003ContainsFoldASCII("Minecraft", "terraria") {
		t.Fatal("expected contains fold false")
	}
	var dst []string
	dst = r2003FieldsASCII("  /tp  Alice  0  64  0  ", dst)
	if len(dst) != 5 || dst[0] != "/tp" || dst[1] != "Alice" || dst[4] != "0" {
		t.Fatalf("unexpected fields: %#v", dst)
	}
}

func BenchmarkR2003LowerASCIIAlreadyLower(b *testing.B) {
	s := "minecraft:diamond_pickaxe"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r2003LowerASCII(s)
	}
}

func BenchmarkR2003ContainsFoldASCII(b *testing.B) {
	s := "minecraft:deepslate_diamond_ore"
	sub := "DIAMOND"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r2003ContainsFoldASCII(s, sub)
	}
}

func BenchmarkR2003FieldsASCII(b *testing.B) {
	s := "  /fill  -10  64  -10  10  70  10  minecraft:stone  "
	dst := make([]string, 0, 16)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		dst = r2003FieldsASCII(s, dst)
	}
}

func BenchmarkR2003FNVWriteU64(b *testing.B) {
	b.ReportAllocs()
	h := r2003FNVOffset64
	for i := 0; i < b.N; i++ {
		h = r2003FNVWriteU64(h, uint64(i))
	}
	_ = h
}

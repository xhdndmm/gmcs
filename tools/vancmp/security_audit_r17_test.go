//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestNBTReaderNeedRejectsNegativeAndOverflow(t *testing.T) {
	r := &nbtReader{data: make([]byte, 8), pos: 2}
	if err := r.need(-1); err == nil {
		t.Fatal("expected error for negative length")
	}
	if err := r.need(7); err == nil {
		t.Fatal("expected error for length past EOF")
	}
	if err := r.need(6); err != nil {
		t.Fatalf("unexpected error for exact remaining length: %v", err)
	}
}

func TestNBTReaderRejectsDeepNesting(t *testing.T) {
	var buf bytes.Buffer
	for i := 0; i < maxNBTDepth+1; i++ {
		buf.WriteByte(tagCompound)
		_ = binary.Write(&buf, binary.BigEndian, int16(1))
		buf.WriteByte('a')
	}
	buf.WriteByte(tagEnd)
	r := &nbtReader{data: buf.Bytes()}
	if _, err := r.payload(tagCompound); err == nil {
		t.Fatal("expected error for NBT nesting beyond maxNBTDepth")
	}
}

func TestNBTReaderRejectsNegativeListLength(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteByte(tagByte)
	_ = binary.Write(&buf, binary.BigEndian, int32(-1))
	r := &nbtReader{data: buf.Bytes()}
	if _, err := r.payload(tagList); err == nil {
		t.Fatal("expected error for negative NBT list length")
	}
}

func TestRegionCoordsRejectsInvalidNames(t *testing.T) {
	if _, _, err := regionCoords("r.0.0.mca.bak"); err == nil {
		t.Fatal("expected error for invalid suffix")
	}
	if _, _, err := regionCoords("x.0.0.mca"); err == nil {
		t.Fatal("expected error for invalid prefix")
	}
	x, z, err := regionCoords("r.-1.2.mca")
	if err != nil || x != -1 || z != 2 {
		t.Fatalf("regionCoords = (%d,%d,%v), want (-1,2,nil)", x, z, err)
	}
}

func TestReadRegionBiomeAtRejectsTruncatedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.0.0.mca")
	if err := os.WriteFile(p, make([]byte, 16), 0o600); err != nil {
		t.Fatalf("write truncated region: %v", err)
	}
	if _, err := readRegionBiomeAt(p, 0, 64, 0); err == nil {
		t.Fatal("expected error for truncated region file")
	}
}

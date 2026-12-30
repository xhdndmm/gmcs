//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/binary"
	"testing"
)

func TestSecurityRound5NBTListRemainingBytesCheck(t *testing.T) {
	// TAG_List of TAG_Byte claiming nbtMaxElements (16M) with 0 remaining bytes.
	buf := make([]byte, 0, 5)
	buf = append(buf, nbtTagByte)
	buf = binary.BigEndian.AppendUint32(buf, uint32(nbtMaxElements))
	dec := &nbtDecoder{data: buf}
	if _, err := dec.list(0); err == nil {
		t.Fatal("expected nbtDecoder.list to reject length exceeding remaining bytes")
	}
}

func TestSecurityRound5GenerateRegionBounds(t *testing.T) {
	r := &Router{}
	if _, err := r.GenerateRegion(0, 0, 100000, 100000, false); err == nil {
		t.Fatal("expected GenerateRegion to reject oversized dimensions")
	}
}

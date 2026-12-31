//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package mcnbt

import "testing"

func TestSecurityDecodeLimitedRejectsNonPositiveMaxNodes(t *testing.T) {
	valid := []byte{TagCompound, 0, 0, TagEnd}
	for _, maxNodes := range []int{0, -1, -100} {
		if _, err := DecodeLimited(valid, 1024, maxNodes); err == nil {
			t.Fatalf("DecodeLimited with maxNodes=%d succeeded, want error", maxNodes)
		}
	}
	if _, err := DecodeLimited(valid, 1024, 16); err != nil {
		t.Fatalf("DecodeLimited with valid maxNodes failed: %v", err)
	}
}

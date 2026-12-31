package vanilla

import (
	"strings"
	"testing"
)

func TestSecuritySNBTOutputBounded(t *testing.T) {
	// Build a compound whose uncompressed SNBT would far exceed maxSNBTOutputBytes.
	large := strings.Repeat("a", 128*1024)
	list := make([]any, 0, 32)
	for i := 0; i < 32; i++ {
		list = append(list, large)
	}
	root := nbtCompound{
		"items": list,
	}

	out, ok := nbtValueToSNBT(root)
	if !ok {
		t.Fatal("expected bounded SNBT output rather than failure")
	}
	if len(out) > maxSNBTOutputBytes {
		t.Fatalf("SNBT output length %d exceeded maxSNBTOutputBytes %d", len(out), maxSNBTOutputBytes)
	}

	tpl := templateEntityNBTString(root)
	if len(tpl) > maxSNBTOutputBytes {
		t.Fatalf("templateEntityNBTString length %d exceeded maxSNBTOutputBytes %d", len(tpl), maxSNBTOutputBytes)
	}
}

func TestSecuritySNBTDeepNestingBounded(t *testing.T) {
	var cur any = "leaf"
	for i := 0; i < maxSNBTDepth+10; i++ {
		cur = nbtCompound{"c": cur}
	}
	out, ok := nbtValueToSNBT(cur)
	if !ok {
		t.Fatal("expected bounded SNBT output for deep nesting")
	}
	if len(out) > maxSNBTOutputBytes {
		t.Fatalf("SNBT output length %d exceeded maxSNBTOutputBytes %d", len(out), maxSNBTOutputBytes)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSecurityRound4SNBTKeyEscapingAndDepthLimit(t *testing.T) {
	raw := nbtCompound{
		"normal_key":    "ok",
		"bad:key,space": "val",
	}
	got := templateEntityNBTString(raw)
	if !strings.Contains(got, `"bad:key,space":"val"`) {
		t.Fatalf("expected unsafe SNBT key to be quoted, got %s", got)
	}

	// Deeply nested compound beyond maxSNBTDepth must terminate cleanly.
	deep := nbtCompound{"leaf": int32(1)}
	for i := 0; i < 64; i++ {
		deep = nbtCompound{"n": deep}
	}
	_ = templateEntityNBTString(deep)
}

func TestSecurityRound4PoolElementNestingLimit(t *testing.T) {
	raw := json.RawMessage(`{"type":"minecraft:empty_pool_element"}`)
	for i := 0; i < 25; i++ {
		raw = json.RawMessage(`{"type":"minecraft:list_pool_element","elements":[` + string(raw) + `]}`)
	}
	if _, err := parsePoolElement(raw); err == nil {
		t.Fatal("expected parsePoolElement to reject nesting > 16")
	}
}

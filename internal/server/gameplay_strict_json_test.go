//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
)

func TestStrictJSONValidationAndDatapackEnforcement(t *testing.T) {
	// 1. 合法严格 JSON 应通过。
	valid := []byte(`{"pack":{"min_format":[94,0],"max_format":[94,1],"description":"strict ok"}}`)
	if err := ValidateStrictJSON(valid); err != nil {
		t.Fatalf("合法 JSON 被误拒：%v", err)
	}

	// 2. 各类非严格 JSON 必须被拒绝。
	invalidCases := []struct {
		name string
		raw  []byte
	}{
		{"empty", []byte("")},
		{"utf8_bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"a":1}`)...)},
		{"duplicate_root_key", []byte(`{"a":1,"a":2}`)},
		{"duplicate_nested_key", []byte(`{"outer":{"x":1,"x":2}}`)},
		{"trailing_token", []byte(`{"a":1} {"b":2}`)},
		{"trailing_comma", []byte(`{"a":1,}`)},
		{"line_comment", []byte(`{"a":1 // comment
}`)},
		{"single_quote", []byte(`{'a':1}`)},
		{"unquoted_key", []byte(`{a:1}`)},
	}
	for _, tc := range invalidCases {
		if err := ValidateStrictJSON(tc.raw); err == nil {
			t.Fatalf("%s 应被严格 JSON 校验拒绝", tc.name)
		}
	}

	// 3. 端到端验证：pack.mcmeta、进度、战利品表均拒绝重复键等非严格 JSON。
	if _, err := ParsePackMeta([]byte(`{"pack":{"min_format":94,"max_format":94,"max_format":94}}`)); err == nil {
		t.Fatalf("ParsePackMeta 应拒绝重复键")
	}
	if _, err := parseAdvancement("test:dup", []byte(`{"criteria":{"a":{"trigger":"minecraft:impossible"},"a":{"trigger":"minecraft:impossible"}}}`)); err == nil {
		t.Fatalf("parseAdvancement 应拒绝重复键")
	}
	s := newHopperTestServer(t)
	if err := s.loadLootTableJSON("test:dup_loot", []byte(`{"pools":[],"pools":[]}`)); err == nil {
		t.Fatalf("loadLootTableJSON 应拒绝重复键")
	}
}

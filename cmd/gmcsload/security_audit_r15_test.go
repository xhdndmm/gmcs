//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"testing"
)

func TestAuditR15TruncatedPacketParsersDoNotPanic(t *testing.T) {
	// Out-of-range and truncated inputs must return false/nil instead of panicking.
	if _, _, _, _, _, ok := parseAddEntity([]byte{0x01, 0x02}, 0); ok {
		t.Fatal("expected parseAddEntity to reject truncated UUID")
	}
	if _, _, _, _, _, ok := parseAddEntity([]byte{0x01}, -1); ok {
		t.Fatal("expected parseAddEntity to reject negative offset")
	}
	if _, _, _, _, _, ok := parseAddEntity([]byte{0x01}, 10); ok {
		t.Fatal("expected parseAddEntity to reject offset past end")
	}
	if _, _, _, _, ok := parseEntityPosition([]byte{0x01}, -1); ok {
		t.Fatal("expected parseEntityPosition to reject negative offset")
	}
	if _, _, _, _, ok := parseEntityPosition([]byte{0x01}, 5); ok {
		t.Fatal("expected parseEntityPosition to reject offset past end")
	}
	if ids := parseRemoveEntities([]byte{0x05, 0x01}, 0); ids != nil {
		t.Fatalf("expected parseRemoveEntities to return nil on truncated list, got %v", ids)
	}
	if ids := parseRemoveEntities([]byte{0x01}, -1); ids != nil {
		t.Fatalf("expected parseRemoveEntities to return nil on negative offset, got %v", ids)
	}
	if _, _, err := readStringAt([]byte{0x01}, -1); err == nil {
		t.Fatal("expected readStringAt to reject negative offset")
	}
	if _, _, err := readStringAt([]byte{0x01}, 5); err == nil {
		t.Fatal("expected readStringAt to reject offset past end")
	}
}

func TestAuditR15ReportZeroElapsedAndPacketsDoesNotPanic(t *testing.T) {
	results := []clientResult{
		{
			name: "bot0",
			byID: map[int32]int64{0x01: 0},
		},
	}
	// Must not panic or produce NaN division errors.
	report(results, 0, 1)
}

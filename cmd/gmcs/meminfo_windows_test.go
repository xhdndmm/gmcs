//go:build windows

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import "testing"

func TestAvailableMemoryBytes(t *testing.T) {
	bytes, ok := availableMemoryBytes()
	if !ok || bytes == 0 {
		t.Fatalf("availableMemoryBytes() = %d,%v; GlobalMemoryStatusEx failed", bytes, ok)
	}
}

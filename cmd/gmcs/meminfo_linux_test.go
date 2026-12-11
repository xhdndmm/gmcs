//go:build linux

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import "testing"

func TestParseMemAvailable(t *testing.T) {
	got, ok := parseMemAvailable([]byte("MemTotal: 8192 kB\nMemFree: 512 kB\nMemAvailable: 2048 kB\n"))
	if !ok || got != 2048*1024 {
		t.Fatalf("MemAvailable = %d,%v; want %d,true", got, ok, 2048*1024)
	}
	got, ok = parseMemAvailable([]byte("MemTotal: 8192 kB\nMemFree: 512 kB\n"))
	if !ok || got != 512*1024 {
		t.Fatalf("MemFree fallback = %d,%v; want %d,true", got, ok, 512*1024)
	}
	if _, ok := parseMemAvailable([]byte("MemTotal: 8192 kB\n")); ok {
		t.Fatal("missing available/free should be rejected")
	}
}

func TestAvailableMemoryBytes(t *testing.T) {
	bytes, ok := availableMemoryBytes()
	if !ok || bytes == 0 {
		t.Fatalf("availableMemoryBytes() = %d,%v; /proc/meminfo probe failed", bytes, ok)
	}
}

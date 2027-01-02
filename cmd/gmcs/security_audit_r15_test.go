//go:build linux

package main

import "testing"

func TestParseMemAvailableOverflowAndFallback(t *testing.T) {
	// Overflowing MemAvailable must be ignored in favor of valid MemFree.
	data := []byte("MemAvailable: 18014398509481984 kB\nMemFree: 2048 kB\n")
	got, ok := parseMemAvailable(data)
	if !ok || got != 2048*1024 {
		t.Fatalf("parseMemAvailable(overflow) = %d, %v; want %d, true", got, ok, 2048*1024)
	}

	// Overflowing both entries must return 0, false.
	overflowOnly := []byte("MemAvailable: 999999999999999999999 kB\nMemFree: 18014398509481984 kB\n")
	if got, ok := parseMemAvailable(overflowOnly); ok || got != 0 {
		t.Fatalf("parseMemAvailable(overflowOnly) = %d, %v; want 0, false", got, ok)
	}

	// Normal case prefers MemAvailable.
	normal := []byte("MemFree: 1024 kB\nMemAvailable: 4096 kB\n")
	got, ok = parseMemAvailable(normal)
	if !ok || got != 4096*1024 {
		t.Fatalf("parseMemAvailable(normal) = %d, %v; want %d, true", got, ok, 4096*1024)
	}
}

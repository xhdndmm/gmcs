//go:build windows

package main

import "testing"

func TestAvailableMemoryBytes(t *testing.T) {
	bytes, ok := availableMemoryBytes()
	if !ok || bytes == 0 {
		t.Fatalf("availableMemoryBytes() = %d,%v; GlobalMemoryStatusEx failed", bytes, ok)
	}
}

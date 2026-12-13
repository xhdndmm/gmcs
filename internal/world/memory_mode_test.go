//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"runtime"
	"testing"
)

func TestPrefetchWorkerCount(t *testing.T) {
	tests := []struct {
		name   string
		high   bool
		procs  int
		expect int
	}{
		{"low 1 cpu", false, 1, 1},
		{"low 2 cpu", false, 2, 1},
		{"low 8 cpu", false, 8, 3},
		{"low 20 cpu", false, 20, AsyncPrefetchWorkers},
		{"high 1 cpu", true, 1, 1},
		{"high 4 cpu", true, 4, 2},
		{"high 8 cpu", true, 8, 4},
		{"high 16 cpu", true, 16, 8},
		{"high 20 cpu", true, 20, 8},
		{"high invalid procs", true, 0, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := prefetchWorkerCount(test.high, test.procs); got != test.expect {
				t.Fatalf("prefetchWorkerCount(%v,%d) = %d, want %d", test.high, test.procs, got, test.expect)
			}
		})
	}
}

func TestPrefetchQueueCapacity(t *testing.T) {
	procs := runtime.GOMAXPROCS(0)
	if got, want := prefetchQueueCapacity(false), tuningForLevel(PerformanceLow, procs).PrefetchQueue; got != want {
		t.Fatalf("low queue = %d, want %d", got, want)
	}
	if got, want := prefetchQueueCapacity(true), tuningForLevel(PerformanceHigh, procs).PrefetchQueue; got != want {
		t.Fatalf("high queue = %d, want %d", got, want)
	}
}

// TestPerformanceLevelsMonotonic 验证档位越高并发/队列/缓存不减，且都受 CPU 上限约束。
func TestPerformanceLevelsMonotonic(t *testing.T) {
	for _, procs := range []int{1, 2, 4, 8, 16, 20} {
		low := tuningForLevel(PerformanceLow, procs)
		mid := tuningForLevel(PerformanceMid, procs)
		high := tuningForLevel(PerformanceHigh, procs)
		if low.PrefetchWorkers > mid.PrefetchWorkers || mid.PrefetchWorkers > high.PrefetchWorkers {
			t.Fatalf("procs=%d workers not monotonic: %d/%d/%d", procs, low.PrefetchWorkers, mid.PrefetchWorkers, high.PrefetchWorkers)
		}
		if low.PrefetchQueue > mid.PrefetchQueue || mid.PrefetchQueue > high.PrefetchQueue {
			t.Fatalf("procs=%d queues not monotonic", procs)
		}
		if high.PrefetchWorkers > procs {
			t.Fatalf("procs=%d high workers %d exceed cpu", procs, high.PrefetchWorkers)
		}
		if procs <= 2 && high.PrefetchWorkers != 1 {
			t.Fatalf("procs=%d high workers = %d, want 1", procs, high.PrefetchWorkers)
		}
	}
}

func TestHighPerformanceModeToggle(t *testing.T) {
	old := HighPerformanceMode()
	t.Cleanup(func() { SetHighPerformanceMode(old) })
	SetHighPerformanceMode(true)
	if !HighPerformanceMode() {
		t.Fatal("high performance mode should be enabled")
	}
	SetHighPerformanceMode(false)
	if HighPerformanceMode() {
		t.Fatal("high performance mode should be disabled")
	}
}

func TestOpenDimensionUsesHighPerformanceQueue(t *testing.T) {
	old := HighPerformanceMode()
	t.Cleanup(func() { SetHighPerformanceMode(old) })
	SetHighPerformanceMode(true)
	gameWorld, err := Open(t.TempDir(), FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gameWorld.Close() })
	if got, want := cap(gameWorld.genQueue), tuningForLevel(PerformanceHigh, runtime.GOMAXPROCS(0)).PrefetchQueue; got != want {
		t.Fatalf("high performance genQueue cap = %d, want %d", got, want)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func TestPrefetchWorkerCount(t *testing.T) {
	tests := []struct {
		name   string
		high   bool
		procs  int
		expect int
	}{
		{"low 1 cpu", false, 1, 1},
		{"low 2 cpu", false, 2, 1},
		{"low 8 cpu", false, 8, AsyncPrefetchWorkers},
		{"high 1 cpu", true, 1, 1},
		{"high 4 cpu", true, 4, 4},
		{"high 8 cpu", true, 8, 4},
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
	if got := prefetchQueueCapacity(false); got != prefetchQueueLimit {
		t.Fatalf("low queue = %d, want %d", got, prefetchQueueLimit)
	}
	if got := prefetchQueueCapacity(true); got != prefetchQueueLimit*2 {
		t.Fatalf("high queue = %d, want %d", got, prefetchQueueLimit*2)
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
	if got, want := cap(gameWorld.genQueue), prefetchQueueLimit*2; got != want {
		t.Fatalf("high performance genQueue cap = %d, want %d", got, want)
	}
}

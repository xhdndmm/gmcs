//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestSaveAllWorldsConcurrent 验证手动 /save-all 与周期保存并发执行时
// 不产生错误（写入由各子系统的锁串行化）。race 检测在 Linux CI 执行。
func TestSaveAllWorldsConcurrent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := instance.closeWorlds(); err != nil {
			t.Errorf("closeWorlds: %v", err)
		}
	}()
	chunk, err := instance.testWorld().Chunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	chunk.SetBlockState(0, 64, 0, world.StoneBlock)
	instance.testWorld().MarkDirty(chunk)

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers+1)
	wg.Add(workers + 1)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			instance.tick()
		}
	}()
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			if err := instance.saveAllWorlds(); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("并发保存失败: %v", err)
	}
}

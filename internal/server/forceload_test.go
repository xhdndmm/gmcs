//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/world"
)

func TestForceloadCommandAndPersistence(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/forceload add 0 0 0 15 0 15")
	if !instance.forceLoadedChunk(world.DimensionOverworld, world.ChunkPos{}) {
		t.Fatal("forceload add 未记录区块")
	}
	buf.Reset()
	instance.handleCommand(player, "/forceload query 0 0 0")
	if text := sessionOutputText(t, buf.Bytes()); text == "" {
		t.Fatal("forceload query 无输出")
	}
	if !instance.testWorld().ChunkLoaded(0, 0) {
		t.Fatal("forceload add 未加载区块")
	}
	// 全量卸载应保留 forceload 区块。
	if _, err := instance.testWorld().UnloadAllExcept(func(pos world.ChunkPos) bool {
		return instance.forceLoadedChunk(world.DimensionOverworld, pos)
	}); err != nil {
		t.Fatal(err)
	}
	if !instance.testWorld().ChunkLoaded(0, 0) {
		t.Fatal("全量卸载移除了 forceload 区块")
	}
	cfg := instance.config
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	if !second.forceLoadedChunk(world.DimensionOverworld, world.ChunkPos{}) {
		second.closeWorlds()
		t.Fatal("forceload 添加未持久化")
	}
	second.closeWorlds()
	instance.handleCommand(player, "/forceload remove 0 0 0 15 0 15")
	if instance.forceLoadedChunk(world.DimensionOverworld, world.ChunkPos{}) {
		t.Fatal("forceload remove 未移除区块")
	}
	third, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer third.closeWorlds()
	if third.forceLoadedChunk(world.DimensionOverworld, world.ChunkPos{}) {
		t.Fatal("forceload 移除后持久化仍保留")
	}
}

// TestForceloadSurvivesIdleDimensionRelease 验证无玩家维度的空闲释放
// 不会卸载 forceload 区块。
func TestForceloadSurvivesIdleDimensionRelease(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	instance.handleCommand(player, "/forceload add 0 0 0")
	if !instance.testWorld().ChunkLoaded(0, 0) {
		t.Fatal("前置：区块未加载")
	}
	instance.dimensionIdleGrace = time.Millisecond
	instance.releaseIdleDimensions(nil)
	time.Sleep(2 * time.Millisecond)
	instance.releaseIdleDimensions(nil)
	if !instance.testWorld().ChunkLoaded(0, 0) {
		t.Fatal("空闲维度释放卸载了 forceload 区块")
	}
}

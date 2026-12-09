//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestFallingBlockSpawnAndTickConcurrent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.worldFor(world.DimensionOverworld).Close()

	w := instance.testWorld()
	sand, ok := registry.BlockStateIDs["minecraft:sand"]
	if !ok {
		t.Fatal("sand state missing")
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("stone state missing")
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				instance.tickFallingBlocks()
			}
		}
	}()

	const y = 80
	for i := 0; i < 128; i++ {
		x, z := 32+i, 32
		w.SetBlock(x, y-1, z, stone)
		w.SetBlock(x, y, z, sand)
		instance.tryStartFallingAt(w, world.DimensionOverworld, x, y, z)
	}
	close(stop)
	wg.Wait()
}

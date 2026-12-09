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

func TestProjectileSpawnAndTickConcurrent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.worldFor(world.DimensionOverworld).Close()

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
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
				instance.tickArrows(nil)
			}
		}
	}()

	for i := 0; i < 64; i++ {
		instance.spawnProjectile(world.DimensionOverworld,
			spawnX+float64(i%8), spawnY+8, spawnZ+float64(i/8),
			0, 0, 0, 2, 0, 0, false, 0, instance.arrowTypeID, 0, "an arrow")
		instance.shootDispenserArrow(world.DimensionOverworld,
			[3]int{int(spawnX), int(spawnY) + 8, int(spawnZ)}, "north", false)
		instance.spawnPotionProjectile(world.DimensionOverworld,
			spawnX, spawnY+8, spawnZ, 0, 0, 0, 0, 0, 0, false)
	}

	close(stop)
	wg.Wait()
}

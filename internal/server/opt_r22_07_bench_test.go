//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newR2207BenchServer(b *testing.B) *Server {
	b.Helper()
	w, err := world.Open(b.TempDir(), world.FlatGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = w.Close() })
	s := &Server{
		arrows:        make(map[int32]*arrowEntity),
		arrowsEnabled: true,
		mobs:          make(map[int32]*mob),
		tnts:          make(map[int32]*primedTnt),
		items:         make(map[int32]*itemEntity),
		players:       make(map[[16]byte]*session),
	}
	cache := [3]*world.World{world.DimensionOverworld: w}
	s.worldsCache.Store(&cache)
	s.rules.doMobLoot.Store(false)
	s.rules.mobGriefing.Store(true)
	s.resolveTntRegistryIDs()
	return s
}

func newR2207BenchSession(id int32, uuidByte byte) *session {
	p := newTestSession([16]byte{uuidByte}, false)
	p.entityID = id
	p.joined.Store(true)
	p.writer = io.Discard
	p.setPlayerPosition(0.5, 64, 0.5, 0, 0)
	return p
}

func BenchmarkR2207TickArrowsFlight(b *testing.B) {
	s := newR2207BenchServer(b)
	w := s.worldFor(world.DimensionOverworld)
	w.SetBlockLoaded(0, 64, 0, registry.BlockStateIDs["minecraft:stone"])
	for i := 0; i < 64; i++ {
		id := int32(1000 + i)
		s.arrows[id] = &arrowEntity{
			ID:   id,
			Dim:  world.DimensionOverworld,
			X:    float64(i%8) * 2,
			Y:    80,
			Z:    float64(i/8) * 2,
			VelX: 0.5,
			VelY: 0.1,
			VelZ: 0.5,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, a := range s.arrows {
			a.AgeTicks = 0
			a.X = 0
			a.Y = 80
			a.Z = 0
			a.VelX = 0.5
			a.VelY = 0.1
			a.VelZ = 0.5
		}
		s.tickArrows(nil)
	}
}

func BenchmarkR2207ExplodeTNT(b *testing.B) {
	s := newR2207BenchServer(b)
	w := s.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	obsidian := registry.BlockStateIDs["minecraft:obsidian"]
	// Ensure chunk (0,0) and neighbors are loaded before placing blocks.
	for x := -4; x <= 4; x++ {
		for y := 60; y <= 68; y++ {
			for z := -4; z <= 4; z++ {
				if (x+y+z)&3 == 0 {
					w.SetBlock(x, y, z, obsidian)
				} else {
					w.SetBlock(x, y, z, stone)
				}
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.SetBlockLoaded(0, 64, 0, stone)
		w.SetBlockLoaded(1, 64, 0, stone)
		w.SetBlockLoaded(-1, 64, 0, stone)
		w.SetBlockLoaded(0, 64, 1, stone)
		w.SetBlockLoaded(0, 64, -1, stone)
		s.explode(world.DimensionOverworld, 0.5, 64.5, 0.5, tntExplosionRadius, tntExplosionPower, "TNT", false)
	}
}

func BenchmarkR2207TickPotionClouds(b *testing.B) {
	s := newR2207BenchServer(b)
	player := newR2207BenchSession(1, 1)
	players := []*session{player}
	for i := 0; i < 8; i++ {
		s.potionClouds = append(s.potionClouds, &potionCloud{
			dim:      world.DimensionOverworld,
			x:        0.5,
			y:        64,
			z:        0.5,
			potionID: registry.PotionSwiftness + 1,
			radius:   lingeringPotionRadius,
			age:      lingeringPotionWaitTicks + lingeringPotionApplyTicks - 1,
			wait:     lingeringPotionWaitTicks,
			duration: lingeringPotionDurationTicks,
		})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, c := range s.potionClouds {
			c.age = lingeringPotionWaitTicks + lingeringPotionApplyTicks - 1
			c.radius = lingeringPotionRadius
		}
		s.tickPotionClouds(players)
	}
}

func BenchmarkR2207ApplySplashPotion(b *testing.B) {
	s := newR2207BenchServer(b)
	p1 := newR2207BenchSession(1, 1)
	p2 := newR2207BenchSession(2, 2)
	players := []*session{p1, p2}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.applySplashPotion(world.DimensionOverworld, 0.5, 64, 0.5, registry.PotionSwiftness+1, players)
	}
}

func BenchmarkR2207TickLeashes(b *testing.B) {
	s := newR2207BenchServer(b)
	p1 := newR2207BenchSession(1, 1)
	p1.setPlayerPosition(10, 64, 10, 0, 0)
	players := []*session{p1}
	for i := 0; i < 4; i++ {
		id := int32(500 + i)
		s.mobs[id] = &mob{
			ID:            id,
			UUID:          [16]byte{byte(i + 10)},
			Dim:           world.DimensionOverworld,
			Kind:          mobPig,
			X:             float64(i),
			Y:             64,
			Z:             0,
			Health:        10,
			LeashHolder:   p1.uuid,
			LeashHolderID: p1.entityID,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.entityMu.Lock()
		for _, m := range s.mobs {
			m.X = 0
			m.Y = 64
			m.Z = 0
		}
		s.entityMu.Unlock()
		s.tickLeashes(players)
	}
}

func BenchmarkR2207DisplayMetadataPacket(b *testing.B) {
	s := &Server{}
	blockDisp := newDisplayEntity(42, [16]byte{}, world.DimensionOverworld, displayBlock, 0, 64, 0)
	textDisp := newDisplayEntity(43, [16]byte{}, world.DimensionOverworld, displayText, 0, 64, 0)
	textDisp.TextJSON = `{"text":"Hello"}`
	b.Run("Block", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = s.displayMetadataPacket(blockDisp)
		}
	})
	b.Run("Text", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = s.displayMetadataPacket(textDisp)
		}
	})
}

func BenchmarkR2207ParseSNBTUUID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = parseSNBTUUID("12345678-1234-5678-1234-567812345678")
	}
}

func BenchmarkR2207IsTntBlockState(b *testing.B) {
	tnt := registry.BlockStateIDs["minecraft:tnt"]
	stone := registry.BlockStateIDs["minecraft:stone"]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = isTntBlockState(tnt)
		_ = isTntBlockState(stone)
	}
}

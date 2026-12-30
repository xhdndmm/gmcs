//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 阶段 D3：统一 Brain 家族 benchmark 矩阵。
//
// 每个家族选一个代表生物，32 只放在同一块平坦场地（水生生物在 3 层水池中），
// 无玩家目标，测量纯 Brain/Activity tick 路径。与 BenchmarkBrainMobAITick
// （128 Frog）互补；后续优化使用同一命令/同一代表生物做前后对比：
//
//	go test ./internal/server -run '^$' \
//	  -bench 'BenchmarkBrainFamilyMatrix' -benchmem -benchtime=100ms -count=1

func BenchmarkBrainFamilyMatrix(b *testing.B) {
	families := []struct {
		name string
		kind mobKind
	}{
		{"allay", mobAllay},
		{"axolotl", mobAxolotl},
		{"aquatic_squid", mobSquid},
		{"blaze", mobBlaze},
		{"breeze", mobBreeze},
		{"creaking", mobCreaking},
		{"endermite", mobEndermite},
		{"evoker", mobEvoker},
		{"fish_cod", mobCod},
		{"frog", mobFrog},
		{"ghast", mobGhast},
		{"giant", mobGiant},
		{"guardian", mobGuardian},
		{"illusioner", mobIllusioner},
		{"nautilus", mobNautilus},
		{"parched", mobParched},
		{"phantom", mobPhantom},
		{"pillager", mobPillager},
		{"pufferfish", mobPufferfish},
		{"ravager", mobRavager},
		{"shulker", mobShulker},
		{"silverfish", mobSilverfish},
		{"slime", mobSlime},
		{"tadpole", mobTadpole},
		{"vex", mobVex},
		{"warden", mobWarden},
		{"witch", mobWitch},
		{"wither", mobWither},
	}
	for _, family := range families {
		family := family
		b.Run(family.name, func(b *testing.B) {
			cfg := config.Default()
			cfg.WorldDir = b.TempDir()
			cfg.SpawnMonsters = false
			instance, err := newServer(cfg, testGenerator{})
			if err != nil {
				b.Fatal(err)
			}
			defer instance.worldFor(world.DimensionOverworld).Close()

			instance.worldAge.Store(worldNightStart)
			spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
			gameWorld := instance.worldFor(world.DimensionOverworld)
			baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
			groundY, ok := gameWorld.GroundY(baseX, baseZ)
			if !ok {
				b.Fatal("no ground at spawn area")
			}
			stats := mobKinds[family.kind]
			for dx := -10; dx <= 10; dx++ {
				for dz := -6; dz <= 6; dz++ {
					gameWorld.SetBlock(baseX+dx, int(groundY)-1, baseZ+dz, world.StoneBlock)
					for dy := 0; dy < 4; dy++ {
						if stats.aquatic {
							gameWorld.SetBlock(baseX+dx, int(groundY)+dy, baseZ+dz, world.WaterBlock)
						} else {
							gameWorld.SetBlock(baseX+dx, int(groundY)+dy, baseZ+dz, world.AirBlock)
						}
					}
				}
			}
			const mobCount = 32
			for i := 0; i < mobCount; i++ {
				x := float64(baseX + i%8*2 - 7)
				z := float64(baseZ + i/8*2 - 3)
				y := groundY
				if stats.aquatic {
					y += 1
				} else if stats.flying {
					y += 2
				}
				m := instance.addMob(world.DimensionOverworld, family.kind, x, y, z)
				if m == nil {
					b.Fatalf("生成 %s 失败", stats.name)
				}
				if family.kind == mobVex {
					instance.entityMu.Lock()
					m.LifeTicks = 120000
					instance.entityMu.Unlock()
				}
				if family.kind == mobWarden {
					// 监守者空闲 1200 tick 后会钻地消失，基准需要保持 32 只以测量稳定 Tick 路径。
					instance.entityMu.Lock()
					m.PersistenceRequired = true
					instance.entityMu.Unlock()
				}
			}
			instance.randState.Store(aiTraceSeed)

			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				instance.tickMobs(nil)
			}
			b.StopTimer()

			instance.entityMu.Lock()
			remaining := len(instance.mobs)
			instance.entityMu.Unlock()
			if remaining != mobCount {
				b.Fatalf("剩余生物 %d，期望 %d", remaining, mobCount)
			}
		})
	}
}

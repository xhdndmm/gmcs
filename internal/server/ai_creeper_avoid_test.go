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

// aiCreeperTestSetup 启动一台测试服务器，并把出生点附近整平成一条通道，
// 避免地形与玩家/生物的随机移动干扰距离断言。
func aiCreeperTestSetup(t *testing.T, name string) (*Server, *session, float64, float64, float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := activeSession(t, instance, name)
	px, py, pz, _, _ := player.playerPosition()
	clearCorridor(instance, int(math.Floor(px)), int(math.Floor(py))-1, int(math.Floor(pz)), 1, 10)
	return instance, player, px, py, pz
}

// aiCreeperSpawnFeline 生成一只固定不动的成年猫/豹猫（NoAI），排除随机
// 幼年判定与游荡对距离断言的影响。
func aiCreeperSpawnFeline(t *testing.T, instance *Server, kind mobKind, x, y, z float64) *mob {
	t.Helper()
	feline := instance.addMobSpawnConfigured(world.DimensionOverworld, kind, x, y, z, 0, false, func(m *mob) {
		m.Baby = false
		m.AgeTicks = 0
		m.NoAI = true
	})
	if feline == nil {
		t.Fatalf("生成 %s 失败", mobKinds[kind].name)
	}
	return feline
}

// TestAICreeperFleesNearbyFelineInsteadOfChasingPlayer 验证猫/豹猫在 6 格内
// 时，苦力怕朝远离猫的方向移动，且同一 tick 不再朝玩家追击或点燃引信。
func TestAICreeperFleesNearbyFelineInsteadOfChasingPlayer(t *testing.T) {
	cases := []struct {
		name       string
		playerName string
		kind       mobKind
	}{
		{name: "cat", playerName: "AICreeperCat", kind: mobCat},
		{name: "ocelot", playerName: "AICreeperOcelot", kind: mobOcelot},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance, _, px, py, pz := aiCreeperTestSetup(t, tc.playerName)
			// 玩家在 z、猫在 z+2、苦力怕在 z+4：玩家在苦力怕的追击范围内，
			// 但远离猫的方向（+z）同时也是远离玩家的方向。
			creeper := instance.addMob(world.DimensionOverworld, mobCreeper, px, py, pz+4)
			if creeper == nil {
				t.Fatal("生成苦力怕失败")
			}
			feline := aiCreeperSpawnFeline(t, instance, tc.kind, px, py, pz+2)

			instance.entityMu.Lock()
			beforeFeline := math.Hypot(creeper.X-feline.X, creeper.Z-feline.Z)
			beforePlayer := math.Hypot(creeper.X-px, creeper.Z-pz)
			instance.entityMu.Unlock()
			if beforeFeline > mobCreeperAvoidCatRange {
				t.Fatalf("%s 与苦力怕的初始距离 = %v，应不大于 %v",
					mobKinds[tc.kind].name, beforeFeline, mobCreeperAvoidCatRange)
			}

			instance.tick()

			instance.entityMu.Lock()
			afterFeline := math.Hypot(creeper.X-feline.X, creeper.Z-feline.Z)
			afterPlayer := math.Hypot(creeper.X-px, creeper.Z-pz)
			fuse := creeper.Fuse
			instance.entityMu.Unlock()
			if afterFeline <= beforeFeline {
				t.Fatalf("苦力怕没有远离 %s：距离 %v → %v",
					mobKinds[tc.kind].name, beforeFeline, afterFeline)
			}
			if afterPlayer <= beforePlayer {
				t.Fatalf("苦力怕躲避 %s 时仍朝玩家移动：玩家距离 %v → %v",
					mobKinds[tc.kind].name, beforePlayer, afterPlayer)
			}
			if fuse != 0 {
				t.Fatalf("躲避 %s 时不应点燃引信，Fuse = %d", mobKinds[tc.kind].name, fuse)
			}
		})
	}
}

// TestAICreeperIgnoresFelineOutsideAvoidRange 验证超过 6 格的猫不会触发
// 躲避（helper 不接管 AI、不移动苦力怕）。
func TestAICreeperIgnoresFelineOutsideAvoidRange(t *testing.T) {
	instance, _, px, py, pz := aiCreeperTestSetup(t, "AICreeperFarCat")
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper, px, py, pz)
	if creeper == nil {
		t.Fatal("生成苦力怕失败")
	}
	aiCreeperSpawnFeline(t, instance, mobCat, px, py, pz+mobCreeperAvoidCatRange+0.5)

	mobWorld := instance.worldFor(world.DimensionOverworld)
	instance.entityMu.Lock()
	moved, handled := instance.tickCreeperAvoidCats(mobWorld, creeper, mobKinds[mobCreeper])
	x, z := creeper.X, creeper.Z
	instance.entityMu.Unlock()
	if handled || moved {
		t.Fatalf("超出躲避距离的猫不应触发躲避：handled=%v moved=%v", handled, moved)
	}
	if x != px || z != pz {
		t.Fatalf("苦力怕位置被意外修改：(%v,%v) → (%v,%v)", px, pz, x, z)
	}
}

// TestAICreeperKeepsFuseWithNearbyFeline 验证已经点燃（Fuse>0）的苦力怕
// 不会因为猫在 6 格内而逃跑或取消引信：位置不变，引信继续推进。
func TestAICreeperKeepsFuseWithNearbyFeline(t *testing.T) {
	instance, _, px, py, pz := aiCreeperTestSetup(t, "AICreeperLit")
	// 玩家在 z、苦力怕在 z+2（引信触发范围 3 格内）、猫在 z+4（2 格内）。
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper, px, py, pz+2)
	if creeper == nil {
		t.Fatal("生成苦力怕失败")
	}
	aiCreeperSpawnFeline(t, instance, mobCat, px, py, pz+4)
	instance.entityMu.Lock()
	creeper.Fuse = 1
	instance.entityMu.Unlock()

	instance.tick()

	instance.entityMu.Lock()
	x, z, fuse := creeper.X, creeper.Z, creeper.Fuse
	instance.entityMu.Unlock()
	if x != px || z != pz+2 {
		t.Fatalf("已点燃的苦力怕不应躲避猫：位置 (%v,%v) → (%v,%v)", px, pz+2, x, z)
	}
	if fuse != 2 {
		t.Fatalf("已点燃的苦力怕引信应继续推进到 2，实际 Fuse = %d", fuse)
	}
}

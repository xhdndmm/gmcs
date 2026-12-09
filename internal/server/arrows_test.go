//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestSegmentIntersectsBox 验证箭矢扫掠命中判定（高速箭矢不再穿过目标）。
func TestSegmentIntersectsBox(t *testing.T) {
	box := world.Box{MinX: -0.3, MinY: 0, MinZ: 1.7, MaxX: 0.3, MaxY: 1.95, MaxZ: 2.3}
	cases := []struct {
		name       string
		x0, y0, z0 float64
		x1, y1, z1 float64
		want       bool
	}{
		{"穿过目标", 0, 1, 0, 0, 1, 3, true},
		{"起点在盒内", 0, 1, 2, 0, 1, 3, true},
		{"终点在盒内", 0, 1, 0, 0, 1, 2.2, true},
		{"完全越过", 0, 1, 3, 0, 1, 6, false},
		{"横向偏离", 1.5, 1, 0, 1.5, 1, 3, false},
		{"高度偏离", 0, 3, 0, 0, 3, 3, false},
	}
	for _, tc := range cases {
		if got := segmentIntersectsBox(tc.x0, tc.y0, tc.z0, tc.x1, tc.y1, tc.z1, box); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestSkeletonArrowDropsCreeperMusicDisc 验证骷髅类生物射死苦力怕时按
// creeper_drop_music_discs 标签随机掉落一张唱片。
func TestSkeletonArrowDropsCreeperMusicDisc(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Disc")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(spawnX), int(spawnZ)
	clearCorridor(instance, baseX, int(spawnY)-1, baseZ, 1, 6)

	skeleton := instance.addMob(world.DimensionOverworld, mobSkeleton, spawnX, spawnY, spawnZ-3)
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper, spawnX, spawnY, spawnZ+2)
	if skeleton == nil || creeper == nil {
		t.Fatal("生成测试生物失败")
	}
	instance.entityMu.Lock()
	creeper.Health = 1
	instance.entityMu.Unlock()
	arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 100, 0, 0, false, 0)
	if arrow == nil {
		t.Fatal("生成测试箭失败")
	}
	instance.entityMu.Lock()
	arrow.ShooterMobID = skeleton.ID
	instance.entityMu.Unlock()
	instance.tick()

	instance.entityMu.Lock()
	disc := ""
	for _, drop := range instance.items {
		if name, ok := registry.ItemName(drop.Stack.ItemID); ok && strings.HasPrefix(name, "minecraft:music_disc_") {
			disc = name
			break
		}
	}
	instance.entityMu.Unlock()
	if disc == "" {
		t.Fatal("骷髅射死苦力怕后没有掉落唱片")
	}
}

// TestArrowHitsMobAtHighSpeed 验证 3 格/tick 的玩家箭矢不会穿过 0.6 格宽的
// 生物（旧实现只检查终点会漏判）。
func TestArrowHitsMobAtHighSpeed(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Tunnel")
	player := findSession(t, instance, "Tunnel")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(spawnX), int(spawnZ)
	clearCorridor(instance, baseX, int(spawnY)-1, baseZ, 1, 6)

	// 目标在 +2 格；一 tick 后箭矢终点约 +3 格（已越过生物），扫掠判定应命中。
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+2)
	if arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 6, player.entityID, 0, false, 0); arrow == nil {
		t.Fatal("spawnArrow returned nil")
	}
	instance.tick()

	instance.entityMu.Lock()
	health := zombie.Health
	remaining := len(instance.arrows)
	instance.entityMu.Unlock()
	if health >= mobKinds[mobZombie].health {
		t.Fatalf("高速箭矢穿过了生物：health=%v", health)
	}
	if remaining != 0 {
		t.Fatalf("命中后仍存在 %d 支箭", remaining)
	}
}

// TestSpectralArrowAppliesGlowing 验证光灵箭命中生物时施加 200 tick 发光效果。
func TestSpectralArrowAppliesGlowing(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Spectral")
	player := findSession(t, instance, "Spectral")
	if instance.spectralArrowTypeID == 0 {
		t.Skip("spectral arrow entity type unavailable")
	}
	itemID, err := registry.ItemID("minecraft:spectral_arrow")
	if err != nil {
		t.Fatal(err)
	}
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(spawnX), int(spawnY)-1, int(spawnZ), 1, 6)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+2)
	arrow := instance.spawnProjectile(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 6, player.entityID, 0, false, 0,
		instance.spectralArrowTypeID, itemID, "an arrow")
	if arrow == nil || !arrow.Spectral {
		t.Fatal("光灵箭未标记 Spectral")
	}
	instance.tick()
	instance.entityMu.Lock()
	effect := zombie.Effects[registry.MobEffectGlowing]
	glowing := zombie.Glowing
	instance.entityMu.Unlock()
	if !effect.active || effect.duration < 190 {
		t.Fatalf("光灵箭未施加发光：active=%v duration=%d", effect.active, effect.duration)
	}
	if !glowing {
		t.Fatal("光灵箭未同步实体 Glowing flags")
	}
}

// TestDispenserSpectralArrow 验证发射器使用光灵箭实体/物品，而不是普通箭。
func TestDispenserSpectralArrow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SpecDisp")
	if instance.spectralArrowTypeID == 0 {
		t.Skip("spectral arrow entity type unavailable")
	}
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	if !instance.shootDispenserArrow(world.DimensionOverworld,
		[3]int{int(spawnX), int(spawnY), int(spawnZ)}, "north", true) {
		t.Fatal("发射器未生成光灵箭")
	}
	instance.entityMu.Lock()
	var (
		spectral bool
		typeID   int32
		itemID   int32
		found    bool
	)
	for _, candidate := range instance.arrows {
		spectral = candidate.Spectral
		typeID = candidate.TypeID
		itemID = candidate.ItemID
		found = true
		break
	}
	instance.entityMu.Unlock()
	if !found || !spectral || typeID != instance.spectralArrowTypeID {
		t.Fatalf("发射器光灵箭状态错误：found=%v spectral=%v type=%d", found, spectral, typeID)
	}
	if name, _ := registry.ItemName(itemID); name != "minecraft:spectral_arrow" {
		t.Fatalf("发射器光灵箭物品 = %q", name)
	}
}

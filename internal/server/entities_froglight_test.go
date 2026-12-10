//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 青蛙吞食小史莱姆测试：目标被移除，原位置变成对应群系的蛙明灯。

// TestFrogEatsSmallSlimeForFroglight 验证普通史莱姆被吞食并生成蛙明灯。
func TestFrogEatsSmallSlimeForFroglight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FrogEat")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	frog := instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	if frog == nil {
		t.Fatal("生成青蛙失败")
	}
	slime := instance.addMob(world.DimensionOverworld, mobSlime, x+2, y, z)
	if slime == nil {
		t.Fatal("生成史莱姆失败")
	}
	instance.entityMu.Lock()
	slime.Size = 1
	instance.entityMu.Unlock()
	instance.tick()
	name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(int(x)+2, int(y), int(z)))
	if !ok || name != "minecraft:ochre_froglight" {
		t.Fatalf("青蛙捕食后方块 = %s (ok=%v), want ochre_froglight", name, ok)
	}
	if countMobsOfKind(instance, mobSlime) != 0 {
		t.Fatal("被吞食的史莱姆仍在生物表中")
	}
}

// TestFrogIgnoresLargeSlime 验证大史莱姆不会被吞食。
func TestFrogIgnoresLargeSlime(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FrogBig")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	slime := instance.addMob(world.DimensionOverworld, mobSlime, x+2, y, z)
	if slime == nil {
		t.Fatal("生成史莱姆失败")
	}
	instance.entityMu.Lock()
	slime.Size = 2
	instance.entityMu.Unlock()
	instance.tick()
	if countMobsOfKind(instance, mobSlime) != 1 {
		t.Fatal("大史莱姆被青蛙吞食")
	}
}

// frogBiomeID 返回同步注册表中的群系 ID（测试专用）。
func frogBiomeID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.SyncEntryID("minecraft:worldgen/biome", name)
	if !ok {
		t.Fatalf("同步注册表缺少群系 %s", name)
	}
	return id
}

// setTestBiome 把覆盖 (x,z) 的区块的 4×4 群系网格全部设为 biomeID。
func setTestBiome(t *testing.T, w *world.World, x, z int, biomeID uint16) {
	t.Helper()
	chunk, err := w.Chunk(x>>4, z>>4)
	if err != nil {
		t.Fatalf("加载区块失败: %v", err)
	}
	var grid [16]uint16
	for i := range grid {
		grid[i] = biomeID
	}
	chunk.SetBiomeGrid(grid)
}

// TestFrogVariantFromBiomeTags 验证变体按原版 spawns_*_variant_frogs 群系标签判定，
// 不在任何标签中的群系与未登记群系 ID 回退 temperate。
func TestFrogVariantFromBiomeTags(t *testing.T) {
	cases := []struct {
		biome string
		want  uint8
	}{
		{"minecraft:desert", frogVariantWarm},
		{"minecraft:jungle", frogVariantWarm},
		{"minecraft:mangrove_swamp", frogVariantWarm},
		{"minecraft:snowy_plains", frogVariantCold},
		{"minecraft:ice_spikes", frogVariantCold},
		{"minecraft:plains", frogVariantTemperate},
		{"minecraft:swamp", frogVariantTemperate},
		{"minecraft:ocean", frogVariantTemperate},
	}
	for _, tc := range cases {
		if got := frogVariantForBiome(frogBiomeID(t, tc.biome)); got != tc.want {
			t.Errorf("群系 %s 的变体 = %d, want %d", tc.biome, got, tc.want)
		}
	}
	// 未登记群系 ID（区块未加载、存档损坏、空群系）回退 temperate。
	for _, unknown := range []int32{-1, 900, 65535} {
		if got := frogVariantForBiome(unknown); got != frogVariantTemperate {
			t.Errorf("未知群系 %d 的变体 = %d, want temperate", unknown, got)
		}
	}
}

// TestFrogVariantChoosesFroglight 验证生成 → 吞食整条链路：青蛙生成时按所在
// 群系记录变体，吞食 Size==1 史莱姆后生成该变体对应的蛙明灯。
func TestFrogVariantChoosesFroglight(t *testing.T) {
	cases := []struct {
		name    string
		biomeID int32 // -1 表示保留测试世界的默认群系（plains）
		variant uint8
		light   string
	}{
		{"temperate", -1, frogVariantTemperate, "minecraft:ochre_froglight"},
		{"warm", frogBiomeID(t, "minecraft:desert"), frogVariantWarm, "minecraft:pearlescent_froglight"},
		{"cold", frogBiomeID(t, "minecraft:snowy_plains"), frogVariantCold, "minecraft:verdant_froglight"},
		// 未登记群系回退 temperate → ochre。
		{"unknown", 65535, frogVariantTemperate, "minecraft:ochre_froglight"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			instance, _ := joinServer(t, cfg, "FrogVariant")
			x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
			if tc.biomeID >= 0 {
				setTestBiome(t, instance.testWorld(), int(x), int(z), uint16(tc.biomeID))
			}
			frog := instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
			if frog == nil {
				t.Fatal("生成青蛙失败")
			}
			if frog.FrogVariant != tc.variant {
				t.Fatalf("生成的青蛙变体 = %d, want %d", frog.FrogVariant, tc.variant)
			}
			slime := instance.addMob(world.DimensionOverworld, mobSlime, x+2, y, z)
			if slime == nil {
				t.Fatal("生成史莱姆失败")
			}
			instance.entityMu.Lock()
			slime.Size = 1
			instance.entityMu.Unlock()
			instance.tick()
			name, ok := registry.BlockNameByState(instance.testWorld().BlockAt(int(x)+2, int(y), int(z)))
			if !ok || name != tc.light {
				t.Fatalf("青蛙捕食后方块 = %s (ok=%v), want %s", name, ok, tc.light)
			}
			if countMobsOfKind(instance, mobSlime) != 0 {
				t.Fatal("被吞食的史莱姆仍在生物表中")
			}
		})
	}
}

// TestFrogVariantPersistsAcrossRestart 验证青蛙变体随 entities.json 往返：
// 重启后变体保持，吞食仍生成对应蛙明灯。
func TestFrogVariantPersistsAcrossRestart(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	frog := first.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	if frog == nil {
		t.Fatal("生成青蛙失败")
	}
	frog.FrogVariant = frogVariantCold
	frog.PersistenceRequired = true
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.testWorld().Close() }()
	var restored *mob
	second.entityMu.Lock()
	for _, m := range second.mobs {
		if m.Kind == mobFrog {
			restored = m
		}
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatal("重启后未恢复青蛙")
	}
	if restored.FrogVariant != frogVariantCold {
		t.Fatalf("恢复后的青蛙变体 = %d, want %d", restored.FrogVariant, frogVariantCold)
	}
	if got := froglightForVariant(restored.FrogVariant); got != "minecraft:verdant_froglight" {
		t.Fatalf("恢复后的青蛙吞食蛙明灯 = %s, want verdant_froglight", got)
	}
}

// TestFrogVariantLegacyAndClampedRecords 验证旧存档（无 frog_variant 字段）
// 按 temperate 恢复，越界的变体值被夹到 cold，不会产生未定义变体。
func TestFrogVariantLegacyAndClampedRecords(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	legacy := `{"mobs":[` +
		`{"type":"minecraft:frog","x":8.5,"y":70,"z":8.5,"health":10},` +
		`{"type":"minecraft:frog","x":12.5,"y":70,"z":8.5,"health":10,"frog_variant":9}` +
		"]}\n"
	if err := os.WriteFile(filepath.Join(cfg.WorldDir, entityFileName), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = instance.testWorld().Close() }()
	variants := make(map[float64]uint8, 2)
	instance.entityMu.Lock()
	for _, m := range instance.mobs {
		if m.Kind == mobFrog {
			variants[m.X] = m.FrogVariant
		}
	}
	instance.entityMu.Unlock()
	if len(variants) != 2 {
		t.Fatalf("恢复的青蛙数量 = %d, want 2", len(variants))
	}
	if got := variants[8.5]; got != frogVariantTemperate {
		t.Errorf("旧存档青蛙变体 = %d, want temperate", got)
	}
	if got := variants[12.5]; got != frogVariantCold {
		t.Errorf("越界存档变体 = %d, want cold(2)", got)
	}
}

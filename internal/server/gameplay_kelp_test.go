//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海带生长测试：age 递增，满 25 后在水上方生成新海带。

// TestKelpGrowsUpward 验证年龄推进与新增顶部海带。
func TestKelpGrowsUpward(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "KelpGrow")
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	w := instance.testWorld()
	base, ok := kelpStateWithAge(0)
	if !ok || !w.SetBlock(x, y, z, base) {
		t.Fatal("缺少海带状态")
	}
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	w.SetBlock(x, y+1, z, water)
	if !instance.kelpRandomTick(w, world.DimensionOverworld, x, y, z, base) {
		t.Fatal("海带 age 未推进")
	}
	if got := w.BlockAt(x, y, z); got != base+1 {
		t.Fatalf("age 推进后 = %d, want %d", got, base+1)
	}
	top, _ := kelpStateWithAge(kelpMaxAge)
	w.SetBlock(x, y, z, top)
	if !instance.kelpRandomTick(w, world.DimensionOverworld, x, y, z, top) {
		t.Fatal("海带未长高")
	}
	if got := w.BlockAt(x, y+1, z); got != base {
		t.Fatalf("新海带 = %d, want %d", got, base)
	}
}

// TestKelpNeedsWaterAbove 验证上方不是水时不生长。
func TestKelpNeedsWaterAbove(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "KelpDry")
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	w := instance.testWorld()
	top, _ := kelpStateWithAge(kelpMaxAge)
	w.SetBlock(x, y, z, top)
	w.SetBlock(x, y+1, z, world.AirBlock)
	if instance.kelpRandomTick(w, world.DimensionOverworld, x, y, z, top) {
		t.Fatal("上方无水的海带仍生长")
	}
}

// TestKelpRejectsFlowingWaterAbove 验证海带仅在上方是完整水源（level=0）时生长，
// 浅层流水不会触发向上生长。
func TestKelpRejectsFlowingWaterAbove(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "KelpFlow")
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	w := instance.testWorld()
	top, _ := kelpStateWithAge(kelpMaxAge)
	w.SetBlock(x, y, z, top)
	flowing, ok := registry.BlockStateWithProps("minecraft:water", map[string]string{"level": "3"})
	if !ok {
		t.Fatal("missing flowing water state")
	}
	w.SetBlock(x, y+1, z, flowing)
	if instance.kelpRandomTick(w, world.DimensionOverworld, x, y, z, top) {
		t.Fatal("上方为浅层流水时海带不应生长")
	}
}

// TestGlowLichenMergeFacePreservesExisting 验证发光地衣骨粉合并单面时保留原有朝向位。
func TestGlowLichenMergeFacePreservesExisting(t *testing.T) {
	down, ok := glowLichenStateForFace("down")
	if !ok {
		t.Fatal("missing down glow_lichen")
	}
	merged, ok := glowLichenMergeFace(down, "north")
	if !ok {
		t.Fatal("glowLichenMergeFace(down, north) failed")
	}
	r, ok := glowLichenStateRange()
	if !ok {
		t.Fatal("missing glow_lichen range")
	}
	wantBits := glowLichenFaceBit["down"] | glowLichenFaceBit["north"]
	if gotBits := r.End - merged; gotBits != wantBits {
		t.Fatalf("merged glow_lichen bits = %d, want %d", gotBits, wantBits)
	}
	if _, dup := glowLichenMergeFace(merged, "north"); dup {
		t.Fatal("重复合并已有面应返回 false")
	}
}

// TestDeadCoralPreservesWaterloggedAndFacing 验证珊瑚脱水死亡时保留 waterlogged=false 与 facing。
func TestDeadCoralPreservesWaterloggedAndFacing(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	w := instance.worldFor(world.DimensionOverworld)
	liveBase, ok := registry.BlockStateIDs["minecraft:tube_coral_wall_fan"]
	if !ok {
		t.Fatal("missing tube_coral_wall_fan")
	}
	liveRange, ok := registry.BlockStateRangeOf(liveBase)
	if !ok || liveRange.End <= liveRange.Start {
		t.Fatal("missing tube_coral_wall_fan range")
	}
	// 选择一个非默认、非 waterlogged 的偏移状态（waterlogged=false）。
	live := liveRange.Start + 1
	for s := liveRange.Start; s <= liveRange.End; s++ {
		if !registry.IsWaterloggedState(s) && s != liveBase {
			live = s
			break
		}
	}
	offset := live - liveRange.Start
	w.SetBlock(8, 70, 8, live)
	instance.tickCoral(w, world.DimensionOverworld, 8, 70, 8, live)
	got := w.BlockAtNoLoad(8, 70, 8)
	deadBase := registry.BlockStateIDs["minecraft:dead_tube_coral_wall_fan"]
	deadRange, _ := registry.BlockStateRangeOf(deadBase)
	if got != deadRange.Start+offset || registry.IsWaterloggedState(got) {
		t.Fatalf("dead coral state = %d (waterlogged=%v), want %d (waterlogged=false)",
			got, registry.IsWaterloggedState(got), deadRange.Start+offset)
	}
}

// TestLecternPermissionDistinguishesMayBuildAndGameMaster 验证讲台取书遵循 mayBuild
// （生存/创造允许，冒险/旁观禁止），与命令方块的 canUseGameMasterBlocks（创造+OP）区分。
func TestLecternPermissionDistinguishesMayBuildAndGameMaster(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.Ops = []string{"Admin"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	mk := func(name string, mode config.GameMode) *session {
		s := &session{server: instance, name: name}
		s.gameMode.Store(uint32(mode))
		return s
	}
	if !instance.canTakeLecternBook(mk("Steve", config.GameModeSurvival)) {
		t.Fatal("生存模式应允许从讲台取书")
	}
	if instance.canTakeLecternBook(mk("Adv", config.GameModeAdventure)) {
		t.Fatal("冒险模式不应允许从讲台取书")
	}
	if instance.canUseGameMasterBlocks(mk("Builder", config.GameModeCreative)) {
		t.Fatal("非 OP 创造模式不应具备命令方块权限")
	}
	if !instance.canUseGameMasterBlocks(mk("Admin", config.GameModeCreative)) {
		t.Fatal("OP 创造模式应具备命令方块权限")
	}
}

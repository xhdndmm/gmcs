//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestFallingAnvilDamageFormula 验证铁砧落地伤害公式：
// i = ceil(fallDistance - 1)，伤害 = min(floor(i×2), 40)；1 格以内不伤害。
func TestFallingAnvilDamageFormula(t *testing.T) {
	cases := []struct {
		fall float64
		want float32
	}{
		{0, 0},
		{0.9, 0},
		{1.0, 0},
		{1.01, 2},
		{2.0, 2},
		{2.5, 4},
		{3.0, 4},
		{10.0, 18},
		{20.0, 38},
		{20.5, 40},
		{64.0, 40},
	}
	for _, c := range cases {
		if got := fallingAnvilDamage(c.fall); got != c.want {
			t.Fatalf("fallingAnvilDamage(%v) = %v, want %v", c.fall, got, c.want)
		}
	}
}

// fallingAnvilTestPad 在 (x, z) 清出竖直通道，并把 (x, y-5, z) 设为石头，
// 返回落点格 Y（支撑块正上方一格）。
func fallingAnvilTestPad(t *testing.T, instance *Server, x, y, z int) int {
	t.Helper()
	w := instance.testWorld()
	for dy := -6; dy <= 2; dy++ {
		if !w.SetBlock(x, y+dy, z, world.AirBlock) {
			t.Fatalf("清空 (%d, %d, %d) 失败", x, y+dy, z)
		}
	}
	if !w.SetBlock(x, y-5, z, world.StoneBlock) {
		t.Fatalf("在 (%d, %d, %d) 放置支撑方块失败", x, y-5, z)
	}
	return y - 4
}

// addFallingTestBlock 直接插入一个待落地的落方块实体：Y 取落点格中部、
// VelY 取首个 tick 的重力速度，使一次 tickFallingBlocks 就落地。
// fallDistance 用于精确控制落地时的累计下落距离。
func addFallingTestBlock(t *testing.T, instance *Server, name string, x, y, z, fallDistance float64) *fallingBlock {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块状态 %s", name)
	}
	f := &fallingBlock{
		ID: instance.entityIDs.Add(1), UUID: newEntityUUID(), Dim: world.DimensionOverworld,
		X: x, Y: y, Z: z, State: state, VelY: -0.04, FallDistance: fallDistance,
	}
	instance.entityMu.Lock()
	instance.fallingBlocks[f.ID] = f
	instance.entityMu.Unlock()
	return f
}

// fallingTestBlockCount 返回当前仍在模拟中的下落实体数量。
func fallingTestBlockCount(instance *Server) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return len(instance.fallingBlocks)
}

// TestFallingAnvilSquashesMob 验证落地铁砧伤害落点上的生物、自身按既有逻辑
// 落地为方块并移除实体。5.08 格 → i=5 → 10 点伤害。
func TestFallingAnvilSquashesMob(t *testing.T) {
	instance := newHopperTestServer(t)
	landY := fallingAnvilTestPad(t, instance, 8, 80, 8)
	anvilState := registry.BlockStateIDs["minecraft:anvil"]
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, float64(landY), 8.5)
	startHealth := zombie.Health
	block := addFallingTestBlock(t, instance, "minecraft:anvil", 8.5, float64(landY)+0.5, 8.5, 5)

	instance.tickFallingBlocks()

	if block.FallDistance < 5 || block.FallDistance >= 6 {
		t.Fatalf("落地时下落距离 = %v, want [5,6)", block.FallDistance)
	}
	if got, want := startHealth-zombie.Health, fallingAnvilDamage(block.FallDistance); got != want {
		t.Fatalf("生物伤害 = %v, want %v", got, want)
	}
	if got := startHealth - zombie.Health; got != 10 {
		t.Fatalf("生物伤害 = %v, want 10", got)
	}
	if zombie.Dead {
		t.Fatal("僵尸不应被 10 点铁砧伤害杀死")
	}
	// 原版落地存在概率损坏（anvil → chipped_anvil），因此落点允许两种状态。
	chippedState := registry.BlockStateIDs[chippedAnvilBlockName]
	if got := instance.testWorld().BlockAt(8, landY, 8); got != anvilState && got != chippedState {
		t.Fatalf("落点方块 = %d, want 铁砧 %d 或 chipped_anvil %d", got, anvilState, chippedState)
	}
	if count := fallingTestBlockCount(instance); count != 0 {
		t.Fatalf("落地后仍有 %d 个下落实体", count)
	}
}

// TestFallingAnvilShortFallKeepsMobHealth 验证下落不足一格时铁砧不伤害生物。
func TestFallingAnvilShortFallKeepsMobHealth(t *testing.T) {
	instance := newHopperTestServer(t)
	landY := fallingAnvilTestPad(t, instance, 9, 80, 9)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 9.5, float64(landY), 9.5)
	startHealth := zombie.Health
	block := addFallingTestBlock(t, instance, "minecraft:anvil", 9.5, float64(landY)+0.5, 9.5, 0)

	instance.tickFallingBlocks()

	if block.FallDistance >= 1 {
		t.Fatalf("下落距离 = %v, want <1", block.FallDistance)
	}
	if zombie.Health != startHealth {
		t.Fatalf("短距离落地后生物生命 = %v, want %v", zombie.Health, startHealth)
	}
	if count := fallingTestBlockCount(instance); count != 0 {
		t.Fatalf("落地后仍有 %d 个下落实体", count)
	}
}

// TestFallingSandDoesNotHurtMob 验证沙等普通落方块落地不伤害落点生物。
func TestFallingSandDoesNotHurtMob(t *testing.T) {
	instance := newHopperTestServer(t)
	landY := fallingAnvilTestPad(t, instance, 10, 80, 10)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 10.5, float64(landY), 10.5)
	startHealth := zombie.Health
	addFallingTestBlock(t, instance, "minecraft:sand", 10.5, float64(landY)+0.5, 10.5, 20)

	instance.tickFallingBlocks()

	if zombie.Health != startHealth {
		t.Fatalf("沙子落地后生物生命 = %v, want %v", zombie.Health, startHealth)
	}
	if got := instance.testWorld().BlockAt(10, landY, 10); got != world.SandBlock {
		t.Fatalf("落点方块 = %d, want 沙子 %d", got, world.SandBlock)
	}
	if count := fallingTestBlockCount(instance); count != 0 {
		t.Fatalf("落地后仍有 %d 个下落实体", count)
	}
}

// TestFallingAnvilSquashesPlayer 验证落地铁砧按 falling_anvil 伤害类型
// 扣除落点玩家生命，并移除自身实体。
func TestFallingAnvilSquashesPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Squashed")
	player := findSession(t, instance, "Squashed")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	x, z := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	landY := int(math.Floor(spawnY))
	if !w.SetBlock(x, landY-1, z, world.StoneBlock) {
		t.Fatal("放置支撑方块失败")
	}
	for dy := 0; dy <= 2; dy++ {
		w.SetBlock(x, landY+dy, z, world.AirBlock)
	}
	player.setPlayerPosition(float64(x)+0.5, float64(landY), float64(z)+0.5, 0, 0)
	startHealth, _, _ := player.healthStatus()
	// 伤害类型必须解析到原版 minecraft:falling_anvil（注册表缺失会退化为摔落伤害）。
	if id, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:falling_anvil"); !ok || instance.fallingAnvilDamageTypeID() != id {
		t.Fatalf("falling_anvil 伤害类型未解析：id=%v ok=%v", instance.fallingAnvilDamageTypeID(), ok)
	}
	block := addFallingTestBlock(t, instance, "minecraft:anvil", float64(x)+0.5, float64(landY)+0.5, float64(z)+0.5, 5)

	instance.tickFallingBlocks()

	health, _, _ := player.healthStatus()
	if got, want := startHealth-health, fallingAnvilDamage(block.FallDistance); got != want {
		t.Fatalf("玩家伤害 = %v, want %v", got, want)
	}
	if got := startHealth - health; got != 10 {
		t.Fatalf("玩家伤害 = %v, want 10", got)
	}
	if health <= 0 {
		t.Fatalf("玩家不应被单次铁砧伤害砸死：health=%v", health)
	}
	if count := fallingTestBlockCount(instance); count != 0 {
		t.Fatalf("落地后仍有 %d 个下落实体", count)
	}
}

// TestFallingAnvilDegradeChanceFormula 验证原版概率公式
// 0.05 + ceil(fallDistance - 1) × 0.05；不足 1 格无损坏机会。
func TestFallingAnvilDegradeChanceFormula(t *testing.T) {
	cases := []struct {
		fall float64
		want float64
	}{
		{0, 0},
		{1.0, 0},
		{1.01, 0.10},
		{2.5, 0.15},
		{5.08, 0.30},
		{20.0, 1.0},
		{30.0, 1.5},
	}
	for _, c := range cases {
		if got := anvilFallDegradeChance(c.fall); math.Abs(got-c.want) > 1e-9 {
			t.Fatalf("anvilFallDegradeChance(%v) = %v, want %v", c.fall, got, c.want)
		}
	}
}

// TestFallingAnvilDegradeStatePreservesFacing 验证 anvil → chipped_anvil →
// damaged_anvil → 破碎（不放置/不掉落）且保留 FACING。
func TestFallingAnvilDegradeStatePreservesFacing(t *testing.T) {
	instance := newHopperTestServer(t)
	anvil, ok := registry.StateWithProps("minecraft:anvil", map[string]string{"facing": "east"})
	if !ok {
		t.Fatal("缺少 anvil facing=east 状态")
	}
	chipped, ok := registry.StateWithProps(chippedAnvilBlockName, map[string]string{"facing": "east"})
	if !ok {
		t.Fatal("缺少 chipped_anvil facing=east 状态")
	}
	damaged, ok := registry.StateWithProps(damagedAnvilBlockName, map[string]string{"facing": "east"})
	if !ok {
		t.Fatal("缺少 damaged_anvil facing=east 状态")
	}
	if got, shatter, ok := instance.degradeFallingAnvilState(anvil); !ok || shatter || got != chipped {
		t.Fatalf("anvil 损坏结果 = (%d, shatter=%v, ok=%v)，want chipped %d", got, shatter, ok, chipped)
	}
	if got, shatter, ok := instance.degradeFallingAnvilState(chipped); !ok || shatter || got != damaged {
		t.Fatalf("chipped 损坏结果 = (%d, shatter=%v, ok=%v)，want damaged %d", got, shatter, ok, damaged)
	}
	if _, shatter, ok := instance.degradeFallingAnvilState(damaged); !ok || !shatter {
		t.Fatalf("damaged 损坏结果应 shatter，got shatter=%v ok=%v", shatter, ok)
	}
	// 高落差概率 >= 1，必触发损坏。
	f := &fallingBlock{State: anvil, FallDistance: 30}
	got, shatter, triggered := instance.maybeDegradeFallingAnvil(f)
	if !triggered || shatter || got != chipped {
		t.Fatalf("高落差必触发损坏结果 = (%d, shatter=%v, triggered=%v)", got, shatter, triggered)
	}
}

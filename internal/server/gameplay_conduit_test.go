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

// 潮涌核心测试（实现范围与已知差异见 blocks.go 顶部的“潮涌核心”说明）：
// 框架格数与档位、浸水与最少框架的激活条件、范围玩家的潮涌能量、满框架攻击
// 敌对生物，以及拆框架/离水后不再刷新效果。
//
// 未验证点：本实现只按 3×3×3 外壳（26 格）建模框架，原版完整框架的格数
// （公开资料为 42 格）、外壳之外的位置以及各档位半径的官方常量都没有与官方
// 源码核对；客户端粒子/音效/攻击射线也不在测试范围内。

// conduitTestSpec 是潮涌核心测试的服务端、已加入玩家与导管坐标。
type conduitTestSpec struct {
	server *Server
	player *session
	x      int
	y      int
	z      int
}

// newConduitTestSpec 启动服务器并加入一名玩家，然后在玩家附近清出一处 3×3×3
// 空间作为导管位置（框架方块与导管都写在这里）。
func newConduitTestSpec(t *testing.T) conduitTestSpec {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Keeper")
	player := findSession(t, instance, "Keeper")
	x, y, z := conduitBuildSpot(t, instance, player)
	w := instance.testWorld()
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if !w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock) {
					t.Fatalf("清空导管空间失败 (%d, %d, %d)", x+dx, y+dy, z+dz)
				}
			}
		}
	}
	return conduitTestSpec{server: instance, player: player, x: x, y: y, z: z}
}

// conduitBuildSpot 返回出生点附近的导管坐标：与玩家水平距离 4 格（框架不会与
// 玩家体积重叠，同时仍在最小效果半径内），高度取玩家脚部上方 2 格。
func conduitBuildSpot(t *testing.T, instance *Server, player *session) (int, int, int) {
	t.Helper()
	px, py, pz, _, _ := player.playerPosition()
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	for _, off := range spawnNearOffsets {
		if max(absInt(off[0]), absInt(off[1])) < 4 {
			continue
		}
		x, z := baseX+off[0], baseZ+off[1]
		if !instance.testWorld().ChunkLoaded(x, z) {
			continue
		}
		return x, int(math.Floor(py)) + 2, z
	}
	t.Fatal("出生点附近找不到可用的导管位置")
	return 0, 0, 0
}

// setConduitBlock 在导管坐标写入浸水或干燥的潮涌核心方块状态。
func setConduitBlock(t *testing.T, spec conduitTestSpec, wet bool) {
	t.Helper()
	dry, ok := registry.BlockStateIDs[conduitBlockName]
	if !ok {
		t.Fatal("缺少 minecraft:conduit 默认状态")
	}
	state := dry
	if wet != registry.BlockStateWaterlogged(dry) {
		updated, ok := registry.WaterloggedState(dry, wet)
		if !ok {
			t.Fatalf("minecraft:conduit 不支持 waterlogged=%v", wet)
		}
		state = updated
	}
	if !spec.server.testWorld().SetBlock(spec.x, spec.y, spec.z, state) {
		t.Fatal("写入导管方块失败")
	}
}

// placeConduitFrame 在导管周围放置 count 个框架方块（按 conduitFrameOffsets
// 顺序），其余位置写入石头（非框架方块）。count 超过 26 时按 26 处理。
func placeConduitFrame(t *testing.T, spec conduitTestSpec, name string, count int) {
	t.Helper()
	frame, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块 %s", name)
	}
	count = min(count, conduitFrameFullBlocks)
	w := spec.server.testWorld()
	for index, offset := range conduitFrameOffsets {
		state := world.StoneBlock
		if index < count {
			state = frame
		}
		if !w.SetBlock(spec.x+offset[0], spec.y+offset[1], spec.z+offset[2], state) {
			t.Fatalf("写入框架方块失败（第 %d 个偏移）", index)
		}
	}
}

// tickConduit 直接结算一次导管周期（不经过 Tick 相位，便于确定性断言）。
func tickConduit(spec conduitTestSpec) {
	spec.server.tickConduitAt(spec.server.testWorld(), world.DimensionOverworld,
		[3]int{spec.x, spec.y, spec.z}, []*session{spec.player})
}

// tickToNextConduitPhase 推进服务器 Tick，直到 gameTicks 恰好落在潮涌核心的
// 结算相位（conduitTickInterval 的整数倍）。
func tickToNextConduitPhase(t *testing.T, instance *Server) {
	t.Helper()
	for (instance.gameTicks.Load()+1)%conduitTickInterval != 0 {
		instance.tick()
	}
	instance.tick()
}

// conduitEffectDuration 返回玩家某效果的剩余持续时间（0 表示不存在）。
func conduitEffectDuration(player *session, id int32) int32 {
	for _, effect := range player.activeEffects() {
		if effect.ID == id {
			return effect.Duration
		}
	}
	return 0
}

// advanceEffectDuration 让玩家的全部效果持续时间减少 ticks 个 tick（模拟流逝）。
func advanceEffectDuration(player *session, ticks int) {
	for i := 0; i < ticks; i++ {
		player.tickEffects()
	}
}

// conduitMobHealth 读取生物当前生命值（加锁）。
func conduitMobHealth(instance *Server, m *mob) float32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return m.Health
}

// TestConduitFrameLevels 验证框架格数到档位与效果半径的映射：不足 16 格不激活，
// 16–22 格为第 1 档（32 格），23 格起为第 2 档（48 格），外壳填满为 26 格。
func TestConduitFrameLevels(t *testing.T) {
	cases := []struct {
		blocks int
		level  int
		radius int
	}{
		{0, 0, 0},
		{15, 0, 0},
		{16, 1, conduitMinEffectRange},
		{22, 1, conduitMinEffectRange},
		{23, 2, conduitMinEffectRange + conduitEffectRangeStep},
		{conduitFrameFullBlocks, 2, conduitMinEffectRange + conduitEffectRangeStep},
	}
	for _, c := range cases {
		if got := conduitFrameLevel(c.blocks); got != c.level {
			t.Fatalf("conduitFrameLevel(%d 格) = %d, want %d", c.blocks, got, c.level)
		}
		if got := conduitEffectRange(conduitFrameLevel(c.blocks)); got != c.radius {
			t.Fatalf("%d 格框架的效果半径 = %d, want %d", c.blocks, got, c.radius)
		}
	}
	if conduitFrameFullBlocks != len(conduitFrameOffsets) {
		t.Fatalf("完整框架格数 %d 与外壳偏移数 %d 不一致",
			conduitFrameFullBlocks, len(conduitFrameOffsets))
	}
	// 外壳偏移必须互不相同且不含导管自身位置，否则框架计数会被重复累加。
	seen := make(map[[3]int]bool, len(conduitFrameOffsets))
	for _, offset := range conduitFrameOffsets {
		if offset == [3]int{} {
			t.Fatal("外壳偏移不应包含导管自身位置")
		}
		if seen[offset] {
			t.Fatalf("外壳偏移 %v 重复", offset)
		}
		seen[offset] = true
	}
	if conduitFrameMinBlocks >= conduitFrameFullBlocks {
		t.Fatalf("激活门槛 %d 不应大于等于完整框架 %d",
			conduitFrameMinBlocks, conduitFrameFullBlocks)
	}
}

// TestConduitFrameCountsPrismarineFamily 验证只有海晶石家族方块计入框架：
// 4 种框架方块各计 1 格，石头等非框架方块不计。
func TestConduitFrameCountsPrismarineFamily(t *testing.T) {
	spec := newConduitTestSpec(t)
	w := spec.server.testWorld()
	setConduitBlock(t, spec, true)
	// 空外壳：没有框架方块。
	placeConduitFrame(t, spec, "minecraft:stone", conduitFrameFullBlocks)
	if got := spec.server.conduitFrameBlocks(w, spec.x, spec.y, spec.z); got != 0 {
		t.Fatalf("石头外壳的框架计数 = %d, want 0", got)
	}
	// 4 种框架方块各放一格。
	for index, name := range conduitFrameNames {
		frame, ok := registry.BlockStateIDs[name]
		if !ok {
			t.Fatalf("缺少框架方块 %s", name)
		}
		offset := conduitFrameOffsets[index]
		if !w.SetBlock(spec.x+offset[0], spec.y+offset[1], spec.z+offset[2], frame) {
			t.Fatalf("写入框架方块 %s 失败", name)
		}
	}
	if got := spec.server.conduitFrameBlocks(w, spec.x, spec.y, spec.z); got != len(conduitFrameNames) {
		t.Fatalf("框架计数 = %d, want %d", got, len(conduitFrameNames))
	}
}

// TestConduitActivationRequiresWaterAndFrame 验证激活条件：干燥导管或框架不足
// 16 格都不下发效果，浸水且补到 16 格后才下发全部潮涌能量效果。
func TestConduitActivationRequiresWaterAndFrame(t *testing.T) {
	spec := newConduitTestSpec(t)
	// 框架够但导管不在水中：不激活。
	setConduitBlock(t, spec, false)
	placeConduitFrame(t, spec, "minecraft:prismarine", conduitFrameMinBlocks)
	tickConduit(spec)
	if got := conduitEffectDuration(spec.player, registry.MobEffectConduitPower); got != 0 {
		t.Fatalf("干燥导管下发了潮涌能量：duration = %d", got)
	}
	// 浸水但框架差 1 格：仍不激活。
	setConduitBlock(t, spec, true)
	placeConduitFrame(t, spec, "minecraft:prismarine", conduitFrameMinBlocks-1)
	tickConduit(spec)
	if got := conduitEffectDuration(spec.player, registry.MobEffectConduitPower); got != 0 {
		t.Fatalf("框架 %d 格（不足 %d）仍下发了潮涌能量：duration = %d",
			conduitFrameMinBlocks-1, conduitFrameMinBlocks, got)
	}
	// 浸水且框架达到门槛：四个效果一起下发。
	placeConduitFrame(t, spec, "minecraft:prismarine", conduitFrameMinBlocks)
	tickConduit(spec)
	for _, id := range conduitPowerEffects {
		if got := conduitEffectDuration(spec.player, id); got != conduitPowerDuration {
			t.Fatalf("效果 %d 的 duration = %d, want %d", id, got, conduitPowerDuration)
		}
	}
}

// TestConduitRangeUsesInflatedCube 验证效果范围判定是导管外扩的立方盒：
// 第 1 档 32 格内覆盖，40 格外不覆盖；三个轴用同一容差。
func TestConduitRangeUsesInflatedCube(t *testing.T) {
	radius := conduitEffectRange(conduitFrameLevel(conduitFrameMinBlocks))
	if radius != conduitMinEffectRange {
		t.Fatalf("最低档效果半径 = %d, want %d", radius, conduitMinEffectRange)
	}
	const (
		originX = 0
		originY = 64
		originZ = 0
	)
	if !conduitInRange(originX, originY, originZ, radius, 30.5, 64.5, 0.5) {
		t.Fatal("30 格处的玩家应处于效果范围内")
	}
	if conduitInRange(originX, originY, originZ, radius, 40.5, 64.5, 0.5) {
		t.Fatal("40 格处的玩家不应处于效果范围内")
	}
	if !conduitInRange(originX, originY, originZ, radius, 0.5, 64.5+float64(radius), 0.5) {
		t.Fatal("垂直方向 radius 格处应处于效果范围内")
	}
	if conduitInRange(originX, originY, originZ, radius, 0.5, 64.5+float64(radius)+1, 0.5) {
		t.Fatal("垂直方向超出 radius+0.5 格不应处于效果范围内")
	}
}

// TestConduitFullFrameAttacksHostileMobs 验证满框架攻击：8 格内的敌对生物受到
// 4 点伤害，被动生物与范围外的敌对生物不受影响。
func TestConduitFullFrameAttacksHostileMobs(t *testing.T) {
	spec := newConduitTestSpec(t)
	setConduitBlock(t, spec, true)
	placeConduitFrame(t, spec, "minecraft:sea_lantern", conduitFrameFullBlocks)
	centerX := float64(spec.x) + 0.5
	centerY := float64(spec.y)
	centerZ := float64(spec.z) + 0.5
	zombie := spec.server.addMob(world.DimensionOverworld, mobZombie, centerX+2, centerY, centerZ)
	cow := spec.server.addMob(world.DimensionOverworld, mobCow, centerX-2, centerY, centerZ)
	farZombie := spec.server.addMob(world.DimensionOverworld, mobZombie,
		centerX+float64(conduitAttackRange)+2, centerY, centerZ)
	if zombie == nil || cow == nil || farZombie == nil {
		t.Fatal("生成测试生物失败")
	}
	zombieBefore := conduitMobHealth(spec.server, zombie)
	cowBefore := conduitMobHealth(spec.server, cow)
	farBefore := conduitMobHealth(spec.server, farZombie)
	tickConduit(spec)
	if got := conduitMobHealth(spec.server, zombie); got != zombieBefore-conduitAttackDamage {
		t.Fatalf("范围内的僵尸生命 %v -> %v, want %v",
			zombieBefore, got, zombieBefore-conduitAttackDamage)
	}
	if got := conduitMobHealth(spec.server, cow); got != cowBefore {
		t.Fatalf("被动生物生命 %v -> %v, want 不变", cowBefore, got)
	}
	if got := conduitMobHealth(spec.server, farZombie); got != farBefore {
		t.Fatalf("范围外的僵尸生命 %v -> %v, want 不变", farBefore, got)
	}
}

// TestConduitFrameNotFullSkipsAttack 验证只有完整框架才攻击：16 格框架激活后
// 只下发效果，不伤害范围内的敌对生物。
func TestConduitFrameNotFullSkipsAttack(t *testing.T) {
	spec := newConduitTestSpec(t)
	setConduitBlock(t, spec, true)
	placeConduitFrame(t, spec, "minecraft:prismarine_bricks", conduitFrameMinBlocks)
	zombie := spec.server.addMob(world.DimensionOverworld, mobZombie,
		float64(spec.x)+0.5+2, float64(spec.y), float64(spec.z)+0.5)
	if zombie == nil {
		t.Fatal("生成测试僵尸失败")
	}
	before := conduitMobHealth(spec.server, zombie)
	tickConduit(spec)
	if got := conduitMobHealth(spec.server, zombie); got != before {
		t.Fatalf("非完整框架（%d 格）不应攻击生物：生命 %v -> %v", conduitFrameMinBlocks, before, got)
	}
	if got := conduitEffectDuration(spec.player, registry.MobEffectConduitPower); got != conduitPowerDuration {
		t.Fatalf("非完整框架仍应下发效果：duration = %d, want %d", got, conduitPowerDuration)
	}
}

// TestConduitStopsRefreshingAfterFrameBrokenOrDry 验证失效：框架被拆到 15 格
// 或导管离开水后不再刷新效果；已下发效果保持原样（原版不会因失效而移除效果）。
func TestConduitStopsRefreshingAfterFrameBrokenOrDry(t *testing.T) {
	spec := newConduitTestSpec(t)
	setConduitBlock(t, spec, true)
	placeConduitFrame(t, spec, "minecraft:dark_prismarine", conduitFrameMinBlocks)
	tickConduit(spec)
	if got := conduitEffectDuration(spec.player, registry.MobEffectConduitPower); got != conduitPowerDuration {
		t.Fatalf("激活后 duration = %d, want %d", got, conduitPowerDuration)
	}
	// 激活状态下再次结算：持续时间刷新回满。
	advanceEffectDuration(spec.player, 5)
	tickConduit(spec)
	if got := conduitEffectDuration(spec.player, registry.MobEffectConduitPower); got != conduitPowerDuration {
		t.Fatalf("激活状态下未刷新效果：duration = %d, want %d", got, conduitPowerDuration)
	}
	// 拆掉 1 格框架（15 格 < 16）：不再刷新。
	broken := conduitFrameOffsets[0]
	if !spec.server.testWorld().SetBlock(spec.x+broken[0], spec.y+broken[1], spec.z+broken[2], world.StoneBlock) {
		t.Fatal("拆除框架方块失败")
	}
	advanceEffectDuration(spec.player, 5)
	tickConduit(spec)
	if got := conduitEffectDuration(spec.player, registry.MobEffectConduitPower); got != conduitPowerDuration-5 {
		t.Fatalf("框架被拆后仍在刷新：duration = %d, want %d", got, conduitPowerDuration-5)
	}
	// 恢复框架：重新刷新。
	placeConduitFrame(t, spec, "minecraft:dark_prismarine", conduitFrameMinBlocks)
	advanceEffectDuration(spec.player, 5)
	tickConduit(spec)
	if got := conduitEffectDuration(spec.player, registry.MobEffectConduitPower); got != conduitPowerDuration {
		t.Fatalf("框架恢复后未刷新：duration = %d, want %d", got, conduitPowerDuration)
	}
	// 导管离开水：不再刷新（效果本身保留到自然到期）。
	setConduitBlock(t, spec, false)
	advanceEffectDuration(spec.player, 5)
	tickConduit(spec)
	for _, id := range conduitPowerEffects {
		if got := conduitEffectDuration(spec.player, id); got != conduitPowerDuration-5 {
			t.Fatalf("导管离水后效果 %d 仍在刷新：duration = %d, want %d",
				id, got, conduitPowerDuration-5)
		}
	}
}

// TestConduitTickedByServerFrame 验证潮涌核心挂在服务器 Tick 帧上：推进到下一个
// 结算相位后，范围玩家获得潮涌能量。
func TestConduitTickedByServerFrame(t *testing.T) {
	spec := newConduitTestSpec(t)
	setConduitBlock(t, spec, true)
	placeConduitFrame(t, spec, "minecraft:prismarine", conduitFrameMinBlocks)
	tickToNextConduitPhase(t, spec.server)
	if got := conduitEffectDuration(spec.player, registry.MobEffectConduitPower); got != conduitPowerDuration {
		t.Fatalf("Tick 帧结算后 duration = %d, want %d", got, conduitPowerDuration)
	}
}

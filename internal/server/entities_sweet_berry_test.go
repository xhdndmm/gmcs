//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// sweetBerryState 返回指定年龄的甜浆果丛方块状态。
func sweetBerryState(t *testing.T, age int) uint16 {
	t.Helper()
	defaultState, ok := registry.BlockStateIDs[sweetBerryBushName]
	if !ok {
		t.Fatal("缺少甜浆果丛方块状态")
	}
	state, ok := registry.BlockStateWithAge(defaultState, age)
	if !ok {
		t.Fatalf("缺少 age=%d 的甜浆果丛方块状态", age)
	}
	return state
}

// sweetBerryDrops 返回世界中甜浆果掉落物的总数量与堆数。
func sweetBerryDrops(instance *Server) (count int32, stacks int) {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, entity := range instance.items {
		if name, ok := registry.ItemName(entity.Stack.ItemID); ok && name == "minecraft:sweet_berries" {
			count += entity.Stack.Count
			stacks++
		}
	}
	return count, stacks
}

// TestSweetBerryBushPickRipeBerries 验证成熟（age=3）的甜浆果丛右键后掉落
// 2–3 个甜浆果并把年龄改回 1（原版 SweetBerryBushBlock.useWithoutItem）。
func TestSweetBerryBushPickRipeBerries(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	player := &session{server: instance, name: "Picker", writer: io.Discard}
	w := instance.testWorld()
	x, y, z := 5, 100, 5
	if !w.SetBlock(x, y, z, sweetBerryState(t, sweetBerryRipeAge)) {
		t.Fatal("无法放置成熟的甜浆果丛")
	}
	use := protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}
	if !instance.tryPickSweetBerries(player, w, use, w.BlockAt(x, y, z)) {
		t.Fatal("成熟的甜浆果丛应可采摘")
	}
	picked := w.BlockAt(x, y, z)
	if name, ok := registry.BlockNameByState(picked); !ok || name != sweetBerryBushName {
		t.Fatalf("采摘后方块 = %q (ok=%v), want %q", name, ok, sweetBerryBushName)
	}
	if age, ok := registry.BlockStateAge(picked); !ok || age != sweetBerryPickedAge {
		t.Fatalf("采摘后 age=%d (ok=%v), want %d", age, ok, sweetBerryPickedAge)
	}
	count, stacks := sweetBerryDrops(instance)
	if stacks != 1 || count < 2 || count > 3 {
		t.Fatalf("采摘掉落 = %d 个 / %d 堆, want 2–3 个一堆", count, stacks)
	}
}

// TestSweetBerryBushNotRipeNotPicked 验证 age 0–2 的甜浆果丛不响应右键
// （原版只在 AGE == 3 时采摘），方块与掉落都不变。
func TestSweetBerryBushNotRipeNotPicked(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	player := &session{server: instance, name: "Picker", writer: io.Discard}
	w := instance.testWorld()
	x, y, z := 5, 100, 5
	for age := 0; age < sweetBerryRipeAge; age++ {
		state := sweetBerryState(t, age)
		if !w.SetBlock(x, y, z, state) {
			t.Fatalf("无法放置 age=%d 的甜浆果丛", age)
		}
		if instance.tryPickSweetBerries(player, w, protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}, state) {
			t.Fatalf("age=%d 的甜浆果丛不应可采摘", age)
		}
		if got := w.BlockAt(x, y, z); got != state {
			t.Fatalf("age=%d 的甜浆果丛被修改：%d -> %d", age, state, got)
		}
	}
	if count, stacks := sweetBerryDrops(instance); count != 0 || stacks != 0 {
		t.Fatalf("未成熟的丛产生了掉落：%d 个 / %d 堆", count, stacks)
	}
}

// TestSweetBerryBushGrowthState 验证生长状态机：光照充足时随机刻每次只长一级、
// 成熟后不再生长、光照不足（< 9）时不生长；登记后由 cropRandomTick 路径驱动。
func TestSweetBerryBushGrowthState(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 6)
	w := instance.testWorld()
	y := groundY + 1
	if light := cropLightLevel(w, x, y+1, z); light < sweetBerryGrowLight {
		t.Fatalf("测试场地光照不足：light=%d, want >= %d", light, sweetBerryGrowLight)
	}
	state := sweetBerryState(t, 1)
	if !w.SetBlock(x, y, z, state) {
		t.Fatal("无法放置甜浆果丛")
	}
	grown := false
	for i := 0; i < 500 && !grown; i++ {
		next, ok := instance.sweetBerryRandomTick(w, x, y, z, state)
		if !ok {
			continue
		}
		age, ageOK := registry.BlockStateAge(next)
		if !ageOK || age != 2 {
			t.Fatalf("age=1 的生长结果 age=%d (ok=%v), want 2", age, ageOK)
		}
		grown = true
	}
	if !grown {
		t.Fatal("光照充足时甜浆果丛在 500 个随机刻内未生长")
	}
	ripe := sweetBerryState(t, sweetBerryRipeAge)
	for i := 0; i < 500; i++ {
		if _, ok := instance.sweetBerryRandomTick(w, x, y, z, ripe); ok {
			t.Fatal("成熟的甜浆果丛不应继续生长")
		}
	}
	// 光照不足：地下暗室中的甜浆果丛不生长。
	darkX, darkZ := 60, 60
	darkY := darkFarmSpot(t, instance, darkX, darkZ)
	w.SetBlock(darkX, darkY+1, darkZ, state)
	if light := cropLightLevel(w, darkX, darkY+2, darkZ); light >= sweetBerryGrowLight {
		t.Fatalf("暗室光照 = %d, want < %d", light, sweetBerryGrowLight)
	}
	for i := 0; i < 2000; i++ {
		if _, ok := instance.sweetBerryRandomTick(w, darkX, darkY+1, darkZ, state); ok {
			t.Fatal("光照不足时甜浆果丛不应生长")
		}
	}
	// 端到端：登记为随机刻作物后由 tickCrops 推进（选中概率 3/4096）。
	if !w.SetBlock(x, y, z, state) {
		t.Fatal("无法重新放置甜浆果丛")
	}
	instance.registerCrop(world.DimensionOverworld, x, y, z)
	for i := 0; i < 100000; i++ {
		instance.tickCrops()
		if age, ok := registry.BlockStateAge(w.BlockAt(x, y, z)); ok && age > 1 {
			return
		}
	}
	t.Fatal("已登记的甜浆果丛在 100000 tick 内未生长")
}

// TestSweetBerryBushDamagesMovingPlayer 验证玩家在 age > 0 的甜浆果丛中水平
// 移动时受到 1 点伤害，静止时不受伤（原版 SweetBerryBushBlock.entityInside）。
func TestSweetBerryBushDamagesMovingPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Pricked")
	player := findSession(t, instance, "Pricked")
	w := instance.testWorld()

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnY)), int(math.Floor(spawnZ))
	flattenTestArea(instance, baseX, baseY, baseZ, 3)
	if !w.SetBlock(baseX, baseY, baseZ, sweetBerryState(t, sweetBerryRipeAge)) {
		t.Fatal("无法在玩家脚下放置甜浆果丛")
	}
	px, py, pz := float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5
	// 两个相同的位置采样：本 tick 没有水平位移。
	player.setPlayerPosition(px, py, pz, 0, 0)
	player.setPlayerPosition(px, py, pz, 0, 0)
	healthBefore, _, _ := player.healthStatus()
	instance.tick()
	if health, _, _ := player.healthStatus(); health != healthBefore {
		t.Fatalf("丛中静止时不应受伤：%v -> %v", healthBefore, health)
	}

	// 水平移动 0.2 格（任一轴 >= 0.003）→ 受到 1 点伤害。
	player.setPlayerPosition(px+0.2, py, pz, 0, 0)
	instance.tick()
	healthAfter, _, _ := player.healthStatus()
	if want := healthBefore - sweetBerryDamage; healthAfter != want {
		t.Fatalf("丛内移动后生命值 = %v, want %v", healthAfter, want)
	}
}

// TestSweetBerryBushCreativeImmune 验证创造模式玩家在甜浆果丛中移动不受伤害
// （伤害结算与护甲/无敌帧共用 applyDamage 的游戏模式免疫）。
func TestSweetBerryBushCreativeImmune(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CreativeBerry")
	player := findSession(t, instance, "CreativeBerry")
	w := instance.testWorld()

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseY, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnY)), int(math.Floor(spawnZ))
	flattenTestArea(instance, baseX, baseY, baseZ, 3)
	if !w.SetBlock(baseX, baseY, baseZ, sweetBerryState(t, sweetBerryRipeAge)) {
		t.Fatal("无法在玩家脚下放置甜浆果丛")
	}
	player.setGameMode(uint8(config.GameModeCreative))
	px, py, pz := float64(baseX)+0.5, float64(baseY), float64(baseZ)+0.5
	player.setPlayerPosition(px, py, pz, 0, 0)
	player.setPlayerPosition(px, py, pz, 0, 0)
	healthBefore, _, _ := player.healthStatus()
	player.setPlayerPosition(px+0.2, py, pz, 0, 0)
	instance.tick()
	if health, _, _ := player.healthStatus(); health != healthBefore {
		t.Fatalf("创造模式玩家在丛中移动受伤：%v -> %v", healthBefore, health)
	}
}

// TestSweetBerryBushSlowsEntitiesInBush 验证丛中减速：原版
// makeStuckInBlock(Vec3(0.8, 0.75, 0.8)) 的乘数，以及任意年龄的丛都会让生物
// 减速（狐狸/蜜蜂免疫）。
func TestSweetBerryBushSlowsEntitiesInBush(t *testing.T) {
	if horizontal, vertical := sweetBerryStuckSpeed(false); horizontal != 1 || vertical != 1 {
		t.Fatalf("不在丛中时速度乘数 = (%v,%v), want (1,1)", horizontal, vertical)
	}
	if horizontal, vertical := sweetBerryStuckSpeed(true); horizontal != sweetBerryStuckHorizontal || vertical != sweetBerryStuckVertical {
		t.Fatalf("丛中速度乘数 = (%v,%v), want (%v,%v)",
			horizontal, vertical, sweetBerryStuckHorizontal, sweetBerryStuckVertical)
	}

	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 6)
	w := instance.testWorld()
	bushAge := 0 // 无碰撞盒的幼年丛同样减速，只是不造成伤害。
	if !w.SetBlock(x, groundY+1, z, sweetBerryState(t, bushAge)) {
		t.Fatal("无法放置甜浆果丛")
	}
	cow := instance.addMob(world.DimensionOverworld, mobCow,
		float64(x)+0.5, float64(groundY+1), float64(z)+0.5)
	if cow == nil {
		t.Fatal("生成牛失败")
	}
	instance.entityMu.Lock()
	cow.NoAI = true
	_, slowed, hit := instance.tickMobSweetBerry(w, cow)
	instance.entityMu.Unlock()
	if !slowed {
		t.Fatal("丛中的生物应被减速")
	}
	if hit {
		t.Fatal("age=0 的甜浆果丛不应造成伤害")
	}
	// 移走丛：不再减速。
	if !w.SetBlock(x, groundY+1, z, world.AirBlock) {
		t.Fatal("无法移除甜浆果丛")
	}
	instance.entityMu.Lock()
	_, slowed, _ = instance.tickMobSweetBerry(w, cow)
	instance.entityMu.Unlock()
	if slowed {
		t.Fatal("离开甜浆果丛后不应减速")
	}
	// 狐狸免疫（原版 entityInside 排除 FOX/BEE）。
	if !w.SetBlock(x, groundY+1, z, sweetBerryState(t, bushAge)) {
		t.Fatal("无法重新放置甜浆果丛")
	}
	fox := instance.addMob(world.DimensionOverworld, mobFox,
		float64(x)+0.5, float64(groundY+1), float64(z)+0.5)
	if fox == nil {
		t.Fatal("生成狐狸失败")
	}
	instance.entityMu.Lock()
	fox.NoAI = true
	_, slowed, hit = instance.tickMobSweetBerry(w, fox)
	instance.entityMu.Unlock()
	if slowed || hit {
		t.Fatalf("狐狸应免疫甜浆果丛：slowed=%v hit=%v", slowed, hit)
	}
}

// TestSweetBerryBushDamagesMovingMob 验证生物在 age > 0 的甜浆果丛中水平移动
// 时受到 1 点伤害，静止时不受伤（原版 SweetBerryBushBlock.entityInside）。
func TestSweetBerryBushDamagesMovingMob(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 6)
	w := instance.testWorld()
	if !w.SetBlock(x, groundY+1, z, sweetBerryState(t, sweetBerryRipeAge)) {
		t.Fatal("无法放置甜浆果丛")
	}
	cow := instance.addMob(world.DimensionOverworld, mobCow,
		float64(x)+0.5, float64(groundY+1), float64(z)+0.5)
	if cow == nil {
		t.Fatal("生成牛失败")
	}
	instance.entityMu.Lock()
	cow.NoAI = true
	cow.PersistenceRequired = true
	healthBefore := cow.Health
	instance.entityMu.Unlock()

	instance.tick()
	instance.entityMu.Lock()
	healthStill := cow.Health
	instance.entityMu.Unlock()
	if healthStill != healthBefore {
		t.Fatalf("丛中静止的生物不应受伤：%v -> %v", healthBefore, healthStill)
	}

	// 水平移动 0.2 格（任一轴 >= 0.003）→ 受到 1 点伤害。
	instance.entityMu.Lock()
	cow.X += 0.2
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	healthMoved := cow.Health
	instance.entityMu.Unlock()
	if want := healthStill - sweetBerryDamage; healthMoved != want {
		t.Fatalf("丛内移动后生物生命值 = %v, want %v", healthMoved, want)
	}
}

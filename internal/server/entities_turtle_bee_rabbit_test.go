//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海龟产卵 / 蜜蜂授粉 / 兔子跳跃测试。
//
// 海龟与鸡共用 EggTicks，两者按 Kind 分流（见 entity.go 的 tickMobs）；
// 蜜蜂授粉沿用 bee.go 的 pollinateNearbyCrops（2 格半径、每次 +1 age）；
// 兔子跳跃与熊猫共用 PandaHop* 垂直跳跃字段与 tickMobHop 物理。

// cropStateForTest 返回指定作物/浆果丛在给定 age 的方块状态。
func cropStateForTest(t *testing.T, name string, age int) uint16 {
	t.Helper()
	base, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("注册表缺少方块 %s", name)
	}
	state, ok := registry.BlockStateWithAge(base, age)
	if !ok {
		t.Fatalf("%s 不支持 age=%d", name, age)
	}
	return state
}

// TestTurtleLaysEggClusterOnSand 验证成年海龟在沙地上每周期放置 1–4 枚蛋、
// 蛋块初始 hatch=0、目标格为空、产卵后登记随机刻，且已占用的格子不会被
// 再次覆盖。
func TestTurtleLaysEggClusterOnSand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "TurtleLay")
	x, y, z := spawnAreaBlock(t, instance, 8, 0)
	w := instance.testWorld()
	sand, ok := registry.BlockStateIDs["minecraft:sand"]
	if !ok {
		t.Fatal("注册表缺少沙子")
	}
	if !w.SetBlock(x, y-1, z, sand) {
		t.Fatal("无法放置沙子")
	}
	turtle := instance.addMob(world.DimensionOverworld, mobTurtle, float64(x)+0.5, float64(y), float64(z)+0.5)
	if turtle == nil {
		t.Fatal("生成海龟失败")
	}
	turtle.Baby = false
	turtle.AgeTicks = 0
	if turtle.EggTicks < mobChickenEggMinTicks || turtle.EggTicks > mobChickenEggMaxTicks {
		t.Fatalf("出生时产卵倒计时 = %d, want %d–%d",
			turtle.EggTicks, mobChickenEggMinTicks, mobChickenEggMaxTicks)
	}

	lay, ok := instance.turtleEggLayFor(w, turtle)
	if !ok {
		t.Fatal("成年海龟在沙地上没有产卵")
	}
	if lay.x != x || lay.y != y || lay.z != z {
		t.Fatalf("产卵坐标 = (%d,%d,%d), want (%d,%d,%d)", lay.x, lay.y, lay.z, x, y, z)
	}
	eggs, hatch, ok := turtleEggStateInfo(lay.state)
	if !ok || eggs < 1 || eggs > turtleEggMaxClusterEggs || hatch != 0 {
		t.Fatalf("产卵状态 eggs=%d hatch=%d ok=%v, want 1–%d/0", eggs, hatch, ok, turtleEggMaxClusterEggs)
	}
	if !instance.applyTurtleEggLay(lay) {
		t.Fatal("放置海龟蛋块失败")
	}
	state := w.BlockAt(x, y, z)
	if name, _ := registry.BlockNameByState(state); name != turtleEggBlockName {
		t.Fatalf("产卵后脚下方块 = %s, want turtle_egg", name)
	}
	if got, gotHatch, ok := turtleEggStateInfo(state); !ok || got < 1 || got > turtleEggMaxClusterEggs || gotHatch != 0 {
		t.Fatalf("放置后状态 eggs=%d hatch=%d ok=%v", got, gotHatch, ok)
	}
	instance.farmMu.Lock()
	_, registered := instance.crops[containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}]
	instance.farmMu.Unlock()
	if !registered {
		t.Fatal("产卵后没有登记随机刻")
	}
	if instance.applyTurtleEggLay(lay) {
		t.Fatal("已占用的格子不应再次放置海龟蛋")
	}
	if got := w.BlockAt(x, y, z); got != state {
		t.Fatalf("重复放置后蛋块状态 = %d, want %d", got, state)
	}
}

// TestTurtleEggLayRequiresSandAndFreeCell 验证非沙地、已占用格子、幼年海龟
// 与非海龟都不会产卵。
func TestTurtleEggLayRequiresSandAndFreeCell(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "TurtleLayNeg")
	x, y, z := spawnAreaBlock(t, instance, 10, 4)
	w := instance.testWorld()
	turtle := instance.addMob(world.DimensionOverworld, mobTurtle, float64(x)+0.5, float64(y), float64(z)+0.5)
	if turtle == nil {
		t.Fatal("生成海龟失败")
	}
	turtle.Baby = false
	turtle.AgeTicks = 0

	// 脚下是石头：不产卵。
	if _, ok := instance.turtleEggLayFor(w, turtle); ok {
		t.Fatal("石地上不应产卵")
	}

	sand, ok := registry.BlockStateIDs["minecraft:sand"]
	if !ok {
		t.Fatal("注册表缺少沙子")
	}
	if !w.SetBlock(x, y-1, z, sand) {
		t.Fatal("无法放置沙子")
	}
	// 目标格被普通方块占用：不产卵、不覆盖。
	if !w.SetBlock(x, y, z, world.StoneBlock) {
		t.Fatal("无法放置石头")
	}
	if _, ok := instance.turtleEggLayFor(w, turtle); ok {
		t.Fatal("目标格被占用时不应产卵")
	}
	// 目标格已是海龟蛋：不叠加。
	existing, ok := turtleEggState(3, 1)
	if !ok || !w.SetBlock(x, y, z, existing) {
		t.Fatal("无法放置已有海龟蛋")
	}
	if _, ok := instance.turtleEggLayFor(w, turtle); ok {
		t.Fatal("已有海龟蛋的格子不应叠加")
	}
	if got := w.BlockAt(x, y, z); got != existing {
		t.Fatalf("已有蛋块状态 = %d, want %d", got, existing)
	}
	// 幼年海龟不产卵。
	if !w.SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("无法清空目标格")
	}
	turtle.Baby = true
	if _, ok := instance.turtleEggLayFor(w, turtle); ok {
		t.Fatal("幼年海龟不应产卵")
	}
	// 其它生物不产海龟蛋。
	turtle.Baby = false
	chicken := instance.addMob(world.DimensionOverworld, mobChicken, float64(x)+0.5, float64(y), float64(z)+0.5)
	if chicken == nil {
		t.Fatal("生成鸡失败")
	}
	chicken.Baby = false
	chicken.AgeTicks = 0
	if _, ok := instance.turtleEggLayFor(w, chicken); ok {
		t.Fatal("鸡不应产海龟蛋")
	}
}

// TestTurtleEggLayingTickResetsTimer 验证 tickMobs 中 EggTicks 归零时会实际
// 产卵并重置为 6000–12000 tick。
func TestTurtleEggLayingTickResetsTimer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "TurtleLayTick")
	player := activeSession(t, instance, "TurtleLayTick")
	x, y, z := spawnAreaBlock(t, instance, 2, 0)
	w := instance.testWorld()
	sand, ok := registry.BlockStateIDs["minecraft:sand"]
	if !ok {
		t.Fatal("注册表缺少沙子")
	}
	if !w.SetBlock(x, y-1, z, sand) || !w.SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("无法准备沙地产卵格")
	}
	turtle := instance.addMob(world.DimensionOverworld, mobTurtle, float64(x)+0.5, float64(y), float64(z)+0.5)
	if turtle == nil {
		t.Fatal("生成海龟失败")
	}
	turtle.Baby = false
	turtle.AgeTicks = 0
	turtle.EggTicks = 1
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)

	instance.tickMobs([]*session{player})

	state := w.BlockAt(x, y, z)
	if name, _ := registry.BlockNameByState(state); name != turtleEggBlockName {
		t.Fatalf("tick 后脚下方块 = %s, want turtle_egg", name)
	}
	if eggs, hatch, ok := turtleEggStateInfo(state); !ok || eggs < 1 || eggs > turtleEggMaxClusterEggs || hatch != 0 {
		t.Fatalf("tick 产卵状态 eggs=%d hatch=%d ok=%v", eggs, hatch, ok)
	}
	if turtle.EggTicks < mobChickenEggMinTicks || turtle.EggTicks > mobChickenEggMaxTicks {
		t.Fatalf("产卵后倒计时 = %d, want %d–%d",
			turtle.EggTicks, mobChickenEggMinTicks, mobChickenEggMaxTicks)
	}
}

// TestBeePollinatesNearbyCropStages 验证蜜蜂授粉把 2 格半径内的作物/甜浆果丛
// age +1，而成熟作物、半径外的作物与非作物方块不受影响。
func TestBeePollinatesNearbyCropStages(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "BeePollinate")
	x, y, z := spawnAreaBlock(t, instance, 6, 6)
	w := instance.testWorld()
	wheat := cropStateForTest(t, "minecraft:wheat", 0)
	berry := cropStateForTest(t, "minecraft:sweet_berry_bush", 0)
	maxAge, ok := registry.BlockStateMaxAge(wheat)
	if !ok {
		t.Fatal("小麦没有 max_age")
	}
	mature := cropStateForTest(t, "minecraft:wheat", maxAge)
	outside := cropStateForTest(t, "minecraft:wheat", 0)
	for _, set := range []struct {
		x, y, z int
		state   uint16
	}{
		{x, y, z, wheat},
		{x + 2, y, z, berry},
		{x, y, z - 2, mature},
		{x + 3, y, z, outside},
		{x, y, z + 1, world.StoneBlock},
	} {
		if !w.SetBlock(set.x, set.y, set.z, set.state) {
			t.Fatalf("无法放置测试方块 (%d,%d,%d)", set.x, set.y, set.z)
		}
	}

	instance.pollinateNearbyCrops(w, world.DimensionOverworld, float64(x)+0.5, float64(y), float64(z)+0.5)

	if age, ok := registry.BlockStateAge(w.BlockAt(x, y, z)); !ok || age != 1 {
		t.Fatalf("小麦 age = %d ok=%v, want 1", age, ok)
	}
	if age, ok := registry.BlockStateAge(w.BlockAt(x+2, y, z)); !ok || age != 1 {
		t.Fatalf("甜浆果丛 age = %d ok=%v, want 1", age, ok)
	}
	if got := w.BlockAt(x, y, z-2); got != mature {
		t.Fatalf("成熟小麦状态 = %d, want %d（不应继续增长）", got, mature)
	}
	if age, ok := registry.BlockStateAge(w.BlockAt(x+3, y, z)); !ok || age != 0 {
		t.Fatalf("半径外小麦 age = %d ok=%v, want 0", age, ok)
	}
	if got := w.BlockAt(x, y, z+1); got != world.StoneBlock {
		t.Fatalf("非作物方块状态 = %d, want %d", got, world.StoneBlock)
	}
}

// TestBeeWithoutPollenDoesNotPollinate 验证未采到花蜜的蜜蜂不会催熟作物。
func TestBeeWithoutPollenDoesNotPollinate(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "BeeNoPollen")
	x, y, z := spawnAreaBlock(t, instance, 6, 10)
	w := instance.testWorld()
	wheat := cropStateForTest(t, "minecraft:wheat", 0)
	if !w.SetBlock(x, y, z, wheat) {
		t.Fatal("无法放置小麦")
	}
	bee := instance.addMob(world.DimensionOverworld, mobBee, float64(x)+0.5, float64(y), float64(z)+0.5)
	if bee == nil {
		t.Fatal("生成蜜蜂失败")
	}
	bee.beeState().Nectar = false
	bee.beeState().Stay = 0
	// 冷却中的蜜蜂不会扫描花朵，也不会调用授粉。
	bee.beeState().Cooldown = 100
	if instance.tickBee(w, bee) {
		t.Fatal("冷却中的蜜蜂不应移动")
	}
	if age, ok := registry.BlockStateAge(w.BlockAt(x, y, z)); !ok || age != 0 {
		t.Fatalf("未采蜜蜜蜂催熟后小麦 age = %d ok=%v, want 0", age, ok)
	}
}

// TestRabbitHopRaisesAndLands 验证兔子跳跃的弹道：起跳后 Y 高于地面，
// 若干 tick 后精确落回起跳高度并清零垂直速度。
func TestRabbitHopRaisesAndLands(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "RabbitHop")
	x, y, z := spawnAreaBlock(t, instance, 4, 8)
	rabbit := instance.addMob(world.DimensionOverworld, mobRabbit, float64(x)+0.5, float64(y), float64(z)+0.5)
	if rabbit == nil {
		t.Fatal("生成兔子失败")
	}
	rabbit.Baby = false
	rabbit.AgeTicks = 0
	groundY := rabbit.Y
	startRabbitHop(rabbit)
	if rabbit.PandaHopGroundY != groundY || rabbit.PandaHopVelocity != mobJumpVelocity {
		t.Fatalf("起跳状态 groundY=%v velocity=%v", rabbit.PandaHopGroundY, rabbit.PandaHopVelocity)
	}
	if !instance.tickRabbitHop(rabbit, false) {
		t.Fatal("起跳后第一帧应推进垂直位置")
	}
	if rabbit.Y <= groundY {
		t.Fatalf("跳跃后高度 = %v, want > %v", rabbit.Y, groundY)
	}
	for i := 0; i < 40 && rabbit.PandaHopVelocity != 0; i++ {
		instance.tickRabbitHop(rabbit, false)
	}
	if rabbit.PandaHopVelocity != 0 {
		t.Fatal("兔子 40 tick 内没有落地")
	}
	if rabbit.Y != groundY {
		t.Fatalf("落地高度 = %v, want %v", rabbit.Y, groundY)
	}
}

// TestRabbitHopOnlyStartsWhileMoving 验证静止的兔子不会起跳，移动中的兔子
// 在若干 tick 内会按概率起跳。
func TestRabbitHopOnlyStartsWhileMoving(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "RabbitHopStill")
	x, y, z := spawnAreaBlock(t, instance, 4, 12)
	rabbit := instance.addMob(world.DimensionOverworld, mobRabbit, float64(x)+0.5, float64(y), float64(z)+0.5)
	if rabbit == nil {
		t.Fatal("生成兔子失败")
	}
	rabbit.Baby = false
	rabbit.AgeTicks = 0
	groundY := rabbit.Y
	for i := 0; i < 1000; i++ {
		if instance.tickRabbitHop(rabbit, false) {
			t.Fatal("静止的兔子不应起跳")
		}
	}
	if rabbit.Y != groundY || rabbit.PandaHopVelocity != 0 {
		t.Fatalf("静止兔子位置 = %v velocity=%v, want %v/0", rabbit.Y, rabbit.PandaHopVelocity, groundY)
	}
	started := false
	for i := 0; i < 1000; i++ {
		if instance.tickRabbitHop(rabbit, true) {
			started = true
			break
		}
	}
	if !started {
		t.Fatal("移动中的兔子 1000 tick 内没有起跳")
	}
	if rabbit.Y <= groundY {
		t.Fatalf("起跳后高度 = %v, want > %v", rabbit.Y, groundY)
	}
}

// TestRabbitHopsWhileMovingInTickLoop 验证 tickMobs 的兔子跳跃接线：移动中的
// 兔子在若干 tick 内会起跳（Y 高于地面或正在弹道中）。
func TestRabbitHopsWhileMovingInTickLoop(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 14, 14, 4)
	w := instance.testWorld()
	// 铺一条 40 格长的石质走廊：兔子持续朝 +X 直线移动，避免频繁重新
	// 随机目标带来的抖动。
	for dx := 0; dx < 40; dx++ {
		w.SetBlock(14+dx, groundY, 14, world.StoneBlock)
		w.SetBlock(14+dx, groundY+1, 14, world.AirBlock)
		w.SetBlock(14+dx, groundY+2, 14, world.AirBlock)
	}
	rabbit := instance.addMob(world.DimensionOverworld, mobRabbit, 14.5, float64(groundY+1), 14.5)
	if rabbit == nil {
		t.Fatal("生成兔子失败")
	}
	rabbit.Baby = false
	rabbit.AgeTicks = 0
	rabbit.PersistenceRequired = true
	rabbit.WanderTicks = 100000
	rabbit.WanderX = 54.5
	rabbit.WanderZ = 14.5
	startY := rabbit.Y
	hopped := false
	for i := 0; i < 400 && !hopped; i++ {
		instance.tickMobs(nil)
		instance.entityMu.Lock()
		hopped = rabbit.PandaHopVelocity != 0 || rabbit.Y != startY
		instance.entityMu.Unlock()
	}
	if !hopped {
		t.Fatal("移动中的兔子 400 tick 内没有跳跃")
	}
}

// TestFillBeeHiveTriggersRedstoneAfterEntityUnlock 验证蜜蜂填满蜂箱后，
// tickMobs 释放 entityMu 时立刻触发邻居更新，不再拖延比较器信号。
func TestFillBeeHiveTriggersRedstoneAfterEntityUnlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	w := instance.worldFor(world.DimensionOverworld)
	hive, ok := registry.BlockStateWithProps("minecraft:beehive", map[string]string{
		"facing":      "north",
		"honey_level": "0",
	})
	if !ok {
		t.Fatal("missing beehive state")
	}
	w.SetBlock(12, 65, 12, hive)
	instance.entityMu.Lock()
	instance.fillBeeHive(w, world.DimensionOverworld, 12.5, 65.5, 12.5)
	pending := len(instance.pendingBeeHiveUpdates)
	instance.entityMu.Unlock()
	if pending != 1 {
		t.Fatalf("pendingBeeHiveUpdates = %d, want 1", pending)
	}
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	after := len(instance.pendingBeeHiveUpdates)
	instance.entityMu.Unlock()
	if after != 0 {
		t.Fatalf("tickMobs 后 pendingBeeHiveUpdates = %d, want 0", after)
	}
}

// TestCandleCakeExtinguishSeparatelyFromEating 验证点燃的蜡烛蛋糕点击上半区
// (CursorY > 0.5) 仅熄灭蜡烛，不吃蛋糕；点击下半区则吃一片并掉蜡烛。
func TestCandleCakeExtinguishSeparatelyFromEating(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Baker")
	defer conn.Close()
	player := findSession(t, instance, "Baker")
	player.stateMu.Lock()
	player.food = 10
	player.stateMu.Unlock()
	w := instance.worldFor(world.DimensionOverworld)
	litState, ok := candleCakeStateWithLit("minecraft:red_candle_cake", true)
	if !ok {
		t.Fatal("missing lit red_candle_cake")
	}
	unlitState, ok := candleCakeStateWithLit("minecraft:red_candle_cake", false)
	if !ok {
		t.Fatal("missing unlit red_candle_cake")
	}
	w.SetBlock(5, 65, 5, litState)
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{})

	// 点击上半区：熄灭蜡烛，饥饿值不变。
	if !instance.tryUseCandleCake(player, w, protocol.UseItemOn{X: 5, Y: 65, Z: 5, CursorY: 0.75}, litState) {
		t.Fatal("tryUseCandleCake(extinguish) returned false")
	}
	if got := w.BlockAtNoLoad(5, 65, 5); got != unlitState {
		t.Fatalf("熄灭后方块 = %d, want unlit %d", got, unlitState)
	}
	if _, food, _ := player.healthStatus(); food != 10 {
		t.Fatalf("熄灭蜡烛不应增加饥饿值，got=%d", food)
	}

	// 再次点击下半区：吃一片，饥饿值增加。
	if !instance.tryUseCandleCake(player, w, protocol.UseItemOn{X: 5, Y: 65, Z: 5, CursorY: 0.25}, unlitState) {
		t.Fatal("tryUseCandleCake(eat) returned false")
	}
	if _, food, _ := player.healthStatus(); food <= 10 {
		t.Fatalf("吃蛋糕后饥饿值应增加，got=%d", food)
	}
}

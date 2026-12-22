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

// 本文件是 F26 批次的红石功能测试。测试名与辅助函数统一使用 f26Red 前缀，
// 便于按前缀筛选本批回归。
//
// 覆盖的功能：
//   - 红石线把光照传感器/探测铁轨/绊线钩/避雷针/标靶/幽匿传感器识别为原版
//     信号源（state.isSignalSource），并因此连接它们；
//   - 中继器/比较器计划刻优先级 HIGH / VERY_HIGH / EXTREMELY_HIGH；
//   - 校准幽匿传感器不向校准输入面（facing 侧）发射红石；
//   - 活塞不推动旁观者玩家；
//   - 活塞不可推动带方块实体的方块（告示牌/旗帜/头颅/钟等）。

// f26RedTestServer 创建手动驱动 tick 的测试服务器（无加入玩家）。
func f26RedTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { instance.closeWorlds() })
	return instance
}

// f26RedDefaultState 返回方块的默认状态 ID（注册表缺失时 fail）。
func f26RedDefaultState(t *testing.T, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("注册表缺少方块 %s", name)
	}
	return state
}

// f26RedWireConnection 返回位置红石线在指定水平方向的连接属性。
func f26RedWireConnection(t *testing.T, instance *Server, w *world.World, pos [3]int, dir string) string {
	t.Helper()
	state := instance.wireStateFor(w, pos, 0)
	_, props, ok := registry.StateProps(state)
	if !ok || props == nil {
		t.Fatalf("wireStateFor(%v) 未返回红石线状态（%d）", pos, state)
	}
	return props[dir]
}

// f26RedScheduledPriority 返回位置已安排计划刻的优先级（未安排时 fail）。
func f26RedScheduledPriority(t *testing.T, instance *Server, pos [3]int) int {
	t.Helper()
	base := containerKey{dim: world.DimensionOverworld, x: pos[0], y: pos[1], z: pos[2]}
	instance.redstoneMu.Lock()
	defer instance.redstoneMu.Unlock()
	for key, priority := range instance.redstonePriority {
		if key.containerKey == base {
			return priority
		}
	}
	t.Fatalf("(%d,%d,%d) 未安排计划刻", pos[0], pos[1], pos[2])
	return 0
}

// TestF26RedSignalSourceWireConnects 验证原版信号源集合：光照传感器、探测
// 铁轨、绊线钩、避雷针、标靶与两种幽匿传感器都是 state.isSignalSource 的
// 方块，红石线因此连接它们（原版 RedStoneWireBlock.shouldConnectTo）。
func TestF26RedSignalSourceWireConnects(t *testing.T) {
	for _, name := range []string{
		daylightDetectorName, detectorRailName, tripwireHookName, targetBlockName,
		sculkSensorBlockName, calibratedSculkSensorBlockName,
		"minecraft:lightning_rod", "minecraft:oxidized_lightning_rod",
	} {
		if !isSignalSourceName(name) {
			t.Errorf("%s 未识别为信号源：红石线不会连接它", name)
		}
	}
	for _, name := range []string{
		"minecraft:stone", "minecraft:dirt", "minecraft:piston", "minecraft:hopper",
	} {
		if isSignalSourceName(name) {
			t.Errorf("%s 不应是信号源", name)
		}
	}

	instance := f26RedTestServer(t)
	w := instance.testWorld()
	pos := [3]int{6, 70, 6}
	// 南北两侧各放一条红石线：避免“直线贯通”规则把东西方向强制连上，
	// 这样 east 属性只反映东侧邻居本身。
	for _, z := range []int{pos[2] - 1, pos[2], pos[2] + 1} {
		placeState(t, instance, pos[0], pos[1], z, wireName,
			map[string]string{"east": "none", "north": "none", "power": "0", "south": "none", "west": "none"})
	}
	w.SetBlock(pos[0]+1, pos[1], pos[2], world.StoneBlock)
	if conn := f26RedWireConnection(t, instance, w, pos, "east"); conn != "none" {
		t.Fatalf("朝向石头的连接 = %q, want none", conn)
	}
	// 探测铁轨有属性状态表，走 StateProps 分支。
	placeState(t, instance, pos[0]+1, pos[1], pos[2], detectorRailName,
		map[string]string{"powered": "false", "shape": "north_south", "waterlogged": "false"})
	if conn := f26RedWireConnection(t, instance, w, pos, "east"); conn != "side" {
		t.Fatalf("朝向探测铁轨的连接 = %q, want side", conn)
	}
	// 幽匿传感器不在属性状态表里，走“按方块名反解”分支。
	w.SetBlock(pos[0]+1, pos[1], pos[2], f26RedDefaultState(t, sculkSensorBlockName))
	if conn := f26RedWireConnection(t, instance, w, pos, "east"); conn != "side" {
		t.Fatalf("朝向幽匿传感器的连接 = %q, want side", conn)
	}
}

// TestF26RedDiodeTickPriority 验证中继器/比较器的计划刻优先级（原版
// DiodeBlock.checkTickOnNeighbor 与 shouldPrioritize）：
//   - 未通电、本次要通电 → HIGH(-1)；
//   - 已通电、本次要断电 → VERY_HIGH(-2)；
//   - 输出侧是 facing 不指向本方块的二极管 → EXTREMELY_HIGH(-3)。
func TestF26RedDiodeTickPriority(t *testing.T) {
	instance := f26RedTestServer(t)
	w := instance.testWorld()
	baseX, baseY, baseZ := 4, 70, 4
	clearRedstoneArea(instance, baseX-1, baseY-1, baseZ-1, 4, 2, 12)

	// 情况一：未通电且输入有信号（本次计划刻要通电）→ HIGH。
	turnOn := [3]int{baseX, baseY, baseZ}
	w.SetBlock(baseX-1, baseY, baseZ, f26RedDefaultState(t, redstoneBlockName))
	state := placeState(t, instance, turnOn[0], turnOn[1], turnOn[2], repeaterName,
		map[string]string{"delay": "1", "facing": "west", "locked": "false", "powered": "false"})
	instance.checkDiodeUpdate(w, world.DimensionOverworld, turnOn, state)
	if got := f26RedScheduledPriority(t, instance, turnOn); got != redstonePriorityHigh {
		t.Fatalf("通电中继器优先级 = %d, want %d", got, redstonePriorityHigh)
	}

	// 情况二：已通电且没有输入（本次计划刻要断电）→ VERY_HIGH。
	turnOff := [3]int{baseX, baseY, baseZ + 4}
	state = placeState(t, instance, turnOff[0], turnOff[1], turnOff[2], repeaterName,
		map[string]string{"delay": "1", "facing": "west", "locked": "false", "powered": "true"})
	instance.checkDiodeUpdate(w, world.DimensionOverworld, turnOff, state)
	if got := f26RedScheduledPriority(t, instance, turnOff); got != redstonePriorityVeryHigh {
		t.Fatalf("断电中继器优先级 = %d, want %d", got, redstonePriorityVeryHigh)
	}

	// 情况三：输出侧是 facing 不指向本方块的二极管 → EXTREMELY_HIGH。
	diodeFront := [3]int{baseX, baseY, baseZ + 8}
	w.SetBlock(baseX-1, baseY, baseZ+8, f26RedDefaultState(t, redstoneBlockName))
	state = placeState(t, instance, diodeFront[0], diodeFront[1], diodeFront[2], comparatorName,
		map[string]string{"facing": "west", "mode": "compare", "powered": "false"})
	placeState(t, instance, diodeFront[0]+1, diodeFront[1], diodeFront[2], repeaterName,
		map[string]string{"delay": "1", "facing": "north", "locked": "false", "powered": "false"})
	instance.checkDiodeUpdate(w, world.DimensionOverworld, diodeFront, state)
	if got := f26RedScheduledPriority(t, instance, diodeFront); got != redstonePriorityExtremelyHigh {
		t.Fatalf("对着二极管输出的优先级 = %d, want %d", got, redstonePriorityExtremelyHigh)
	}
}

// TestF26RedCalibratedSculkSensorSkipsInputFaceSignal 验证校准幽匿传感器在校准
// 输入面（facing 侧）不发射红石（原版 CalibratedSculkSensorBlock.getSignal），
// 其余五个方向仍按距离输出 1–15。
func TestF26RedCalibratedSculkSensorSkipsInputFaceSignal(t *testing.T) {
	instance := f26RedTestServer(t)
	w := instance.testWorld()
	pos := [3]int{8, 70, 8}
	sensorState := calibratedSculkSensorStateWithFacing(t, "north")
	if !w.SetBlock(pos[0], pos[1], pos[2], sensorState) {
		t.Fatal("SetBlock(calibrated_sculk_sensor) failed")
	}
	if !instance.activateSculkSensor(world.DimensionOverworld, pos, 1,
		calibratedSculkSensorListenerRadius, vibrationFrequencyStep) {
		t.Fatal("传感器未被激活")
	}
	active := w.BlockAt(pos[0], pos[1], pos[2])
	if phase, ok := sculkSensorPhaseOf(active); !ok || phase != sculkSensorActive {
		t.Fatalf("激活后相位 = %v,%v, want active", phase, ok)
	}

	// facing=north：输入面在传感器北侧，接收者位于该侧时 dir = south。
	if got := instance.emittedSignal(w, pos, oppositeDir("north")); got != 0 {
		t.Fatalf("校准输入面发射 = %d, want 0", got)
	}
	for _, dir := range []string{"north", "south", "east", "west", "up", "down"} {
		if dir == oppositeDir("north") {
			continue
		}
		if got := instance.emittedSignal(w, pos, dir); got <= 0 {
			t.Errorf("dir %s 发射 = %d, want > 0", dir, got)
		}
	}
	// 普通幽匿传感器没有输入面，六个方向都发射。
	plainPos := [3]int{12, 70, 8}
	if !w.SetBlock(plainPos[0], plainPos[1], plainPos[2], f26RedDefaultState(t, sculkSensorBlockName)) {
		t.Fatal("SetBlock(sculk_sensor) failed")
	}
	if !instance.activateSculkSensor(world.DimensionOverworld, plainPos, 1,
		sculkSensorListenerRadius, vibrationFrequencyStep) {
		t.Fatal("普通传感器未被激活")
	}
	for _, dir := range []string{"north", "south", "east", "west", "up", "down"} {
		if got := instance.emittedSignal(w, plainPos, dir); got <= 0 {
			t.Errorf("普通传感器 dir %s 发射 = %d, want > 0", dir, got)
		}
	}
}

// f26RedPistonPushFixture 搭好“拉杆 → 活塞（朝东）”并返回活塞坐标。
func f26RedPistonPushFixture(t *testing.T, instance *Server, x, y, z int) [3]int {
	t.Helper()
	placeState(t, instance, x-1, y, z, leverName,
		map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	placePiston(t, instance, x, y, z, pistonName, "east")
	return [3]int{x, y, z}
}

// TestF26RedPistonSkipsSpectatorPlayer 验证活塞不推动旁观者玩家（原版
// Entity.isPushable 对旁观者为 false，旁观者也不与方块碰撞）。
func TestF26RedPistonSkipsSpectatorPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "F26Spectator")
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	clearRedstoneArea(instance, baseX-1, y-1, baseZ-1, 8, 3, 2)
	piston := f26RedPistonPushFixture(t, instance, baseX, y, baseZ)

	player := testPlayer(t, instance)
	player.setGameMode(uint8(config.GameModeSpectator))
	startX, startZ := float64(baseX+1)+0.5, float64(baseZ)+0.5
	player.setPlayerPosition(startX, float64(y), startZ, 0, 0)

	toggleLever(t, instance, baseX-1, y, baseZ)
	instance.tickRedstone()

	if _, props := blockProps(t, instance, piston[0], piston[1], piston[2]); props["extended"] != "true" {
		t.Fatal("活塞未伸展（用例前提不成立）")
	}
	x, py, z, _, _ := player.playerPosition()
	if x != startX || py != float64(y) || z != startZ {
		t.Fatalf("旁观者被活塞推到 (%.3f,%.3f,%.3f), want (%.3f,%.3f,%.3f)",
			x, py, z, startX, float64(y), startZ)
	}
}

// TestF26RedPistonPushesSurvivalPlayer 是对照用例：同一位置的生存玩家会被
// 活塞推出，证明确实处在推动范围内（避免上一个用例因位置错误而假通过）。
func TestF26RedPistonPushesSurvivalPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "F26Survival")
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	clearRedstoneArea(instance, baseX-1, y-1, baseZ-1, 8, 3, 2)
	piston := f26RedPistonPushFixture(t, instance, baseX, y, baseZ)

	player := testPlayer(t, instance)
	startX, startZ := float64(baseX+1)+0.5, float64(baseZ)+0.5
	player.setPlayerPosition(startX, float64(y), startZ, 0, 0)

	toggleLever(t, instance, baseX-1, y, baseZ)
	instance.tickRedstone()

	if _, props := blockProps(t, instance, piston[0], piston[1], piston[2]); props["extended"] != "true" {
		t.Fatal("活塞未伸展（用例前提不成立）")
	}
	x, _, z, _, _ := player.playerPosition()
	if x <= startX+0.5 {
		t.Fatalf("生存玩家未被推出：x = %.3f, want > %.3f", x, startX+0.5)
	}
	if z != startZ {
		t.Fatalf("推动只应沿 +X：z = %.3f, want %.3f", z, startZ)
	}
}

// TestF26RedPistonCannotPushBlockEntities 验证带方块实体的方块不可推动
// （原版 PistonBaseBlock.isPushable 末尾的 !state.hasBlockEntity()）：告示牌/
// 悬挂告示牌/旗帜按名字后缀识别，尖啸者、幽匿催化剂、鸣骇者心脏逐个列出。
// 钟、头颅、装饰罐等推反应为 DESTROY 的方块由反应表破坏，不在本用例范围。
func TestF26RedPistonCannotPushBlockEntities(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "F26EntityPush")
	w := instance.testWorld()
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	clearRedstoneArea(instance, baseX-1, y-1, baseZ-1, 4, 3, 12)

	names := []string{
		"minecraft:spruce_sign",
		"minecraft:bamboo_hanging_sign",
		"minecraft:black_banner",
		"minecraft:sculk_shrieker",
		"minecraft:sculk_catalyst",
		"minecraft:creaking_heart",
	}
	for i, name := range names {
		z := baseZ + i
		f26RedPistonPushFixture(t, instance, baseX, y, z)
		block := f26RedDefaultState(t, name)
		w.SetBlock(baseX+1, y, z, block)

		toggleLever(t, instance, baseX-1, y, z)
		instance.tickRedstone()

		if _, props := blockProps(t, instance, baseX, y, z); props["extended"] != "false" {
			t.Errorf("%s 前方的活塞不应伸展", name)
		}
		if got := w.BlockAt(baseX+1, y, z); got != block {
			t.Errorf("%s 被活塞推动（状态 %d → %d）", name, block, got)
		}
		// 断电复位，避免影响后续用例。
		toggleLever(t, instance, baseX-1, y, z)
		instance.tickRedstone()
	}

	// 对照：普通方块（石头）仍然可以被推动。
	z := baseZ + len(names)
	f26RedPistonPushFixture(t, instance, baseX, y, z)
	w.SetBlock(baseX+1, y, z, world.StoneBlock)
	toggleLever(t, instance, baseX-1, y, z)
	instance.tickRedstone()
	if _, props := blockProps(t, instance, baseX, y, z); props["extended"] != "true" {
		t.Fatal("石头前方的活塞应伸展")
	}
	if got := w.BlockAt(baseX+2, y, z); got != world.StoneBlock {
		t.Fatalf("石头未被推动一格（目标格状态 %d）", got)
	}
}

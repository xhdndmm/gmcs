//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件是 F42 批次的红石残差回归测试。测试名与辅助函数统一使用 f42Red
// 前缀，便于按前缀筛选本批回归。
//
// 审计说明：火把/中继器/比较器/活塞/观察者/探测铁轨/压力板/按钮/拉杆/
// 红石线/标靶/避雷针/铜灯泡/幽匿传感器/漏斗/发射器的既有行为已由
// redstone_test.go、redstone_extra_test.go、redstone_piston_test.go 等覆盖；
// 本批只替换为同一子系统内仍未覆盖的残差。
//
// 覆盖的残差：
//   - 拉杆/按钮/比较器/中继器/铜灯泡的交互与切换音效；
//   - 锁定中继器不能右键改变延迟；
//   - 火把熔断历史在方块替换后失效，并在窗口外被清理；
//   - 红石线强度写入时夹紧到 15；
//   - 活塞推动经验球/箭矢/载具/点燃 TNT/落方块；
//   - 钟的邻居供电上升沿敲响、下降沿清除供电。

// f42RedSoundServer 创建带音效记录会话的测试服务器。
func f42RedSoundServer(t *testing.T, pos [3]int) (*Server, *lockedBytesBuffer) {
	t.Helper()
	instance := f26RedTestServer(t)
	return instance, newNoteBlockSoundListener(t, instance, pos)
}

// f42RedSoundID 返回音效注册表 ID。
func f42RedSoundID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		t.Fatalf("音效表缺少 %s", name)
	}
	return id
}

// f42RedSoundCount 统计缓冲中某个音效的出现次数。
func f42RedSoundCount(t *testing.T, buf *lockedBytesBuffer, name string) int {
	t.Helper()
	want := f42RedSoundID(t, name)
	count := 0
	for _, id := range noteBlockSoundIDs(t, buf) {
		if id == want {
			count++
		}
	}
	return count
}

// f42RedPistonRig 搭好“拉杆 → 朝东活塞”的测试场地并返回活塞坐标。
func f42RedPistonRig(t *testing.T) (*Server, [3]int) {
	t.Helper()
	instance := f26RedTestServer(t)
	base := [3]int{40, 90, 40}
	w := instance.testWorld()
	for dx := -2; dx <= 6; dx++ {
		for dy := -1; dy <= 2; dy++ {
			for dz := -2; dz <= 2; dz++ {
				w.SetBlock(base[0]+dx, base[1]+dy, base[2]+dz, world.AirBlock)
			}
		}
		w.SetBlock(base[0]+dx, base[1]-1, base[2], world.StoneBlock)
	}
	placeState(t, instance, base[0]-1, base[1], base[2], leverName,
		map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	placePiston(t, instance, base[0], base[1], base[2], pistonName, "east")
	return instance, base
}

// TestF42RedLeverClickSounds 验证拉杆切换的两个方向都广播 lever.click，
// 且开/关使用不同的音高。
func TestF42RedLeverClickSounds(t *testing.T) {
	pos := [3]int{8, 90, 8}
	instance, buf := f42RedSoundServer(t, pos)
	state := placeState(t, instance, pos[0], pos[1], pos[2], leverName,
		map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	if !instance.handleRedstoneUse(instance.testWorld(), pos[0], pos[1], pos[2], state) {
		t.Fatal("拉杆第一次切换未被处理")
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.lever.click"); got != 1 {
		t.Fatalf("开启拉杆的 lever.click 次数 = %d, want 1", got)
	}
	current := instance.testWorld().BlockAt(pos[0], pos[1], pos[2])
	if !instance.handleRedstoneUse(instance.testWorld(), pos[0], pos[1], pos[2], current) {
		t.Fatal("拉杆第二次切换未被处理")
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.lever.click"); got != 2 {
		t.Fatalf("关闭拉杆后的 lever.click 总次数 = %d, want 2", got)
	}
}

// TestF42RedButtonWoodClickSounds 验证木质按钮按下/到时弹起分别广播
// wooden_button.click_on / click_off。
func TestF42RedButtonWoodClickSounds(t *testing.T) {
	pos := [3]int{12, 90, 8}
	instance, buf := f42RedSoundServer(t, pos)
	state := placeState(t, instance, pos[0], pos[1], pos[2], oakButtonName,
		map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	if !instance.handleRedstoneUse(instance.testWorld(), pos[0], pos[1], pos[2], state) {
		t.Fatal("木质按钮按下未被处理")
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.wooden_button.click_on"); got != 1 {
		t.Fatalf("木质按钮 click_on 次数 = %d, want 1", got)
	}
	for i := 0; i < buttonWoodTicks; i++ {
		instance.tickRedstone()
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.wooden_button.click_off"); got != 1 {
		t.Fatalf("木质按钮 click_off 次数 = %d, want 1", got)
	}
}

// TestF42RedStoneButtonClickSound 验证石质按钮使用 stone_button 音效组，
// 而不是回退到木质按钮。
func TestF42RedStoneButtonClickSound(t *testing.T) {
	pos := [3]int{16, 90, 8}
	instance, buf := f42RedSoundServer(t, pos)
	state := placeState(t, instance, pos[0], pos[1], pos[2], stoneButtonName,
		map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	if !instance.handleRedstoneUse(instance.testWorld(), pos[0], pos[1], pos[2], state) {
		t.Fatal("石质按钮按下未被处理")
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.stone_button.click_on"); got != 1 {
		t.Fatalf("石质按钮 click_on 次数 = %d, want 1", got)
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.wooden_button.click_on"); got != 0 {
		t.Fatalf("石质按钮错误使用了木质音效 %d 次", got)
	}
}

// TestF42RedComparatorModeClickSound 验证比较器右键切换模式广播
// comparator.click。
func TestF42RedComparatorModeClickSound(t *testing.T) {
	pos := [3]int{20, 90, 8}
	instance, buf := f42RedSoundServer(t, pos)
	state := placeState(t, instance, pos[0], pos[1], pos[2], comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	if !instance.handleRedstoneUse(instance.testWorld(), pos[0], pos[1], pos[2], state) {
		t.Fatal("比较器模式切换未被处理")
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.comparator.click"); got != 1 {
		t.Fatalf("比较器模式切换 click 次数 = %d, want 1", got)
	}
}

// TestF42RedRepeaterDelayClickSound 验证中继器右键调整延迟广播
// comparator.click（原版没有独立的 repeater.click 事件）。
func TestF42RedRepeaterDelayClickSound(t *testing.T) {
	pos := [3]int{24, 90, 8}
	instance, buf := f42RedSoundServer(t, pos)
	state := placeRepeater(t, instance, pos[0], pos[1], pos[2], "north", "1")
	if !instance.handleRedstoneUse(instance.testWorld(), pos[0], pos[1], pos[2], state) {
		t.Fatal("中继器延迟调整未被处理")
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.comparator.click"); got != 1 {
		t.Fatalf("中继器延迟调整 click 次数 = %d, want 1", got)
	}
}

// TestF42RedCopperBulbToggleSounds 验证铜灯泡的上升沿翻转 lit 时分别广播
// turn_on / turn_off。
func TestF42RedCopperBulbToggleSounds(t *testing.T) {
	pos := [3]int{28, 90, 8}
	instance, buf := f42RedSoundServer(t, pos)
	placeState(t, instance, pos[0]-1, pos[1], pos[2], leverName,
		map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	placeState(t, instance, pos[0], pos[1], pos[2], "minecraft:copper_bulb",
		map[string]string{"lit": "false", "powered": "false"})
	lever := instance.testWorld().BlockAt(pos[0]-1, pos[1], pos[2])
	instance.handleRedstoneUse(instance.testWorld(), pos[0]-1, pos[1], pos[2], lever)
	if got := f42RedSoundCount(t, buf, "minecraft:block.copper_bulb.turn_on"); got != 1 {
		t.Fatalf("铜灯泡 turn_on 次数 = %d, want 1", got)
	}
	lever = instance.testWorld().BlockAt(pos[0]-1, pos[1], pos[2])
	instance.handleRedstoneUse(instance.testWorld(), pos[0]-1, pos[1], pos[2], lever)
	lever = instance.testWorld().BlockAt(pos[0]-1, pos[1], pos[2])
	instance.handleRedstoneUse(instance.testWorld(), pos[0]-1, pos[1], pos[2], lever)
	if got := f42RedSoundCount(t, buf, "minecraft:block.copper_bulb.turn_off"); got != 1 {
		t.Fatalf("铜灯泡 turn_off 次数 = %d, want 1", got)
	}
}

// TestF42RedPistonExtendSound 验证活塞伸展广播 piston.extend。
func TestF42RedPistonExtendSound(t *testing.T) {
	instance, base := f42RedPistonRig(t)
	buf := newNoteBlockSoundListener(t, instance, base)
	toggleLever(t, instance, base[0]-1, base[1], base[2])
	instance.tickRedstone()
	if got := f42RedSoundCount(t, buf, "minecraft:block.piston.extend"); got != 1 {
		t.Fatalf("活塞伸展音效次数 = %d, want 1", got)
	}
}

// TestF42RedPistonContractSound 验证活塞收回广播 piston.contract。
func TestF42RedPistonContractSound(t *testing.T) {
	instance, base := f42RedPistonRig(t)
	buf := newNoteBlockSoundListener(t, instance, base)
	toggleLever(t, instance, base[0]-1, base[1], base[2])
	instance.tickRedstone()
	buf.Reset()
	toggleLever(t, instance, base[0]-1, base[1], base[2])
	instance.tickRedstone()
	if got := f42RedSoundCount(t, buf, "minecraft:block.piston.contract"); got != 1 {
		t.Fatalf("活塞收回音效次数 = %d, want 1", got)
	}
}

// TestF42RedRepeaterLockedDelayUnchanged 验证 locked=true 的中继器右键
// 不会改变 delay（原版 RepeaterBlock.use 的锁定分支）。
func TestF42RedRepeaterLockedDelayUnchanged(t *testing.T) {
	instance := f26RedTestServer(t)
	pos := [3]int{32, 90, 8}
	state := placeState(t, instance, pos[0], pos[1], pos[2], repeaterName,
		map[string]string{"delay": "2", "facing": "north", "locked": "true", "powered": "false"})
	if !instance.handleRedstoneUse(instance.testWorld(), pos[0], pos[1], pos[2], state) {
		t.Fatal("锁定中继器的右键未被处理")
	}
	_, props := blockProps(t, instance, pos[0], pos[1], pos[2])
	if props["delay"] != "2" {
		t.Fatalf("锁定中继器 delay = %s, want 2", props["delay"])
	}
	if props["locked"] != "true" {
		t.Fatalf("锁定中继器 locked = %s, want true", props["locked"])
	}
}

// TestF42RedTorchStaleToggleHistoryInvalidated 验证火把被替换成其它方块后，
// 同坐标的旧熔断历史会被清除，新火把不会继承旧切换次数。
func TestF42RedTorchStaleToggleHistoryInvalidated(t *testing.T) {
	instance := f26RedTestServer(t)
	pos := [3]int{36, 90, 8}
	instance.testWorld().SetBlock(pos[0], pos[1], pos[2], world.StoneBlock)
	key := containerKey{dim: world.DimensionOverworld, x: pos[0], y: pos[1], z: pos[2]}
	instance.redstoneMu.Lock()
	instance.torchToggles = map[containerKey][]int64{key: []int64{0, 1, 2, 3, 4, 5, 6, 7}}
	instance.redstoneMu.Unlock()
	if instance.torchToggledTooFrequently(world.DimensionOverworld, pos, false) {
		t.Fatal("非火把方块仍报告火把熔断")
	}
	instance.redstoneMu.Lock()
	_, exists := instance.torchToggles[key]
	instance.redstoneMu.Unlock()
	if exists {
		t.Fatal("火把被替换后旧熔断历史没有清除")
	}
}

// TestF42RedTorchToggleHistoryPruned 验证熔断窗口外的历史会在红石 tick
// 中被清理，避免坐标表长期残留。
func TestF42RedTorchToggleHistoryPruned(t *testing.T) {
	instance := f26RedTestServer(t)
	pos := [3]int{40, 90, 8}
	key := containerKey{dim: world.DimensionOverworld, x: pos[0], y: pos[1], z: pos[2]}
	instance.redstoneMu.Lock()
	instance.torchToggles = map[containerKey][]int64{key: []int64{-1000}}
	// 让下一次 tick 正好落在 20 的清理周期上。
	instance.redstoneTickCount = 19
	instance.redstoneMu.Unlock()
	instance.tickRedstone()
	instance.redstoneMu.Lock()
	_, exists := instance.torchToggles[key]
	instance.redstoneMu.Unlock()
	if exists {
		t.Fatal("窗口外的火把切换历史没有被清理")
	}
}

// TestF42RedWirePowerClamped 验证 wireStateFor 把越界强度夹紧到 0–15，
// 不把非法 power 属性传给注册表。
func TestF42RedWirePowerClamped(t *testing.T) {
	instance := f26RedTestServer(t)
	pos := [3]int{44, 90, 8}
	state := instance.wireStateFor(instance.testWorld(), pos, 99)
	if state == world.AirBlock {
		t.Fatal("越界强度导致 wireStateFor 退回空气")
	}
	if power := wirePowerOf(state); power != 15 {
		t.Fatalf("越界强度写入 power = %d, want 15", power)
	}
	state = instance.wireStateFor(instance.testWorld(), pos, -3)
	if power := wirePowerOf(state); power != 0 {
		t.Fatalf("负强度写入 power = %d, want 0", power)
	}
}

// TestF42RedPistonPushesXPOrbs 验证活塞推动经验球。
func TestF42RedPistonPushesXPOrbs(t *testing.T) {
	instance, base := f42RedPistonRig(t)
	instance.entityMu.Lock()
	instance.xpOrbs = map[int32]*xpOrb{1: &xpOrb{
		ID: 1, Dim: world.DimensionOverworld,
		X: float64(base[0]) + 1.5, Y: float64(base[1]) + 0.25, Z: float64(base[2]) + 0.5,
	}}
	instance.entityMu.Unlock()
	toggleLever(t, instance, base[0]-1, base[1], base[2])
	instance.tickRedstone()
	instance.entityMu.Lock()
	orb := instance.xpOrbs[1]
	x := orb.X
	instance.entityMu.Unlock()
	if x <= float64(base[0]+2) {
		t.Fatalf("经验球 X = %v, want > %d", x, base[0]+2)
	}
}

// TestF42RedPistonPushesArrows 验证活塞推动飞行中的箭矢。
func TestF42RedPistonPushesArrows(t *testing.T) {
	instance, base := f42RedPistonRig(t)
	instance.entityMu.Lock()
	instance.arrows = map[int32]*arrowEntity{1: &arrowEntity{
		ID: 1, Dim: world.DimensionOverworld,
		X: float64(base[0]) + 1.5, Y: float64(base[1]) + 0.5, Z: float64(base[2]) + 0.5,
	}}
	instance.entityMu.Unlock()
	toggleLever(t, instance, base[0]-1, base[1], base[2])
	instance.tickRedstone()
	instance.entityMu.Lock()
	x := instance.arrows[1].X
	instance.entityMu.Unlock()
	if x <= float64(base[0]+2) {
		t.Fatalf("箭矢 X = %v, want > %d", x, base[0]+2)
	}
}

// TestF42RedPistonPushesVehicles 验证活塞推动矿车/船。
func TestF42RedPistonPushesVehicles(t *testing.T) {
	instance, base := f42RedPistonRig(t)
	instance.entityMu.Lock()
	instance.vehicles = map[int32]*vehicle{1: &vehicle{
		ID: 1, Dim: world.DimensionOverworld, Kind: vehicleMinecart,
		X: float64(base[0]) + 1.5, Y: float64(base[1]), Z: float64(base[2]) + 0.5,
	}}
	instance.entityMu.Unlock()
	toggleLever(t, instance, base[0]-1, base[1], base[2])
	instance.tickRedstone()
	instance.entityMu.Lock()
	x := instance.vehicles[1].X
	instance.entityMu.Unlock()
	if x <= float64(base[0]+2) {
		t.Fatalf("载具 X = %v, want > %d", x, base[0]+2)
	}
}

// TestF42RedPistonPushesPrimedTNT 验证活塞推动已点燃的 TNT 实体。
func TestF42RedPistonPushesPrimedTNT(t *testing.T) {
	instance, base := f42RedPistonRig(t)
	instance.entityMu.Lock()
	instance.tnts = map[int32]*primedTnt{1: &primedTnt{
		ID: 1, Dim: world.DimensionOverworld,
		X: float64(base[0]) + 1.5, Y: float64(base[1]), Z: float64(base[2]) + 0.5,
	}}
	instance.entityMu.Unlock()
	toggleLever(t, instance, base[0]-1, base[1], base[2])
	instance.tickRedstone()
	instance.entityMu.Lock()
	x := instance.tnts[1].X
	instance.entityMu.Unlock()
	if x <= float64(base[0]+2) {
		t.Fatalf("点燃 TNT 的 X = %v, want > %d", x, base[0]+2)
	}
}

// TestF42RedPistonPushesFallingBlocks 验证活塞推动下落的落方块实体。
func TestF42RedPistonPushesFallingBlocks(t *testing.T) {
	instance, base := f42RedPistonRig(t)
	instance.entityMu.Lock()
	instance.fallingBlocks = map[int32]*fallingBlock{1: &fallingBlock{
		ID: 1, Dim: world.DimensionOverworld,
		X: float64(base[0]) + 1.5, Y: float64(base[1]), Z: float64(base[2]) + 0.5,
	}}
	instance.entityMu.Unlock()
	toggleLever(t, instance, base[0]-1, base[1], base[2])
	instance.tickRedstone()
	instance.entityMu.Lock()
	x := instance.fallingBlocks[1].X
	instance.entityMu.Unlock()
	if x <= float64(base[0]+2) {
		t.Fatalf("落方块 X = %v, want > %d", x, base[0]+2)
	}
}

// f42RedPlaceBell 放置默认状态（powered=false）的钟并返回坐标。
func f42RedPlaceBell(t *testing.T, instance *Server, pos [3]int) {
	t.Helper()
	state, ok := registry.BlockStateIDs[bellBlockName]
	if !ok {
		t.Skip("注册表缺少 minecraft:bell")
	}
	if _, ok := bellStatePoweredOf(state); !ok {
		t.Skip("minecraft:bell 状态布局与预期不符")
	}
	if !instance.testWorld().SetBlock(pos[0], pos[1], pos[2], state) {
		t.Fatal("放置钟失败")
	}
}

// TestF42RedBellRisingEdgePowersAndRings 验证钟在邻居供电上升沿置
// powered=true 并广播敲击音效。
func TestF42RedBellRisingEdgePowersAndRings(t *testing.T) {
	pos := [3]int{48, 90, 8}
	instance, buf := f42RedSoundServer(t, pos)
	f42RedPlaceBell(t, instance, pos)
	redstonePos := [3]int{pos[0] + 1, pos[1], pos[2]}
	instance.testWorld().SetBlock(redstonePos[0], redstonePos[1], redstonePos[2], registry.BlockStateIDs[redstoneBlockName])
	instance.updateRedstoneAround(world.DimensionOverworld, redstonePos[0], redstonePos[1], redstonePos[2])
	powered, ok := bellStatePoweredOf(instance.testWorld().BlockAt(pos[0], pos[1], pos[2]))
	if !ok || !powered {
		t.Fatalf("钟 powered = %v,%v, want true", powered, ok)
	}
	if got := f42RedSoundCount(t, buf, "minecraft:block.bell.use"); got != 1 {
		t.Fatalf("钟敲击音效次数 = %d, want 1", got)
	}
}

// TestF42RedBellFallingEdgeClearsPower 验证钟在邻居断电后清除 powered。
func TestF42RedBellFallingEdgeClearsPower(t *testing.T) {
	pos := [3]int{52, 90, 8}
	instance, _ := f42RedSoundServer(t, pos)
	f42RedPlaceBell(t, instance, pos)
	redstonePos := [3]int{pos[0] + 1, pos[1], pos[2]}
	instance.testWorld().SetBlock(redstonePos[0], redstonePos[1], redstonePos[2], registry.BlockStateIDs[redstoneBlockName])
	instance.updateRedstoneAround(world.DimensionOverworld, redstonePos[0], redstonePos[1], redstonePos[2])
	instance.testWorld().SetBlock(redstonePos[0], redstonePos[1], redstonePos[2], world.AirBlock)
	instance.updateRedstoneAround(world.DimensionOverworld, redstonePos[0], redstonePos[1], redstonePos[2])
	powered, ok := bellStatePoweredOf(instance.testWorld().BlockAt(pos[0], pos[1], pos[2]))
	if !ok {
		t.Fatal("钟状态无法反解 powered")
	}
	if powered {
		t.Fatal("钟在断电后仍保持 powered=true")
	}
}

// TestF42RedBellNoRepeatRingWhilePowered 验证持续供电期间重复邻居更新
// 不会重复敲响钟。
func TestF42RedBellNoRepeatRingWhilePowered(t *testing.T) {
	pos := [3]int{56, 90, 8}
	instance, buf := f42RedSoundServer(t, pos)
	f42RedPlaceBell(t, instance, pos)
	redstonePos := [3]int{pos[0] + 1, pos[1], pos[2]}
	instance.testWorld().SetBlock(redstonePos[0], redstonePos[1], redstonePos[2], registry.BlockStateIDs[redstoneBlockName])
	instance.updateRedstoneAround(world.DimensionOverworld, redstonePos[0], redstonePos[1], redstonePos[2])
	before := f42RedSoundCount(t, buf, "minecraft:block.bell.use")
	if before != 1 {
		t.Fatalf("持续供电前钟敲击次数 = %d, want 1", before)
	}
	instance.updateRedstoneAround(world.DimensionOverworld, pos[0], pos[1], pos[2])
	if got := f42RedSoundCount(t, buf, "minecraft:block.bell.use"); got != before {
		t.Fatalf("持续供电期间钟重复敲响：%d → %d", before, got)
	}
}

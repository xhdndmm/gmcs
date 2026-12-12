//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 铜方块家族回归测试：铜栏杆连接、铜灯笼悬挂/含水与光照、铜火把墙式附着
// 与失去支撑掉落，以及架子的 side_chain/powered 邻居更新。
//
// 状态布局依据 1.21.11 reports/blocks.json；铜火把在 1.21.11 没有 waterlogged
// 属性（copper_torch 只有 1 个状态、copper_wall_torch 4 个），因此“水中放置”
// 只验证水被方块替换，不能保留水源。

// newCopperTestPlayer 返回一个无网络会话（writer 指向 io.Discard）。掉落物
// 断言不依赖注册表初始化路径，这里显式启用掉落物系统。
func newCopperTestPlayer(instance *Server, name string) *session {
	instance.itemsEnabled = true
	return &session{server: instance, name: name, writer: io.Discard}
}

// usePlaceBlock 通过真实方块交互入口在点击面的相邻位置放置一个方块物品。
func usePlaceBlock(t *testing.T, instance *Server, player *session, x, y, z int, direction int32, itemName string) {
	t.Helper()
	id, err := registry.ItemID(itemName)
	if err != nil {
		t.Fatalf("缺少物品 %s：%v", itemName, err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: id, Count: 1})
	instance.handleUseItemOn(player, protocol.UseItemOn{
		X: x, Y: y, Z: z, Direction: direction,
		CursorX: 0.5, CursorY: 0.5, CursorZ: 0.5,
	})
}

// copperBarsInfoAt 读取并解码某格铜栏杆状态。
func copperBarsInfoAt(t *testing.T, instance *Server, x, y, z int) copperBarsStateInfo {
	t.Helper()
	info, ok := copperBarsStateOf(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatalf("(%d,%d,%d) 不是铜栏杆", x, y, z)
	}
	return info
}

// copperLanternInfoAt 读取并解码某格铜灯笼状态。
func copperLanternInfoAt(t *testing.T, instance *Server, x, y, z int) copperLanternStateInfo {
	t.Helper()
	info, ok := copperLanternStateOf(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatalf("(%d,%d,%d) 不是铜灯笼", x, y, z)
	}
	return info
}

// TestCopperBlockStateLayout 锁定铜栏杆/铜灯笼/墙式铜火把的状态区间与属性
// 位组合（1.21.11 blocks.json 顺序：east/north/south/waterlogged/west 等）。
func TestCopperBlockStateLayout(t *testing.T) {
	barsRange, ok := copperBlockStateRange("minecraft:copper_bars", copperBarsStateCount)
	if !ok {
		t.Fatal("缺少 copper_bars 状态区间")
	}
	startInfo, ok := copperBarsStateOf(barsRange.Start)
	if !ok || startInfo.name != "minecraft:copper_bars" ||
		!startInfo.link.east || !startInfo.link.north || !startInfo.link.south || !startInfo.link.west ||
		!startInfo.waterlogged {
		t.Fatalf("铜栏杆区间起点 = %+v ok=%v, want 全连接/含水", startInfo, ok)
	}
	defaultBars := registry.BlockStateIDs["minecraft:copper_bars"]
	if defaultBars != barsRange.End {
		t.Fatalf("copper_bars 默认状态 = %d, want 区间终点 %d", defaultBars, barsRange.End)
	}
	defaultInfo, ok := copperBarsStateOf(defaultBars)
	if !ok || defaultInfo.link != (copperBarsLink{}) || defaultInfo.waterlogged {
		t.Fatalf("copper_bars 默认状态 = %+v ok=%v, want 无连接/干态", defaultInfo, ok)
	}

	lanternRange, ok := copperBlockStateRange("minecraft:copper_lantern", copperLanternStateCount)
	if !ok {
		t.Fatal("缺少 copper_lantern 状态区间")
	}
	for _, tc := range []struct {
		hanging     bool
		waterlogged bool
		want        uint16
	}{
		{true, true, lanternRange.Start},
		{true, false, lanternRange.Start + 1},
		{false, true, lanternRange.Start + 2},
		{false, false, lanternRange.Start + 3},
	} {
		state, ok := copperLanternState("minecraft:copper_lantern", tc.hanging, tc.waterlogged)
		if !ok || state != tc.want {
			t.Fatalf("铜灯笼 hanging=%v waterlogged=%v = %d ok=%v, want %d",
				tc.hanging, tc.waterlogged, state, ok, tc.want)
		}
		info, ok := copperLanternStateOf(state)
		if !ok || info.hanging != tc.hanging || info.waterlogged != tc.waterlogged {
			t.Fatalf("铜灯笼状态 %d 解码 = %+v ok=%v", state, info, ok)
		}
	}

	wallRange, ok := copperBlockStateRange(copperWallTorchName, 4)
	if !ok {
		t.Fatal("缺少 copper_wall_torch 状态区间")
	}
	for index, facing := range horizontalFacings {
		state, ok := copperWallTorchStateForFacing(facing)
		if !ok || state != wallRange.Start+uint16(index) {
			t.Fatalf("墙式铜火把 facing=%s = %d ok=%v, want %d",
				facing, state, ok, wallRange.Start+uint16(index))
		}
		if got, ok := copperWallTorchFacingOf(state); !ok || got != facing {
			t.Fatalf("墙式铜火把状态 %d facing = %q ok=%v, want %s", state, got, ok, facing)
		}
	}
}

// TestCopperBarsConnectionsFollowNeighbors 验证放置时与邻居变化后的连接：
// 相邻铜栏杆互相连接、实心方块面决定连接、移除后断开，且 waterlogged 保留。
func TestCopperBarsConnectionsFollowNeighbors(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	w := instance.testWorld()
	player := newCopperTestPlayer(instance, "CopperBars")
	player.setPlayerPosition(8.5, float64(groundY+1), 8.5, 0, 0)

	// 两格相邻铜栏杆：第一格先放置时还没有邻居，第二格放置后两者都连接。
	usePlaceBlock(t, instance, player, 6, groundY, 6, 1, "minecraft:copper_bars")
	usePlaceBlock(t, instance, player, 7, groundY, 6, 1, "minecraft:copper_bars")
	info := copperBarsInfoAt(t, instance, 6, groundY+1, 6)
	if !info.link.east {
		t.Fatalf("西侧铜栏杆未连接东侧铜栏杆：%+v", info.link)
	}
	info = copperBarsInfoAt(t, instance, 7, groundY+1, 6)
	if !info.link.west {
		t.Fatalf("东侧铜栏杆未连接西侧铜栏杆：%+v", info.link)
	}

	// 相邻实心方块：放置后广播方块更新，栏杆连接西侧。
	if !w.SetBlock(5, groundY+1, 6, world.StoneBlock) {
		t.Fatal("无法放置实心方块")
	}
	instance.broadcastBlockUpdate(world.DimensionOverworld, 5, groundY+1, 6, int32(world.StoneBlock))
	info = copperBarsInfoAt(t, instance, 6, groundY+1, 6)
	if !info.link.west {
		t.Fatalf("实心方块旁铜栏杆未连接西侧：%+v", info.link)
	}
	// 移除实心方块：连接断开。
	if !w.SetBlock(5, groundY+1, 6, world.AirBlock) {
		t.Fatal("无法移除实心方块")
	}
	instance.broadcastBlockUpdate(world.DimensionOverworld, 5, groundY+1, 6, int32(world.AirBlock))
	info = copperBarsInfoAt(t, instance, 6, groundY+1, 6)
	if info.link.west {
		t.Fatalf("实心方块移除后铜栏杆仍连接西侧：%+v", info.link)
	}

	// 水中放置保留 waterlogged，后续邻居更新也不能丢失它。
	waterState, ok := registry.BlockStateIDs["minecraft:water"]
	if !ok {
		t.Fatal("缺少水方块状态")
	}
	if !w.SetBlock(6, groundY+1, 7, waterState) {
		t.Fatal("无法放置水源")
	}
	usePlaceBlock(t, instance, player, 6, groundY, 7, 1, "minecraft:copper_bars")
	info = copperBarsInfoAt(t, instance, 6, groundY+1, 7)
	if !info.waterlogged {
		t.Fatalf("水中放置的铜栏杆 waterlogged = false, want true")
	}
	if !w.SetBlock(5, groundY+1, 7, world.StoneBlock) {
		t.Fatal("无法放置第二块实心方块")
	}
	instance.broadcastBlockUpdate(world.DimensionOverworld, 5, groundY+1, 7, int32(world.StoneBlock))
	info = copperBarsInfoAt(t, instance, 6, groundY+1, 7)
	if !info.waterlogged || !info.link.west {
		t.Fatalf("邻居更新后铜栏杆 = %+v, want waterlogged=true/west=true", info)
	}
}

// TestCopperLanternHangingWaterloggedAndLight 验证铜灯笼按点击面/支撑设置
// hanging、水中放置保留 waterlogged，三种状态的光照都是 15；支撑移除后掉落。
func TestCopperLanternHangingWaterloggedAndLight(t *testing.T) {
	t.Run("floor", func(t *testing.T) {
		instance := newHopperTestServer(t)
		groundY := hopperTestPad(t, instance, 8, 8, 4)
		player := newCopperTestPlayer(instance, "CopperLamp")
		player.setPlayerPosition(8.5, float64(groundY+1), 8.5, 0, 0)
		usePlaceBlock(t, instance, player, 6, groundY, 6, 1, "minecraft:copper_lantern")

		info := copperLanternInfoAt(t, instance, 6, groundY+1, 6)
		if info.hanging || info.waterlogged {
			t.Fatalf("落地铜灯笼 = %+v, want hanging=false/waterlogged=false", info)
		}
		state := instance.testWorld().BlockAt(6, groundY+1, 6)
		if emission, _ := registry.BlockLightAttributes(state); emission != 15 {
			t.Fatalf("铜灯笼光照 = %d, want 15", emission)
		}
		// 邻居方块更新不应重置 hanging/waterlogged。
		neighbor := placeBlockAt(t, instance, 5, groundY+1, 6, "minecraft:stone")
		instance.broadcastBlockUpdate(world.DimensionOverworld, 5, groundY+1, 6, int32(neighbor))
		info = copperLanternInfoAt(t, instance, 6, groundY+1, 6)
		if info.hanging || info.waterlogged {
			t.Fatalf("邻居更新后落地铜灯笼 = %+v, want hanging=false/waterlogged=false", info)
		}

		// 移除下方支撑：灯笼被移除并按铜灯笼物品掉落。
		instance.testWorld().SetBlock(6, groundY, 6, world.AirBlock)
		instance.broadcastBlockUpdate(world.DimensionOverworld, 6, groundY, 6, int32(world.AirBlock))
		if name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(6, groundY+1, 6)); name == "minecraft:copper_lantern" {
			t.Fatal("支撑移除后落地铜灯笼仍然存在")
		}
		id, err := registry.ItemID("minecraft:copper_lantern")
		if err != nil {
			t.Fatal(err)
		}
		if got := droppedItemsByID(instance)[id]; got != 1 {
			t.Fatalf("铜灯笼掉落数量 = %d, want 1", got)
		}
	})

	t.Run("hanging-waterlogged", func(t *testing.T) {
		instance := newHopperTestServer(t)
		groundY := hopperTestPad(t, instance, 8, 8, 4)
		w := instance.testWorld()
		player := newCopperTestPlayer(instance, "CopperLamp")
		player.setPlayerPosition(8.5, float64(groundY+1), 8.5, 0, 0)
		placeBlockAt(t, instance, 6, groundY+2, 6, "minecraft:stone")
		waterState, ok := registry.BlockStateIDs["minecraft:water"]
		if !ok || !w.SetBlock(6, groundY+1, 6, waterState) {
			t.Fatal("无法放置水源")
		}
		// 点击上方石块的底面：灯笼挂在目标位置上方，并保留水源。
		usePlaceBlock(t, instance, player, 6, groundY+2, 6, 0, "minecraft:copper_lantern")

		info := copperLanternInfoAt(t, instance, 6, groundY+1, 6)
		if !info.hanging || !info.waterlogged {
			t.Fatalf("悬挂铜灯笼 = %+v, want hanging=true/waterlogged=true", info)
		}
		state := w.BlockAt(6, groundY+1, 6)
		if emission, _ := registry.BlockLightAttributes(state); emission != 15 {
			t.Fatalf("悬挂铜灯笼光照 = %d, want 15", emission)
		}

		w.SetBlock(6, groundY+2, 6, world.AirBlock)
		instance.broadcastBlockUpdate(world.DimensionOverworld, 6, groundY+2, 6, int32(world.AirBlock))
		if _, ok := copperLanternStateOf(w.BlockAt(6, groundY+1, 6)); ok {
			t.Fatal("上方支撑移除后悬挂铜灯笼仍然存在")
		}
		if !registry.IsWaterState(w.BlockAt(6, groundY+1, 6)) {
			t.Fatal("含水悬挂铜灯笼失去支撑后水源丢失")
		}
	})

	t.Run("waterlogged", func(t *testing.T) {
		instance := newHopperTestServer(t)
		groundY := hopperTestPad(t, instance, 8, 8, 4)
		w := instance.testWorld()
		player := newCopperTestPlayer(instance, "CopperLamp")
		player.setPlayerPosition(8.5, float64(groundY+1), 8.5, 0, 0)
		waterState, ok := registry.BlockStateIDs["minecraft:water"]
		if !ok || !w.SetBlock(6, groundY+1, 6, waterState) {
			t.Fatal("无法放置水源")
		}
		usePlaceBlock(t, instance, player, 6, groundY, 6, 1, "minecraft:copper_lantern")

		info := copperLanternInfoAt(t, instance, 6, groundY+1, 6)
		if info.hanging || !info.waterlogged {
			t.Fatalf("水中放置的铜灯笼 = %+v, want hanging=false/waterlogged=true", info)
		}
		state := w.BlockAt(6, groundY+1, 6)
		if emission, _ := registry.BlockLightAttributes(state); emission != 15 {
			t.Fatalf("含水铜灯笼光照 = %d, want 15", emission)
		}
	})
}

// TestCopperTorchAttachAndSupportDrop 验证铜火把的地面/墙式放置、墙式朝向、
// 水中放置行为与失去支撑后的掉落。1.21.11 的铜火把没有 waterlogged 属性，
// 因此水中放置不保留水源。
func TestCopperTorchAttachAndSupportDrop(t *testing.T) {
	t.Run("orient", func(t *testing.T) {
		defaultState, ok := registry.BlockStateIDs[copperTorchName]
		if !ok {
			t.Fatal("缺少 copper_torch")
		}
		floor, name, ok := orientPlacement(copperTorchName, defaultState, 0, 0, protocol.UseItemOn{Direction: 1})
		if !ok || name != copperTorchName || floor != defaultState {
			t.Fatalf("点击顶面 = state %d name %q ok=%v, want 地面铜火把", floor, name, ok)
		}
		wall, name, ok := orientPlacement(copperTorchName, defaultState, 0, 0, protocol.UseItemOn{Direction: 3})
		if !ok || name != copperWallTorchName {
			t.Fatalf("点击南面 = state %d name %q ok=%v, want 墙式铜火把", wall, name, ok)
		}
		if facing, ok := copperWallTorchFacingOf(wall); !ok || facing != "north" {
			t.Fatalf("点击南面的墙式铜火把 facing = %q ok=%v, want north", facing, ok)
		}
		if _, _, ok := orientPlacement(copperTorchName, defaultState, 0, 0, protocol.UseItemOn{Direction: 0}); ok {
			t.Fatal("点击底面不应放置铜火把")
		}
	})

	t.Run("wall-drops", func(t *testing.T) {
		instance := newHopperTestServer(t)
		groundY := hopperTestPad(t, instance, 8, 8, 4)
		w := instance.testWorld()
		player := newCopperTestPlayer(instance, "CopperTorch")
		player.setPlayerPosition(9.5, float64(groundY+1), 8.5, 0, 0)
		placeBlockAt(t, instance, 7, groundY+1, 6, "minecraft:stone")
		// 点击石块东面：火把放在东侧一格，facing=west（指向支撑）。
		usePlaceBlock(t, instance, player, 7, groundY+1, 6, 5, "minecraft:copper_torch")
		state := w.BlockAt(8, groundY+1, 6)
		if name, _ := registry.BlockNameByState(state); name != copperWallTorchName {
			t.Fatalf("墙上铜火把方块 = %s, want %s", name, copperWallTorchName)
		}
		if facing, ok := copperWallTorchFacingOf(state); !ok || facing != "west" {
			t.Fatalf("墙式铜火把 facing = %q ok=%v, want west", facing, ok)
		}

		w.SetBlock(7, groundY+1, 6, world.AirBlock)
		instance.broadcastBlockUpdate(world.DimensionOverworld, 7, groundY+1, 6, int32(world.AirBlock))
		if name, _ := registry.BlockNameByState(w.BlockAt(8, groundY+1, 6)); name == copperWallTorchName {
			t.Fatal("支撑移除后墙式铜火把仍然存在")
		}
		id, err := registry.ItemID(copperTorchName)
		if err != nil {
			t.Fatal(err)
		}
		if got := droppedItemsByID(instance)[id]; got != 1 {
			t.Fatalf("墙式铜火把掉落数量 = %d, want 1", got)
		}
	})

	t.Run("floor-water-drops", func(t *testing.T) {
		instance := newHopperTestServer(t)
		groundY := hopperTestPad(t, instance, 8, 8, 4)
		w := instance.testWorld()
		player := newCopperTestPlayer(instance, "CopperTorch")
		player.setPlayerPosition(8.5, float64(groundY+1), 8.5, 0, 0)
		waterState, ok := registry.BlockStateIDs["minecraft:water"]
		if !ok || !w.SetBlock(6, groundY+1, 6, waterState) {
			t.Fatal("无法放置水源")
		}
		usePlaceBlock(t, instance, player, 6, groundY, 6, 1, "minecraft:copper_torch")
		state := w.BlockAt(6, groundY+1, 6)
		if name, _ := registry.BlockNameByState(state); name != copperTorchName {
			t.Fatalf("水中放置的铜火把 = %s, want %s", name, copperTorchName)
		}
		if registry.IsWaterloggedState(state) {
			t.Fatal("1.21.11 的 copper_torch 不应有 waterlogged=true 状态")
		}

		w.SetBlock(6, groundY, 6, world.AirBlock)
		instance.broadcastBlockUpdate(world.DimensionOverworld, 6, groundY, 6, int32(world.AirBlock))
		if name, _ := registry.BlockNameByState(w.BlockAt(6, groundY+1, 6)); name == copperTorchName {
			t.Fatal("支撑移除后地面铜火把仍然存在")
		}
		id, err := registry.ItemID(copperTorchName)
		if err != nil {
			t.Fatal(err)
		}
		if got := droppedItemsByID(instance)[id]; got != 1 {
			t.Fatalf("地面铜火把掉落数量 = %d, want 1", got)
		}
	})
}

// TestShelfSideChainAndPoweredNeighborUpdates 验证架子在邻居方块变化时重算
// side_chain 与 powered，并保留 facing/waterlogged。
func TestShelfSideChainAndPoweredNeighborUpdates(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	const (
		x    = 6
		y    = 100
		z    = 6
		name = "minecraft:oak_shelf"
	)
	putShelf := func(px int, waterlogged bool) uint16 {
		t.Helper()
		state, ok := shelfState(name, "north", instance.shelfSideChainAt(w, [3]int{px, y, z}, "north"), false, waterlogged)
		if !ok {
			t.Fatalf("无法构造 (%d,%d,%d) 的架子状态", px, y, z)
		}
		if !w.SetBlock(px, y, z, state) {
			t.Fatalf("无法放置 (%d,%d,%d) 的架子", px, y, z)
		}
		instance.broadcastBlockUpdate(world.DimensionOverworld, px, y, z, int32(state))
		return state
	}
	shelfInfoAt := func(px int) shelfStateInfo {
		t.Helper()
		info, ok := shelfStateOf(w.BlockAt(px, y, z))
		if !ok {
			t.Fatalf("(%d,%d,%d) 不是架子", px, y, z)
		}
		return info
	}

	putShelf(x, true)
	putShelf(x+1, false)
	info := shelfInfoAt(x)
	if info.sideChain != "right" || info.facing != "north" || !info.waterlogged || info.powered {
		t.Fatalf("西侧架子 = %+v, want side_chain=right/facing=north/waterlogged=true", info)
	}
	info = shelfInfoAt(x + 1)
	if info.sideChain != "left" || info.facing != "north" || info.waterlogged || info.powered {
		t.Fatalf("东侧架子 = %+v, want side_chain=left/facing=north/waterlogged=false", info)
	}

	// 再放一格：中间架子两侧都连接，变成 center。
	putShelf(x-1, false)
	info = shelfInfoAt(x)
	if info.sideChain != "center" || !info.waterlogged {
		t.Fatalf("中间架子 = %+v, want side_chain=center/waterlogged=true", info)
	}

	// 上方红石方块通电：powered=true，side_chain/facing/waterlogged 不变。
	redstoneState := placeBlockAt(t, instance, x, y+1, z, "minecraft:redstone_block")
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, y+1, z, int32(redstoneState))
	info = shelfInfoAt(x)
	if !info.powered || info.sideChain != "center" || info.facing != "north" || !info.waterlogged {
		t.Fatalf("通电架子 = %+v, want powered=true/center/north/waterlogged=true", info)
	}

	// 移除红石方块：powered 回到 false，其它属性保持。
	w.SetBlock(x, y+1, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, y+1, z, int32(world.AirBlock))
	info = shelfInfoAt(x)
	if info.powered || info.sideChain != "center" || info.facing != "north" || !info.waterlogged {
		t.Fatalf("断电架子 = %+v, want powered=false/center/north/waterlogged=true", info)
	}

	// 移除东侧架子：中间架子只剩西侧连接，side_chain 变为 left。
	w.SetBlock(x+1, y, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x+1, y, z, int32(world.AirBlock))
	info = shelfInfoAt(x)
	if info.sideChain != "left" || !info.waterlogged || info.facing != "north" {
		t.Fatalf("东侧架子移除后 = %+v, want side_chain=left/waterlogged=true", info)
	}
}

// newSculkExtraFixture 在测试场地放置一个幽匿传感器，返回服务器、传感器
// 坐标与地面高度。振动源位于传感器西侧 1.5 格处，路径无遮挡。
func newSculkExtraFixture(t *testing.T) (*Server, [3]int, int) {
	t.Helper()
	instance := newHopperTestServer(t)
	// 测试不经过实体注册表初始化路径：确保投射物/掉落物系统启用。
	instance.arrowsEnabled = true
	instance.itemsEnabled = true
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	sensorState, ok := registry.BlockStateIDs[sculkSensorBlockName]
	if !ok {
		t.Fatal("缺少 sculk_sensor")
	}
	sensorPos := [3]int{10, groundY + 1, 8}
	if !instance.testWorld().SetBlock(sensorPos[0], sensorPos[1], sensorPos[2], sensorState) {
		t.Fatal("无法放置 sculk_sensor")
	}
	return instance, sensorPos, groundY
}

// assertSculkReceivedFrequency 断言传感器接收到指定频率的振动（比较器通道）。
func assertSculkReceivedFrequency(t *testing.T, instance *Server, pos [3]int, want int) {
	t.Helper()
	if got := instance.sculkSensorAnalogSignal(world.DimensionOverworld, pos); got != want {
		t.Fatalf("传感器频率 = %d, want %d", got, want)
	}
	if got := instance.sculkSensorSignal(world.DimensionOverworld, pos); got == 0 {
		t.Fatal("传感器被振动激活后红石输出为 0")
	}
}

// TestSculkSensorReceivesNewVibrationSources 验证新增振动源（游泳/离开水、
// 投射物落地、物品拾取、物品使用）都能被幽匿传感器接收。
func TestSculkSensorReceivesNewVibrationSources(t *testing.T) {
	t.Run("swim-and-leave-water", func(t *testing.T) {
		instance, sensorPos, groundY := newSculkExtraFixture(t)
		player := newCopperTestPlayer(instance, "Swimmer")
		player.setPlayerPosition(8.5, float64(groundY+1), 8.5, 0, 0)
		instance.notePlayerSwim(player, 8.5, float64(groundY+1), 8.5, 7.5, 8.5)
		assertSculkReceivedFrequency(t, instance, sensorPos, vibrationFrequencyStep)

		other, otherSensor, otherGroundY := newSculkExtraFixture(t)
		otherPlayer := newCopperTestPlayer(other, "Swimmer")
		otherPlayer.setPlayerPosition(8.5, float64(otherGroundY+1), 8.5, 0, 0)
		other.notePlayerLeaveWater(otherPlayer, 8.5, float64(otherGroundY+1), 8.5)
		assertSculkReceivedFrequency(t, other, otherSensor, vibrationFrequencyProjectile)
	})

	t.Run("projectile-land", func(t *testing.T) {
		instance, sensorPos, groundY := newSculkExtraFixture(t)
		if arrow := instance.spawnArrow(world.DimensionOverworld,
			8.5, float64(groundY+3), 8.5, 0, -2, 0, 1, 0, 0, false, 0); arrow == nil {
			t.Fatal("spawnArrow 返回 nil")
		}
		instance.tickArrows(nil)
		assertSculkReceivedFrequency(t, instance, sensorPos, vibrationFrequencyProjectile)
	})

	t.Run("item-pickup", func(t *testing.T) {
		instance, sensorPos, groundY := newSculkExtraFixture(t)
		player := newCopperTestPlayer(instance, "Picker")
		player.joined.Store(true)
		player.setPlayerPosition(8.5, float64(groundY+1), 8.5, 0, 0)
		stoneID, err := registry.ItemID("minecraft:stone")
		if err != nil {
			t.Fatal(err)
		}
		if itemEntity := instance.spawnItem(world.DimensionOverworld,
			item.Stack{ItemID: stoneID, Count: 1},
			8.5, float64(groundY)+1.2, 8.5, 0, 0, 0, 0); itemEntity == nil {
			t.Fatal("spawnItem 返回 nil")
		}
		instance.tickItems([]*session{player})
		assertSculkReceivedFrequency(t, instance, sensorPos, vibrationFrequencyEntityInteract)
	})

	t.Run("item-use", func(t *testing.T) {
		instance, sensorPos, groundY := newSculkExtraFixture(t)
		player := newCopperTestPlayer(instance, "User")
		player.setPlayerPosition(8.5, float64(groundY+1), 8.5, 0, 0)
		appleID, err := registry.ItemID("minecraft:apple")
		if err != nil {
			t.Fatal(err)
		}
		player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: appleID, Count: 1})
		instance.handleUseItem(player, 0)
		assertSculkReceivedFrequency(t, instance, sensorPos, vibrationFrequencyItemInteract)
	})
}

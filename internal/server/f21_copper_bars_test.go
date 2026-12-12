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

// f21BarsBlockState 返回方块默认状态；缺失时终止测试。
func f21BarsBlockState(t *testing.T, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块 %s", name)
	}
	return state
}

// f21BarsSetupWorld 启动测试服务器并把出生点旁两格写为空气，返回世界与坐标。
func f21BarsSetupWorld(t *testing.T, name string) (*Server, *world.World, int, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	w := instance.testWorld()
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	bx, by, bz := int(x)+2, int(y), int(z)
	for dx := 0; dx <= 2; dx++ {
		if !w.SetBlock(bx+dx, by, bz, world.AirBlock) {
			t.Fatalf("清空栏杆测试位置失败 (%d, %d, %d)", bx+dx, by, bz)
		}
	}
	return instance, w, bx, by, bz
}

// TestF21CopperBarsConnectIronBars 验证铜栏杆与铁栏杆按 minecraft:bars
// 标签互连：铜栏杆 east 连接，铁栏杆 west 连接，且刷新双方状态。
func TestF21CopperBarsConnectIronBars(t *testing.T) {
	instance, w, x, y, z := f21BarsSetupWorld(t, "F21CopperBarsIron")
	copper := f21BarsBlockState(t, "minecraft:copper_bars")
	iron := f21BarsBlockState(t, "minecraft:iron_bars")
	if !w.SetBlock(x, y, z, copper) || !w.SetBlock(x+1, y, z, iron) {
		t.Fatal("写入铜/铁栏杆失败")
	}
	instance.updateCopperBarsAround(world.DimensionOverworld, x, y, z)

	info, ok := copperBarsStateOf(w.BlockAtNoLoad(x, y, z))
	if !ok {
		t.Fatal("铜栏杆状态解码失败")
	}
	if !info.link.east {
		t.Fatalf("铜栏杆 east 连接 = false, want true（相邻铁栏杆）: %+v", info.link)
	}
	mask, wet, ok := paneBarsMask("minecraft:iron_bars", w.BlockAtNoLoad(x+1, y, z))
	if !ok {
		t.Fatal("铁栏杆状态解码失败")
	}
	if mask&8 == 0 {
		t.Fatalf("铁栏杆 west 连接位未置位: mask=%d", mask)
	}
	if wet {
		t.Fatal("铁栏杆默认状态不应含水")
	}
}

// TestF21CopperBarsVariantAndWaterloggedPreserved 验证任一铜栏杆氧化/打蜡
// 变体都能与铁栏杆互连，且刷新连接时保留双方 waterlogged。
func TestF21CopperBarsVariantAndWaterloggedPreserved(t *testing.T) {
	instance, w, x, y, z := f21BarsSetupWorld(t, "F21CopperBarsWet")
	name := "minecraft:waxed_exposed_copper_bars"
	dry := f21BarsBlockState(t, name)
	copperWet, ok := registry.WaterloggedState(dry, true)
	if !ok {
		t.Fatalf("%s 不支持 waterlogged", name)
	}
	ironDry := f21BarsBlockState(t, "minecraft:iron_bars")
	ironWet, ok := registry.WaterloggedState(ironDry, true)
	if !ok {
		t.Fatal("iron_bars 不支持 waterlogged")
	}
	if !w.SetBlock(x, y, z, copperWet) || !w.SetBlock(x+1, y, z, ironWet) {
		t.Fatal("写入含水铜/铁栏杆失败")
	}
	instance.updateCopperBarsAround(world.DimensionOverworld, x, y, z)

	info, ok := copperBarsStateOf(w.BlockAtNoLoad(x, y, z))
	if !ok {
		t.Fatal("含水铜栏杆状态解码失败")
	}
	if !info.waterlogged {
		t.Fatal("刷新铜栏杆连接后 waterlogged 丢失")
	}
	if !info.link.east {
		t.Fatalf("打蜡铜栏杆 east 连接 = false, want true: %+v", info.link)
	}
	mask, wet, ok := paneBarsMask("minecraft:iron_bars", w.BlockAtNoLoad(x+1, y, z))
	if !ok || !wet {
		t.Fatalf("含水铁栏杆状态解码失败或 waterlogged 丢失: ok=%v wet=%v", ok, wet)
	}
	if mask&8 == 0 {
		t.Fatalf("含水铁栏杆 west 连接位未置位: mask=%d", mask)
	}
}

// TestF21BarsIgnoreNonBarNeighbor 验证非栏杆玻璃板不会被 bars 标签误判：
// 铜栏杆只按实心面连接玻璃板，而不是像铁栏杆那样无条件同类连接。
func TestF21BarsIgnoreNonBarNeighbor(t *testing.T) {
	instance, w, x, y, z := f21BarsSetupWorld(t, "F21CopperBarsPane")
	copper := f21BarsBlockState(t, "minecraft:copper_bars")
	pane := f21BarsBlockState(t, "minecraft:glass_pane")
	if !w.SetBlock(x, y, z, copper) || !w.SetBlock(x+1, y, z, pane) {
		t.Fatal("写入铜栏杆/玻璃板失败")
	}
	link := instance.copperBarsLinkAt(w, [3]int{x, y, z})
	if link.east {
		t.Fatal("铜栏杆不应把玻璃板当作同类栏杆连接")
	}
}

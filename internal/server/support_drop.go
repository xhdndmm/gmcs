//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// supportedPlants 是下方方块被移除后应一并破坏的农作物/花草/菌类。
// 原版由 BushBlock/CropBlock.canSurvive 的邻居更新完成；这里按方块名
// 覆盖常见植物，不校验下方方块类型（正常世界不会让这些方块悬空）。
var supportedPlants = map[string]bool{
	"minecraft:wheat":              true,
	"minecraft:carrots":            true,
	"minecraft:potatoes":           true,
	"minecraft:beetroots":          true,
	"minecraft:torchflower_crop":   true,
	"minecraft:pitcher_crop":       true,
	"minecraft:melon_stem":         true,
	"minecraft:pumpkin_stem":       true,
	"minecraft:sweet_berry_bush":   true,
	"minecraft:bamboo":             true,
	"minecraft:sugar_cane":         true,
	"minecraft:cactus":             true,
	"minecraft:short_grass":        true,
	"minecraft:fern":               true,
	"minecraft:dead_bush":          true,
	"minecraft:dandelion":          true,
	"minecraft:poppy":              true,
	"minecraft:blue_orchid":        true,
	"minecraft:allium":             true,
	"minecraft:azure_bluet":        true,
	"minecraft:red_tulip":          true,
	"minecraft:orange_tulip":       true,
	"minecraft:white_tulip":        true,
	"minecraft:pink_tulip":         true,
	"minecraft:oxeye_daisy":        true,
	"minecraft:cornflower":         true,
	"minecraft:lily_of_the_valley": true,
	"minecraft:wither_rose":        true,
	"minecraft:torchflower":        true,
	"minecraft:azalea":             true,
	"minecraft:flowering_azalea":   true,
	"minecraft:oak_sapling":        true,
	"minecraft:spruce_sapling":     true,
	"minecraft:birch_sapling":      true,
	"minecraft:jungle_sapling":     true,
	"minecraft:acacia_sapling":     true,
	"minecraft:dark_oak_sapling":   true,
	"minecraft:cherry_sapling":     true,
	"minecraft:pale_oak_sapling":   true,
	"minecraft:mangrove_propagule": true,
	"minecraft:brown_mushroom":     true,
	"minecraft:red_mushroom":       true,
	"minecraft:crimson_fungus":     true,
	"minecraft:warped_fungus":      true,
	"minecraft:crimson_roots":      true,
	"minecraft:warped_roots":       true,
	"minecraft:nether_sprouts":     true,
	"minecraft:nether_wart":        true,
	"minecraft:tall_grass":         true,
	"minecraft:large_fern":         true,
	"minecraft:sunflower":          true,
	"minecraft:lilac":              true,
	"minecraft:rose_bush":          true,
	"minecraft:peony":              true,
	"minecraft:pitcher_plant":      true,
	"minecraft:lily_pad":           true,
}

// dropUnsupportedAttachedBlocks 在方块被移除后检查六个相邻格：
// 火把、梯子、拉杆/按钮、告示牌、铁轨、压力板等依附方块失去支撑时
// 立即移除并掉落自身（原版 canSurvive/neighborChanged 的常见路径）。
// 作物、花、蘑菇、可可豆、睡莲、脚手架等见 docs/TODO.md 的覆盖说明。
func (s *Server) dropUnsupportedAttachedBlocks(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	var toBreak [][3]int
	for _, off := range [][3]int{{0, 1, 0}, {0, -1, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
		cx, cy, cz := x+off[0], y+off[1], z+off[2]
		state := w.BlockAtNoLoad(cx, cy, cz)
		name := blockNameOfState(state)
		if name == "" {
			continue
		}
		dx, dy, dz, ok := attachedSupportOffset(state, name)
		if !ok || cx+dx != x || cy+dy != y || cz+dz != z {
			continue
		}
		toBreak = append(toBreak, [3]int{cx, cy, cz})
	}
	for _, pos := range toBreak {
		state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
		if state == world.AirBlock {
			continue
		}
		name := blockNameOfState(state)
		// 双格植物：先移除另一半且不掉落，再由当前格统一结算一次掉落。
		if doublePlants[name] || name == "minecraft:pitcher_crop" {
			s.removeDoublePlantPair(w, dim, pos[0], pos[1], pos[2], state)
		}
		next := uint16(world.AirBlock)
		if registry.IsWaterloggedState(state) {
			// 含水方块失去支撑时保留水源（与 removeBlockAndBroadcast 一致）。
			if water, ok := registry.BlockStateIDs["minecraft:water"]; ok {
				next = water
			}
		}
		if !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
			continue
		}
		s.dropBlockItem(dim, state, pos[0], pos[1], pos[2], item.Empty())
		_ = w.RemoveBlockEntity(pos[0], pos[1], pos[2])
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	}
}

// attachedSupportOffset 返回从依附方块指向其支撑方块的偏移。
// 墙式火把/梯子/拉杆/按钮的 facing 指支撑；墙式告示牌的 facing 指背向支撑。
func attachedSupportOffset(state uint16, name string) (int, int, int, bool) {
	if supportedPlants[name] {
		return 0, -1, 0, true
	}
	if isCopperLanternName(name) {
		info, ok := copperLanternStateOf(state)
		if !ok {
			return 0, 0, 0, false
		}
		if info.hanging {
			return 0, 1, 0, true
		}
		return 0, -1, 0, true
	}
	switch name {
	case copperTorchName, "minecraft:torch", "minecraft:soul_torch", "minecraft:redstone_torch",
		"minecraft:rail", "minecraft:powered_rail", "minecraft:detector_rail",
		"minecraft:activator_rail":
		return 0, -1, 0, true
	case copperWallTorchName, "minecraft:wall_torch", "minecraft:soul_wall_torch", "minecraft:redstone_wall_torch",
		"minecraft:ladder":
		facing, ok := facingOfAttachedState(state, name)
		if !ok {
			return 0, 0, 0, false
		}
		return facingOffset(facing, false)
	case "minecraft:lever":
		return faceAttachedSupportOffset(state, name)
	case "minecraft:cocoa":
		// 可可豆状态按 age×facing 排列，facing 指向所依附的原木。
		r, ok := registry.BlockStateRangeOf(state)
		if !ok {
			return 0, 0, 0, false
		}
		facing := [4]string{"north", "south", "west", "east"}[(state-r.Start)%4]
		return facingOffset(facing, false)
	}
	if strings.HasSuffix(name, "_button") {
		return faceAttachedSupportOffset(state, name)
	}
	if strings.HasSuffix(name, "_pressure_plate") {
		return 0, -1, 0, true
	}
	if strings.HasSuffix(name, "_wall_sign") || strings.HasSuffix(name, "_wall_hanging_sign") ||
		strings.HasSuffix(name, "_wall_head") || strings.HasSuffix(name, "_wall_skull") {
		facing, ok := facingOfAttachedState(state, name)
		if !ok {
			return 0, 0, 0, false
		}
		return facingOffset(facing, true)
	}
	if strings.HasSuffix(name, "_sign") && !strings.Contains(name, "hanging") {
		return 0, -1, 0, true
	}
	return 0, 0, 0, false
}

// facingOfAttachedState 优先使用属性表；墙式火把/梯子/墙式告示牌的 facing
// 不在 BlockPropertyStates 中（生成器只收录多属性状态），回退到放置表。
func facingOfAttachedState(state uint16, name string) (string, bool) {
	if _, props, ok := registry.StateProps(state); ok {
		if facing := props["facing"]; facing != "" {
			return facing, true
		}
	}
	if name == copperWallTorchName {
		return copperWallTorchFacingOf(state)
	}
	if table, ok := registry.PlacementWallTorches[name]; ok {
		return facingFromTable(state, table, 0)
	}
	if table, ok := registry.PlacementLadders[name]; ok {
		return facingFromTable(state, table, 0)
	}
	if table, ok := registry.PlacementWallSigns[name]; ok {
		// 墙式告示牌每个 facing 有 waterlogged=false/true 两个状态。
		return facingFromTable(state, table, 1)
	}
	if strings.HasSuffix(name, "_wall_head") || strings.HasSuffix(name, "_wall_skull") {
		return wallHeadFacingOf(state)
	}
	return "", false
}

// facingFromTable 在 [north,south,west,east] 放置表中按状态查找 facing；
// step 用于红石火把等每个 facing 占多个状态的情况。
func facingFromTable(state uint16, table [4]uint16, step int) (string, bool) {
	dirs := [4]string{"north", "south", "west", "east"}
	for i, base := range table {
		if state == base {
			return dirs[i], true
		}
		if step > 0 && state >= base && state <= base+uint16(step) {
			return dirs[i], true
		}
	}
	return "", false
}

// faceAttachedSupportOffset 处理拉杆/按钮的 floor/wall/ceiling 三种附着方式。
func faceAttachedSupportOffset(state uint16, name string) (int, int, int, bool) {
	if _, props, ok := registry.StateProps(state); ok && props["face"] != "" {
		switch props["face"] {
		case "floor":
			return 0, -1, 0, true
		case "ceiling":
			return 0, 1, 0, true
		case "wall":
			return facingOffset(props["facing"], false)
		}
	}
	// 属性表缺失时按放置表（powered=false）回退。
	table, ok := registry.PlacementFaceAttached[name]
	if !ok {
		return 0, 0, 0, false
	}
	for face, states := range table {
		for i, candidate := range states {
			if candidate != state {
				continue
			}
			switch face {
			case 0:
				return 0, -1, 0, true
			case 2:
				return 0, 1, 0, true
			default:
				return facingOffset([4]string{"north", "south", "west", "east"}[i], false)
			}
		}
	}
	return 0, 0, 0, false
}

// dropUnsupportedSugarCane 在方块更新后检查受影响的甘蔗：原版甘蔗要求
// 下方为 #dirt/#sand（或甘蔗），且支撑方块同层的水平四邻至少有一格水
// （含 waterlogged）。更新位置可能正是支撑方块，或其水平邻格水源，
// 对应甘蔗位于更新位置的上一格。
func (s *Server) dropUnsupportedSugarCane(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	candidates := [][3]int{{x, y + 1, z}}
	for _, off := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		candidates = append(candidates, [3]int{x + off[0], y + 1, z + off[1]})
	}
	// 同一位置本身也可能是甘蔗（更新发生在甘蔗格同层邻格）。
	candidates = append(candidates, [3]int{x, y, z})
	seen := make(map[[3]int]bool, len(candidates))
	for _, pos := range candidates {
		cx, cy, cz := pos[0], pos[1], pos[2]
		if seen[pos] {
			continue
		}
		seen[pos] = true
		if blockNameOfState(w.BlockAtNoLoad(cx, cy, cz)) != "minecraft:sugar_cane" {
			continue
		}
		if sugarCaneCanSurvive(w, cx, cy, cz) {
			continue
		}
		state := w.BlockAtNoLoad(cx, cy, cz)
		if w.SetBlockLoaded(cx, cy, cz, world.AirBlock) {
			s.unregisterCrop(dim, cx, cy, cz)
			s.dropBlockItem(dim, state, cx, cy, cz, item.Empty())
			s.broadcastBlockUpdate(dim, cx, cy, cz, int32(world.AirBlock))
		}
	}
}

// sugarCaneHasWater 报告甘蔗支撑方块同层四邻是否有水（源/流动/waterlogged）。
func sugarCaneHasWater(w *world.World, x, y, z int) bool {
	for _, off := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		state := w.BlockAtNoLoad(x+off[0], y-1, z+off[1])
		if registry.IsWaterState(state) || registry.IsWaterloggedState(state) {
			return true
		}
	}
	return false
}

// facingOffset 把 facing 转成偏移；toward=false 表示 facing 指向支撑，
// toward=true 表示 facing 背向支撑（墙式告示牌的约定）。
func facingOffset(facing string, away bool) (int, int, int, bool) {
	var dx, dy, dz int
	switch facing {
	case "north":
		dz = -1
	case "south":
		dz = 1
	case "west":
		dx = -1
	case "east":
		dx = 1
	default:
		return 0, 0, 0, false
	}
	if away {
		dx, dz = -dx, -dz
	}
	return dx, dy, dz, true
}

// updateVinesAround 在方块变化后更新相邻藤蔓的面：失去支撑的面被清除，
// 全部面都失去支撑时藤蔓掉落。原版 VineBlock.getUpdatedState 的近似实现。
// 藤蔓状态共 32 个，ID 顺序为 east/north/south/up/west 全 true 开始，
// 每清除一个面 ID +1（位权 west=1、up=2、south=4、north=8、east=16）。
func (s *Server) updateVinesAround(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	for _, off := range [][3]int{{0, 1, 0}, {0, -1, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
		cx, cy, cz := x+off[0], y+off[1], z+off[2]
		state := w.BlockAtNoLoad(cx, cy, cz)
		if blockNameOfState(state) != "minecraft:vine" {
			continue
		}
		r, ok := registry.BlockStateRangeOf(state)
		if !ok || r.End-r.Start != 31 {
			continue
		}
		oldMask := 31 - int(state-r.Start)
		newMask := 0
		faces := []struct {
			bit int
			dx  int
			dy  int
			dz  int
		}{
			{1, -1, 0, 0}, // west
			{2, 0, 1, 0},  // up
			{4, 0, 0, 1},  // south
			{8, 0, 0, -1}, // north
			{16, 1, 0, 0}, // east
		}
		for _, face := range faces {
			if oldMask&face.bit == 0 {
				continue
			}
			if vineSupport(w.BlockAtNoLoad(cx+face.dx, cy+face.dy, cz+face.dz)) {
				newMask |= face.bit
			}
		}
		if newMask == oldMask {
			continue
		}
		if newMask == 0 {
			if w.SetBlockLoaded(cx, cy, cz, world.AirBlock) {
				s.dropBlockItem(dim, state, cx, cy, cz, item.Empty())
				s.broadcastBlockUpdate(dim, cx, cy, cz, int32(world.AirBlock))
			}
			continue
		}
		next := r.Start + uint16(31-newMask)
		if w.SetBlockLoaded(cx, cy, cz, next) {
			s.broadcastBlockUpdate(dim, cx, cy, cz, int32(next))
		}
	}
}

// vineSupport 近似 VineBlock 的 isAcceptableNeighbour：非空气/流体且有
// 碰撞形状的方块面可以支撑藤蔓。
func vineSupport(state uint16) bool {
	if state == world.AirBlock || registry.IsWaterState(state) || registry.IsLavaState(state) {
		return false
	}
	return len(registry.BlockStateShape(state)) > 0
}

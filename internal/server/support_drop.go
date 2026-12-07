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

// dropUnsupportedAttachedBlocks 在方块被移除后检查六个相邻格：
// 火把、梯子、拉杆/按钮、告示牌、铁轨、压力板等依附方块失去支撑时
// 立即移除并掉落自身（原版 canSurvive/neighborChanged 的常见路径）。
// 作物、花、蘑菇、可可豆、脚手架等仍有专门逻辑或尚未覆盖，见 docs/TODO.md。
func (s *Server) dropUnsupportedAttachedBlocks(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	var toBreak [][3]int
	for _, off := range [][3]int{{0, 1, 0}, {0, -1, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
		cx, cy, cz := x+off[0], y+off[1], z+off[2]
		state := w.BlockAt(cx, cy, cz)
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
		state := w.BlockAt(pos[0], pos[1], pos[2])
		if state == world.AirBlock || !w.SetBlock(pos[0], pos[1], pos[2], world.AirBlock) {
			continue
		}
		s.dropBlockItem(dim, state, pos[0], pos[1], pos[2], item.Empty())
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(world.AirBlock))
	}
}

// attachedSupportOffset 返回从依附方块指向其支撑方块的偏移。
// 墙式火把/梯子/拉杆/按钮的 facing 指支撑；墙式告示牌的 facing 指背向支撑。
func attachedSupportOffset(state uint16, name string) (int, int, int, bool) {
	switch name {
	case "minecraft:torch", "minecraft:soul_torch", "minecraft:redstone_torch",
		"minecraft:rail", "minecraft:powered_rail", "minecraft:detector_rail",
		"minecraft:activator_rail":
		return 0, -1, 0, true
	case "minecraft:wall_torch", "minecraft:soul_wall_torch", "minecraft:redstone_wall_torch",
		"minecraft:ladder":
		facing, ok := facingOfAttachedState(state, name)
		if !ok {
			return 0, 0, 0, false
		}
		return facingOffset(facing, false)
	case "minecraft:lever":
		return faceAttachedSupportOffset(state, name)
	}
	if strings.HasSuffix(name, "_button") {
		return faceAttachedSupportOffset(state, name)
	}
	if strings.HasSuffix(name, "_pressure_plate") {
		return 0, -1, 0, true
	}
	if strings.HasSuffix(name, "_wall_sign") || strings.HasSuffix(name, "_wall_hanging_sign") {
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

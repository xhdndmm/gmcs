//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 珊瑚脱水死亡（原版 CoralBlock / CoralPlantBlock / CoralFanBlock）：
// 活珊瑚六个相邻方向都没有水或 waterlogged 方块时，在约 3–4.95 秒后变成
// 对应 dead_ 珊瑚；有水时保持。gmcs 用红石计划刻队列承载这个延迟。
//
// 已知限制：计划刻不写入区块存档；区块卸载/重启后未到期的珊瑚不会继续死亡。
const (
	coralDeathDelayMin = 60
	coralDeathDelayMax = 99
)

// coralNameOfState 返回活珊瑚方块名；dead_ 或非珊瑚返回 false。
func coralNameOfState(state uint16) (string, bool) {
	name, ok := registry.BlockNameByState(state)
	if !ok || !strings.Contains(name, "coral") || strings.Contains(name, "dead_") {
		return "", false
	}
	rest := strings.TrimPrefix(name, "minecraft:")
	// 只覆盖珊瑚块/珊瑚/扇/墙扇，排除珊瑚块台阶等未来扩展。
	if !(strings.HasSuffix(rest, "_coral") || strings.HasSuffix(rest, "_coral_block") ||
		strings.HasSuffix(rest, "_coral_fan") || strings.HasSuffix(rest, "_coral_wall_fan")) {
		return "", false
	}
	return name, true
}

// deadCoralName 返回对应 dead_ 珊瑚方块名。
func deadCoralName(name string) (string, bool) {
	coral, ok := coralNameOfStateName(name)
	if !ok {
		return "", false
	}
	rest := strings.TrimPrefix(coral, "minecraft:")
	dead := "minecraft:dead_" + rest
	if _, ok := registry.BlockStateIDs[dead]; !ok {
		return "", false
	}
	return dead, true
}

// coralNameOfStateName 只按名称校验活珊瑚。
func coralNameOfStateName(name string) (string, bool) {
	if !strings.HasPrefix(name, "minecraft:") || !strings.Contains(name, "coral") || strings.Contains(name, "dead_") {
		return "", false
	}
	rest := strings.TrimPrefix(name, "minecraft:")
	if !(strings.HasSuffix(rest, "_coral") || strings.HasSuffix(rest, "_coral_block") ||
		strings.HasSuffix(rest, "_coral_fan") || strings.HasSuffix(rest, "_coral_wall_fan")) {
		return "", false
	}
	return name, true
}

// coralHasWater 报告珊瑚六邻接（含自身 waterlogged）是否有水。
func coralHasWater(w *world.World, x, y, z int, state uint16) bool {
	if w == nil {
		return false
	}
	if registry.IsWaterloggedState(state) {
		return true
	}
	for _, d := range neighborOffsets6 {
		neighbor := w.BlockAtNoLoad(x+d[0], y+d[1], z+d[2])
		if isWaterState(neighbor) || registry.IsWaterloggedState(neighbor) {
			return true
		}
	}
	return false
}

// scheduleCoralDeathIfNeeded 检查珊瑚是否需要安排脱水死亡。
func (s *Server) scheduleCoralDeathIfNeeded(dim world.Dimension, w *world.World, x, y, z int, state uint16) {
	if _, ok := coralNameOfState(state); !ok || coralHasWater(w, x, y, z, state) {
		return
	}
	s.scheduleRedstoneTick(dim, [3]int{x, y, z},
		s.nextInt(coralDeathDelayMax-coralDeathDelayMin+1)+coralDeathDelayMin)
}

// tickCoral 处理珊瑚死亡计划刻。
func (s *Server) tickCoral(w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	name, ok := coralNameOfState(state)
	if !ok || coralHasWater(w, x, y, z, state) {
		return
	}
	dead, ok := deadCoralName(name)
	if !ok {
		return
	}
	deadBase, ok := registry.BlockStateIDs[dead]
	if !ok {
		return
	}
	next := deadBase
	// 活珊瑚与对应 dead_ 珊瑚拥有完全一致的属性布局（waterlogged / facing），
	// 按状态区间偏移量映射即可无损保留 waterlogged 与朝向。
	if liveRange, okLive := registry.BlockStateRangeOf(state); okLive {
		if deadRange, okDead := registry.BlockStateRangeOf(deadBase); okDead &&
			liveRange.End-liveRange.Start == deadRange.End-deadRange.Start {
			next = deadRange.Start + (state - liveRange.Start)
		}
	}
	if !ok || !w.SetBlockLoaded(x, y, z, next) {
		return
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(next))
}

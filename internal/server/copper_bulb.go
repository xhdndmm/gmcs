//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func isCopperBulbState(state uint16) bool {
	name, _, ok := registry.StateProps(state)
	if !ok {
		return false
	}
	return name == "minecraft:copper_bulb" || strings.HasSuffix(name, "_copper_bulb")
}

// refreshCopperBulb 实现 CopperBulbBlock 的红石边沿语义：
// powered 跟随邻近信号；下一次 rising edge 翻转 lit。
func (s *Server) refreshCopperBulb(w *world.World, pos [3]int, state uint16) {
	name, props, ok := registry.StateProps(state)
	if !ok || props == nil {
		return
	}
	powered := s.bestNeighborSignal(w, pos) > 0
	wasPowered := props["powered"] == "true"
	next := cloneProps(props)
	next["powered"] = boolString(powered)
	if powered && !wasPowered {
		next["lit"] = boolString(props["lit"] != "true")
	}
	if next["powered"] == props["powered"] && next["lit"] == props["lit"] {
		return
	}
	s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next)
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/registry"
)

// 混凝土粉末遇水凝固（原版 ConcretePowderBlock）：
//   - 方块放到水中时直接变成对应颜色的混凝土；
//   - 下落中的粉末接触水/岩浆时在落点凝固成混凝土方块，而不是掉成物品。
//
// 不处理“水流入粉末所在格”的扩散路径；gmcs 的流体 tick/方块更新尚未完整
// 覆盖该场景（见 docs/TODO 的流体限制）。
func concreteBlockName(powderName string) (string, bool) {
	if !strings.HasSuffix(powderName, "_concrete_powder") {
		return "", false
	}
	name := strings.TrimSuffix(powderName, "_powder")
	if _, ok := registry.BlockStateIDs[name]; !ok {
		return "", false
	}
	return name, true
}

// concreteStateForPowderState 把混凝土粉末方块状态转换成对应混凝土状态。
func concreteStateForPowderState(state uint16) (uint16, bool) {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return 0, false
	}
	concrete, ok := concreteBlockName(name)
	if !ok {
		return 0, false
	}
	next, ok := registry.BlockStateIDs[concrete]
	return next, ok
}

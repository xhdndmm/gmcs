//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 草方块/菌丝体扩散与菌岩退化（随机刻）。
//
// 对照 1.21.11 反编译：
//   - SpreadingSnowyDirtBlock（ehw.b）与 GrassBlock/MyceliumBlock：
//     不能存活时方块自身退化为泥土；能存活且上方光照 >= 9 时做 4 次
//     随机偏移（dx∈[-1,1]、dy∈[-3,1]、dz∈[-1,1]），把泥土转化为
//     草方块/菌丝体，snowy 由目标上方是否为 1 层雪决定；
//   - NyliumBlock（efj.b）：没有向相邻方块扩散的逻辑；随机刻只在上方
//     方块完整遮挡光照时退化为下界岩。
//
// 原版用 LightEngine.getLightBlockInto(...) < 15 判断“上方没有完整遮挡”
// （16 表示完整遮挡）。gmcs 使用官方逐状态导出的 lightBlock 不透明度：
// lightBlock >= 15 视为完整遮挡。随机刻的选择概率复用 farming.go 的
// 3/4096 登记表（与原版每 section 3 个随机位置等价）。

const (
	grassBlockName         = "minecraft:grass_block"
	myceliumBlockName      = "minecraft:mycelium"
	crimsonNyliumBlockName = "minecraft:crimson_nylium"
	warpedNyliumBlockName  = "minecraft:warped_nylium"
	netherrackBlockName    = "minecraft:netherrack"
	dirtBlockName          = "minecraft:dirt"
	// spreadingDirtLight 是原版 randomTick 中
	// level.getMaxLocalRawBrightness(pos.above()) >= 9 的光照门槛。
	spreadingDirtLight = 9
)

const (
	r1807SpreadFlagDirt        uint8 = 1 << iota
	r1807SpreadFlagGrass       uint8 = 1 << iota
	r1807SpreadFlagMycelium    uint8 = 1 << iota
	r1807SpreadFlagSnow1       uint8 = 1 << iota
	r1807SpreadFlagFullFluid   uint8 = 1 << iota
	r1807SpreadFlagWater       uint8 = 1 << iota
	r1807SpreadFlagWaterlogged uint8 = 1 << iota
	r1807SpreadFlagOpaque15    uint8 = 1 << iota
)

type r1807BlockSpreadTableData struct {
	flags           []uint8
	dirtState       uint16
	netherrackState uint16
	grassNoSnow     uint16
	grassSnow       uint16
	myceliumNoSnow  uint16
	myceliumSnow    uint16
	hasDirt         bool
	hasNetherrack   bool
	hasGrassNoSnow  bool
	hasGrassSnow    bool
	hasMycelNoSnow  bool
	hasMycelSnow    bool
}

var r1807BlockSpreadTable = sync.OnceValue(func() *r1807BlockSpreadTableData {
	data := &r1807BlockSpreadTableData{}
	data.dirtState, data.hasDirt = registry.BlockStateIDs[dirtBlockName]
	data.netherrackState, data.hasNetherrack = registry.BlockStateIDs[netherrackBlockName]
	resolveSnowy := func(name string) (noSnow uint16, hasNo bool, snow uint16, hasSnow bool) {
		state, ok := registry.BlockStateIDs[name]
		if !ok {
			return 0, false, 0, false
		}
		noSnow, hasNo = state, true
		if r, ok := registry.BlockStateRangeOf(state); ok && r.Name == name && r.End-r.Start == 1 && state == r.End {
			snow, hasSnow = r.Start, true
		}
		return
	}
	data.grassNoSnow, data.hasGrassNoSnow, data.grassSnow, data.hasGrassSnow = resolveSnowy(grassBlockName)
	data.myceliumNoSnow, data.hasMycelNoSnow, data.myceliumSnow, data.hasMycelSnow = resolveSnowy(myceliumBlockName)

	maxState := uint16(0)
	for _, base := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End > maxState {
			maxState = r.End
		}
	}
	flags := make([]uint8, int(maxState)+1)
	for st := 1; st <= int(maxState); st++ {
		u := uint16(st)
		var f uint8
		if layers, ok := snowLayerCount(u); ok && layers == 1 {
			f |= r1807SpreadFlagSnow1
		}
		if info, ok := fluidInfoOf(u); ok && info.amount == 8 {
			f |= r1807SpreadFlagFullFluid
		}
		if registry.IsWaterState(u) {
			f |= r1807SpreadFlagWater
		}
		if registry.IsWaterloggedState(u) {
			f |= r1807SpreadFlagWaterlogged
		}
		if _, lightBlock := registry.BlockLightAttributes(u); lightBlock >= 15 {
			f |= r1807SpreadFlagOpaque15
		}
		flags[st] = f
	}
	markRange := func(name string, bit uint8) {
		if base, ok := registry.BlockStateIDs[name]; ok {
			if r, ok := registry.BlockStateRangeOf(base); ok {
				for st := int(r.Start); st <= int(r.End) && st < len(flags); st++ {
					flags[st] |= bit
				}
			}
		}
	}
	markRange(dirtBlockName, r1807SpreadFlagDirt)
	markRange(grassBlockName, r1807SpreadFlagGrass)
	markRange(myceliumBlockName, r1807SpreadFlagMycelium)
	data.flags = flags
	return data
})

func r1807SpreadFlagsOf(t *r1807BlockSpreadTableData, state uint16) uint8 {
	if state == world.AirBlock || int(state) >= len(t.flags) {
		return 0
	}
	return t.flags[state]
}

// spreadingDirtName 返回草方块/菌丝体的方块名（其它状态返回 false）。
func spreadingDirtName(state uint16) (string, bool) {
	f := r1807SpreadFlagsOf(r1807BlockSpreadTable(), state)
	if f&r1807SpreadFlagGrass != 0 {
		return grassBlockName, true
	}
	if f&r1807SpreadFlagMycelium != 0 {
		return myceliumBlockName, true
	}
	return "", false
}

// spreadingDirtState 返回 snowy 属性匹配的草方块/菌丝体状态。
// 这两个方块的默认状态是 snowy=false，且范围里只有 snowy=false/true
// 两个状态：官方状态表中 snowy=true 是范围起点，默认状态是范围终点
// （grass_block 8..9、mycelium 8717..8718，默认状态分别为 9、8718）。
func spreadingDirtState(name string, snowy bool) (uint16, bool) {
	t := r1807BlockSpreadTable()
	switch name {
	case grassBlockName:
		if snowy {
			return t.grassSnow, t.hasGrassSnow
		}
		return t.grassNoSnow, t.hasGrassNoSnow
	case myceliumBlockName:
		if snowy {
			return t.myceliumSnow, t.hasMycelSnow
		}
		return t.myceliumNoSnow, t.hasMycelNoSnow
	}
	return 0, false
}

// spreadingSnowyAbove 对应原版 SnowyDirtBlock.isSnowySetting：
// 上方是 1 层雪时，新长出的草方块/菌丝体带 snowy=true。
func spreadingSnowyAbove(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	f := r1807SpreadFlagsOf(r1807BlockSpreadTable(), w.BlockAtNoLoad(x, y, z))
	return f&r1807SpreadFlagSnow1 != 0
}

func r1807CanSurviveAboveFlags(f uint8) bool {
	if f&r1807SpreadFlagSnow1 != 0 {
		return true
	}
	if f&(r1807SpreadFlagFullFluid|r1807SpreadFlagWaterlogged|r1807SpreadFlagOpaque15) != 0 {
		return false
	}
	return true
}

// spreadingDirtCanSurviveAbove 判定已知上方方块状态时草方块/菌丝体能否存活。
func spreadingDirtCanSurviveAbove(above uint16) bool {
	return r1807CanSurviveAboveFlags(r1807SpreadFlagsOf(r1807BlockSpreadTable(), above))
}

// spreadingDirtCanSurvive 对应原版 SpreadingSnowyDirtBlock.canBeGrass：
//   - 上方是 1 层雪 → true；
//   - 上方是满流体（getFluidState().getAmount() == 8，含水源/含水方块）
//     → false；
//   - 否则要求上方方块没有完整遮挡光照（lightBlock < 15）。
func spreadingDirtCanSurvive(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	return spreadingDirtCanSurviveAbove(w.BlockAtNoLoad(x, y+1, z))
}

// spreadingDirtCanPropagate 对应原版 canPropagate：
// 目标是泥土、目标自身能存活，且目标上方没有水。
func spreadingDirtCanPropagate(w *world.World, x, y, z int) bool {
	_, ok := spreadingDirtPropagateAbove(w, x, y, z)
	return ok
}

// spreadingDirtPropagateAbove 在 canPropagate 成立时同时返回上方方块状态，
// 避免调用方为判断 snowy 属性重复读取同一坐标。
func spreadingDirtPropagateAbove(w *world.World, x, y, z int) (uint16, bool) {
	if w == nil {
		return 0, false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return 0, false
	}
	t := r1807BlockSpreadTable()
	if r1807SpreadFlagsOf(t, w.BlockAtNoLoad(x, y, z))&r1807SpreadFlagDirt == 0 {
		return 0, false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return 0, false
	}
	above := w.BlockAtNoLoad(x, y+1, z)
	af := r1807SpreadFlagsOf(t, above)
	if !r1807CanSurviveAboveFlags(af) {
		return 0, false
	}
	if af&(r1807SpreadFlagWater|r1807SpreadFlagWaterlogged) != 0 {
		return 0, false
	}
	return above, true
}

// spreadingDirtTick 执行一次原版 SpreadingSnowyDirtBlock.randomTick。
func (s *Server) spreadingDirtTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	if s == nil || w == nil {
		return
	}
	t := r1807BlockSpreadTable()
	f := r1807SpreadFlagsOf(t, state)
	var name string
	if f&r1807SpreadFlagGrass != 0 {
		name = grassBlockName
	} else if f&r1807SpreadFlagMycelium != 0 {
		name = myceliumBlockName
	} else {
		return
	}
	if _, ok := world.SectionIndex(y + 1); !ok || !r1807CanSurviveAboveFlags(r1807SpreadFlagsOf(t, w.BlockAtNoLoad(x, y+1, z))) {
		if !t.hasDirt || !w.SetBlockLoaded(x, y, z, t.dirtState) {
			return
		}
		s.unregisterCrop(dim, x, y, z)
		s.broadcastBlockUpdate(dim, x, y, z, int32(t.dirtState))
		return
	}
	if localRawBrightness(w, x, y+1, z, 0) < spreadingDirtLight {
		return
	}
	for i := 0; i < 4; i++ {
		tx := x + s.nextInt(3) - 1
		ty := y + s.nextInt(5) - 3
		tz := z + s.nextInt(3) - 1
		s.spreadDirtTargetWithTable(w, dim, t, name, tx, ty, tz)
	}
}

// spreadDirtTarget 尝试把单个泥土方块转化为草方块/菌丝体
// （原版 canPropagate + setBlockAndUpdate）。返回是否发生转化。
func (s *Server) spreadDirtTarget(w *world.World, dim world.Dimension, name string, x, y, z int) bool {
	if s == nil || w == nil {
		return false
	}
	return s.spreadDirtTargetWithTable(w, dim, r1807BlockSpreadTable(), name, x, y, z)
}

func (s *Server) spreadDirtTargetWithTable(w *world.World, dim world.Dimension, t *r1807BlockSpreadTableData, name string, x, y, z int) bool {
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if r1807SpreadFlagsOf(t, w.BlockAtNoLoad(x, y, z))&r1807SpreadFlagDirt == 0 {
		return false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	above := w.BlockAtNoLoad(x, y+1, z)
	af := r1807SpreadFlagsOf(t, above)
	if !r1807CanSurviveAboveFlags(af) || af&(r1807SpreadFlagWater|r1807SpreadFlagWaterlogged) != 0 {
		return false
	}
	snowy := af&r1807SpreadFlagSnow1 != 0
	var next uint16
	var ok bool
	switch name {
	case grassBlockName:
		if snowy {
			next, ok = t.grassSnow, t.hasGrassSnow
		} else {
			next, ok = t.grassNoSnow, t.hasGrassNoSnow
		}
	case myceliumBlockName:
		if snowy {
			next, ok = t.myceliumSnow, t.hasMycelSnow
		} else {
			next, ok = t.myceliumNoSnow, t.hasMycelNoSnow
		}
	}
	if !ok || !w.SetBlockLoaded(x, y, z, next) {
		return false
	}
	// 新长出的草方块/菌丝体继续参与后续随机刻（原版每个方块都独立随机刻；
	// gmcs 通过登记表近似，因此扩散成功后立即登记）。
	s.registerCrop(dim, x, y, z)
	s.broadcastBlockUpdate(dim, x, y, z, int32(next))
	return true
}

// nyliumRandomTick 执行一次原版 NyliumBlock.randomTick：上方方块完整遮挡
// 光照时退化为下界岩。菌岩没有扩散逻辑，因此不修改相邻方块。
func (s *Server) nyliumRandomTick(w *world.World, dim world.Dimension, x, y, z int) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return
	}
	t := r1807BlockSpreadTable()
	if r1807SpreadFlagsOf(t, w.BlockAtNoLoad(x, y+1, z))&r1807SpreadFlagOpaque15 == 0 {
		return
	}
	if !t.hasNetherrack || !w.SetBlockLoaded(x, y, z, t.netherrackState) {
		return
	}
	s.unregisterCrop(dim, x, y, z)
	s.broadcastBlockUpdate(dim, x, y, z, int32(t.netherrackState))
}

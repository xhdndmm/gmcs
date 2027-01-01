//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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

// spreadingDirtName 返回草方块/菌丝体的方块名（其它状态返回 false）。
func spreadingDirtName(state uint16) (string, bool) {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return "", false
	}
	switch name {
	case grassBlockName, myceliumBlockName:
		return name, true
	}
	return "", false
}

// spreadingDirtState 返回 snowy 属性匹配的草方块/菌丝体状态。
// 这两个方块的默认状态是 snowy=false，且范围里只有 snowy=false/true
// 两个状态：官方状态表中 snowy=true 是范围起点，默认状态是范围终点
// （grass_block 8..9、mycelium 8717..8718，默认状态分别为 9、8718）。
func spreadingDirtState(name string, snowy bool) (uint16, bool) {
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		return 0, false
	}
	if !snowy {
		return state, true
	}
	r, ok := registry.BlockStateRangeOf(state)
	if !ok || r.Name != name || r.End-r.Start != 1 || state != r.End {
		return 0, false
	}
	return r.Start, true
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
	layers, ok := snowLayerCount(w.BlockAtNoLoad(x, y, z))
	return ok && layers == 1
}

// spreadingDirtCanSurviveAbove 判定已知上方方块状态时草方块/菌丝体能否存活。
func spreadingDirtCanSurviveAbove(above uint16) bool {
	if layers, ok := snowLayerCount(above); ok && layers == 1 {
		return true
	}
	if info, ok := fluidInfoOf(above); ok && info.amount == 8 {
		return false
	}
	if registry.IsWaterloggedState(above) {
		return false
	}
	_, lightBlock := registry.BlockLightAttributes(above)
	return lightBlock < 15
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
	name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, y, z))
	if !ok || name != dirtBlockName {
		return 0, false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return 0, false
	}
	above := w.BlockAtNoLoad(x, y+1, z)
	if !spreadingDirtCanSurviveAbove(above) {
		return 0, false
	}
	if registry.IsWaterState(above) || registry.IsWaterloggedState(above) {
		return 0, false
	}
	return above, true
}

// spreadingDirtTick 执行一次原版 SpreadingSnowyDirtBlock.randomTick。
func (s *Server) spreadingDirtTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	if s == nil || w == nil {
		return
	}
	name, ok := spreadingDirtName(state)
	if !ok {
		return
	}
	if !spreadingDirtCanSurvive(w, x, y, z) {
		dirt, ok := registry.BlockStateIDs[dirtBlockName]
		if !ok || !w.SetBlockLoaded(x, y, z, dirt) {
			return
		}
		s.unregisterCrop(dim, x, y, z)
		s.broadcastBlockUpdate(dim, x, y, z, int32(dirt))
		return
	}
	if localRawBrightness(w, x, y+1, z, 0) < spreadingDirtLight {
		return
	}
	for i := 0; i < 4; i++ {
		tx := x + s.nextInt(3) - 1
		ty := y + s.nextInt(5) - 3
		tz := z + s.nextInt(3) - 1
		s.spreadDirtTarget(w, dim, name, tx, ty, tz)
	}
}

// spreadDirtTarget 尝试把单个泥土方块转化为草方块/菌丝体
// （原版 canPropagate + setBlockAndUpdate）。返回是否发生转化。
func (s *Server) spreadDirtTarget(w *world.World, dim world.Dimension, name string, x, y, z int) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok || !w.ChunkLoaded(x, z) {
		return false
	}
	above, ok := spreadingDirtPropagateAbove(w, x, y, z)
	if !ok {
		return false
	}
	layers, isSnow := snowLayerCount(above)
	next, ok := spreadingDirtState(name, isSnow && layers == 1)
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
	if _, lightBlock := registry.BlockLightAttributes(w.BlockAtNoLoad(x, y+1, z)); lightBlock < 15 {
		return
	}
	netherrack, ok := registry.BlockStateIDs[netherrackBlockName]
	if !ok || !w.SetBlockLoaded(x, y, z, netherrack) {
		return
	}
	s.unregisterCrop(dim, x, y, z)
	s.broadcastBlockUpdate(dim, x, y, z, int32(netherrack))
}

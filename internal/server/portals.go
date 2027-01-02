//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 传送门系统：下界传送门（黑曜石框 + 打火石点燃）与末地传送门（末地传送门框 +
// 末影之眼激活），以及玩家进入传送门方块时的维度传送。
//
// 近似实现说明（未与原版逐项对比，见 docs/TODO.md）：
//   - 框架检测为有界矩形穷举（内部宽 2–21、高 3–21），不实现原版 PortalShape
//     的搜索顺序细节；
//   - 目标维度没有已存在的传送门时构建 2×3 传送门与黑曜石平台，门轴保持
//     源门朝向（axis=x 宽度沿 X / axis=z 宽度沿 Z）；
//   - 已存在传送门按维度搜索：下界水平 16 格、主世界水平 128 格，整个
//     世界高度，按 3D 距离取最近（与原版 PortalForcer 一致，见
//     findExistingNetherPortal）；只扫描已加载区块；
//   - 玩家进入下界传送门按原版 PortalProcessor 计数：站内 80 tick 后传送
//     （创造模式 0 tick，下一 tick 即传），离开后每 tick 衰减 4；末地传送门
//     与折跃门等待时间 0，下一 tick 立即结算；传送后冷却 300 tick（15 秒）
//     防回环；传送门计时由服务器 tick 推进，站立不动也会传送；
//   - 非玩家实体（生物/掉落物）在传送门方块内停留 entityPortalDelayTicks
//     （近似值，原版各类实体的等待时间未逐项复刻）后传送，传送后同样冷却
//     300 tick；落点从目标门面移出一格，避免立刻再次触发；
//   - 末地出口传送门在主岛中心上方按简化结构生成；末地到达平台固定在 (100, 50, 0)。
//   - 主世界与下界的坐标缩放为 1:8，与原版一致。
const (
	// portalCooldownTicks 是传送后的冷却（近似原版 15 秒）。
	portalCooldownTicks = 300
	// entityPortalDelayTicks 是非玩家实体在传送门方块内的进入延迟
	// （近似值：原版不同实体的传送等待时间未逐项复刻）。
	entityPortalDelayTicks = 20
	// 玩家进入下界传送门的等待时间（原版 players_nether_portal_default_delay
	// 80 tick；创造模式为 creative_delay 0，即下一 tick 立即传送）。
	netherPortalWaitTicks         = 80
	netherPortalCreativeWaitTicks = 0
	// 离开传送门方块后 PortalProcessor 每 tick 衰减 4（原版 PortalProcessor.f）。
	portalTicksDecay  = 4
	portalKindNone    = 0
	portalKindNether  = 1
	portalKindEnd     = 2
	portalKindGateway = 3

	// 查找已有下界传送门的水平半径：下界 16 格、主世界 128 格（原版）；
	// 垂直方向覆盖整个世界高度（原版按 3D 距离选择最近的门）。
	portalSearchRadiusNether    = 16
	portalSearchRadiusOverworld = 128
	// netherScale 是主世界与下界之间的坐标缩放（原版 1:8）。
	netherScale = 8
	// 传送门内部尺寸范围（与原版一致：2–21 宽、3–21 高）。
	portalMinWidth  = 2
	portalMaxWidth  = 21
	portalMinHeight = 3
	portalMaxHeight = 21

	// endPlatformY 是末地到达平台的脚部高度（与原版平台高度一致：y=50）。
	endPlatformY = 50
)

var (
	flintAndSteelName = "minecraft:flint_and_steel"
	enderEyeName      = "minecraft:ender_eye"
)

var (
	portalStatesOnce   sync.Once
	netherPortalStateX uint16
	netherPortalStateZ uint16
	hasNetherPortalX   bool
	hasNetherPortalZ   bool
	endPortalStateID   uint16
	hasEndPortalState  bool
	endGatewayStateID  uint16
	hasEndGatewayState bool
)

func initPortalStates() {
	portalStatesOnce.Do(func() {
		netherPortalStateX, hasNetherPortalX = registry.BlockStateWithProps("minecraft:nether_portal", map[string]string{"axis": "x"})
		netherPortalStateZ, hasNetherPortalZ = registry.BlockStateWithProps("minecraft:nether_portal", map[string]string{"axis": "z"})
		endPortalStateID, hasEndPortalState = registry.BlockStateIDs["minecraft:end_portal"]
		endGatewayStateID, hasEndGatewayState = registry.BlockStateIDs["minecraft:end_gateway"]
	})
}

// isNetherPortalState 报告方块状态是否为下界传送门方块。
func isNetherPortalState(state uint16) bool {
	initPortalStates()
	return (hasNetherPortalX && state == netherPortalStateX) || (hasNetherPortalZ && state == netherPortalStateZ)
}

// isEndPortalState 报告方块状态是否为末地传送门方块（无属性，按状态 ID 比较）。
func isEndPortalState(state uint16) bool {
	initPortalStates()
	return hasEndPortalState && state == endPortalStateID
}

// isEndGatewayState 报告方块状态是否为末地折跃门。
func isEndGatewayState(state uint16) bool {
	initPortalStates()
	return hasEndGatewayState && state == endGatewayStateID
}

// portalBlockState 构造指定朝向的下界传送门方块状态。
// axis "x" 表示门面沿 X 轴展开（宽度沿 X）；"z" 表示沿 Z 轴展开。
func portalBlockState(axis string) (uint16, bool) {
	initPortalStates()
	if axis == "x" {
		return netherPortalStateX, hasNetherPortalX
	}
	if axis == "z" {
		return netherPortalStateZ, hasNetherPortalZ
	}
	return registry.BlockStateWithProps("minecraft:nether_portal", map[string]string{"axis": axis})
}

// portalInterior 是检测到的传送门内部区域。
// alongX 为 true 时 h=h1..h2 表示 x 范围（z=fixed）；否则 h 表示 z 范围（x=fixed）。
type portalInterior struct {
	alongX     bool
	h1, h2     int
	y1, y2     int
	fixedCoord int
}

// findPortalInterior 以点击的黑曜石为出发点，穷举包含它的矩形框架，
// 返回第一个合法的内部区域（内部全为空气或已点亮的传送门方块，边框为黑曜石）。
func findPortalInterior(w *world.World, alongX bool, hClick, yClick, fixed int) (portalInterior, bool) {
	initPortalStates()
	block := func(h, y int) uint16 {
		if alongX {
			return w.BlockAtNoLoad(h, y, fixed)
		}
		return w.BlockAtNoLoad(fixed, y, h)
	}
	isInterior := func(state uint16) bool {
		return state == world.AirBlock ||
			(hasNetherPortalX && state == netherPortalStateX) ||
			(hasNetherPortalZ && state == netherPortalStateZ)
	}
	// Precompute contiguous obsidian spans around the clicked block to prune
	// impossible frame candidates without repeating beam/pillar scans.
	minH := hClick
	for h := hClick - 1; h >= hClick-portalMaxWidth; h-- {
		if block(h, yClick) != world.ObsidianBlock {
			break
		}
		minH = h
	}
	maxH := hClick
	for h := hClick + 1; h <= hClick+portalMaxWidth; h++ {
		if block(h, yClick) != world.ObsidianBlock {
			break
		}
		maxH = h
	}
	// 情况 1：点击在底部横梁（内部从上一格开始）。
	if maxH-minH-1 >= portalMinWidth {
		h1Start := max(hClick-portalMaxWidth+1, minH+1)
		h1End := min(hClick+1, maxH-portalMinWidth)
		for h1 := h1Start; h1 <= h1End; h1++ {
			h2End := min(h1+portalMaxWidth-1, maxH-1)
			y1 := yClick + 1
			if block(h1-1, y1) != world.ObsidianBlock {
				continue
			}
			for h2 := max(hClick, h1+portalMinWidth-1); h2 <= h2End; h2++ {
				if block(h2+1, y1) != world.ObsidianBlock {
					continue
				}
				// 底部横梁 h1-1..h2+1 已由 minH..maxH 保证为黑曜石；
				// 逐行向上校验侧柱与内部，一旦中断即可提前终止更高候选。
				for height := 1; height <= portalMaxHeight; height++ {
					yy := y1 + height - 1
					if height > 1 && (block(h1-1, yy) != world.ObsidianBlock || block(h2+1, yy) != world.ObsidianBlock) {
						break
					}
					rowClear := true
					for h := h1; h <= h2; h++ {
						if !isInterior(block(h, yy)) {
							rowClear = false
							break
						}
					}
					if !rowClear {
						break
					}
					if height < portalMinHeight {
						continue
					}
					topY := yy + 1
					topOK := true
					for h := h1 - 1; h <= h2+1; h++ {
						if block(h, topY) != world.ObsidianBlock {
							topOK = false
							break
						}
					}
					if topOK {
						return portalInterior{alongX: alongX, h1: h1, h2: h2, y1: y1, y2: yy, fixedCoord: fixed}, true
					}
				}
			}
		}
	}
	// 情况 2：点击在顶部横梁（内部到下一格结束）。
	if maxH-minH-1 >= portalMinWidth {
		h1Start := max(hClick-portalMaxWidth+1, minH+1)
		h1End := min(hClick+1, maxH-portalMinWidth)
		for h1 := h1Start; h1 <= h1End; h1++ {
			h2End := min(h1+portalMaxWidth-1, maxH-1)
			y2 := yClick - 1
			if block(h1-1, y2) != world.ObsidianBlock {
				continue
			}
			for h2 := max(hClick, h1+portalMinWidth-1); h2 <= h2End; h2++ {
				if block(h2+1, y2) != world.ObsidianBlock {
					continue
				}
				// 顶部横梁 h1-1..h2+1 已由 minH..maxH 保证为黑曜石；
				// 逐行向下校验侧柱与内部。
				for height := 1; height <= portalMaxHeight; height++ {
					yy := y2 - height + 1
					if height > 1 && (block(h1-1, yy) != world.ObsidianBlock || block(h2+1, yy) != world.ObsidianBlock) {
						break
					}
					rowClear := true
					for h := h1; h <= h2; h++ {
						if !isInterior(block(h, yy)) {
							rowClear = false
							break
						}
					}
					if !rowClear {
						break
					}
					if height < portalMinHeight {
						continue
					}
					botY := yy - 1
					botOK := true
					for h := h1 - 1; h <= h2+1; h++ {
						if block(h, botY) != world.ObsidianBlock {
							botOK = false
							break
						}
					}
					if botOK {
						return portalInterior{alongX: alongX, h1: h1, h2: h2, y1: yy, y2: y2, fixedCoord: fixed}, true
					}
				}
			}
		}
	}
	minY := yClick
	for y := yClick - 1; y >= yClick-portalMaxHeight-1; y-- {
		if block(hClick, y) != world.ObsidianBlock {
			break
		}
		minY = y
	}
	maxY := yClick
	for y := yClick + 1; y <= yClick+portalMaxHeight+1; y++ {
		if block(hClick, y) != world.ObsidianBlock {
			break
		}
		maxY = y
	}
	// 情况 3：点击在低坐标侧柱（内部从坐标 +1 开始）。
	if maxY-minY-1 >= portalMinHeight {
		y1Start := max(yClick-portalMaxHeight, minY+1)
		y1End := min(yClick+1, maxY-portalMinHeight)
		for y1 := y1Start; y1 <= y1End; y1++ {
			y2End := min(y1+portalMaxHeight-1, maxY-1)
			h1 := hClick + 1
			if block(h1, y1-1) != world.ObsidianBlock {
				continue
			}
			for y2 := max(yClick, y1+portalMinHeight-1); y2 <= y2End; y2++ {
				if block(h1, y2+1) != world.ObsidianBlock {
					continue
				}
				// 左侧柱 y1-1..y2+1 已由 minY..maxY 保证为黑曜石；
				// 逐列向右校验上下横梁与内部。
				for width := 1; width <= portalMaxWidth; width++ {
					hh := h1 + width - 1
					if width > 1 && (block(hh, y1-1) != world.ObsidianBlock || block(hh, y2+1) != world.ObsidianBlock) {
						break
					}
					colClear := true
					for y := y1; y <= y2; y++ {
						if !isInterior(block(hh, y)) {
							colClear = false
							break
						}
					}
					if !colClear {
						break
					}
					if width < portalMinWidth {
						continue
					}
					rightH := hh + 1
					rightOK := true
					for y := y1 - 1; y <= y2+1; y++ {
						if block(rightH, y) != world.ObsidianBlock {
							rightOK = false
							break
						}
					}
					if rightOK {
						return portalInterior{alongX: alongX, h1: h1, h2: hh, y1: y1, y2: y2, fixedCoord: fixed}, true
					}
				}
			}
		}
	}
	// 情况 4：点击在高坐标侧柱（内部到坐标 −1 结束）。
	if maxY-minY-1 >= portalMinHeight {
		y1Start := max(yClick-portalMaxHeight, minY+1)
		y1End := min(yClick+1, maxY-portalMinHeight)
		for y1 := y1Start; y1 <= y1End; y1++ {
			y2End := min(y1+portalMaxHeight-1, maxY-1)
			h2 := hClick - 1
			if block(h2, y1-1) != world.ObsidianBlock {
				continue
			}
			for y2 := max(yClick, y1+portalMinHeight-1); y2 <= y2End; y2++ {
				if block(h2, y2+1) != world.ObsidianBlock {
					continue
				}
				// 右侧柱 y1-1..y2+1 已由 minY..maxY 保证为黑曜石；
				// 逐列向左校验上下横梁与内部。
				for width := 1; width <= portalMaxWidth; width++ {
					hh := h2 - width + 1
					if width > 1 && (block(hh, y1-1) != world.ObsidianBlock || block(hh, y2+1) != world.ObsidianBlock) {
						break
					}
					colClear := true
					for y := y1; y <= y2; y++ {
						if !isInterior(block(hh, y)) {
							colClear = false
							break
						}
					}
					if !colClear {
						break
					}
					if width < portalMinWidth {
						continue
					}
					leftH := hh - 1
					leftOK := true
					for y := y1 - 1; y <= y2+1; y++ {
						if block(leftH, y) != world.ObsidianBlock {
							leftOK = false
							break
						}
					}
					if leftOK {
						return portalInterior{alongX: alongX, h1: hh, h2: h2, y1: y1, y2: y2, fixedCoord: fixed}, true
					}
				}
			}
		}
	}
	return portalInterior{}, false
}

// tryUseFlintAndSteel 处理打火石点击黑曜石：点燃下界传送门（仅主世界/下界）。
// 返回 true 表示已处理（调用方跳过常规放置流程）。
func (s *Server) tryUseFlintAndSteel(player *session, w *world.World, x, y, z int, current uint16) bool {
	if w == nil || current != world.ObsidianBlock {
		return false
	}
	dim := w.Dimension()
	if dim == world.DimensionEnd {
		return false
	}
	axis, interior, ok := "", portalInterior{}, false
	for _, alongX := range [2]bool{true, false} {
		if alongX {
			axis = "x"
		} else {
			axis = "z"
		}
		hClick := xOrZ(alongX, x, z)
		fixed := xOrZ(!alongX, x, z)
		if interior, ok = findPortalInterior(w, alongX, hClick, y, fixed); ok {
			break
		}
	}
	if !ok {
		return false
	}
	state, ok := portalBlockState(axis)
	if !ok {
		return false
	}
	changed := 0
	for h := interior.h1; h <= interior.h2; h++ {
		for yy := interior.y1; yy <= interior.y2; yy++ {
			bx, bz := h, interior.fixedCoord
			if !interior.alongX {
				bx, bz = interior.fixedCoord, h
			}
			if w.SetBlock(bx, yy, bz, state) {
				s.broadcastBlockUpdate(dim, bx, yy, bz, int32(state))
				changed++
			}
		}
	}
	if changed == 0 {
		return false
	}
	s.broadcastToNearby(dim,
		protocol.EncodeSoundEffect(s.soundFlintUse, protocol.SoundCategoryBlock, float64(x), float64(y), float64(z), 1, 1, 0),
		float64(x), float64(z), s.playerSnapshot())
	return true
}

// xOrZ 按方向返回水平坐标（alongX 为 true 时取 x，否则取 z）。
func xOrZ(alongX bool, x, z int) int {
	if alongX {
		return x
	}
	return z
}

// endPortalFrameOffsets 是末地传送门框相对中心（框架环半径 2）的 12 个位置
// （不含四角）；内部为 |dx|≤1、|dz|≤1 的 3×3。
var endPortalFrameOffsets = [12][2]int{
	{-2, -1}, {-2, 0}, {-2, 1},
	{2, -1}, {2, 0}, {2, 1},
	{-1, -2}, {0, -2}, {1, -2},
	{-1, 2}, {0, 2}, {1, 2},
}

// tryPlaceEnderEye 处理末影之眼点击末地传送门框：填充眼睛并在 12 个眼睛
// 齐备时激活传送门（中心 3×3 填为末地传送门方块）。
// 返回 true 表示已处理（调用方跳过常规放置流程）。
func (s *Server) tryPlaceEnderEye(player *session, w *world.World, x, y, z int, current uint16) bool {
	if w == nil {
		return false
	}
	name, props, ok := registry.StateProps(current)
	if !ok || name != "minecraft:end_portal_frame" {
		return false
	}
	dim := w.Dimension()
	if props["eye"] != "true" {
		next := map[string]string{"eye": "true", "facing": props["facing"]}
		state, ok := registry.BlockStateWithProps("minecraft:end_portal_frame", next)
		if !ok || !w.SetBlock(x, y, z, state) {
			return true
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(state))
		s.broadcastToNearby(dim,
			protocol.EncodeSoundEffect(s.soundEndPortalFrameFill, protocol.SoundCategoryBlock, float64(x), float64(y), float64(z), 1, 1, 0),
			float64(x), float64(z), s.playerSnapshot())
		if player != nil && player.gameModeID() != uint8(config.GameModeCreative) {
			s.consumeSelectedItem(player, enderEyeName)
		}
	}
	// 眼睛齐备时激活：对每个候选中心校验 12 个框架。
	for _, offset := range endPortalFrameOffsets {
		centerX, centerZ := x-offset[0], z-offset[1]
		if !s.endPortalRingComplete(w, centerX, y, centerZ) {
			continue
		}
		if s.activateEndPortal(w, centerX, y, centerZ) {
			s.broadcastToNearby(dim,
				protocol.EncodeSoundEffect(s.soundEndPortalSpawn, protocol.SoundCategoryBlock,
					float64(centerX)+0.5, float64(y), float64(centerZ)+0.5, 1, 1, 0),
				float64(centerX)+0.5, float64(centerZ)+0.5, s.playerSnapshot())
			break
		}
	}
	return true
}

type r2107EndPortalFrameEyeLUTData struct {
	minID uint16
	maxID uint16
	valid bool
	eye   []bool
}

var r2107EndPortalFrameEyeLUT = sync.OnceValue(func() r2107EndPortalFrameEyeLUTData {
	var data r2107EndPortalFrameEyeLUTData
	id, ok := registry.BlockStateIDs["minecraft:end_portal_frame"]
	if !ok {
		return data
	}
	r, ok := registry.BlockStateRangeOf(id)
	if !ok || r.Name != "minecraft:end_portal_frame" || r.End < r.Start {
		return data
	}
	eye := make([]bool, int(r.End-r.Start)+1)
	for s := r.Start; ; s++ {
		if name, props, ok := registry.StateProps(s); ok && name == "minecraft:end_portal_frame" && props["eye"] == "true" {
			eye[s-r.Start] = true
		}
		if s == r.End {
			break
		}
	}
	data.minID = r.Start
	data.maxID = r.End
	data.eye = eye
	data.valid = true
	return data
})

// endPortalRingComplete 报告以 (centerX, y, centerZ) 为中心的 12 个末地传送门
// 框是否都已填充眼睛。
func (s *Server) endPortalRingComplete(w *world.World, centerX, y, centerZ int) bool {
	lut := r2107EndPortalFrameEyeLUT()
	if !lut.valid {
		return false
	}
	for _, offset := range endPortalFrameOffsets {
		state := w.BlockAtNoLoad(centerX+offset[0], y, centerZ+offset[1])
		if state < lut.minID || state > lut.maxID || !lut.eye[state-lut.minID] {
			return false
		}
	}
	return true
}

// activateEndPortal 把中心 3×3 填为末地传送门方块；已有传送门时返回 false。
func (s *Server) activateEndPortal(w *world.World, centerX, y, centerZ int) bool {
	state, ok := registry.BlockStateIDs["minecraft:end_portal"]
	if !ok {
		return false
	}
	dim := w.Dimension()
	placed := 0
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			bx, bz := centerX+dx, centerZ+dz
			if isEndPortalState(w.BlockAtNoLoad(bx, y, bz)) {
				continue
			}
			if w.SetBlock(bx, y, bz, state) {
				s.broadcastBlockUpdate(dim, bx, y, bz, int32(state))
				placed++
			}
		}
	}
	return placed > 0
}

// consumeSelectedItem 消耗手持物品一个（按物品名匹配；不匹配时不做任何事）。
// 用于末影之眼等按次消耗的物品。
func (s *Server) consumeSelectedItem(player *session, itemName string) {
	slot := player.selectedHotbarSlot()
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		return
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok || name != itemName {
		return
	}
	stack.Count--
	if stack.Count <= 0 {
		stack = item.Empty()
	}
	player.inventory.Set(slot, stack)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
}

// playerPortalKindAt 返回玩家脚部/头部的传送门类型（0 无）。
func playerPortalKindAt(w *world.World, dim world.Dimension, x, y, z float64) int32 {
	if w == nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return portalKindNone
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	feet, head := w.BlockPairNoLoad(bx, by, by+1, bz)
	if feet == world.AirBlock && head == world.AirBlock {
		return portalKindNone
	}
	if (dim == world.DimensionOverworld || dim == world.DimensionNether) &&
		(isNetherPortalState(feet) || isNetherPortalState(head)) {
		return portalKindNether
	}
	if isEndPortalState(feet) || isEndPortalState(head) {
		return portalKindEnd
	}
	if isEndGatewayState(feet) || isEndGatewayState(head) {
		return portalKindGateway
	}
	return portalKindNone
}

// tickPlayerPortal 推进单个玩家的传送门进入计时（原版 Entity.handlePortal/
// PortalProcessor）：下界传送门需持续站内 80 tick（创造模式 0 tick），离开
// 后每 tick 衰减 4；末地传送门与末地折跃门进入计时为 0，下一 tick 传送。
// 由 tickPortals 串行调用，保证站立不动时也会推进。
func (s *Server) tickPlayerPortal(player *session) {
	if !player.isJoined() || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		if player.portalKind.Load() != portalKindNone {
			player.portalKind.Store(portalKindNone)
		}
		if player.portalTicks.Load() != 0 {
			player.portalTicks.Store(0)
		}
		return
	}
	// 传送后冷却期间不累计进入进度；原版冷却只阻止传送判定。
	if player.portalCooldown.Load() > 0 {
		if player.portalKind.Load() != portalKindNone {
			player.portalKind.Store(portalKindNone)
		}
		if player.portalTicks.Load() != 0 {
			player.portalTicks.Store(0)
		}
		return
	}
	pose := player.loadPose()
	x, y, z, yaw, pitch, dim := pose.x, pose.y, pose.z, pose.yaw, pose.pitch, pose.dim
	w := s.worldFor(dim)
	kind := playerPortalKindAt(w, dim, x, y, z)
	if kind == portalKindNone {
		prev := player.portalTicks.Load()
		if prev == 0 {
			if player.portalKind.Load() != portalKindNone {
				player.portalKind.Store(portalKindNone)
			}
			return
		}
		ticks := prev - portalTicksDecay
		if ticks < 0 {
			ticks = 0
		}
		player.portalTicks.Store(ticks)
		if ticks == 0 {
			player.portalKind.Store(portalKindNone)
		}
		return
	}
	if player.portalKind.Load() != kind {
		player.portalKind.Store(kind)
		player.portalTicks.Store(0)
	}
	if kind == portalKindNether {
		if dim == world.DimensionOverworld && !s.rules.allowEnteringNetherPortals() {
			player.portalTicks.Store(0)
			return
		}
		// F45：进入下界传送门时按节拍广播环境音（不改变传送判定）。
		s.playPortalAmbientSoundF45(dim, x, y, z)
		delay := s.rules.playersNetherPortalDefaultDelayValue()
		if player.gameModeID() == uint8(config.GameModeCreative) {
			delay = s.rules.playersNetherPortalCreativeDelayValue()
		}
		ticks := player.portalTicks.Add(1)
		if ticks <= delay {
			return
		}
		player.portalKind.Store(portalKindNone)
		player.portalTicks.Store(0)
		s.travelThroughNetherPortal(player, x, y, z, yaw, pitch)
		return
	}
	// 末地传送门/折跃门原版等待时间为 0：进入后下一 tick 立即结算。
	player.portalKind.Store(portalKindNone)
	player.portalTicks.Store(0)
	switch kind {
	case portalKindEnd:
		s.travelThroughEndPortal(player, x, y, z, yaw, pitch)
	case portalKindGateway:
		s.travelThroughEndGateway(player, x, y, z, yaw, pitch)
	}
}

// travelThroughNetherPortal 执行下界传送门的维度切换（坐标 1:8 缩放，
// 目标维度没有已存在传送门时构建传送门与平台）。
func (s *Server) travelThroughNetherPortal(player *session, x, y, z float64, yaw, pitch float32) {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	from := player.dimensionID()
	sourceAxis := netherPortalAxisAt(s.worldFor(from), x, y, z)
	var to world.Dimension
	if from == world.DimensionNether {
		to = world.DimensionOverworld
	} else {
		to = world.DimensionNether
	}
	w := s.worldFor(to)
	if w == nil {
		return
	}
	// 坐标缩放（下界 ↔ 主世界 1:8）。
	targetX, targetZ := x, z
	if to == world.DimensionNether {
		targetX, targetZ = x/netherScale, z/netherScale
	} else {
		targetX, targetZ = x*netherScale, z*netherScale
	}
	if math.IsNaN(targetX) || math.IsInf(targetX, 0) || math.IsNaN(targetZ) || math.IsInf(targetZ, 0) {
		return
	}
	// 边界裁剪：在 float64 域内先裁剪，避免溢出 int64。
	const maxCoord = 29999984.0
	targetX = math.Max(-maxCoord, math.Min(maxCoord, targetX))
	targetZ = math.Max(-maxCoord, math.Min(maxCoord, targetZ))
	if centerX, centerZ, half := s.worldBorderSnapshot(); half > 0 && !math.IsNaN(centerX) && !math.IsInf(centerX, 0) && !math.IsNaN(centerZ) && !math.IsInf(centerZ, 0) && !math.IsInf(half, 0) {
		limit := half - 8
		if limit < 0 {
			limit = 0
		}
		targetX = math.Max(centerX-limit, math.Min(centerX+limit, targetX))
		targetZ = math.Max(centerZ-limit, math.Min(centerZ+limit, targetZ))
	}
	blockX, blockZ := int(math.Floor(targetX)), int(math.Floor(targetZ))
	blockY := int(math.Floor(y))
	if minY := to.MinY(); blockY < minY {
		blockY = minY
	} else if maxY := minY + to.Height() - 1; blockY > maxY {
		blockY = maxY
	}
	var destX, destY, destZ float64
	if px, py, pz, ok := s.findExistingNetherPortal(w, blockX, blockY, blockZ); ok {
		destX, destY, destZ = px, py, pz
	} else {
		destX, destY, destZ = s.buildNetherPortal(w, to, blockX, blockY, blockZ, sourceAxis)
	}
	// 原版出传送门后朝向由目标门轴决定（而非照搬旧维度视角）：沿门面
	// 宽度方向看出去。保留原版 axis 相同旋转 0、不同旋转 90 的语义。
	if targetAxis := netherPortalAxisAt(w, destX, destY, destZ); targetAxis != "" && targetAxis != sourceAxis {
		yaw += 90
		if yaw > 180 {
			yaw -= 360
		}
	} else if targetAxis != "" {
		// 同一轴时保持北/南或东/西朝向门面法线。
		if targetAxis == "x" {
			yaw = 0
		} else {
			yaw = 90
		}
	}
	s.playPortalSound(player, x, y, z)
	if err := player.teleportTo(to, destX, destY, destZ, yaw, pitch); err != nil {
		slog.Warn("下界传送失败", "name", player.name, "err", err)
		player.tryWrite(protocol.EncodeSystemChat("传送失败。"))
		return
	}
	player.portalCooldown.Store(portalCooldownTicks)
	s.playPortalSound(player, destX, destY, destZ)
}

// pendingEntityPortal 记录一个在传送门方块内达到进入延迟、等待锁外结算的
// 非玩家实体。目标维度解析/建门与旧维度观察者的移除都在 entityMu 之外执行。
type pendingEntityPortal struct {
	id      int32
	item    bool
	from    world.Dimension
	x, y, z float64
}

// entityInNetherPortal 报告实体脚部或头部所在方块是否为下界传送门方块。
// 非玩家实体只在主世界/下界之间传送，末地门不参与。
func (s *Server) entityInNetherPortal(dim world.Dimension, x, y, z float64) bool {
	if dim != world.DimensionOverworld && dim != world.DimensionNether {
		return false
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return false
	}
	w := s.worldFor(dim)
	if w == nil {
		return false
	}
	bx, bz := int(math.Floor(x)), int(math.Floor(z))
	feet, head := w.BlockPairNoLoad(bx, int(math.Floor(y+0.1)), int(math.Floor(y+1)), bz)
	return (feet != world.AirBlock && isNetherPortalState(feet)) ||
		(head != world.AirBlock && isNetherPortalState(head))
}

// netherPortalDestination 计算非玩家实体从 from 维度传送的目标坐标：
// 与玩家相同的 1:8 缩放、世界边界裁剪、已有门搜索与缺门构建。
// 返回目标维度与落点（落点已从门面移出）。
func (s *Server) netherPortalDestination(from world.Dimension, x, y, z float64) (world.Dimension, float64, float64, float64, bool) {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return from, x, y, z, false
	}
	var to world.Dimension
	switch from {
	case world.DimensionOverworld:
		to = world.DimensionNether
	case world.DimensionNether:
		to = world.DimensionOverworld
	default:
		return from, x, y, z, false
	}
	w := s.worldFor(to)
	if w == nil {
		return from, x, y, z, false
	}
	targetX, targetZ := x*netherScale, z*netherScale
	if to == world.DimensionNether {
		targetX, targetZ = x/netherScale, z/netherScale
	}
	if math.IsNaN(targetX) || math.IsInf(targetX, 0) || math.IsNaN(targetZ) || math.IsInf(targetZ, 0) {
		return from, x, y, z, false
	}
	const maxCoord = 29999984.0
	targetX = math.Max(-maxCoord, math.Min(maxCoord, targetX))
	targetZ = math.Max(-maxCoord, math.Min(maxCoord, targetZ))
	if centerX, centerZ, half := s.worldBorderSnapshot(); half > 0 && !math.IsNaN(centerX) && !math.IsInf(centerX, 0) && !math.IsNaN(centerZ) && !math.IsInf(centerZ, 0) && !math.IsInf(half, 0) {
		limit := half - 8
		if limit < 0 {
			limit = 0
		}
		targetX = math.Max(centerX-limit, math.Min(centerX+limit, targetX))
		targetZ = math.Max(centerZ-limit, math.Min(centerZ+limit, targetZ))
	}
	blockX, blockZ := int(math.Floor(targetX)), int(math.Floor(targetZ))
	blockY := int(math.Floor(y))
	if minY := to.MinY(); blockY < minY {
		blockY = minY
	} else if maxY := minY + to.Height() - 1; blockY > maxY {
		blockY = maxY
	}
	sourceAxis := netherPortalAxisAt(s.worldFor(from), x, y, z)
	var destX, destY, destZ float64
	if px, py, pz, ok := s.findExistingNetherPortal(w, blockX, blockY, blockZ); ok {
		destX, destY, destZ = px, py, pz
	} else {
		destX, destY, destZ = s.buildNetherPortal(w, to, blockX, blockY, blockZ, sourceAxis)
	}
	destX, destY, destZ = netherPortalExitPosition(w, destX, destY, destZ)
	return to, destX, destY, destZ, true
}

// netherPortalExitPosition 把落点沿门面法线移出一格：axis=x 的门面沿 X 展开、
// 法线是 Z；axis=z 时法线是 X。两侧都是非空气时退回半格偏移（近似原版从
// 门内走出的落点，避免实体传送后仍站在传送门方块里）。
func netherPortalExitPosition(w *world.World, x, y, z float64) (float64, float64, float64) {
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	state := w.BlockAtNoLoad(bx, by, bz)
	initPortalStates()
	var dx, dz float64
	switch {
	case hasNetherPortalX && state == netherPortalStateX:
		dx, dz = 0.0, 1.0
	case hasNetherPortalZ && state == netherPortalStateZ:
		dx, dz = 1.0, 0.0
	default:
		return x, y, z
	}
	// 优先选择头脚 2 格无碰撞且脚下有安全支撑方块的一侧，避免落地窒息或踏空掉入岩浆/虚空。
	var airFallbackX, airFallbackZ float64
	hasAirFallback := false
	for _, dir := range [2]float64{1, -1} {
		ox, oz := x+dx*dir, z+dz*dir
		obx, oby, obz := int(math.Floor(ox)), int(math.Floor(y)), int(math.Floor(oz))
		feetClear := !registry.BlockStateCollides(w.BlockAtNoLoad(obx, oby, obz))
		headClear := !registry.BlockStateCollides(w.BlockAtNoLoad(obx, oby+1, obz))
		if !feetClear || !headClear {
			continue
		}
		if registry.BlockStateCollides(w.BlockAtNoLoad(obx, oby-1, obz)) {
			return ox, y, oz
		}
		if !hasAirFallback {
			airFallbackX, airFallbackZ, hasAirFallback = ox, oz, true
		}
	}
	if hasAirFallback {
		return airFallbackX, y, airFallbackZ
	}
	return x + dx*0.5, y, z + dz*0.5
}

// applyEntityNetherPortalTravel 在锁外解析目标门（可能构建门并广播方块更新），
// 再在 entityMu 内把实体移动到目标维度。旧维度观察者的跟踪记录被清除并
// 广播移除；新维度观察者由同一帧的 tickEntityTracking 补发。
func (s *Server) applyEntityNetherPortalTravel(travel pendingEntityPortal) {
	to, destX, destY, destZ, ok := s.netherPortalDestination(travel.from, travel.x, travel.y, travel.z)
	if !ok {
		return
	}
	s.entityMu.Lock()
	if travel.item {
		if e, exists := s.items[travel.id]; exists {
			e.Dim = to
			e.X, e.Y, e.Z = destX, destY, destZ
			e.VelX, e.VelY, e.VelZ = 0, 0, 0
			e.PortalCooldown = portalCooldownTicks
			e.PortalTicks = 0
		} else {
			ok = false
		}
	} else if m, exists := s.mobs[travel.id]; exists && !m.Dead {
		m.Dim = to
		m.X, m.Y, m.Z = destX, destY, destZ
		// 方块内移动判定以上一 tick 位置为基准：跨维度后重置，避免把
		// 旧维度的坐标当成“本 tick 移动过”。
		m.PrevX, m.PrevZ = destX, destZ
		m.PortalCooldown = portalCooldownTicks
		m.PortalTicks = 0
	} else {
		ok = false
	}
	s.entityMu.Unlock()
	if !ok {
		return
	}
	s.untrackEntityEverywhere(travel.id)
	s.broadcastToNearby(travel.from, protocol.EncodeRemoveEntities([]int32{travel.id}), travel.x, travel.z, s.playerSnapshot())
}

// travelThroughEndGateway 执行末地折跃门传送。自然折跃门的目标是外岛；
// 这里按折跃门 X 方向偏移 1000 格选择一个确定的外岛落点，并在目标处
// 构建一个小的黑曜石平台。原版折跃门的 ExitPortal NBT 尚未接入，因此
// 目标点不等同于原版逐门保存的联动坐标。
func (s *Server) travelThroughEndGateway(player *session, x, y, z float64, yaw, pitch float32) {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if player.dimensionID() != world.DimensionEnd {
		return
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	targetX := x + 1000
	if targetX > 29000000 {
		targetX = x - 1000
	}
	targetZ := z
	end := s.worldFor(world.DimensionEnd)
	if end == nil {
		return
	}
	// 生成阶段的 end_gateway 方块实体携带 ExitPortal；有目标时优先使用。
	var targetY int
	exact := false
	for _, dy := range [2]float64{0, 1} {
		bx := int(math.Floor(x))
		by := int(math.Floor(y + dy))
		bz := int(math.Floor(z))
		if entity, err := end.BlockEntityAt(bx, by, bz); err == nil && entity.GatewayExit != [3]int{} {
			targetX = float64(entity.GatewayExit[0]) + 0.5
			targetY = entity.GatewayExit[1]
			targetZ = float64(entity.GatewayExit[2]) + 0.5
			exact = entity.GatewayExact
			break
		}
	}
	if math.IsNaN(targetX) || math.IsInf(targetX, 0) || math.IsNaN(targetZ) || math.IsInf(targetZ, 0) {
		return
	}
	targetX, targetZ = s.clampToWorldBorder(targetX, targetZ)
	// 折跃门的目标通常是外岛地面；若目标列是虚空，才构建保底平台。
	// exact=true 时 ExitPortal 已经是精确落点；exact=false / 无 NBT 时
	// 从目标列地形选择一个安全站立高度（虚空则建平台）。
	if targetY == 0 {
		if exact {
			targetY = endPlatformY
		} else if surface := end.SurfaceY(int(math.Floor(targetX)), int(math.Floor(targetZ))); surface > world.WorldMinY+1 {
			targetY = surface + 1
		}
	}
	if targetY <= world.WorldMinY {
		s.ensureEndPlatform(end, int(math.Floor(targetX)), int(math.Floor(targetZ)))
		targetY = endPlatformY
	}
	if maxY := world.DimensionEnd.MinY() + world.DimensionEnd.Height() - 1; targetY > maxY {
		targetY = maxY
	}
	destY := float64(targetY)
	s.playPortalSound(player, x, y, z)
	if err := player.teleportTo(world.DimensionEnd, targetX, destY, targetZ, yaw, pitch); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("传送失败。"))
		return
	}
	player.portalCooldown.Store(portalCooldownTicks)
	s.playPortalSound(player, targetX, destY, targetZ)
}

// travelThroughEndPortal 执行末地传送门传送：进入末地使用 (100, 50, 0) 平台，
// 离开末地回到主世界出生点。
func (s *Server) travelThroughEndPortal(player *session, x, y, z float64, yaw, pitch float32) {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	from := player.dimensionID()
	if from == world.DimensionEnd {
		sx, sy, sz := s.spawnPositionFor(world.DimensionOverworld)
		s.playPortalSound(player, x, y, z)
		if err := player.teleportTo(world.DimensionOverworld, sx, sy, sz, yaw, pitch); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("传送失败。"))
			return
		}
		player.portalCooldown.Store(portalCooldownTicks)
		s.playPortalSound(player, sx, sy, sz)
		return
	}
	// 进入末地：确保到达平台存在（首次传送时构建）。
	end := s.worldFor(world.DimensionEnd)
	if end == nil {
		return
	}
	const platformX, platformZ = 100, 0
	s.ensureEndPlatform(end, platformX, platformZ)
	destX := float64(platformX) + 0.5
	destY := float64(endPlatformY)
	destZ := float64(platformZ) + 0.5
	s.playPortalSound(player, x, y, z)
	if err := player.teleportTo(world.DimensionEnd, destX, destY, destZ, yaw, pitch); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("传送失败。"))
		return
	}
	player.portalCooldown.Store(portalCooldownTicks)
	s.playPortalSound(player, destX, destY, destZ)
}

// ensureEndPlatform 按原版 EndPlatformFeature 逐项恢复末地到达平台：
// 每次进入均补齐 5×5 黑曜石底面（endPlatformY-1）并清空上方 3 格空气（endPlatformY..+2），
// 避免玩家在已有平台被放置方块时窒息或从残缺平台坠入虚空；仅对变化方块广播更新。
func (s *Server) ensureEndPlatform(w *world.World, centerX, centerZ int) {
	dim := world.DimensionEnd
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			x, z := centerX+dx, centerZ+dz
			if w.BlockAtNoLoad(x, endPlatformY-1, z) != world.ObsidianBlock {
				if w.SetBlock(x, endPlatformY-1, z, world.ObsidianBlock) {
					s.broadcastBlockUpdate(dim, x, endPlatformY-1, z, int32(world.ObsidianBlock))
				}
			}
			for dy := 0; dy <= 2; dy++ {
				if w.BlockAtNoLoad(x, endPlatformY+dy, z) != world.AirBlock {
					if w.SetBlock(x, endPlatformY+dy, z, world.AirBlock) {
						s.broadcastBlockUpdate(dim, x, endPlatformY+dy, z, int32(world.AirBlock))
					}
				}
			}
		}
	}
}

// findExistingNetherPortal 在目标坐标附近查找已存在的下界传送门方块，
// 返回其底部中心处的脚部坐标。
func (s *Server) findExistingNetherPortal(w *world.World, x, y, z int) (float64, float64, float64, bool) {
	searchRadius := portalSearchRadiusOverworld
	if w.Dimension() == world.DimensionNether {
		searchRadius = portalSearchRadiusNether
	}
	// 原版 PortalForcer.findClosestPortalPosition：在目标坐标水平半径
	// 128（主世界）/16（下界）格、**整个世界高度**的范围内找最近的可用
	// 传送门方块（按 3D 直线距离）；只有下方不是传送门方块的“底层”门方块
	// 参与距离计算。gmcs 只扫描已加载区块（section 调色板预筛，代价很低）；
	// 目标位置所在区块先加载，避免“刚建好的门还没加载就被判定不存在”而
	// 反复生成新门。
	targetChunkX, targetChunkZ := floorDiv16(x), floorDiv16(z)
	if _, err := w.Chunk(targetChunkX, targetChunkZ); err != nil {
		slog.Warn("加载传送门目标区块失败", "dimension", w.Dimension(), "error", err)
	}
	positions := w.BlockStatePositionsInRadius(x, z, searchRadius, isNetherPortalState)
	if len(positions) == 0 {
		// 原版传送门搜索会读取半径内其它区块；gmcs 只查已加载区块。返回
		// 主世界/下界时，旧门因坐标缩放可能只差 0–4 格而落在相邻且已卸载
		// 的区块里，直接建门会形成相邻双门。这里补加载目标 3×3 区块后重查
		// （不需要加载 128 格半径；缩放后旧门必然在目标附近）。
		for dz := -1; dz <= 1; dz++ {
			for dx := -1; dx <= 1; dx++ {
				if _, err := w.Chunk(targetChunkX+dx, targetChunkZ+dz); err != nil {
					slog.Warn("加载传送门邻近区块失败", "dimension", w.Dimension(), "error", err)
				}
			}
		}
		positions = w.BlockStatePositionsInRadius(x, z, searchRadius, isNetherPortalState)
	}
	bestX, bestY, bestZ := 0, 0, 0
	bestDistSq := int64(math.MaxInt64)
	found := false
	for _, pos := range positions {
		// 只统计“底层”门方块（原版 isActivePortal：下方相同位置的方块
		// 不是同一方块类型时该门方块才是候选）。
		if isNetherPortalState(w.BlockAtNoLoad(pos[0], pos[1]-1, pos[2])) {
			continue
		}
		dx := int64(pos[0] - x)
		dy := int64(pos[1] - y)
		dz := int64(pos[2] - z)
		distSq := dx*dx + dy*dy + dz*dz
		// 原版 PortalForcer.findClosestPortalPosition：距离平方优先，等距时最低 Y 优先。
		better := !found || distSq < bestDistSq ||
			(distSq == bestDistSq && (pos[1] < bestY ||
				(pos[1] == bestY && (pos[0] < bestX || (pos[0] == bestX && pos[2] < bestZ)))))
		if better {
			bestDistSq = distSq
			bestX, bestY, bestZ = pos[0], pos[1], pos[2]
			found = true
		}
	}
	if !found {
		return 0, 0, 0, false
	}
	// 沿该列向下找到传送门底部（玩家站在最底一格的高度）。
	for {
		if _, ok := world.SectionIndex(bestY - 1); !ok {
			break
		}
		if !isNetherPortalState(w.BlockAtNoLoad(bestX, bestY-1, bestZ)) {
			break
		}
		bestY--
	}
	return float64(bestX) + 0.5, float64(bestY), float64(bestZ) + 0.5, true
}

// floorDiv16 返回方块坐标所在区块坐标（向下取整除法）。
func floorDiv16(coord int) int {
	if coord >= 0 {
		return coord / world.SectionSize
	}
	return -((-coord + world.SectionSize - 1) / world.SectionSize)
}

// netherPortalAxisAt 返回 (x,y,z) 脚部/头部下界传送门的轴（"x"/"z"）。
// 默认按 x 处理，用于保持源门朝向。
func netherPortalAxisAt(w *world.World, x, y, z float64) string {
	if w == nil {
		return "x"
	}
	initPortalStates()
	bx, bz := int(math.Floor(x)), int(math.Floor(z))
	for _, dy := range [2]float64{0, 1} {
		state := w.BlockAtNoLoad(bx, int(math.Floor(y+dy)), bz)
		if hasNetherPortalZ && state == netherPortalStateZ {
			return "z"
		}
		if hasNetherPortalX && state == netherPortalStateX {
			return "x"
		}
	}
	return "x"
}

// buildNetherPortal 在目标维度构建一个 2×3 的下界传送门与黑曜石平台，
// 返回玩家落点；axis 保持源门朝向（"x" 宽度沿 X / "z" 宽度沿 Z）。
// 平台位置根据地形选择（下界选实体地面，主世界避开水面）。
func (s *Server) buildNetherPortal(w *world.World, dim world.Dimension, x, y, z int, axis string) (float64, float64, float64) {
	if axis != "z" {
		axis = "x"
	}
	state, ok := portalBlockState(axis)
	if !ok {
		return float64(x) + 0.5, float64(y), float64(z) + 0.5
	}
	feetY := s.portalFeetY(w, dim, x, y, z)
	if centerX, centerZ, half := s.worldBorderSnapshot(); half > 0 && !math.IsNaN(centerX) && !math.IsInf(centerX, 0) && !math.IsNaN(centerZ) && !math.IsInf(centerZ, 0) && !math.IsInf(half, 0) {
		limit := half - 4
		if limit < 0 {
			limit = 0
		}
		x = int(math.Max(centerX-limit, math.Min(centerX+limit, float64(x))))
		z = int(math.Max(centerZ-limit, math.Min(centerZ+limit, float64(z))))
	}
	// 沿门宽/法线的单位向量：axis=x 时宽度沿 X、法线沿 Z；axis=z 反之。
	ux, uz := 1, 0
	if axis == "z" {
		ux, uz = 0, 1
	}
	nx, nz := uz, ux
	// 清理 4×5×5 区域并铺底部黑曜石平台（原版平台布局）。
	for du := -1; du <= 2; du++ {
		for dn := -2; dn <= 2; dn++ {
			bx, bz := x+ux*du+nx*dn, z+uz*du+nz*dn
			setPortalBlock(s, w, dim, bx, feetY-1, bz, world.ObsidianBlock)
			for dy := 0; dy <= 4; dy++ {
				setPortalBlock(s, w, dim, bx, feetY+dy, bz, world.AirBlock)
			}
		}
	}
	// 侧面柱与上下横梁（内部宽 2 高 3）。
	for yy := feetY - 1; yy <= feetY+3; yy++ {
		for _, du := range [2]int{-1, 2} {
			bx, bz := x+ux*du, z+uz*du
			setPortalBlock(s, w, dim, bx, yy, bz, world.ObsidianBlock)
		}
	}
	for du := 0; du <= 1; du++ {
		bx, bz := x+ux*du, z+uz*du
		setPortalBlock(s, w, dim, bx, feetY+3, bz, world.ObsidianBlock)
	}
	// 内部传送门方块。
	for du := 0; du <= 1; du++ {
		bx, bz := x+ux*du, z+uz*du
		for yy := feetY; yy <= feetY+2; yy++ {
			setPortalBlock(s, w, dim, bx, yy, bz, state)
		}
	}
	// 返回两格宽内部中心的脚部位置。
	destX := float64(x) + 0.5 + float64(ux)*0.5
	destZ := float64(z) + 0.5 + float64(uz)*0.5
	return destX, float64(feetY), destZ
}

// netherPortalHasOpenSide 报告 (x, y, z) 的水平四邻中是否至少有一列在
// y..y+2 有可站立空气。用于避免把传送门选在四面封闭的 1×4 空气柱里。
func netherPortalHasOpenSide(w *world.World, x, y, z int) bool {
	for _, dir := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		nx, nz := x+dir[0], z+dir[1]
		open := true
		for dy := 0; dy <= 2; dy++ {
			state := w.BlockAtNoLoad(nx, y+dy, nz)
			if state != world.AirBlock && !isNetherPortalState(state) {
				open = false
				break
			}
		}
		if open {
			return true
		}
	}
	return false
}

// portalFeetY 选择新建传送门的脚部高度：下界从内存高度向下搜索实体地面；
// 主世界取列支撑面（水面以上）。
func (s *Server) portalFeetY(w *world.World, dim world.Dimension, x, y, z int) int {
	if dim == world.DimensionNether {
		start := y
		if start < 32 {
			start = 32
		}
		if start > 110 {
			start = 110
		}
		for scanY := start; scanY >= 8; scanY-- {
			below := w.BlockAtNoLoad(x, scanY-1, z)
			if below == world.AirBlock || below == world.LavaBlock || below == world.BedrockBlock {
				continue
			}
			clear := true
			for dy := 0; dy <= 3; dy++ {
				state := w.BlockAtNoLoad(x, scanY+dy, z)
				if state != world.AirBlock && !isNetherPortalState(state) {
					clear = false
					break
				}
			}
			// 只有竖直空气柱而四面都是实心方块时，清出 4×5×5 区域后会形成
			// 封闭石室（玩家传进去像“门生成在石头里”）。要求至少一侧已有
			// 可通行的空气，优先落在洞穴/开阔空间。
			if clear && !netherPortalHasOpenSide(w, x, scanY, z) {
				clear = false
			}
			if clear {
				return scanY
			}
		}
		return 32
	}
	column, ok := w.ColumnAtLoaded(x, z)
	if !ok || !column.HasSolid {
		fallback := y
		if fallback < world.SeaLevel+2 {
			fallback = world.SeaLevel + 2
		}
		return fallback
	}
	feet := column.SolidY + 1
	if feet <= world.SeaLevel+1 {
		feet = world.SeaLevel + 2
	}
	return feet
}

// setPortalBlock 设置方块并广播变更（传送门构建辅助）。
func setPortalBlock(s *Server, w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	if !w.SetBlock(x, y, z, state) {
		return
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(state))
}

// playPortalSound 向玩家播放传送门音效（传送前/后各一次，与原版观感一致）。
func (s *Server) playPortalSound(player *session, x, y, z float64) {
	if s.soundPortalTravel == 0 {
		return
	}
	player.tryWrite(protocol.EncodeSoundEffect(s.soundPortalTravel,
		protocol.SoundCategoryAmbient, x, y, z, 1, 1, 0))
}

type r2107PortalPoint struct{ x, y, z int }

var r2107PortalVisitedPool = sync.Pool{
	New: func() any {
		return make(map[r2107PortalPoint]struct{}, 32)
	},
}

// clearPortalsNear 在破坏黑曜石后清除与之相连的传送门方块
// （近似原版“框架破坏后传送门熄灭”行为）。
func (s *Server) clearPortalsNear(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	hasAdjacent := false
	for _, offset := range neighborOffsets6 {
		ny := y + offset[1]
		if _, ok := world.SectionIndex(ny); !ok {
			continue
		}
		if isNetherPortalState(w.BlockAtNoLoad(x+offset[0], ny, z+offset[2])) {
			hasAdjacent = true
			break
		}
	}
	if !hasAdjacent {
		return
	}
	var queueBuf [32]r2107PortalPoint
	queue := queueBuf[:0]
	var clearedBuf [32]r2107PortalPoint
	cleared := clearedBuf[:0]
	visited := r2107PortalVisitedPool.Get().(map[r2107PortalPoint]struct{})
	defer func() {
		if len(visited) <= 2048 {
			clear(visited)
			r2107PortalVisitedPool.Put(visited)
		}
	}()
	for _, offset := range neighborOffsets6 {
		queue = append(queue, r2107PortalPoint{x + offset[0], y + offset[1], z + offset[2]})
	}
	for head := 0; head < len(queue) && len(visited) < 1024; head++ {
		pos := queue[head]
		if _, seen := visited[pos]; seen {
			continue
		}
		visited[pos] = struct{}{}
		if _, ok := world.SectionIndex(pos.y); !ok {
			continue
		}
		if !isNetherPortalState(w.BlockAtNoLoad(pos.x, pos.y, pos.z)) {
			continue
		}
		cleared = append(cleared, pos)
		for _, offset := range neighborOffsets6 {
			next := r2107PortalPoint{pos.x + offset[0], pos.y + offset[1], pos.z + offset[2]}
			if _, seen := visited[next]; !seen {
				queue = append(queue, next)
			}
		}
	}
	for _, pos := range cleared {
		if w.SetBlock(pos.x, pos.y, pos.z, world.AirBlock) {
			s.broadcastBlockUpdate(dim, pos.x, pos.y, pos.z, int32(world.AirBlock))
		}
	}
}

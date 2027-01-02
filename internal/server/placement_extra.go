//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"

	"math"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件补充三类方块放置/更新语义：
//
//   - 台阶的邻居形状更新（原版 StairsBlock.getStairsShape）：
//     straight / inner_left / inner_right / outer_left / outer_right；
//   - 床（原版 BedBlock）：占两格，脚格为放置位置、头格在 facing 方向；
//   - 告示牌（原版 StandingSignBlock / WallSignBlock）：立式按玩家朝向取
//     rotation（0–15），贴墙时改为墙式变体并按点击面取 facing。

const (
	// 台阶 shape 索引，与原版 BlockState.Shape 枚举顺序一致。
	stairsStraight   = 0
	stairsInnerLeft  = 1
	stairsInnerRight = 2
	stairsOuterLeft  = 3
	stairsOuterRight = 4

	// 床的 part 索引。
	bedPartFoot = 0
	bedPartHead = 1
)

// stairsFacingOffsets 是水平 facing 索引对应的位移（0=north、1=south、2=west、3=east）。
var stairsFacingOffsets = [4][3]int{{0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

// stairsCounterClockwise 等价 Direction.getCounterClockWise 的水平四向映射：
// north→west、west→south、south→east、east→north。
var stairsCounterClockwise = [4]int{2, 3, 1, 0}

// oppositeFacingIndex 返回水平朝向的反方向（north↔south、west↔east）。
func oppositeFacingIndex(facing int) int {
	return facing ^ 1
}

// facingAxisOf 返回水平朝向所在的轴：0=X（west/east）、1=Z（north/south）。
func facingAxisOf(facing int) int {
	if facing < 2 {
		return 1
	}
	return 0
}

var stairsStateCache = sync.OnceValue(func() *[65536]uint8 {
	cache := new([65536]uint8)
	for name, table := range registry.PlacementStairsShape {
		for h := 0; h < 2; h++ {
			for f := 0; f < 4; f++ {
				for s := 0; s < 5; s++ {
					cache[table[h][f][s]] = 0x80 | uint8(h<<5) | uint8(f<<3) | uint8(s)
				}
			}
		}
		if wetTable, ok := registry.PlacementStairsShapeWaterlogged[name]; ok {
			for h := 0; h < 2; h++ {
				for f := 0; f < 4; f++ {
					for s := 0; s < 5; s++ {
						cache[wetTable[h][f][s]] = 0xC0 | uint8(h<<5) | uint8(f<<3) | uint8(s)
					}
				}
			}
		}
	}
	return cache
})

// stairsStateParts 反查台阶状态对应的 (half, facing, shape, waterlogged)。
func stairsStateParts(name string, state uint16) (half, facing, shape int, wet bool, ok bool) {
	if state == world.AirBlock {
		return 0, 0, 0, false, false
	}
	entry := stairsStateCache()[state]
	if entry == 0 {
		return 0, 0, 0, false, false
	}
	if _, exists := registry.PlacementStairsShape[name]; !exists {
		return 0, 0, 0, false, false
	}
	return int((entry >> 5) & 1), int((entry >> 3) & 3), int(entry & 7), entry&0x40 != 0, true
}

// stairsPartsAt 返回该位置台阶的 (half, facing)，非台阶返回 ok=false。
func (s *Server) stairsPartsAt(w *world.World, x, y, z int) (half, facing int, ok bool) {
	state := w.BlockAtNoLoad(x, y, z)
	if state == world.AirBlock {
		return 0, 0, false
	}
	entry := stairsStateCache()[state]
	if entry == 0 {
		return 0, 0, false
	}
	return int((entry >> 5) & 1), int((entry >> 3) & 3), true
}

// canTakeStairsShape 等价原版 StairsBlock.canTakeShape：
// 目标方向上的方块不是台阶，或台阶的 facing/half 与本方块不同。
func (s *Server) canTakeStairsShape(w *world.World, x, y, z, half, facing, dir int) bool {
	nx := x + stairsFacingOffsets[dir][0]
	nz := z + stairsFacingOffsets[dir][2]
	otherHalf, otherFacing, ok := s.stairsPartsAt(w, nx, y, nz)
	return !ok || otherFacing != facing || otherHalf != half
}

// stairsShapeFor 等价原版 StairsBlock.getStairsShape。
func (s *Server) stairsShapeFor(w *world.World, x, y, z, half, facing int) int {
	// 前方（facing 方向）的台阶决定 outer_left / outer_right。
	ax := x + stairsFacingOffsets[facing][0]
	az := z + stairsFacingOffsets[facing][2]
	if otherHalf, otherFacing, ok := s.stairsPartsAt(w, ax, y, az); ok && otherHalf == half {
		if facingAxisOf(otherFacing) != facingAxisOf(facing) &&
			s.canTakeStairsShape(w, x, y, z, half, facing, oppositeFacingIndex(otherFacing)) {
			if otherFacing == stairsCounterClockwise[facing] {
				return stairsOuterLeft
			}
			return stairsOuterRight
		}
	}
	// 后方（facing 反方向）的台阶决定 inner_left / inner_right。
	back := oppositeFacingIndex(facing)
	bx := x + stairsFacingOffsets[back][0]
	bz := z + stairsFacingOffsets[back][2]
	if otherHalf, otherFacing, ok := s.stairsPartsAt(w, bx, y, bz); ok && otherHalf == half {
		if facingAxisOf(otherFacing) != facingAxisOf(facing) &&
			s.canTakeStairsShape(w, x, y, z, half, facing, otherFacing) {
			if otherFacing == stairsCounterClockwise[facing] {
				return stairsInnerLeft
			}
			return stairsInnerRight
		}
	}
	return stairsStraight
}

// refreshStairsShape 重算某格台阶的 shape 并广播结果（非台阶方块直接返回）。
func (s *Server) refreshStairsShape(dim world.Dimension, w *world.World, x, y, z int) {
	state := w.BlockAtNoLoad(x, y, z)
	if state == world.AirBlock {
		return
	}
	entry := stairsStateCache()[state]
	if entry == 0 {
		return
	}
	half := int((entry >> 5) & 1)
	facing := int((entry >> 3) & 3)
	shape := int(entry & 7)
	wet := entry&0x40 != 0
	next := s.stairsShapeFor(w, x, y, z, half, facing)
	if next == shape {
		return
	}
	name, ok := s.blockNameOf(state)
	if !ok {
		return
	}
	var table [2][4][5]uint16
	if wet {
		table, ok = registry.PlacementStairsShapeWaterlogged[name]
	} else {
		table, ok = registry.PlacementStairsShape[name]
	}
	if !ok {
		return
	}
	newState := table[half][facing][next]
	if w.SetBlock(x, y, z, newState) {
		s.broadcastBlockUpdate(dim, x, y, z, int32(newState))
	}
}

// updateStairsAround 在 (x, y, z) 变化后重算该格与其水平相邻（含对角）的台阶形状。
// 原版由 Block.updateShape 逐邻居触发，这里按同一层 3×3 邻域统一刷新。
func (s *Server) updateStairsAround(dim world.Dimension, w *world.World, x, y, z int) {
	if w == nil {
		return
	}
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			s.refreshStairsShape(dim, w, x+dx, y, z+dz)
		}
	}
}

// placeBed 放置床：脚格放在 (x, y, z)、头格放在 facing 方向（原版
// BedBlock.getStateForPlacement + BedBlock.canSurvive 的两格校验）。
// 返回 true 表示已放置（调用方负责消耗物品）。
func (s *Server) placeBed(player *session, w *world.World, dim world.Dimension, x, y, z int, name string, yaw float32) bool {
	if player == nil || w == nil || !isFiniteFloat32(yaw) || player.isDead() {
		return false
	}
	mode := player.gameModeID()
	if mode == uint8(config.GameModeAdventure) || mode == uint8(config.GameModeSpectator) {
		return false
	}
	table, ok := registry.PlacementBeds[name]
	if !ok {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	facing := horizontalFacingIndex(yawToFacing(yaw))
	offset := stairsFacingOffsets[facing]
	headX, headZ := x+offset[0], z+offset[2]
	footState := table[facing][bedPartFoot]
	headState := table[facing][bedPartHead]
	if !replaceableForPlacement(w.BlockAtNoLoad(x, y, z)) || !replaceableForPlacement(w.BlockAtNoLoad(headX, y, headZ)) {
		return false
	}
	if !supportedBelow(w, x, y, z) || !supportedBelow(w, headX, y, headZ) {
		return false
	}
	if !w.SetBlock(x, y, z, footState) {
		return false
	}
	if !w.SetBlock(headX, y, headZ, headState) {
		w.SetBlock(x, y, z, world.AirBlock)
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(footState))
	s.broadcastBlockUpdate(dim, headX, y, headZ, int32(headState))
	s.updateRedstoneAround(dim, x, y, z)
	s.updateFluidsAround(dim, x, y, z)
	s.consumeHeldItem(player)
	return true
}

// removeBedPair 在破坏床的一格时同步移除另一格（原版 BedBlock.updateShape 的
// 掉落/移除语义；掉落由被破坏格的战利品表结算）。
func (s *Server) removeBedPair(w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	if w == nil {
		return
	}
	name, ok := s.blockNameOf(state)
	if !ok {
		return
	}
	table, ok := registry.PlacementBeds[name]
	if !ok {
		return
	}
	facing, part, ok := bedPartsOf(table, state)
	if !ok {
		return
	}
	offset := stairsFacingOffsets[facing]
	siblingX, siblingZ := x+offset[0], z+offset[2]
	if part == bedPartHead {
		siblingX, siblingZ = x-offset[0], z-offset[2]
	}
	other := w.BlockAtNoLoad(siblingX, y, siblingZ)
	otherName, ok := s.blockNameOf(other)
	if !ok || otherName != name {
		return
	}
	otherFacing, otherPart, ok := bedPartsOf(table, other)
	if !ok || otherPart == part || otherFacing != facing {
		return
	}
	if w.SetBlock(siblingX, y, siblingZ, world.AirBlock) {
		s.broadcastBlockUpdate(dim, siblingX, y, siblingZ, int32(world.AirBlock))
	}
}

// bedPartsOf 反查床状态对应的 (facing, part)。
func bedPartsOf(table [4][2]uint16, state uint16) (facing, part int, ok bool) {
	for f := 0; f < 4; f++ {
		for p := 0; p < 2; p++ {
			falseState := table[f][p]
			if state == falseState || state == falseState-2 {
				return f, p, true
			}
		}
	}
	return 0, 0, false
}

// signPlacement 返回告示牌的放置结果：贴墙时改用墙式变体（facing = 点击面），
// 否则用立式变体（rotation 由玩家 yaw 决定）。
func signPlacement(name string, yaw float32, use protocol.UseItemOn) (uint16, string, bool) {
	if !isFiniteFloat32(yaw) {
		return 0, name, false
	}
	table, ok := registry.PlacementStandingSigns[name]
	if !ok {
		return 0, name, false
	}
	if use.Direction >= 2 {
		if int(use.Direction) >= len(faceNames) {
			return 0, name, false
		}
		wallName, ok := wallSignVariant(name)
		if !ok {
			return 0, name, false
		}
		wallTable, ok := registry.PlacementWallSigns[wallName]
		if !ok {
			return 0, name, false
		}
		return wallTable[horizontalFacingIndex(faceNames[use.Direction])], wallName, true
	}
	// 原版 StandingSignBlock.getStateForPlacement：
	// rotation = floor((180 + yaw) * 16 / 360 + 0.5) & 15。
	rotation := int(math.Floor(float64((180.0+yaw)*16.0/360.0+0.5))) & 15
	return table[rotation], name, true
}

// wallSignVariant 返回立式告示牌对应的墙式变体名。
func wallSignVariant(name string) (string, bool) {
	switch {
	case strings.HasSuffix(name, "_hanging_sign"):
		return strings.TrimSuffix(name, "_hanging_sign") + "_wall_hanging_sign", true
	case strings.HasSuffix(name, "_sign"):
		return strings.TrimSuffix(name, "_sign") + "_wall_sign", true
	}
	return "", false
}

var r2206ReplaceableForPlacementTable = sync.OnceValue(func() []bool {
	var tmp [65536]bool
	maxID := 0
	for st := uint32(0); st < 65536; st++ {
		s := uint16(st)
		if s == world.AirBlock || registry.IsWaterState(s) || registry.IsLavaState(s) {
			tmp[st] = true
			if int(st) > maxID {
				maxID = int(st)
			}
		}
	}
	if maxID == 0 {
		return nil
	}
	out := make([]bool, maxID+1)
	copy(out, tmp[:maxID+1])
	return out
})

var r2206ReplaceableClickedNameTable = sync.OnceValue(func() []string {
	var tmp [65536]string
	maxID := 0
	for st := uint32(1); st < 65536; st++ {
		s := uint16(st)
		if !registry.BlockTagContains("minecraft:replaceable", s) {
			continue
		}
		if name, ok := registry.BlockNameByState(s); ok {
			tmp[st] = name
		} else {
			tmp[st] = "\x00"
		}
		if int(st) > maxID {
			maxID = int(st)
		}
	}
	if maxID == 0 {
		return nil
	}
	out := make([]string, maxID+1)
	copy(out, tmp[:maxID+1])
	return out
})

// replaceableForPlacement 报告该状态是否可被放置覆盖（空气/水/岩浆）。
func replaceableForPlacement(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	tbl := r2206ReplaceableForPlacementTable()
	return int(state) < len(tbl) && tbl[state]
}

// replaceableClickedBlock 报告放置方块时点击的方块能否被直接替换
// （原版 BlockPlaceContext.replaceClicked）。原版条件是
// state.canBeReplaced(context)：方块属于 #minecraft:replaceable（雪层、草、
// 花、火、水、岩浆、藤蔓等）且手持物品不是该方块本身。
//
// 因此“在雪层上放石头”应当替换雪层并在雪的位置放置，而不是把方块放到
// 雪上方一格；手持雪物品点击雪层时按原版 SnowLayerBlock.canBeReplaced /
// getStateForPlacement 增加层数（见 tryStackSnowLayer）。
func replaceableClickedBlock(state uint16, heldName string) bool {
	if state == world.AirBlock {
		return false
	}
	tbl := r2206ReplaceableClickedNameTable()
	if int(state) >= len(tbl) {
		return false
	}
	name := tbl[state]
	if name == "" {
		return false
	}
	return name == "\x00" || name != heldName
}

// snowLayerStackingItem 报告手持物品能否叠高雪层。
//
// 原版依据：SnowLayerBlock.canBeReplaced 在手持雪层物品（minecraft:snow）
// 且 layers < 8 时允许直接替换，getStateForPlacement 返回 layers + 1。
// 任务额外指定雪球与雪块也可叠层（原版这两种物品不能叠雪层），因此这里
// 把三者都接受，属任务约定的放宽行为；非雪物品不受影响。
func snowLayerStackingItem(name string) bool {
	switch name {
	case "minecraft:snow", "minecraft:snowball", "minecraft:snow_block":
		return true
	}
	return false
}

// tryStackSnowLayer 处理“手持雪球/雪块点击雪层叠高一层”：
// 只在点击位置本身是 layers < 8 的雪层、且未潜行时生效；成功时写入
// layers+1、广播方块更新并消耗 1 个手持物品。返回 true 表示已处理。
// 雪层达到 8 层或手持非雪物品时返回 false，交回通用放置流程。
func (s *Server) tryStackSnowLayer(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16, heldName string) bool {
	if player == nil || w == nil || player.sneaking || !snowLayerStackingItem(heldName) {
		return false
	}
	layers, ok := snowLayerCount(current)
	if !ok || layers >= snowMaxLayers {
		return false
	}
	next, ok := snowLayerState(layers + 1)
	if !ok {
		return false
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	s.consumeHeldItem(player)
	return true
}

// supportedBelow 报告 (x, y, z) 下方是否有可支撑的方块（用于床的 canSurvive 近似）。
func supportedBelow(w *world.World, x, y, z int) bool {
	below := w.BlockAtNoLoad(x, y-1, z)
	if replaceableForPlacement(below) {
		return false
	}
	return len(registry.BlockStateShape(below)) > 0
}

type scaffoldingCacheData struct {
	dist    [65536]int8
	wet     [65536]uint8
	byProps [2][8][2]uint16 // [bottom][distance][waterlogged]
	ok      bool
}

var scaffoldingCache = sync.OnceValue(func() *scaffoldingCacheData {
	data := &scaffoldingCacheData{}
	for i := range data.dist {
		data.dist[i] = -1
	}
	states, exists := registry.BlockPropertyStates["minecraft:scaffolding"]
	if !exists {
		return data
	}
	for _, st := range states {
		d, err := strconv.Atoi(st.Props["distance"])
		if err != nil || d < 0 || d > 7 {
			continue
		}
		bottom := 0
		if st.Props["bottom"] == "true" {
			bottom = 1
		}
		wet := 0
		if st.Props["waterlogged"] == "true" {
			wet = 1
		}
		data.dist[st.ID] = int8(d)
		data.wet[st.ID] = uint8(wet)
		data.byProps[bottom][d][wet] = st.ID
	}
	data.ok = true
	return data
})

// scaffoldingDistance 返回脚手架到最近支撑的距离（0..7，7 表示无支撑）。
// 对应 ScaffoldingBlock.getDistance：下方完整方块为 0；下方脚手架沿用其
// distance；水平邻居脚手架取 distance+1 的最小值。
func scaffoldingDistance(w *world.World, x, y, z int) int {
	cache := scaffoldingCache()
	distance := 7
	below := w.BlockAtNoLoad(x, y-1, z)
	if below != world.AirBlock {
		if d := cache.dist[below]; d >= 0 {
			distance = int(d)
		} else if sturdyTopFace(below) {
			return 0
		}
	}
	for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		neighbor := w.BlockAtNoLoad(x+d[0], y, z+d[1])
		if neighbor == world.AirBlock {
			continue
		}
		if nd := cache.dist[neighbor]; nd >= 0 && int(nd)+1 < distance {
			distance = int(nd) + 1
		}
	}
	return distance
}

// scaffoldingCanSurvive 报告脚手架能否在 (x,y,z) 放置。原版
// ScaffoldingBlock.canSurvive 要求 getDistance < 7。
func scaffoldingCanSurvive(w *world.World, x, y, z int) bool {
	return scaffoldingDistance(w, x, y, z) < 7
}

// scaffoldingPlacementState 计算脚手架放置后的 distance/bottom/waterlogged。
// 对应 ScaffoldingBlock.getStateForPlacement：distance 由 getDistance 得到；
// bottom = distance>0 且下方不是脚手架；目标格本身是水源时 waterlogged=true。
func scaffoldingPlacementState(w *world.World, x, y, z int) (uint16, bool) {
	cache := scaffoldingCache()
	if !cache.ok {
		return 0, false
	}
	distance := scaffoldingDistance(w, x, y, z)
	below := w.BlockAtNoLoad(x, y-1, z)
	bottom := 0
	if distance > 0 && (below == world.AirBlock || cache.dist[below] < 0) {
		bottom = 1
	}
	targetState := w.BlockAtNoLoad(x, y, z)
	wet := 0
	if targetState != world.AirBlock {
		if cache.dist[targetState] >= 0 {
			// 传播时目标位置已经是脚手架：保留其 waterlogged。
			wet = int(cache.wet[targetState])
		} else if targetInfo, targetFluid := fluidInfoOf(targetState); targetFluid && targetInfo.name == waterBlockName && targetInfo.source {
			wet = 1
		}
	}
	state := cache.byProps[bottom][distance][wet]
	return state, state != 0
}

type r1408ScaffoldingScratch struct {
	seen    map[[3]int]bool
	queue   [][3]int
	network [][3]int
}

var r1408ScaffoldingScratchPool = sync.Pool{
	New: func() any {
		return &r1408ScaffoldingScratch{
			seen:    make(map[[3]int]bool, 32),
			queue:   make([][3]int, 0, 32),
			network: make([][3]int, 0, 32),
		}
	},
}

func r1408PutScaffoldingScratch(sc *r1408ScaffoldingScratch) {
	if cap(sc.queue) > 1024 || cap(sc.network) > 1024 || len(sc.seen) > 1024 {
		return
	}
	clear(sc.seen)
	sc.queue = sc.queue[:0]
	sc.network = sc.network[:0]
	r1408ScaffoldingScratchPool.Put(sc)
}

type r1408ScaffoldingRemovalScratch struct {
	visited map[[3]int]bool
	queue   [][3]int
}

var r1408ScaffoldingRemovalPool = sync.Pool{
	New: func() any {
		return &r1408ScaffoldingRemovalScratch{
			visited: make(map[[3]int]bool, 16),
			queue:   make([][3]int, 0, 16),
		}
	},
}

func r1408PutScaffoldingRemoval(sc *r1408ScaffoldingRemovalScratch) {
	if cap(sc.queue) > 4096 || len(sc.visited) > 4096 {
		return
	}
	clear(sc.visited)
	sc.queue = sc.queue[:0]
	r1408ScaffoldingRemovalPool.Put(sc)
}

// propagateScaffoldingDistances 在放置脚手架后更新连通网络的 distance。
// 原版通过 neighborChanged/updateShape 逐格传播；这里对最多 512 个连通
// 脚手架做广度收集，再迭代 8 轮（distance 上限 7），只广播真正变化的格。
func (s *Server) propagateScaffoldingDistances(dim world.Dimension, w *world.World, start [3]int) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(start[1]); !ok {
		return
	}
	cache := scaffoldingCache()
	sc := r1408ScaffoldingScratchPool.Get().(*r1408ScaffoldingScratch)
	seen := sc.seen
	clear(seen)
	seen[start] = true
	queue := append(sc.queue[:0], start)
	network := sc.network[:0]
	dirs := [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
	for head := 0; head < len(queue) && len(network) < 512; head++ {
		pos := queue[head]
		network = append(network, pos)
		for _, d := range dirs {
			next := [3]int{pos[0] + d[0], pos[1] + d[1], pos[2] + d[2]}
			if seen[next] {
				continue
			}
			st := w.BlockAtNoLoad(next[0], next[1], next[2])
			if st == world.AirBlock || cache.dist[st] < 0 {
				continue
			}
			seen[next] = true
			queue = append(queue, next)
		}
	}
	for pass := 0; pass < 8; pass++ {
		changed := false
		for _, pos := range network {
			current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
			if current == world.AirBlock || cache.dist[current] < 0 {
				continue
			}
			next, ok := scaffoldingPlacementState(w, pos[0], pos[1], pos[2])
			if !ok || next == current {
				continue
			}
			if !w.SetBlock(pos[0], pos[1], pos[2], next) {
				continue
			}
			s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
			changed = true
		}
		if !changed {
			break
		}
	}
	sc.queue = queue
	sc.network = network
	r1408PutScaffoldingScratch(sc)
}

const maxScaffoldingCascade = 4096

// updateScaffoldingAfterRemoval 在方块被移除后处理六邻域的脚手架：
// 仍可支撑的连通网络重算 distance；失去支撑的脚手架移除并掉落自身，
// 再以有界 BFS 队列检查它支撑的其他脚手架。visited 防止环状网络重复处理。
func (s *Server) updateScaffoldingAfterRemoval(dim world.Dimension, w *world.World, x, y, z int) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	cache := scaffoldingCache()
	sc := r1408ScaffoldingRemovalPool.Get().(*r1408ScaffoldingRemovalScratch)
	visited := sc.visited
	clear(visited)
	queue := append(sc.queue[:0], [3]int{x, y, z})
	dirs := [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
	dropItems := s.rules.doTileDrops.Load()
	processed := 0
	for head := 0; head < len(queue) && processed < maxScaffoldingCascade; head++ {
		pos := queue[head]
		for _, d := range dirs {
			next := [3]int{pos[0] + d[0], pos[1] + d[1], pos[2] + d[2]}
			if visited[next] {
				continue
			}
			state := w.BlockAtNoLoad(next[0], next[1], next[2])
			if state == world.AirBlock || cache.dist[state] < 0 {
				continue
			}
			visited[next] = true
			if scaffoldingDistance(w, next[0], next[1], next[2]) < 7 {
				s.propagateScaffoldingDistances(dim, w, next)
				continue
			}
			if !w.SetBlock(next[0], next[1], next[2], world.AirBlock) {
				continue
			}
			if dropItems {
				s.dropBlockItem(dim, state, next[0], next[1], next[2], item.Empty())
			}
			s.broadcastBlockUpdate(dim, next[0], next[1], next[2], int32(world.AirBlock))
			queue = append(queue, next)
			processed++
			if processed >= maxScaffoldingCascade {
				break
			}
		}
	}
	sc.queue = queue
	sc.visited = visited
	r1408PutScaffoldingRemoval(sc)
}

// blockNameOfState 是 registry.BlockNameByState 的轻量包装，供支撑判断使用。
func blockNameOfState(state uint16) string {
	name, _ := registry.BlockNameByState(state)
	return name
}

// hangingSignPlacement 计算立式悬挂告示牌的 attached 状态。
// 原版 CeilingHangingSignBlock.getStateForPlacement：上方方块不能提供
// 中心向下支撑（或玩家潜行进行二次使用时）attached=true。状态区间按
// attached=true(32 个旋转×waterlogged) 在前、attached=false 在后排列。
func hangingSignPlacement(w *world.World, name string, yaw float32, use protocol.UseItemOn, aboveX, aboveY, aboveZ int, sneaking bool) (uint16, bool) {
	state, placedName, ok := signPlacement(name, yaw, use)
	if !ok || placedName != name {
		return 0, false
	}
	if !sneaking && fullBlockSupportAt(w, aboveX, aboveY, aboveZ) {
		return state, true
	}
	r, ok := registry.BlockStateRangeOf(state)
	if !ok || r.Name != name || r.End-r.Start != 63 || state < r.Start+32 {
		return state, true
	}
	return state - 32, true // attached=true 对应区间前半部分
}

var r2206FullBlockSupportTable = sync.OnceValue(func() []bool {
	var tmp [65536]bool
	maxID := 0
	for st := uint32(1); st < 65536; st++ {
		for _, box := range registry.BlockStateShape(uint16(st)) {
			if box.X1 == 0 && box.Y1 == 0 && box.Z1 == 0 &&
				box.X2 == 16 && box.Y2 == 16 && box.Z2 == 16 {
				tmp[st] = true
				maxID = int(st)
				break
			}
		}
	}
	if maxID == 0 {
		return nil
	}
	out := make([]bool, maxID+1)
	copy(out, tmp[:maxID+1])
	return out
})

// fullBlockSupportAt 报告该位置是否有完整 1×1×1 碰撞面，可提供中心向下支撑。
func fullBlockSupportAt(w *world.World, x, y, z int) bool {
	state := w.BlockAtNoLoad(x, y, z)
	if state == world.AirBlock {
		return false
	}
	tbl := r2206FullBlockSupportTable()
	return int(state) < len(tbl) && tbl[state]
}

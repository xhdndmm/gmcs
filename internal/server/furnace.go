//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 熔炉类容器（熔炉/高炉/烟熏炉）：原料 + 燃料 + 产物三槽窗口与逐 tick 烹饪。
//
// 运行时状态由 Server.furnaceStates 权威持有（无窗口打开时同样推进），
// 方块实体保存槽位与燃烧/烹饪进度（存储格式 v3），重启后恢复。
//
// 行为对齐原版 AbstractFurnaceBlockEntity：
//   - 点燃条件：有匹配配方且产物可叠加、燃料可用；点燃立即消耗 1 个燃料
//     （岩浆桶留下空桶）；
//   - 高炉/烟熏炉燃料燃烧速度是熔炉的 2 倍（燃烧时长减半），烹饪时间
//     由配方给出（熔炉 200 / 高炉与烟熏炉 100 tick）；
//   - 熄火时部分烹饪进度以 2 倍速度回退；
//   - 经验累积在产物中，玩家手动取走产物时结算。

// furnaceState 是一个熔炉方块的运行时状态（含槽位与进度）。
type furnaceState struct {
	mu     sync.Mutex
	dim    world.Dimension
	pos    [3]int
	typeID int32
	kind   registry.CookingKind
	slots  [3]item.Stack // 0 原料、1 燃料、2 产物

	burnRemaining int32
	burnTotal     int32
	cookProgress  int32
	cookTotal     int32
	cookXP        float64

	// lit 是方块 state 的 lit 属性镜像（燃烧时为 true）；litDirty 表示
	// 需要在 Tick 锁外写回方块并广播（原版 AbstractFurnaceBlockEntity.setLit）。
	lit      bool
	litDirty bool

	dirty bool // 有未写回方块实体的变更
}

var cachedFurnaceTypeIDs = sync.OnceValue(func() map[int32]bool {
	ids := make(map[int32]bool, 3)
	for _, name := range []string{"minecraft:furnace", "minecraft:blast_furnace", "minecraft:smoker"} {
		if id, ok := registry.StaticEntryID("minecraft:block_entity_type", name); ok {
			ids[id] = true
		}
	}
	return ids
})

// furnaceTypeIDs 返回熔炉类方块实体类型 ID 集合（扫描注册用）。
func (s *Server) furnaceTypeIDs() map[int32]bool {
	return cachedFurnaceTypeIDs()
}

// registerFurnace 注册（或返回已有的）熔炉运行时状态。
// 方块实体已带内容/进度时载入状态。由会话 goroutine 与 Tick 调用。
func (s *Server) registerFurnace(dim world.Dimension, x, y, z int) *furnaceState {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.furnaceMu.Lock()
	if state, ok := s.furnaces[key]; ok {
		s.furnaceMu.Unlock()
		return state
	}
	s.furnaceMu.Unlock()

	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		return nil
	}
	// 优先按方块名解析类型（空方块实体的 TypeID 零值会与 furnace 的 ID 0 混淆）。
	blockState := w.BlockAtNoLoad(x, y, z)
	blockName, nameOK := s.blockNameOf(blockState)
	var typeID int32
	if nameOK {
		typeID, _ = registry.StaticEntryID("minecraft:block_entity_type", blockName)
	}
	if !s.furnaceKindOf(typeID) {
		// 方块名不可用时退回方块实体类型。
		typeID = entity.TypeID
		if !s.furnaceKindOf(typeID) {
			return nil
		}
	}
	state := &furnaceState{
		dim:           dim,
		pos:           [3]int{x, y, z},
		typeID:        typeID,
		kind:          s.cookKindOf(typeID),
		burnRemaining: max(entity.BurnRemaining, 0),
		burnTotal:     max(entity.BurnTotal, 0),
		cookProgress:  max(entity.CookProgress, 0),
		cookTotal:     max(entity.CookTotal, 0),
		lit:           furnaceLitOf(blockState),
		dirty:         true,
	}
	for i := range state.slots {
		if i < len(entity.Items) {
			state.slots[i] = stackFromContainer(entity.Items[i])
		}
	}

	s.furnaceMu.Lock()
	defer s.furnaceMu.Unlock()
	if existing, ok := s.furnaces[key]; ok {
		return existing
	}
	s.furnaces[key] = state
	return state
}

// furnaceKindOf 报告方块实体类型是否为熔炉类。
func (s *Server) furnaceKindOf(typeID int32) bool {
	_, ok := s.cookKinds[typeID]
	return ok
}

// cookKindOf 返回方块实体类型对应的烹饪类型。
func (s *Server) cookKindOf(typeID int32) registry.CookingKind {
	return s.cookKinds[typeID]
}

// initFurnaceKinds 构建方块实体类型 → 烹饪类型映射。
func (s *Server) initFurnaceKinds() {
	s.cookKinds = make(map[int32]registry.CookingKind, 3)
	add := func(blockEntity, menu string, kind registry.CookingKind) {
		typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", blockEntity)
		if !ok {
			slog.Warn("熔炉方块实体类型缺失", "name", blockEntity)
			return
		}
		s.cookKinds[typeID] = kind
	}
	add("minecraft:furnace", "minecraft:furnace", registry.CookingSmelting)
	add("minecraft:blast_furnace", "minecraft:blast_furnace", registry.CookingBlasting)
	add("minecraft:smoker", "minecraft:smoker", registry.CookingSmoking)
}

var r1409FurnaceStateSlicePool = sync.Pool{
	New: func() any {
		s := make([]*furnaceState, 0, 16)
		return &s
	},
}

// tickFurnaces 每 tick 推进全部已注册熔炉的燃烧与烹饪进度。
// 每 20 tick 重新扫描加载区块，注册未跟踪的熔炉（含从磁盘恢复的）。
func (s *Server) tickFurnaces() {
	s.furnaceScanCounter++
	if s.furnaceScanCounter >= 20 {
		s.furnaceScanCounter = 0
		s.scanFurnaces()
	}
	s.furnaceMu.Lock()
	if len(s.furnaces) == 0 {
		s.furnaceMu.Unlock()
		return
	}
	statesPtr := r1409FurnaceStateSlicePool.Get().(*[]*furnaceState)
	states := (*statesPtr)[:0]
	for _, state := range s.furnaces {
		states = append(states, state)
	}
	s.furnaceMu.Unlock()
	for _, state := range states {
		// 防御：运行时状态若指向已卸载区块（卸载与 tick 并发或容器仍打开
		// 等边界），不得通过写回/方块查询重新加载区块，直接丢弃缓存。
		if gameWorld := s.worldFor(state.dim); gameWorld == nil || !gameWorld.ChunkLoaded(state.pos[0], state.pos[2]) {
			s.dropFurnaceState(state)
			continue
		}
		if s.tickFurnace(state) {
			s.flushFurnace(state)
			// 有玩家查看窗口时同步进度条与槽位。
			key := containerKey{dim: state.dim, x: state.pos[0], y: state.pos[1], z: state.pos[2]}
			s.containerMu.Lock()
			container := s.containers[key]
			s.containerMu.Unlock()
			if container != nil && container.furnace == state {
				s.broadcastFurnaceUpdate(container)
			}
		}
		// 燃烧状态变化时同步方块 lit 属性（锁外写方块，避免与世界锁交叉）。
		s.applyFurnaceLit(state)
		// F45：燃烧中的熔炉类方块按节拍广播环境音。
		s.playFurnaceAmbientSoundF45(state)
	}
	clear(states)
	*statesPtr = states[:0]
	r1409FurnaceStateSlicePool.Put(statesPtr)
}

// dropFurnaceState 从运行时表移除指定熔炉状态（仅当表项仍指向它）。
func (s *Server) dropFurnaceState(state *furnaceState) {
	key := containerKey{dim: state.dim, x: state.pos[0], y: state.pos[1], z: state.pos[2]}
	s.furnaceMu.Lock()
	if s.furnaces[key] == state {
		delete(s.furnaces, key)
	}
	s.furnaceMu.Unlock()
}

// applyFurnaceLit 把熔炉方块的 lit 属性同步到世界并广播。
// 原版 AbstractFurnaceBlockEntity.setLit：方块状态变化时设置 LIT 并广播方块更新。
func (s *Server) applyFurnaceLit(state *furnaceState) {
	state.mu.Lock()
	if !state.litDirty {
		state.mu.Unlock()
		return
	}
	state.litDirty = false
	lit := state.lit
	dim, pos := state.dim, state.pos
	state.mu.Unlock()

	w := s.worldFor(dim)
	if w == nil {
		return
	}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	next, ok := furnaceStateWithLit(current, lit)
	if !ok || next == current {
		return
	}
	if w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	}
}

type r1409FurnaceLitEntry struct {
	lit        bool
	litState   uint16
	unlitState uint16
	valid      bool
}

var r1409FurnaceLitTable = sync.OnceValue(func() []r1409FurnaceLitEntry {
	var tmp [65536]r1409FurnaceLitEntry
	maxID := 0
	for _, blockName := range [3]string{"minecraft:furnace", "minecraft:blast_furnace", "minecraft:smoker"} {
		base, ok := registry.BlockStateIDs[blockName]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(base)
		if !ok || r.End < r.Start {
			continue
		}
		for st := r.Start; ; st++ {
			name, props, ok := registry.StateProps(st)
			if ok && name == blockName {
				lit := props["lit"] == "true"
				nextProps := make(map[string]string, len(props)+1)
				for k, v := range props {
					nextProps[k] = v
				}
				nextProps["lit"] = "true"
				litSt, ok1 := registry.BlockStateWithProps(name, nextProps)
				nextProps["lit"] = "false"
				unlitSt, ok2 := registry.BlockStateWithProps(name, nextProps)
				if ok1 && ok2 {
					tmp[st] = r1409FurnaceLitEntry{
						lit:        lit,
						litState:   litSt,
						unlitState: unlitSt,
						valid:      true,
					}
					if int(st) > maxID {
						maxID = int(st)
					}
				}
			}
			if st == r.End {
				break
			}
		}
	}
	if maxID == 0 {
		return nil
	}
	table := make([]r1409FurnaceLitEntry, maxID+1)
	copy(table, tmp[:maxID+1])
	return table
})

// furnaceLitOf 报告熔炉方块状态是否为 lit=true。
func furnaceLitOf(state uint16) bool {
	if tbl := r1409FurnaceLitTable(); int(state) < len(tbl) {
		if entry := tbl[state]; entry.valid {
			return entry.lit
		}
	}
	name, props, ok := registry.StateProps(state)
	if !ok || !strings.HasPrefix(name, "minecraft:") {
		return false
	}
	return props["lit"] == "true"
}

// furnaceStateWithLit 返回熔炉方块状态把 lit 设为指定值后的状态。
func furnaceStateWithLit(state uint16, lit bool) (uint16, bool) {
	if tbl := r1409FurnaceLitTable(); int(state) < len(tbl) {
		if entry := tbl[state]; entry.valid {
			if lit {
				return entry.litState, true
			}
			return entry.unlitState, true
		}
	}
	name, props, ok := registry.StateProps(state)
	if !ok {
		return 0, false
	}
	switch name {
	case "minecraft:furnace", "minecraft:blast_furnace", "minecraft:smoker":
	default:
		return 0, false
	}
	litStr := "false"
	if lit {
		litStr = "true"
	}
	if props["lit"] == litStr {
		return state, true
	}
	next := make(map[string]string, len(props)+1)
	for key, value := range props {
		next[key] = value
	}
	next["lit"] = litStr
	return registry.BlockStateWithProps(name, next)
}

// scanFurnaces 把已加载区块中的熔炉类方块实体注册到运行时表（全部已加载维度）。
func (s *Server) scanFurnaces() {
	typeIDs := s.furnaceTypeIDs()
	for _, loaded := range s.knownWorlds() {
		for _, pos := range loaded.world.FurnaceBlockPositions(typeIDs) {
			s.registerFurnace(loaded.dim, pos[0], pos[1], pos[2])
		}
	}
}

// tickFurnace 推进单个熔炉一 tick；返回是否有变更需要写回。
func (s *Server) tickFurnace(state *furnaceState) bool {
	state.mu.Lock()
	defer state.mu.Unlock()
	changed := false

	if state.burnRemaining > 0 {
		state.burnRemaining--
		changed = true
	}
	var (
		recipe    registry.CookingRecipe
		ok        bool
		canOutput bool
	)
	if !state.slots[0].IsEmpty() {
		recipe, ok = registry.CookingRecipeFor(state.kind, state.slots[0].ItemID)
		canOutput = ok && recipeOutputFits(state.slots[2], recipe.Result, recipe.ResultCount)
	}

	// 未点燃时尝试点燃（消耗燃料）。
	if state.burnRemaining == 0 && canOutput {
		if ticks := s.furnaceBurnTicks(state, state.slots[1]); ticks > 0 {
			fuel := state.slots[1]
			fuel.Count--
			if fuel.Count <= 0 {
				// 岩浆桶留下空桶；其余燃料直接清空。
				if isLavaBucket(fuel.ItemID) {
					fuel = item.Stack{ItemID: bucketItemID, Count: 1}
				} else {
					fuel = item.Empty()
				}
			}
			state.slots[1] = fuel
			state.burnRemaining = ticks
			state.burnTotal = ticks
			changed = true
		}
	}

	if state.burnRemaining > 0 && canOutput {
		if state.cookTotal != recipe.CookTime {
			state.cookTotal = recipe.CookTime
			changed = true
		}
		state.cookProgress++
		changed = true
		if state.cookProgress >= recipe.CookTime {
			state.cookProgress = 0
			inputID := state.slots[0].ItemID
			state.slots[0].Count--
			if state.slots[0].Count <= 0 {
				state.slots[0] = item.Empty()
			}
			if state.slots[2].IsEmpty() {
				state.slots[2] = item.Stack{ItemID: recipe.Result, Count: recipe.ResultCount}
			} else {
				state.slots[2].Count += recipe.ResultCount
			}
			state.cookXP += recipe.Experience
			// 湿海绵特判（原版 AbstractFurnaceBlockEntity#burn）：烘干后若燃料槽里是
			// 空桶，把它换成水桶（整个燃料槽会被替换为单个水桶，与原版一致）。
			if inputID == wetSpongeItemID && !state.slots[1].IsEmpty() && state.slots[1].ItemID == bucketItemID {
				state.slots[1] = item.Stack{ItemID: bucketWaterItemID, Count: 1}
			}
		}
	} else if state.burnRemaining == 0 && state.cookProgress > 0 {
		// 熄火：部分进度以 2 倍速度回退（原版行为）。
		state.cookProgress -= 2
		if state.cookProgress < 0 {
			state.cookProgress = 0
		}
		changed = true
	}
	// lit 属性跟随燃烧状态（原版 setLit；只在变化时写回方块）。
	if lit := state.burnRemaining > 0; lit != state.lit {
		state.lit = lit
		state.litDirty = true
	}
	return changed
}

// furnaceBurnTicks 返回该燃料在该类熔炉中的燃烧时长（0 = 非燃料）。
// 高炉/烟熏炉燃烧速度是熔炉的 2 倍（时长减半）。
func (s *Server) furnaceBurnTicks(state *furnaceState, fuel item.Stack) int32 {
	ticks := registry.FuelBurnTicks(fuel.ItemID)
	if ticks <= 0 {
		return 0
	}
	if state.kind != registry.CookingSmelting && ticks > 1 {
		ticks /= 2
	}
	return ticks
}

// recipeOutputFits 报告产物槽能否容纳本次产出。
func recipeOutputFits(result item.Stack, itemID, count int32) bool {
	if count <= 0 {
		return false
	}
	if result.IsEmpty() {
		return count <= item.Stack{ItemID: itemID, Count: 1}.MaxStack()
	}
	return result.ItemID == itemID && count <= result.MaxStack()-result.Count
}

// isLavaBucket 报告物品是否为岩浆桶（燃料耗尽留下空桶）。
func isLavaBucket(itemID int32) bool {
	return itemID == bucketLavaItemID
}

// bucketItemID / bucketLavaItemID / bucketWaterItemID / wetSpongeItemID 由
// initFurnaceItems 解析。
var (
	bucketItemID      int32
	bucketLavaItemID  int32
	bucketWaterItemID int32
	wetSpongeItemID   int32
)

// initFurnaceItems 解析燃料与湿海绵特判相关物品 ID（并发安全、只解析一次）。
var furnaceItemsOnce sync.Once

func initFurnaceItems() {
	furnaceItemsOnce.Do(func() {
		bucketItemID, _ = registry.ItemID("minecraft:bucket")
		bucketLavaItemID, _ = registry.ItemID("minecraft:lava_bucket")
		bucketWaterItemID, _ = registry.ItemID("minecraft:water_bucket")
		wetSpongeItemID, _ = registry.ItemID("minecraft:wet_sponge")
	})
}

var r1409SessionSlicePool = sync.Pool{
	New: func() any {
		s := make([]*session, 0, 8)
		return &s
	},
}

// broadcastFurnaceUpdate 把熔炉进度与槽位变化同步给正在查看窗口的玩家
// （Set Container Property 进度条 + Set Container Slot 槽位）。窗口属性只在
// 值变化时下发（见 sendWindowProperties），避免每 tick 重发相同进度。
func (s *Server) broadcastFurnaceUpdate(container *containerState) {
	state := container.furnace
	if state == nil {
		return
	}
	container.mu.Lock()
	if len(container.viewers) == 0 {
		container.mu.Unlock()
		return
	}
	viewersPtr := r1409SessionSlicePool.Get().(*[]*session)
	viewers := (*viewersPtr)[:0]
	for viewer := range container.viewers {
		viewers = append(viewers, viewer)
	}
	container.mu.Unlock()
	state.mu.Lock()
	slots := state.slots
	properties := [4]int16{
		int16(clampI32(state.burnRemaining, 32767)),
		int16(clampI32(state.burnTotal, 32767)),
		int16(clampI32(state.cookProgress, 32767)),
		int16(clampI32(state.cookTotal, 32767)),
	}
	state.mu.Unlock()

	var slotBuf [64]byte
	for _, viewer := range viewers {
		s.sendWindowProperties(container, viewer, properties[:])
		windowID := viewer.windowID
		stateID := viewer.windowState
		for i, stack := range slots {
			viewer.tryWrite(protocol.EncodeSetContainerSlot(windowID, stateID, int16(i), stack.AppendSlot(slotBuf[:0])))
		}
	}
	clear(viewers)
	*viewersPtr = viewers[:0]
	r1409SessionSlicePool.Put(viewersPtr)
}

// furnaceWindowProperties 返回熔炉窗口属性，下标与原版 AbstractFurnaceMenu 的
// DataSlot 一致：0 燃烧剩余、1 燃料总时长、2 烹饪进度、3 烹饪总时长。
func furnaceWindowProperties(state *furnaceState) [4]int16 {
	state.mu.Lock()
	defer state.mu.Unlock()
	return [4]int16{
		int16(clampI32(state.burnRemaining, 32767)),
		int16(clampI32(state.burnTotal, 32767)),
		int16(clampI32(state.cookProgress, 32767)),
		int16(clampI32(state.cookTotal, 32767)),
	}
}

// sendFurnaceProperties 把熔炉窗口属性同步给单个观察者（打开窗口时调用；
// 只下发与已下发值不同的项）。
func (s *Server) sendFurnaceProperties(player *session, container *containerState) {
	if container.furnace == nil {
		return
	}
	properties := furnaceWindowProperties(container.furnace)
	s.sendWindowProperties(container, player, properties[:])
}

// clampI32 把值限制在 [0, max]。
func clampI32(value, max int32) int32 {
	if value < 0 {
		return 0
	}
	if value > max {
		return max
	}
	return value
}

// flushFurnace 把熔炉状态写回方块实体（槽位 + 进度）。
func (s *Server) flushFurnace(state *furnaceState) {
	state.mu.Lock()
	entity := world.BlockEntity{
		TypeID:        state.typeID,
		Items:         make([]world.ContainerItem, 3),
		BurnRemaining: state.burnRemaining,
		BurnTotal:     state.burnTotal,
		CookProgress:  state.cookProgress,
		CookTotal:     state.cookTotal,
	}
	for i, stack := range state.slots {
		entity.Items[i] = containerItemFromStack(stack)
	}
	state.dirty = false
	state.mu.Unlock()

	w := s.worldFor(state.dim)
	if w == nil || !w.ChunkLoaded(state.pos[0], state.pos[2]) {
		return
	}
	if err := w.SetBlockEntity(state.pos[0], state.pos[1], state.pos[2], entity); err != nil {
		slog.Error("写回熔炉状态失败", "x", state.pos[0], "y", state.pos[1], "z", state.pos[2], "error", err)
	}
}

// destroyFurnace 处理熔炉方块被破坏：写回状态后按普通容器掉落内容。
func (s *Server) destroyFurnace(dim world.Dimension, breaker *session, x, y, z int, def *containerDef) {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.furnaceMu.Lock()
	state := s.furnaces[key]
	delete(s.furnaces, key)
	s.furnaceMu.Unlock()
	if state != nil {
		s.flushFurnace(state)
	}
	s.destroyContainer(dim, breaker, x, y, z, def)
}

// awardFurnaceXP 把熔炉累积的经验发放给取走产物的玩家（原版行为）。
func (s *Server) awardFurnaceXP(player *session, state *furnaceState) {
	state.mu.Lock()
	total := state.cookXP
	state.cookXP = 0
	state.mu.Unlock()
	if math.IsNaN(total) || total <= 0 {
		return
	}
	if math.IsInf(total, 1) || total > math.MaxInt32 {
		total = math.MaxInt32
	}
	// 整数部分固定发放，小数部分按概率发放（原版算法）。
	points := int32(math.Floor(total))
	if frac := total - float64(points); frac > 0 && points < math.MaxInt32 && s.nextRandom()%1000 < uint64(frac*1000) {
		points++
	}
	if points > 0 {
		bar, level, exp := player.addExperience(points)
		player.tryWrite(protocol.EncodeSetExperience(bar, level, exp))
	}
}

// 熔炉窗口槽位（与原版 AbstractFurnaceMenu 一致）：0 原料、1 燃料、2 产物。
const (
	furnaceInputSlot  = 0
	furnaceFuelSlot   = 1
	furnaceResultSlot = 2
)

// furnaceSlotBacking 是熔炉窗口的槽位访问层：
// 0 原料、1 燃料、2 产物、3–29 主背包、30–38 快捷栏（共 39 槽）。
type furnaceSlotBacking struct {
	server    *Server
	player    *session
	container *containerState
	state     *furnaceState
}

// furnaceInvSlot 把窗口槽位映射到物品栏槽位。
func furnaceInvSlot(index int) int {
	if index >= 30 {
		return index - 30 // 快捷栏
	}
	return index + 6 // 主背包（9–35）
}

// SlotCount 返回窗口槽位总数（3 + 36）。
func (b furnaceSlotBacking) SlotCount() int { return 3 + 36 }

func (b furnaceSlotBacking) sharedSlotCount() int {
	if b.state == nil {
		return 0
	}
	return len(b.state.slots)
}

func (b furnaceSlotBacking) commitShared(before, working []item.Stack) ([]int, bool) {
	if b.state == nil {
		return nil, true
	}
	if b.container != nil {
		b.container.mu.Lock()
		closed := b.container.closed
		b.container.mu.Unlock()
		if closed {
			return nil, false
		}
	}
	b.state.mu.Lock()
	defer b.state.mu.Unlock()
	for i := 0; i < len(b.state.slots) && i < len(working); i++ {
		if !working[i].Equal(before[i]) && !b.state.slots[i].Equal(before[i]) {
			return nil, false
		}
	}
	changed := false
	for i := 0; i < len(b.state.slots) && i < len(working); i++ {
		if !working[i].Equal(before[i]) {
			b.state.slots[i] = working[i]
			b.state.dirty = true
			changed = true
		}
	}
	if !changed {
		return nil, true
	}
	return r2206FurnaceCommitted, true
}

// r2206FurnaceCommitted is a read-only sentinel returned by
// furnaceSlotBacking.commitShared to signal that at least one slot changed
// without allocating a per-click slice (afterSharedCommit checks len only).
var r2206FurnaceCommitted = []int{0}

func (b furnaceSlotBacking) afterSharedCommit(committed []int, working []item.Stack) {
	if len(committed) > 0 && b.server != nil {
		b.server.flushFurnace(b.state)
	}
}

// Get 返回槽位内容。
func (b furnaceSlotBacking) Get(index int) item.Stack {
	if index < 0 || index >= b.SlotCount() {
		return item.Empty()
	}
	if index < 3 {
		b.state.mu.Lock()
		defer b.state.mu.Unlock()
		return b.state.slots[index]
	}
	return b.player.inventory.Get(furnaceInvSlot(index))
}

func (b furnaceSlotBacking) snapshotInto(dst []item.Stack) {
	b.state.mu.Lock()
	copy(dst, b.state.slots[:])
	b.state.mu.Unlock()
	for i := 3; i < len(dst); i++ {
		dst[i] = b.player.inventory.Get(furnaceInvSlot(i))
	}
}

// Set 设置槽位内容。
func (b furnaceSlotBacking) Set(index int, stack item.Stack) {
	if index < 0 || index >= b.SlotCount() {
		return
	}
	if index < 3 {
		b.state.mu.Lock()
		b.state.slots[index] = stack
		b.state.dirty = true
		b.state.mu.Unlock()
		return
	}
	b.player.inventory.Set(furnaceInvSlot(index), stack)
}

// Supported 报告槽位是否可交互（产物槽只取不放，由专用路径处理）。
func (b furnaceSlotBacking) Supported(index int) bool {
	return index != 2
}

// CanPlace 限制燃料槽可放入的物品（原版 AbstractFurnaceBlockEntity#canPlaceItem）：
// 只接受可作为燃料的物品；空桶例外（用于湿海绵烘干，且槽位里不能已有空桶）。
func (b furnaceSlotBacking) CanPlace(index int, stack item.Stack) bool {
	if index != 1 {
		return true
	}
	if registry.FuelBurnTicks(stack.ItemID) > 0 {
		return true
	}
	if stack.ItemID != bucketItemID {
		return false
	}
	b.state.mu.Lock()
	current := b.state.slots[1]
	b.state.mu.Unlock()
	return current.IsEmpty() || current.ItemID != bucketItemID
}

// furnaceResultClick 处理产物槽点击（只取不放），返回新的光标、是否需要发放经验，
// 以及需要丢弃到世界的物品（由调用方在原子 CAS 提交成功后执行副作用）。
func (s *Server) furnaceResultClick(player *session, b furnaceSlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) (item.Stack, bool, item.Stack) {
	result := working[2]
	if result.IsEmpty() {
		return cursor, false, item.Empty()
	}
	switch click.Mode {
	case protocol.ClickModePickup:
		switch {
		case cursor.IsEmpty():
			working[2] = item.Empty()
			return result, true, item.Empty()
		case cursor.SameKind(result) && int64(cursor.Count)+int64(result.Count) <= int64(cursor.MaxStack()):
			working[2] = item.Empty()
			cursor.Count += result.Count
			return cursor, true, item.Empty()
		}
	case protocol.ClickModeQuickMove:
		// 原版：结果槽 → moveItemStackTo(3, 39, true)——反向填充（先快捷栏末尾）；
		// 背包放不下时保持结果不动。
		if fitsInArea(working, 3, 39, result) {
			quickMoveArea(b, working, result, 3, 39, true)
			working[2] = item.Empty()
			return cursor, true, item.Empty()
		}
	case protocol.ClickModeThrow:
		working[2] = item.Empty()
		return cursor, true, result
	}
	return cursor, false, item.Empty()
}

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

// 营火（minecraft:campfire）与灵魂营火（minecraft:soul_campfire）基础烹饪。
//
// 两者在原版共用 CampfireBlockEntity 与方块实体类型 minecraft:campfire，
// 只有方块属性与火焰表现不同：这里对两种方块走同一套烹饪/熄灭/掉落逻辑。
//
// 行为对齐原版 CampfireBlockEntity / CampfireBlock 中被本次功能覆盖的部分：
//   - 4 个食物槽，右键手持可烤食物放入 1 个（原版 CampfireBlock.useItemOn →
//     placeFood）；槽位满时原版返回成功但不消耗物品，这里同样不消耗；
//   - 方块 lit=true 时每个非空槽位各自按配方烹饪时间推进（原版 cookTick），
//     营火配方（*_from_campfire_cooking）的 cookingtime 均为 600 tick；烤熟后
//     槽位清空、产物以掉落物弹到方块上方（原版 Containers.dropItemStack）；
//   - 槽位与每槽烹饪进度随区块方块实体存档（原版 CookingTimes /
//     CookingTotalTimes），区块重载后继续烹饪；
//   - 方块被破坏时弹出全部内容（原版 CampfireBlock.onRemove → dropAllItems）。
//
// 与原版/本次功能规格的已知差异（均在同处标注）：
//   - 空手右键取出食物是本功能规格的扩展，原版无法从营火取回食物；
//   - 用水桶/铲子熄灭营火时内容物立即掉落（功能规格要求），原版熄灭只暂停
//     并回退烹饪进度，内容物在方块被破坏时才掉落；因此不实现原版熄火时的
//     “进度每 tick 回退 2”逻辑（熄灭后槽位已空）；
//   - 熄灭用水桶会留下空桶（近似原版），用铲子熄灭的原版行为未经核对；
//   - 站到营火上受到火焰伤害按原版 CampfireBlock.entityInside 实现：
//     campfire 1 点、soul_campfire 2 点，两者使用同一伤害类型
//     minecraft:campfire；伤害频率由 0.5 秒受击无敌帧限制；
//   - 音效/粒子已由 F45 接入：两种营火共用 block.campfire.crackle，
//     粒子按 campfire_cosy_smoke / campfire_signal_smoke / soul_fire_flame
//     区分；周期性广播仍是近似，未逐 tick 对拍客户端表现；
//   - 用打火石重新点燃熄灭的营火已实现（原版 FlintAndSteelItem 的
//     CampfireBlock.canLight 分支）；点燃已点燃的营火仍走常规火焰放置逻辑；
//   - 未发送 Block Entity Data 包：客户端不会显示营火上的食物（本次功能
//     不验证客户端表现）。

const (
	// campfireBlockName 是营火方块名（方块实体类型同名）。灵魂营火与营火
	// 共用该方块实体类型，见 campfireBlockEntityTypeID。
	campfireBlockName = "minecraft:campfire"
	// soulCampfireBlockName 是灵魂营火方块名。
	soulCampfireBlockName = "minecraft:soul_campfire"
	// campfireStatesPerBlock 是每营火方块的状态总数（facing 4 × lit 2 ×
	// signal_fire 2 × waterlogged 2）。
	campfireStatesPerBlock = 32
	// campfireFacingStates 是营火每个朝向的状态数；campfireLitStates 是其中
	// lit=true 的状态数。见 campfireStateRange 的排列说明。
	campfireFacingStates = 8
	campfireLitStates    = 4
	// campfireFoodSlots 是营火的食物槽数量（原版 CampfireBlockEntity 的 4 槽）。
	campfireFoodSlots = 4
	// campfireFallbackCookTicks 是营火配方的烹饪时间（tick）：原版
	// data/minecraft/recipe 下全部 *_from_campfire_cooking 配方均为 600 tick
	// （见 registry.CookingRecipes）。仅在配方数据缺失时兜底。
	campfireFallbackCookTicks = 600
	// campfireScanInterval 是扫描已加载区块补充注册营火的间隔（tick）。
	campfireScanInterval = 20
	// campfireStandingDamage / soulCampfireStandingDamage 是实体站在点燃的
	// 普通/灵魂营火上每次结算的伤害（原版 CampfireBlock.entityInside）。
	campfireStandingDamage     = 1
	soulCampfireStandingDamage = 2
)

// campfireState 是一个营火的运行时状态：4 个食物槽与各自的烹饪进度。
// 槽位与进度写回区块方块实体，运行时状态只是它的缓存。
type campfireState struct {
	mu       sync.Mutex
	dim      world.Dimension
	pos      [3]int
	typeID   int32
	slots    [campfireFoodSlots]item.Stack
	progress [campfireFoodSlots]int32
	total    [campfireFoodSlots]int32
	// lit 是方块 state 的 lit 属性镜像：未点燃时不推进烹饪。
	lit bool
}

// campfireBlockEntityTypeID 返回营火方块实体类型 ID（注册表缺失时为 0）。
// 原版营火与灵魂营火注册为同一个方块实体类型 minecraft:campfire，因此两种
// 方块（含已加载区块中的方块实体扫描）共用该 ID。
var campfireBlockEntityTypeID = sync.OnceValue(func() int32 {
	id, ok := registry.StaticEntryID("minecraft:block_entity_type", campfireBlockName)
	if !ok {
		return 0
	}
	return id
})

type r1705CampfireTableData struct {
	campfireStart      uint16
	campfireEnd        uint16
	campfireOK         bool
	soulCampfireStart  uint16
	soulCampfireEnd    uint16
	soulCampfireOK     bool
	lavaCauldronStart  uint16
	lavaCauldronEnd    uint16
	lavaCauldronOK     bool
	waterCauldronStart uint16
	waterCauldronEnd   uint16
	waterCauldronOK    bool
	potionItemID       int32
	splashPotionItemID int32
}

var r1705CampfireTables = sync.OnceValue(func() r1705CampfireTableData {
	var d r1705CampfireTableData
	if def, ok := registry.BlockStateIDs[campfireBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok && int(r.End-r.Start)+1 == campfireStatesPerBlock {
			d.campfireStart, d.campfireEnd, d.campfireOK = r.Start, r.End, true
		}
	}
	if def, ok := registry.BlockStateIDs[soulCampfireBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok && int(r.End-r.Start)+1 == campfireStatesPerBlock {
			d.soulCampfireStart, d.soulCampfireEnd, d.soulCampfireOK = r.Start, r.End, true
		}
	}
	if def, ok := registry.BlockStateIDs["minecraft:lava_cauldron"]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			d.lavaCauldronStart, d.lavaCauldronEnd, d.lavaCauldronOK = r.Start, r.End, true
		}
	}
	if def, ok := registry.BlockStateIDs["minecraft:water_cauldron"]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			d.waterCauldronStart, d.waterCauldronEnd, d.waterCauldronOK = r.Start, r.End, true
		}
	}
	if id, ok := registry.StaticEntryID("minecraft:item", "minecraft:potion"); ok {
		d.potionItemID = id
	}
	if id, ok := registry.StaticEntryID("minecraft:item", "minecraft:splash_potion"); ok {
		d.splashPotionItemID = id
	}
	return d
})

// isCampfireBlockName 报告方块名是否为营火或灵魂营火（两种方块共用烹饪逻辑）。
func isCampfireBlockName(name string) bool {
	return name == campfireBlockName || name == soulCampfireBlockName
}

// campfireStateRange 返回营火状态的方块状态区间起点与区间内偏移；
// 不是营火状态（或状态区间长度不是预期的状态数）时返回 false。
//
// 属性状态表 BlockPropertyStates 只收录了 minecraft:campfire，灵魂营火只在
// 全量区间表里，因此 lit 统一按状态区间布局推导：原版 blocks.json 的枚举顺序是
// facing × lit × signal_fire × waterlogged，每朝向 8 个状态、前 4 个为
// lit=true。该布局已用 minecraft:campfire 的属性状态表逐条核对
// （20675..20678 为 lit=true、20679..20682 为 lit=false），区间长度不匹配时
// 返回 false 而不猜测。
func campfireStateRange(state uint16) (base, offset uint16, ok bool) {
	if state == world.AirBlock {
		return 0, 0, false
	}
	t := r1705CampfireTables()
	if t.campfireOK && state >= t.campfireStart && state <= t.campfireEnd {
		return t.campfireStart, state - t.campfireStart, true
	}
	if t.soulCampfireOK && state >= t.soulCampfireStart && state <= t.soulCampfireEnd {
		return t.soulCampfireStart, state - t.soulCampfireStart, true
	}
	return 0, 0, false
}

// campfireLitOf 报告方块状态是否为点燃的营火（含灵魂营火）。
func campfireLitOf(state uint16) bool {
	_, offset, ok := campfireStateRange(state)
	if !ok {
		return false
	}
	return offset%campfireFacingStates < campfireLitStates
}

// campfireLitState 返回同一营火切换 lit 后的方块状态（facing/signal_fire/
// waterlogged 保持不变）。
func campfireLitState(state uint16, lit bool) (uint16, bool) {
	base, offset, ok := campfireStateRange(state)
	if !ok {
		return 0, false
	}
	litGroup := uint16(0)
	if !lit {
		litGroup = 1
	}
	facingBase := offset - offset%campfireFacingStates
	return base + facingBase + litGroup*campfireLitStates + offset%campfireLitStates, true
}

// isCampfireState 报告方块状态是否为营火（含灵魂营火）。
func isCampfireState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	t := r1705CampfireTables()
	return (t.campfireOK && state >= t.campfireStart && state <= t.campfireEnd) ||
		(t.soulCampfireOK && state >= t.soulCampfireStart && state <= t.soulCampfireEnd)
}

// standingCampfireDamage 返回实体脚部所在方块为点燃营火时的每次伤害：
// 普通营火 1 点、灵魂营火 2 点。调用方按每 tick 尝试结算，实际频率由
// 0.5 秒受击无敌帧限制。脚部高度取 floor(y)，与玩家/生物站在营火顶面
// （约 y+0.4375）时的方块坐标一致。
func standingCampfireDamageState(state uint16) (float32, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	t := r1705CampfireTables()
	if t.campfireOK && state >= t.campfireStart && state <= t.campfireEnd {
		if (state-t.campfireStart)%campfireFacingStates >= campfireLitStates {
			return 0, false
		}
		return campfireStandingDamage, true
	}
	if t.soulCampfireOK && state >= t.soulCampfireStart && state <= t.soulCampfireEnd {
		if (state-t.soulCampfireStart)%campfireFacingStates >= campfireLitStates {
			return 0, false
		}
		return soulCampfireStandingDamage, true
	}
	return 0, false
}

func standingCampfireDamage(w *world.World, x, y, z float64) (float32, bool) {
	if w == nil {
		return 0, false
	}
	return standingCampfireDamageState(w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))))
}

func standingCauldronsState(state uint16) (lava, water bool) {
	if state == world.AirBlock {
		return false, false
	}
	t := r1705CampfireTables()
	if t.lavaCauldronOK && state >= t.lavaCauldronStart && state <= t.lavaCauldronEnd {
		return true, false
	}
	if t.waterCauldronOK && state >= t.waterCauldronStart && state <= t.waterCauldronEnd {
		return false, true
	}
	return false, false
}

// standingCauldrons 一次读取脚部方块并同时判定岩浆锅/水炼药锅，避免热路径
// 对同一坐标重复读取方块与重复二分查找方块名。
func standingCauldrons(w *world.World, x, y, z float64) (lava, water bool) {
	if w == nil {
		return false, false
	}
	return standingCauldronsState(w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))))
}

// registerCampfire 注册（或返回已有的）营火运行时状态。
// 方块实体中已有的槽位与烹饪进度会被载入。由会话 goroutine 与 Tick 调用。
func (s *Server) registerCampfire(dim world.Dimension, x, y, z int) *campfireState {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.campfireMu.Lock()
	if state, ok := s.campfires[key]; ok {
		s.campfireMu.Unlock()
		return state
	}
	s.campfireMu.Unlock()

	typeID := campfireBlockEntityTypeID()
	if typeID == 0 {
		return nil
	}
	w := s.worldFor(dim)
	if w == nil || !w.ChunkLoaded(x, z) {
		return nil
	}
	blockState := w.BlockAtNoLoad(x, y, z)
	if !isCampfireState(blockState) {
		return nil
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		return nil
	}
	state := &campfireState{
		dim:    dim,
		pos:    [3]int{x, y, z},
		typeID: typeID,
		lit:    campfireLitOf(blockState),
	}
	for i := 0; i < campfireFoodSlots && i < len(entity.Items); i++ {
		state.slots[i] = stackFromContainer(entity.Items[i])
	}
	copy(state.progress[:], entity.CampfireCookProgress[:])
	copy(state.total[:], entity.CampfireCookTotal[:])
	// 空槽位的进度没有意义（存档被外部改写时可能出现），归零后重新开始。
	for i := range state.slots {
		if state.slots[i].IsEmpty() {
			state.progress[i], state.total[i] = 0, 0
		}
	}

	s.campfireMu.Lock()
	defer s.campfireMu.Unlock()
	if existing, ok := s.campfires[key]; ok {
		return existing
	}
	s.campfires[key] = state
	return state
}

// dropCampfireState 从运行时表移除指定营火状态（仅当表项仍指向它）。
func (s *Server) dropCampfireState(state *campfireState) {
	key := containerKey{dim: state.dim, x: state.pos[0], y: state.pos[1], z: state.pos[2]}
	s.campfireMu.Lock()
	if s.campfires[key] == state {
		delete(s.campfires, key)
	}
	s.campfireMu.Unlock()
}

// tickCampfires 每 tick 推进全部已注册营火的烹饪进度。
// 每 20 tick 重新扫描已加载区块，注册未跟踪的营火（含从磁盘恢复的）。
func (s *Server) tickCampfires() {
	if campfireBlockEntityTypeID() == 0 {
		return
	}
	s.campfireScanCounter++
	if s.campfireScanCounter >= campfireScanInterval {
		s.campfireScanCounter = 0
		s.scanCampfires()
	}
	s.campfireMu.Lock()
	if len(s.campfires) == 0 {
		s.campfireMu.Unlock()
		return
	}
	var stackStates [16]*campfireState
	var states []*campfireState
	if len(s.campfires) <= len(stackStates) {
		states = stackStates[:0]
	} else {
		states = make([]*campfireState, 0, len(s.campfires))
	}
	for _, state := range s.campfires {
		states = append(states, state)
	}
	s.campfireMu.Unlock()
	for _, state := range states {
		// 防御：运行时状态若指向已卸载区块，不得通过写回/方块查询重新加载
		// 区块，直接丢弃缓存（区块重载后由扫描重新注册并载入存档进度）。
		if w := s.worldFor(state.dim); w == nil || !w.ChunkLoaded(state.pos[0], state.pos[2]) {
			s.dropCampfireState(state)
			continue
		}
		drops, changed := tickCampfire(state)
		if changed {
			s.flushCampfire(state)
		}
		for _, stack := range drops {
			s.dropCampfireStack(state.dim, state.pos, stack)
		}
		// F45：已点燃营火按节拍广播噼啪声与烟雾粒子。
		phase := s.gameTicks.Load() + int64(state.pos[0]*31+state.pos[2]*17)
		if phase%40 == 0 {
			s.playCampfireCrackleSoundF45(state)
		}
		if phase%20 == 0 {
			s.playCampfireSmokeParticlesF45(state)
		}
	}
}

var cachedCampfireTypeIDs = sync.OnceValue(func() map[int32]bool {
	id := campfireBlockEntityTypeID()
	if id == 0 {
		return nil
	}
	return map[int32]bool{id: true}
})

// scanCampfires 把已加载区块中的营火（含灵魂营火，两者共用方块实体类型）
// 注册到运行时表。
// 只扫描存在方块实体记录的营火：空营火没有可烹饪内容，交互时会即时注册。
func (s *Server) scanCampfires() {
	typeIDs := cachedCampfireTypeIDs()
	if len(typeIDs) == 0 {
		return
	}
	for _, loaded := range s.knownWorlds() {
		for _, pos := range loaded.world.FurnaceBlockPositions(typeIDs) {
			s.registerCampfire(loaded.dim, pos[0], pos[1], pos[2])
		}
	}
}

// tickCampfire 推进单个营火一 tick（原版 CampfireBlockEntity.cookTick）：
// 点燃时每个非空槽位各自累计进度，达到配方烹饪时间后清空槽位并把产物作为
// 掉落物返回（由调用方在锁外生成实体）。返回产物与是否有变更需要写回。
func tickCampfire(state *campfireState) ([]item.Stack, bool) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.lit {
		return nil, false
	}
	var (
		drops   []item.Stack
		changed bool
	)
	for slot := range state.slots {
		if state.slots[slot].IsEmpty() {
			if state.progress[slot] != 0 || state.total[slot] != 0 {
				state.progress[slot], state.total[slot] = 0, 0
				changed = true
			}
			continue
		}
		recipe, ok := registry.CookingRecipeFor(registry.CookingCampfire, state.slots[slot].ItemID)
		if !ok {
			continue
		}
		total := recipe.CookTime
		if total <= 0 {
			total = campfireFallbackCookTicks
		}
		if state.total[slot] != total {
			state.total[slot] = total
			changed = true
		}
		state.progress[slot]++
		changed = true
		if state.progress[slot] < total {
			continue
		}
		count := recipe.ResultCount
		if count <= 0 {
			count = 1
		}
		state.slots[slot] = item.Empty()
		state.progress[slot], state.total[slot] = 0, 0
		drops = append(drops, item.Stack{ItemID: recipe.Result, Count: count})
	}
	return drops, changed
}

// flushCampfire 把营火状态写回区块方块实体（槽位 + 每槽烹饪进度/总时长）。
func (s *Server) flushCampfire(state *campfireState) {
	state.mu.Lock()
	entity := world.BlockEntity{
		TypeID:               state.typeID,
		Items:                make([]world.ContainerItem, campfireFoodSlots),
		CampfireCookProgress: state.progress,
		CampfireCookTotal:    state.total,
	}
	for i, stack := range state.slots {
		entity.Items[i] = containerItemFromStack(stack)
	}
	dim, pos := state.dim, state.pos
	state.mu.Unlock()

	w := s.worldFor(dim)
	if w == nil {
		return
	}
	if !isCampfireState(w.BlockAtNoLoad(pos[0], pos[1], pos[2])) {
		// 方块已被替换（/setblock、活塞等）：丢弃运行时状态，避免把方块实体
		// 记录写回一个已经不是营火的位置。
		s.dropCampfireState(state)
		return
	}
	if err := w.SetBlockEntity(pos[0], pos[1], pos[2], entity); err != nil {
		slog.Error("写回营火状态失败", "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
	}
}

// placeCampfireFood 把一个食物放入第一个空槽位（原版 placeFood）：
// 记录该槽位的烹饪总时长并清零进度。槽位已满时返回 false。
func (s *Server) placeCampfireFood(state *campfireState, stack item.Stack, cookTicks int32) bool {
	if state == nil || stack.IsEmpty() {
		return false
	}
	state.mu.Lock()
	placed := false
	for slot := range state.slots {
		if !state.slots[slot].IsEmpty() {
			continue
		}
		placedStack := stack
		placedStack.Count = 1
		state.slots[slot] = placedStack
		state.progress[slot] = 0
		state.total[slot] = cookTicks
		placed = true
		break
	}
	state.mu.Unlock()
	if !placed {
		return false
	}
	s.flushCampfire(state)
	return true
}

// takeCampfireFood 取出第一个非空槽位的食物交给玩家（本功能规格的扩展语义），
// 取出后该槽位的烹饪进度归零。槽位全空时返回 false。
func (s *Server) takeCampfireFood(player *session, state *campfireState) bool {
	state.mu.Lock()
	index := -1
	for slot := range state.slots {
		if !state.slots[slot].IsEmpty() {
			index = slot
			break
		}
	}
	if index < 0 {
		state.mu.Unlock()
		return false
	}
	stack := state.slots[index]
	state.slots[index] = item.Empty()
	state.progress[index], state.total[index] = 0, 0
	state.mu.Unlock()

	remaining, changed := player.inventory.Add(stack)
	for _, slot := range changed {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(nil)))
	}
	if remaining > 0 {
		stack.Count = remaining
		s.dropFromContainer(player, stack)
	}
	s.flushCampfire(state)
	return true
}

// extinguishCampfireState 熄灭营火：清空全部槽位并把内容作为掉落物返回，
// 同时把运行时状态的 lit 置为 false（方块属性由调用方写回）。
func extinguishCampfireState(state *campfireState) []item.Stack {
	state.mu.Lock()
	defer state.mu.Unlock()
	state.lit = false
	var drops []item.Stack
	for slot := range state.slots {
		if state.slots[slot].IsEmpty() {
			state.progress[slot], state.total[slot] = 0, 0
			continue
		}
		drops = append(drops, state.slots[slot])
		state.slots[slot] = item.Empty()
		state.progress[slot], state.total[slot] = 0, 0
	}
	return drops
}

// setCampfireLit 把营火（含灵魂营火）方块状态的 lit 属性设为指定值并广播
// 方块更新。
func (s *Server) setCampfireLit(dim world.Dimension, pos [3]int, lit bool) bool {
	w := s.worldFor(dim)
	if w == nil {
		return false
	}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	state, ok := campfireLitState(current, lit)
	if !ok {
		return false
	}
	if state == current {
		return true
	}
	if w.SetBlock(pos[0], pos[1], pos[2], state) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(state))
	}
	return true
}

// dropCampfireStack 把营火内容作为掉落物弹到方块上方
// （原版 Containers.dropItemStack：方块中心，附加小幅随机水平速度）。
func (s *Server) dropCampfireStack(dim world.Dimension, pos [3]int, stack item.Stack) {
	if stack.IsEmpty() {
		return
	}
	vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
	vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
	s.spawnItem(dim, stack, float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5, vx, 0.2, vz, itemPickupDelayMining)
}

// dropCampfireContents 弹出营火的全部内容（方块被破坏或熄灭时）。
func (s *Server) dropCampfireContents(state *campfireState) {
	state.mu.Lock()
	var drops []item.Stack
	for slot := range state.slots {
		if state.slots[slot].IsEmpty() {
			continue
		}
		drops = append(drops, state.slots[slot])
		state.slots[slot] = item.Empty()
		state.progress[slot], state.total[slot] = 0, 0
	}
	dim, pos := state.dim, state.pos
	state.mu.Unlock()
	for _, stack := range drops {
		s.dropCampfireStack(dim, pos, stack)
	}
}

// destroyCampfire 处理营火方块被破坏：从运行时表移除状态并弹出全部内容
// （原版 CampfireBlock.onRemove → dropAllItems）。方块实体记录随方块消失。
func (s *Server) destroyCampfire(dim world.Dimension, x, y, z int) {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.campfireMu.Lock()
	state := s.campfires[key]
	delete(s.campfires, key)
	s.campfireMu.Unlock()
	if state != nil {
		s.dropCampfireContents(state)
	} else {
		// 未注册的营火（例如刚由存档加载、尚未被扫描到）直接读取方块实体内容。
		if w := s.worldFor(dim); w != nil {
			entity, err := w.BlockEntityAt(x, y, z)
			if err == nil {
				for _, slot := range entity.Items {
					s.dropCampfireStack(dim, [3]int{x, y, z}, stackFromContainer(slot))
				}
			}
		}
	}
	// 方块实体记录不随 SetBlock 自动清除（与原版一致：由方块自身的移除钩子
	// 负责），这里显式删除，避免存档里留下孤立记录。
	if w := s.worldFor(dim); w != nil {
		if err := w.RemoveBlockEntity(x, y, z); err != nil {
			slog.Error("清除营火方块实体失败", "x", x, "y", y, "z", z, "error", err)
		}
	}
}

// tryCampfireUse 处理右键营火（原版 CampfireBlock.useItemOn + 本次功能规格
// 扩展的空手取出与水/铲熄灭）。返回 true 表示交互已被处理。
// 仅由会话读循环调用（手持非食物物品时返回 false，继续走放置/物品使用流程）。
func (s *Server) tryCampfireUse(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if !isCampfireState(current) {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	dim := player.dimensionID()
	pos := [3]int{use.X, use.Y, use.Z}
	if campfireLitOf(current) {
		// 熄灭：水桶（留下空桶，近似原版）、水瓶/喷溅水瓶或铲子；熄灭后内容全部掉落。
		const (
			extinguishNone uint8 = iota
			extinguishShovel
			extinguishWaterBucket
			extinguishWaterBottle
			extinguishSplashWater
		)
		extinguishKind := extinguishNone
		if held.ItemID != 0 && registry.ItemInTag("minecraft:shovels", held.ItemID) {
			extinguishKind = extinguishShovel
		} else if held.ItemID != 0 && held.ItemID == bucketWaterItemID {
			extinguishKind = extinguishWaterBucket
		} else if held.ItemID != 0 && held.PotionID == 0 {
			ct := r1705CampfireTables()
			if held.ItemID == ct.potionItemID && ct.potionItemID != 0 {
				extinguishKind = extinguishWaterBottle
			} else if held.ItemID == ct.splashPotionItemID && ct.splashPotionItemID != 0 {
				extinguishKind = extinguishSplashWater
			}
		}
		if extinguishKind != extinguishNone {
			state := s.registerCampfire(dim, pos[0], pos[1], pos[2])
			if state == nil {
				return false
			}
			// Only transition and consume if the campfire is still lit to avoid
			// double-consuming tools/buckets on concurrent extinguish attempts.
			state.mu.Lock()
			wasLit := state.lit
			if wasLit {
				state.lit = false
			}
			state.mu.Unlock()
			if !wasLit {
				return false
			}
			if !s.setCampfireLit(dim, state.pos, false) {
				state.mu.Lock()
				state.lit = true
				state.mu.Unlock()
				return false
			}
			if player.gameModeID() != uint8(config.GameModeCreative) {
				switch extinguishKind {
				case extinguishWaterBucket:
					emptyBucket := item.Stack{ItemID: bucketItemID, Count: 1}
					slot := player.selectedHotbarSlot()
					player.inventory.Set(slot, emptyBucket)
					player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), emptyBucket.AppendSlot(nil)))
				case extinguishWaterBottle:
					player.replaceConsumedWith(player.selectedHotbarSlot(), "minecraft:glass_bottle")
				case extinguishSplashWater:
					s.consumeHeldItem(player)
				}
			}
			drops := extinguishCampfireState(state)
			s.flushCampfire(state)
			for _, stack := range drops {
				s.dropCampfireStack(dim, state.pos, stack)
			}
			return true
		}
	}
	if held.IsEmpty() {
		// 潜行时空手不取回（与花盆等方块的“潜行保持不变”惯例一致）。
		if player.sneaking {
			return false
		}
		state := s.registerCampfire(dim, pos[0], pos[1], pos[2])
		if state == nil {
			return false
		}
		return s.takeCampfireFood(player, state)
	}
	recipe, cookable := registry.CookingRecipeFor(registry.CookingCampfire, held.ItemID)
	if !cookable {
		return false
	}
	state := s.registerCampfire(dim, pos[0], pos[1], pos[2])
	if state == nil {
		return false
	}
	cookTicks := recipe.CookTime
	if cookTicks <= 0 {
		cookTicks = campfireFallbackCookTicks
	}
	if !s.placeCampfireFood(state, held, cookTicks) {
		// 4 个槽位已满：原版返回成功但不消耗、不放入。
		return true
	}
	if player.gameModeID() != uint8(config.GameModeCreative) {
		held.Count--
		if held.Count <= 0 {
			held = item.Empty()
		}
		slot := player.selectedHotbarSlot()
		player.inventory.Set(slot, held)
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), held.AppendSlot(nil)))
	}
	return true
}

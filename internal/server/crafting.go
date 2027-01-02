//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 合成系统：玩家物品栏 2×2 合成格与工作台 3×3 合成格。
//
// 结果槽（槽位 0）始终由合成格内容实时计算（registry.MatchCrafting），
// 不参与普通取放；取走产物时消耗 1 个每个占用格的原料，容器类原料按
// 原版 craftRemainder 留下空容器（如蛋糕的奶桶 → 空桶）。支持：
//   - 单击取走一次合成（左/右键语义一致：整组产物合并到光标）；
//   - Shift 取走（尽可能多次合成并放入背包，放不下为止）；
//   - Q 丢弃（合成一次并沿视线抛出）。
//
// 合成格内容保存在会话状态（invCraft / openCraft）：窗口 0 的 2×2 格在
// 物品栏窗口生命周期内保留；工作台 3×3 格在窗口关闭时归还到背包（放不下掉落）。

// craftingState 是一个合成窗口的合成格内容（结果槽由格子计算，不存储）。
// mu 保护 grid：会话 goroutine 写入、测试/其他 goroutine 读取快照。
type craftingState struct {
	mu    sync.Mutex
	grid  []item.Stack
	width int
	// dim/pos 是工作台方块的位置（窗口 0 的 2×2 合成格没有方块，hasPos=false）。
	dim    world.Dimension
	pos    [3]int
	hasPos bool
}

// gridSnapshot 返回合成格内容的副本（线程安全）。
func (s *craftingState) gridSnapshot() []item.Stack {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]item.Stack, len(s.grid))
	copy(out, s.grid)
	return out
}

// newCraftingState 创建 width×width 的合成格状态。
func newCraftingState(width int) *craftingState {
	return &craftingState{grid: make([]item.Stack, width*width), width: width}
}

// craftSlotBacking 是合成窗口的槽位访问层。两种布局（均 46 槽）：
//
//	玩家物品栏窗口 0：0 结果、1–4 合成格、5–8 盔甲、9–35 主背包、36–44 快捷栏、45 副手
//	工作台窗口：        0 结果、1–9 合成格、10–36 主背包、37–45 快捷栏
type craftSlotBacking struct {
	player     *session
	state      *craftingState
	windowZero bool
}

// gridCount 返回合成格数量。
func (b craftSlotBacking) gridCount() int {
	return len(b.state.grid)
}

// playerStart 返回窗口内玩家槽位区的起点。
func (b craftSlotBacking) playerStart() int {
	return 1 + b.gridCount()
}

// SlotCount 返回窗口槽位总数。
func (b craftSlotBacking) SlotCount() int {
	if b.windowZero {
		return 1 + b.gridCount() + 41 // 合成格 + 盔甲 4 + 主背包 27 + 快捷栏 9 + 副手 1
	}
	return 1 + b.gridCount() + 36
}

// invSlot 把窗口槽位映射到物品栏槽位（非玩家槽位返回 false）。
func (b craftSlotBacking) invSlot(index int) (int, bool) {
	if b.windowZero {
		return playerInvForMenuSlot(index)
	}
	switch {
	case index >= 10 && index <= 36:
		return index - 1, true
	case index >= 37 && index <= 45:
		return index - 37, true
	}
	return 0, false
}

// Get 返回槽位内容；结果槽返回按合成格计算的产物。
func (b craftSlotBacking) Get(index int) item.Stack {
	if index < 0 {
		return item.Empty()
	}
	switch {
	case index == 0:
		return b.resultOf(nil)
	case index <= b.gridCount():
		b.state.mu.Lock()
		stack := b.state.grid[index-1]
		b.state.mu.Unlock()
		return stack
	default:
		if slot, ok := b.invSlot(index); ok {
			return b.player.inventory.Get(slot)
		}
		return item.Empty()
	}
}

// Set 设置槽位内容；结果槽忽略（由合成格计算）。
func (b craftSlotBacking) Set(index int, stack item.Stack) {
	if index < 0 {
		return
	}
	switch {
	case index == 0:
		return
	case index <= b.gridCount():
		b.state.mu.Lock()
		b.state.grid[index-1] = stack
		b.state.mu.Unlock()
	default:
		if slot, ok := b.invSlot(index); ok {
			b.player.inventory.Set(slot, stack)
		}
	}
}

// Supported 报告槽位是否可交互（结果槽只取不放，由专用路径处理）。
func (b craftSlotBacking) Supported(index int) bool {
	return index != 0
}

// windowZeroEquipSlots 是玩家物品栏窗口（window 0）的盔甲槽：菜单槽位 → 装备槽名
// （原版 InventoryMenu：5..8 头/胸/腿/脚；45 副手）。
var windowZeroEquipSlots = map[int]string{5: "head", 6: "chest", 7: "legs", 8: "feet"}

// equipSlotMenuSlot 是装备槽名 → 玩家物品栏窗口中的盔甲槽位
// （原版 InventoryMenu 的 8 - EquipmentSlot.getIndex()）。
var equipSlotMenuSlot = map[string]int{"head": 5, "chest": 6, "legs": 7, "feet": 8}

// CanPlace 实现原版各槽位的 Slot.mayPlace：玩家物品栏窗口的盔甲槽只接受
// 对应部位的装备（原版 ArmorSlot：物品 mincraft:equippable 组件的 slot 必须匹配），
// 结果槽不可放入；副手与合成格不限（原版为普通 Slot）。
func (b craftSlotBacking) CanPlace(slot int, stack item.Stack) bool {
	if slot == 0 {
		return false // 原版 ResultSlot.mayPlace 恒为 false
	}
	if !b.windowZero {
		return true
	}
	if equip, ok := windowZeroEquipSlots[slot]; ok {
		return registry.PlayerEquippableSlot(stack.ItemID) == equip
	}
	return true
}

// CanPickup 实现原版 ArmorSlot.mayPickup：生存/冒险模式下带绑定诅咒的盔甲
// 不能从装备槽取出（创造模式可以）。
func (b craftSlotBacking) CanPickup(slot int, player *session) bool {
	if !b.windowZero || player.gameModeID() == uint8(config.GameModeCreative) {
		return true
	}
	if _, ok := windowZeroEquipSlots[slot]; !ok {
		return true
	}
	return !hasBindingCurse(b.Get(slot))
}

// SlotLimit 实现原版 Slot.getMaxStackSize：玩家物品栏窗口的盔甲槽为 1
// （原版 ArmorSlot.getMaxStackSize 恒为 1；头颅/南瓜等可堆叠装备因此只能放 1 个）。
func (b craftSlotBacking) SlotLimit(slot int) int32 {
	if b.windowZero {
		if _, ok := windowZeroEquipSlots[slot]; ok {
			return 1
		}
	}
	return 0
}

// equipQuickMoveTarget 返回 Shift 点击的“自动装备”目标槽位（原版 InventoryMenu
// quickMoveStack 的装备分支）：物品可由玩家装备到某个空装备槽时返回该槽位；
// 返回 0 表示没有可用目标。副手槽（45）需要单独判断空位。
func equipQuickMoveTarget(working []item.Stack, stack item.Stack) int {
	equip := registry.PlayerEquippableSlot(stack.ItemID)
	if equip == "" {
		return 0
	}
	if target, ok := equipSlotMenuSlot[equip]; ok && working[target].IsEmpty() {
		return target
	}
	if equip == "offhand" && working[45].IsEmpty() {
		return 45
	}
	return 0
}

// resultOf 计算当前合成结果；working 非空时按 working 副本计算。
func (b craftSlotBacking) resultOf(working []item.Stack) item.Stack {
	count := b.gridCount()
	if working != nil {
		return craftingResultOfGrid(working[1:1+count], b.state.width)
	}
	var gridBuf [9]item.Stack
	var grid []item.Stack
	if count <= len(gridBuf) {
		grid = gridBuf[:count]
	} else {
		grid = make([]item.Stack, count)
	}
	b.state.mu.Lock()
	copy(grid, b.state.grid)
	b.state.mu.Unlock()
	return craftingResultOfGrid(grid, b.state.width)
}

// gridWithWorking 返回合成格内容：working 非空时取窗口工作副本的合成格部分
// （working[1+i]），否则读取会话状态的快照。
func (b craftSlotBacking) gridWithWorking(working []item.Stack) []item.Stack {
	if working != nil {
		return working[1 : 1+b.gridCount()]
	}
	return b.state.gridSnapshot()
}

// craftingResultOfGrid 按合成格内容（width×width，行主序）匹配配方并返回产物；
// grid 不会被修改。合成窗口的结果槽与合成器共用这一入口。
func craftingResultOfGrid(grid []item.Stack, width int) item.Stack {
	return craftingResultOfGridWithServer(nil, grid, width)
}

func craftingResultOfGridWithServer(s *Server, grid []item.Stack, width int) item.Stack {
	var (
		idsBuf    [9]int32
		windowBuf [10]item.Stack
		ids       []int32
		window    []item.Stack
	)
	if len(grid) <= len(idsBuf) {
		ids = idsBuf[:len(grid)]
		window = windowBuf[:1+len(grid)]
	} else {
		ids = make([]int32, len(grid))
		window = make([]item.Stack, 1+len(grid))
	}
	nonEmpty := 0
	for i, stack := range grid {
		if !stack.IsEmpty() {
			ids[i] = stack.ItemID
			nonEmpty++
		}
	}
	if nonEmpty == 0 {
		return item.Empty()
	}
	// 修复/药箭配方按合成窗口的布局读取（下标 0 是结果槽占位，合成格从 1 开始），
	// 仅在非空格数量满足条件时构造窗口切片并调用。
	if nonEmpty == 2 {
		copy(window[1:], grid)
		if result, ok := repairCraftingResult(grid, window, width); ok {
			return result
		}
	}
	if width == 3 && nonEmpty == 9 {
		copy(window[1:], grid)
		if result, ok := tippedArrowCraftingResult(grid, window, width); ok {
			return result
		}
	}
	if recipe, ok := specialCrafting(grid); ok {
		return recipe.result
	}
	var (
		result registry.CraftedResult
		ok     bool
	)
	if s != nil {
		result, ok = s.matchCustomCrafting(ids, int32(width), int32(width))
	}
	if !ok {
		result, ok = registry.MatchCraftingResult(ids, int32(width), int32(width))
	}
	if !ok {
		return item.Empty()
	}
	stack := item.Stack{ItemID: result.ItemID, Count: result.Count}
	// crafting_transmute（染色 bundle/潜影盒）：原版 TransmuteRecipe.assemble
	// 把输入物品的数据组件复制到结果，只替换物品与数量；否则潜影盒内容与
	// 自定义名会丢失（原版染色不会清空盒子）。
	if result.TransmuteInput != 0 {
		for _, source := range grid {
			if source.ItemID != result.TransmuteInput {
				continue
			}
			stack = source
			stack.ItemID = result.ItemID
			stack.Count = result.Count
			break
		}
	}
	// 可疑炖菜：原版配方结果内嵌 effects 组件（效果 ID + 持续时间）。
	if len(result.StewEffects) > 0 {
		effects := make([]item.StewEffect, 0, len(result.StewEffects))
		for _, effect := range result.StewEffects {
			effects = append(effects, item.StewEffect{Effect: effect.Effect, Duration: effect.Duration})
		}
		stack = stack.WithSuspiciousStewEffects(effects)
	}
	if result.Components != nil {
		stack = applyRecipeResultComponents(stack, result.Components)
	}
	return stack
}

// repairCraftingResult 实现 crafting_special_repairitem：合成格恰好有两个
// 同类、数量为 1 的可损坏物品时，按原版 RepairItemRecipe 合并耐久：
// 剩余耐久 = 两件剩余耐久之和 + 最大耐久 × 5%；附魔取两者较高等级。
func repairCraftingResult(grid, working []item.Stack, width int) (item.Stack, bool) {
	var stacksBuf [2]item.Stack
	stacks := stacksBuf[:0]
	for i := 0; i < width*width; i++ {
		stack := grid[i]
		if working != nil {
			stack = working[1+i]
		}
		if !stack.IsEmpty() {
			stacks = append(stacks, stack)
		}
	}
	if len(stacks) != 2 || stacks[0].ItemID != stacks[1].ItemID ||
		stacks[0].Count != 1 || stacks[1].Count != 1 {
		return item.Stack{}, false
	}
	maxDamage, damageable := registry.MaxDamage(stacks[0].ItemID)
	if !damageable || maxDamage <= 0 {
		return item.Stack{}, false
	}
	durabilityA := maxDamage - stacks[0].Damage
	durabilityB := maxDamage - stacks[1].Damage
	if durabilityA < 0 {
		durabilityA = 0
	}
	if durabilityB < 0 {
		durabilityB = 0
	}
	durability := durabilityA + durabilityB + maxDamage*5/100
	if durability > maxDamage {
		durability = maxDamage
	}
	result := item.Stack{ItemID: stacks[0].ItemID, Count: 1, Damage: max(0, maxDamage-durability)}
	// 原版合并附魔时取两件物品同一附魔的较高等级。
	for _, entry := range stacks[0].Enchantments {
		result = result.WithEnchantment(entry.ID, entry.Level)
	}
	for _, entry := range stacks[1].Enchantments {
		if result.EnchantmentLevel(entry.ID) < entry.Level {
			result = result.WithEnchantment(entry.ID, entry.Level)
		}
	}
	return result, true
}

var (
	tippedArrowID   = sync.OnceValues(func() (int32, bool) { id, err := registry.ItemID("minecraft:tipped_arrow"); return id, err == nil })
	arrowItemID     = sync.OnceValues(func() (int32, bool) { id, err := registry.ItemID("minecraft:arrow"); return id, err == nil })
	lingeringItemID = sync.OnceValues(func() (int32, bool) { id, err := registry.ItemID("minecraft:lingering_potion"); return id, err == nil })
)

// tippedArrowCraftingResult 实现 crafting_special_tippedarrow：
// 3×3 合成格中心必须是一瓶滞留药水，其余 8 格必须是普通箭，
// 产物为 8 支带相同药水内容的药箭（原版 TippedArrowRecipe）。
func tippedArrowCraftingResult(grid, working []item.Stack, width int) (item.Stack, bool) {
	if width != 3 {
		return item.Stack{}, false
	}
	stacks := working
	if stacks == nil {
		stacks = grid
	}
	if len(stacks) < 10 {
		return item.Stack{}, false
	}
	center := stacks[1+4]
	if center.IsEmpty() {
		return item.Stack{}, false
	}
	lingeringID, ok := lingeringItemID()
	if !ok || center.ItemID != lingeringID {
		return item.Stack{}, false
	}
	arrowID, ok := arrowItemID()
	if !ok {
		return item.Stack{}, false
	}
	tippedID, ok := tippedArrowID()
	if !ok {
		return item.Stack{}, false
	}
	for i := 0; i < 9; i++ {
		if i == 4 {
			continue
		}
		stack := stacks[1+i]
		if stack.IsEmpty() || stack.ItemID != arrowID {
			return item.Stack{}, false
		}
	}
	return item.Stack{ItemID: tippedID, Count: 8, PotionID: center.PotionID}, true
}

// consumeGrid 消耗一轮原料（每个占用格 −1），并处理容器类原料的剩余物
// （原版 Item.Properties#craftRemainder）：原料格消耗后为空时剩余物留在原格；
// 原料格仍有余量时剩余物放入玩家物品栏，放不下则沿视线抛出。
func (b craftSlotBacking) consumeGrid(working []item.Stack) {
	grid := b.gridWithWorking(working)
	spilled := consumeCraftingGridWithRemainders(grid)
	for _, remainder := range spilled {
		placed := false
		for _, area := range b.invRanges() {
			if mergeIntoArea(b, working, remainder, area[0], area[1]).IsEmpty() {
				placed = true
				break
			}
		}
		if !placed && b.player != nil && b.player.server != nil {
			b.player.server.dropFromContainer(b.player, remainder)
		}
	}
	for i := range grid {
		working[1+i] = grid[i]
	}
}

// consumeCraftingGrid 消耗一轮原料，丢弃无法放回原料格的剩余物。
// 合成器使用此入口（其槽位由方块实体权威持有，剩余物处理不属于本函数）。
func consumeCraftingGrid(grid []item.Stack) {
	consumeCraftingGridWithRemainders(grid)
}

// consumeCraftingGridWithRemainders 消耗一轮原料：特殊配方按其每格消耗数量
// （-1 表示整栈），其余配方每个占用格消耗 1 个（数量归零后清空）。
//
// 普通配方消耗的容器类物品（水/岩浆/牛奶/细雪桶、蜂蜜瓶、龙息）按原版
// craftRemainder 留下空桶/玻璃瓶：原料格清空时直接写回该格，否则作为
// 溢出剩余物返回，由调用方放入玩家物品栏或掉落。特殊配方当前没有注册
// craftRemainder 的原料，因此不处理剩余物（与原版配方表一致）。
func consumeCraftingGridWithRemainders(grid []item.Stack) []item.Stack {
	if recipe, ok := specialCrafting(grid); ok {
		for i, amount := range recipe.consume {
			if i >= len(grid) {
				break
			}
			stack := grid[i]
			if stack.IsEmpty() || amount == 0 {
				continue
			}
			if amount < 0 || amount >= stack.Count {
				stack = item.Empty()
			} else {
				stack.Count -= amount
			}
			grid[i] = stack
		}
		return nil
	}
	var spilled []item.Stack
	for i := range grid {
		stack := grid[i]
		if stack.IsEmpty() {
			continue
		}
		itemID := stack.ItemID
		stack.Count--
		if stack.Count <= 0 {
			stack = item.Empty()
		}
		if remainderID, ok := craftingRemainderID(itemID); ok {
			remainder := item.Stack{ItemID: remainderID, Count: 1}
			if stack.IsEmpty() {
				stack = remainder
			} else {
				spilled = append(spilled, remainder)
			}
		}
		grid[i] = stack
	}
	return spilled
}

// craftingRemainderIDs 是物品 → 合成剩余物的静态表（原版
// Item.Properties#craftRemainder；1.21.11）。注册表生成数据不含该属性，
// 这里按原版物品表维护：四类桶留下空桶，蜂蜜瓶/龙息留下玻璃瓶。
var craftingRemainderIDs = sync.OnceValue(func() map[int32]int32 {
	bucket, _ := registry.ItemID("minecraft:bucket")
	glassBottle, _ := registry.ItemID("minecraft:glass_bottle")
	out := make(map[int32]int32, 6)
	add := func(name string, remainder int32) {
		id, err := registry.ItemID(name)
		if err != nil || id <= 0 || remainder <= 0 {
			return
		}
		out[id] = remainder
	}
	add("minecraft:water_bucket", bucket)
	add("minecraft:lava_bucket", bucket)
	add("minecraft:milk_bucket", bucket)
	add("minecraft:powder_snow_bucket", bucket)
	add("minecraft:honey_bottle", glassBottle)
	add("minecraft:dragon_breath", glassBottle)
	return out
})

// craftingRemainderID 返回物品合成消耗后的剩余物（无则 ok=false）。
func craftingRemainderID(itemID int32) (int32, bool) {
	id, ok := craftingRemainderIDs()[itemID]
	return id, ok
}

// invRange 返回玩家槽位区的起止（结果槽快速移动用；原版 move(9,45,true)
// 等反向填充）。
func (b craftSlotBacking) invRange() (int, int) {
	if b.windowZero {
		return 9, 45
	}
	return 10, 46
}

// invRanges 返回玩家槽位区的目标区间（Shift 移动用；按尝试顺序）。
func (b craftSlotBacking) invRanges() [2][2]int {
	if b.windowZero {
		return [2][2]int{{9, 36}, {36, 45}}
	}
	return [2][2]int{{10, 37}, {37, 46}}
}

// fitsInArea 报告堆栈能否完整放入 [start, end) 区间（有空槽或同类有空间）。
func fitsInArea(working []item.Stack, start, end int, stack item.Stack) bool {
	if stack.IsEmpty() || start < 0 || end > len(working) || start >= end {
		return false
	}
	limit := int64(stack.MaxStack())
	for i := start; i < end; i++ {
		current := working[i]
		if current.IsEmpty() {
			return true
		}
		if current.SameKind(stack) && int64(current.Count)+int64(stack.Count) <= limit {
			return true
		}
	}
	return false
}

// awardCraftScoreboardStats 按原版 ResultSlot.checkTakeAchievements 累加
// crafted 统计（minecraft:crafted.<item>）：取走 n 个产物增加 n 分。
func (s *Server) awardCraftScoreboardStats(player *session, result item.Stack) {
	if player == nil || result.IsEmpty() {
		return
	}
	if name, ok := registry.ItemName(result.ItemID); ok {
		s.awardPlayerStat(player, scoreboardStatCrafted, name, result.Count)
	}
}

// craftResultClick 处理结果槽点击（取走合成产物），返回新的光标。
func (s *Server) craftResultClick(player *session, b craftSlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	switch click.Mode {
	case protocol.ClickModePickup:
		result := b.resultOf(working)
		if result.IsEmpty() {
			return cursor
		}
		switch {
		case cursor.IsEmpty():
			b.consumeGrid(working)
			s.awardCraftScoreboardStats(player, result)
			return result
		case cursor.ItemID == result.ItemID && cursor.SameKind(result) && int64(cursor.Count)+int64(result.Count) <= int64(cursor.MaxStack()):
			b.consumeGrid(working)
			s.awardCraftScoreboardStats(player, result)
			cursor.Count += result.Count
			return cursor
		}
		return cursor
	case protocol.ClickModeQuickMove:
		// Shift 取走：尽可能多次合成并放入背包。原版：结果槽 →
		// moveItemStackTo(9, 45, true)/(10, 46, true)——反向填充（先快捷栏末尾）；
		// 放不下则停止。
		start, end := b.invRange()
		for i := 0; i < 64; i++ {
			result := b.resultOf(working)
			if result.IsEmpty() {
				break
			}
			if !fitsInArea(working, start, end, result) {
				break
			}
			quickMoveArea(b, working, result, start, end, true)
			b.consumeGrid(working)
			s.awardCraftScoreboardStats(player, result)
		}
		return cursor
	case protocol.ClickModeThrow:
		result := b.resultOf(working)
		if !result.IsEmpty() {
			b.consumeGrid(working)
			s.awardCraftScoreboardStats(player, result)
			s.dropFromContainer(player, result)
		}
		return cursor
	}
	return cursor
}

// openCraftingTable 打开工作台 3×3 合成窗口（右键工作台方块）。
// 由会话 goroutine 调用。
func (s *Server) openCraftingTable(player *session, x, y, z int) {
	// 关闭上一个窗口（原版同一时间只允许一个活动窗口）。
	s.closeAllWindows(player)
	menuType, ok := registry.StaticEntryID("minecraft:menu", "minecraft:crafting")
	if !ok {
		return
	}
	craft := newCraftingState(3)
	// 记录工作台位置：窗口有效性需要校验“仍是工作台且在交互距离内”
	// （原版 CraftingMenu.stillValid）。
	craft.dim, craft.pos, craft.hasPos = player.dimensionID(), [3]int{x, y, z}, true
	player.setOpenCraft(craft)
	player.windowID = player.nextWindowID()
	player.windowState = 0

	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, "Crafting")); err != nil {
		player.setOpenCraft(nil)
		return
	}
	s.sendCraftContent(player, craftSlotBacking{player: player, state: player.getOpenCraft()})
}

// sendCraftContent 把合成窗口的全部槽位内容发送给玩家。
func (s *Server) sendCraftContent(player *session, b craftSlotBacking) {
	_ = player.writePacket(r2108EncodeContainerContentPacket(player.windowID, player.windowState, b, player.getCursor()))
}

// closeCrafting 关闭工作台合成窗口：合成格内容归还到背包（放不下则掉落）。
// sendClose 表示是否向客户端发送 Close Container（客户端主动关闭时为 false）。
// 由会话 goroutine 调用。
func (s *Server) closeCrafting(player *session, sendClose bool) {
	state := player.getOpenCraft()
	if state == nil {
		return
	}
	player.setOpenCraft(nil)
	windowID := player.windowID
	s.releaseCursor(player)
	s.returnCraftGrid(player, state)
	if sendClose {
		player.tryWrite(protocol.EncodeContainerClose(windowID))
	}
}

// returnInventoryCraft 把窗口 0（玩家物品栏）2×2 合成格的内容归还背包。
// 会话结束时调用；窗口 0 生命周期内合成格随物品栏保留（与原版一致）。
func (s *Server) returnInventoryCraft(player *session) {
	state := player.clearInvCraft()
	if state == nil {
		return
	}
	s.returnCraftGrid(player, state)
}

// returnCraftGrid 把合成格内容归还到背包，放不下的部分掉落。
func (s *Server) returnCraftGrid(player *session, state *craftingState) {
	if player == nil || state == nil {
		return
	}
	var snapshotBuf [9]item.Stack
	state.mu.Lock()
	n := len(state.grid)
	var snapshot []item.Stack
	if n <= len(snapshotBuf) {
		snapshot = snapshotBuf[:n]
	} else {
		snapshot = make([]item.Stack, n)
	}
	copy(snapshot, state.grid)
	for i := range state.grid {
		state.grid[i] = item.Empty()
	}
	state.mu.Unlock()
	var slotBuf [64]byte
	for _, stack := range snapshot {
		if stack.IsEmpty() {
			continue
		}
		remaining, changed := player.inventory.Add(stack)
		for _, slot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(slotBuf[:0])))
		}
		if remaining > 0 {
			left := stack
			left.Count = remaining
			s.dropFromContainer(player, left)
		}
	}
}

// 合成器（minecraft:crafter）：9 个输入槽 + 1 个输出槽。
//
// 原版 CrafterBlock：上电沿把方块属性 triggered 置 true 并安排计划刻，计划刻
// 到点后按 3×3 配方合成一次；断电沿把 triggered 清回 false。
// 本实现无法按方块属性读写 triggered（registry.BlockPropertyStates 不包含
// minecraft:crafter，注册表没有它的属性状态表），因此上电沿锁存与禁用槽位
// 记在服务器侧运行时状态（containerState.crafter）里；槽位内容以区块方块实体
// 为唯一权威（随区块持久化，服务器侧不保存副本）。
const (
	// crafterBlockName 是合成器的方块名。
	crafterBlockName = "minecraft:crafter"
	// crafterWidth 是合成格边长（原版 3×3）。
	crafterWidth = 3
	// crafterInputSlots 是输入槽数量（原版 3×3 合成格）。
	crafterInputSlots = crafterWidth * crafterWidth
	// crafterOutputSlot 是输出槽下标（原版 CrafterBlockEntity 的槽位 9）。
	crafterOutputSlot = crafterInputSlots
	// crafterSlots 是方块实体槽位总数（9 输入 + 1 输出）。
	crafterSlots = crafterInputSlots + 1
	// crafterCraftDelayTicks 是上电沿到合成计划刻的延迟。原版延迟未在本环境
	// 核实，这里取 1 tick（与音符盒上电沿的计划刻一致）。
	crafterCraftDelayTicks = 1
)

// crafterState 是一个合成器方块的运行时状态（不保存槽位内容）。
type crafterState struct {
	mu sync.Mutex
	// disabled 是禁用槽位位掩码（bit i 对应输入槽 i）：禁用槽位既不参与配方
	// 匹配，也不会被合成消耗（对应原版 CrafterBlockEntity 的 disabled_slots）。
	disabled uint16
	// powered 是最近一次邻居变化观测到的供电状态，用于识别上升沿。
	powered bool
}

// crafterStateRange 是合成器的连续方块状态区间（合成器不在
// BlockPropertyStates 中，只能按状态区间识别；保留两次比较的热路径判定）。
var crafterStateRange = sync.OnceValue(func() [2]uint16 {
	r, ok := registry.BlockStateRangeOf(registry.BlockStateIDs[crafterBlockName])
	if !ok {
		return [2]uint16{1, 0}
	}
	return [2]uint16{r.Start, r.End}
})

// crafterBlockEntityTypeID 返回合成器的方块实体类型 ID（缺失时为 0）。
var crafterBlockEntityTypeID = sync.OnceValue(func() int32 {
	id, _ := registry.StaticEntryID("minecraft:block_entity_type", crafterBlockName)
	return id
})

// isCrafterState 报告方块状态是否为合成器。
func isCrafterState(state uint16) bool {
	r := crafterStateRange()
	return state >= r[0] && state <= r[1]
}

// crafterStateAt 返回合成器的运行时状态，没有时创建。
//
// 合成器状态复用 s.containers（Server 侧唯一按方块坐标索引的运行时状态表）：
// 合成器不是可打开的容器，因此不会与容器窗口状态冲突；该坐标已有其它容器
// 的窗口状态时返回 nil，不覆盖正在打开的窗口。
func (s *Server) crafterStateAt(dim world.Dimension, pos [3]int) *crafterState {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.containerMu.Lock()
	defer s.containerMu.Unlock()
	if container := s.containers[key]; container != nil {
		return container.crafter
	}
	state := &crafterState{}
	s.containers[key] = &containerState{dim: dim, pos: pos, crafter: state, viewers: make(map[*session]struct{})}
	return state
}

// setCrafterSlotDisabled 设置合成器输入槽的禁用状态（原版由合成器窗口的槽位
// 开关触发；本实现的合成器窗口尚未接入，禁用状态只能经此入口改变）。
// 槽位越界或坐标处已有其它容器状态时返回 false。
func (s *Server) setCrafterSlotDisabled(dim world.Dimension, pos [3]int, slot int, disabled bool) bool {
	if slot < 0 || slot >= crafterInputSlots {
		return false
	}
	state := s.crafterStateAt(dim, pos)
	if state == nil {
		return false
	}
	mask := uint16(1) << uint(slot)
	state.mu.Lock()
	if disabled {
		state.disabled |= mask
	} else {
		state.disabled &^= mask
	}
	state.mu.Unlock()
	return true
}

// refreshCrafter 处理合成器的红石邻居变化：上电沿安排一次合成计划刻，断电沿
// 清除锁存（原版 CrafterBlock.neighborChanged 的 triggered 语义）。
func (s *Server) refreshCrafter(w *world.World, dim world.Dimension, pos [3]int) {
	state := s.crafterStateAt(dim, pos)
	if state == nil {
		return
	}
	powered := s.bestNeighborSignal(w, pos) > 0
	state.mu.Lock()
	rose := powered && !state.powered
	state.powered = powered
	state.mu.Unlock()
	if rose {
		s.scheduleRedstoneTick(dim, pos, crafterCraftDelayTicks)
	}
}

// crafterOutputWith 返回把合成产物并入输出槽后的内容；输出槽为空或持有同种
// 物品且未超过堆叠上限时成功（原版 CrafterBlockEntity 的输出槽规则）。
func crafterOutputWith(output, result item.Stack) (item.Stack, bool) {
	if output.IsEmpty() {
		return result, true
	}
	if !output.SameKind(result) || int64(output.Count)+int64(result.Count) > int64(output.MaxStack()) {
		return item.Stack{}, false
	}
	output.Count += result.Count
	return output, true
}

// tickCrafter 处理合成器的合成计划刻：按 9 个输入槽匹配 3×3 配方，成功时消耗
// 每个参与槽位的原料并把产物放入输出槽。
//
// 语义：
//   - 禁用槽位不参与配方匹配，也不会被消耗；
//   - 输出槽放不下产物（已有其它物品或已满）时本次不合成、不消耗、不掉落；
//   - 配方不匹配时什么都不做；计划刻等待期间断电则本次合成取消。
func (s *Server) tickCrafter(w *world.World, dim world.Dimension, pos [3]int) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.containerTransferMu.Lock()
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container == nil || container.crafter == nil {
		s.containerTransferMu.Unlock()
		return
	}
	state := container.crafter
	state.mu.Lock()
	powered, disabled := state.powered, state.disabled
	state.mu.Unlock()
	if !powered {
		s.containerTransferMu.Unlock()
		return
	}
	// 坐标处必须是合成器（方块可能已被替换）。
	if name, ok := s.blockNameOf(w.BlockAtNoLoad(pos[0], pos[1], pos[2])); !ok || name != crafterBlockName {
		s.containerTransferMu.Unlock()
		return
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		s.containerTransferMu.Unlock()
		slog.Debug("无法读取合成器内容", "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
		return
	}
	var inputsBuf [crafterInputSlots]item.Stack
	inputs := inputsBuf[:]
	windowOpen := false
	container.mu.Lock()
	if !container.closed && len(container.slots) == crafterInputSlots {
		copy(inputs, container.slots)
		windowOpen = true
	}
	container.mu.Unlock()
	if !windowOpen {
		for i := range inputs {
			if i < len(entity.Items) {
				inputs[i] = stackFromContainer(entity.Items[i])
			}
		}
	}
	var gridBuf [crafterInputSlots]item.Stack
	grid := gridBuf[:]
	for i := range inputs {
		if disabled&(uint16(1)<<uint(i)) == 0 {
			grid[i] = inputs[i]
		}
	}
	result := craftingResultOfGridWithServer(s, grid, crafterWidth)
	if result.IsEmpty() {
		s.containerTransferMu.Unlock()
		return
	}
	output := item.Empty()
	if len(entity.Items) > crafterOutputSlot {
		output = stackFromContainer(entity.Items[crafterOutputSlot])
	}
	merged, ok := crafterOutputWith(output, result)
	if !ok {
		s.containerTransferMu.Unlock()
		return
	}
	consumeCraftingGrid(grid)
	items := make([]world.ContainerItem, crafterSlots)
	var newInputs [crafterInputSlots]item.Stack
	for i := 0; i < crafterInputSlots; i++ {
		stack := grid[i]
		if disabled&(uint16(1)<<uint(i)) != 0 {
			stack = inputs[i] // 禁用槽位不消耗
		}
		newInputs[i] = stack
		items[i] = containerItemFromStack(stack)
	}
	items[crafterOutputSlot] = containerItemFromStack(merged)
	entity.Items = items
	if entity.TypeID == 0 {
		entity.TypeID = crafterBlockEntityTypeID()
	}
	type slotUpdate struct {
		index int
		prev  item.Stack
		stack item.Stack
	}
	var updatesBuf [crafterInputSlots]slotUpdate
	updates := updatesBuf[:0]
	if windowOpen {
		container.mu.Lock()
		if !container.closed && len(container.slots) == crafterInputSlots {
			for i := 0; i < crafterInputSlots; i++ {
				prev := container.slots[i]
				next := newInputs[i]
				if !prev.Equal(next) {
					container.slots[i] = next
					updates = append(updates, slotUpdate{index: i, prev: prev, stack: next})
				}
			}
		}
		container.mu.Unlock()
	}
	if err := w.SetBlockEntity(pos[0], pos[1], pos[2], entity); err != nil {
		if len(updates) > 0 {
			container.mu.Lock()
			if !container.closed && len(container.slots) == crafterInputSlots {
				for _, u := range updates {
					container.slots[u.index] = u.prev
				}
			}
			container.mu.Unlock()
			updates = nil
		}
		slog.Error("保存合成器内容失败", "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
	}
	s.containerTransferMu.Unlock()
	for _, u := range updates {
		s.broadcastContainerSlot(container, u.index, u.stack, nil)
	}
}

// dropCrafterContents 把合成器的 9 个输入槽与输出槽内容掉落到世界并清除方块
// 实体（合成器被破坏时由 blocks.go 的 playerBreakHooks 调用）。
//
// 原版 BaseContainerBlockEntity.preRemoveSideEffects → Containers.dropContents
// 在方块被移除时把方块实体的全部槽位（CrafterBlockEntity 共 10 个：9 输入 +
// 输出）掉落到方块中心，且不区分游戏模式（创造模式破坏容器同样掉出内容），
// 因此这里不做游戏模式/doTileDrops 门控——与 containers.go 的
// dropContainerContents 一致。空合成器（方块实体不存在或全部槽位为空）不掉出
// 任何物品。槽位先读出再删除方块实体，掉落只发生一次，不复制也不丢失内容。
func (s *Server) dropCrafterContents(dim world.Dimension, x, y, z int) {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.containerTransferMu.Lock()
	var droppedBuf [crafterSlots]item.Stack
	dropped := droppedBuf[:0]
	var viewersBuf [8]*session
	viewers := viewersBuf[:0]
	hasActive := false
	s.containerMu.Lock()
	if container := s.containers[key]; container != nil && container.crafter != nil {
		delete(s.containers, key)
		container.mu.Lock()
		container.closed = true
		hasActive = len(container.slots) > 0
		for _, slot := range container.slots {
			if !slot.IsEmpty() {
				dropped = append(dropped, slot)
			}
		}
		for viewer := range container.viewers {
			viewers = append(viewers, viewer)
		}
		clear(container.viewers)
		container.mu.Unlock()
	}
	s.containerMu.Unlock()
	w := s.worldFor(dim)
	if w != nil {
		if entity, err := w.BlockEntityAt(x, y, z); err != nil {
			slog.Error("读取合成器内容失败", "x", x, "y", y, "z", z, "error", err)
		} else if !hasActive {
			for _, slot := range entity.Items {
				if !slot.IsEmpty() {
					dropped = append(dropped, stackFromContainer(slot))
				}
			}
		} else if len(entity.Items) > crafterOutputSlot && !entity.Items[crafterOutputSlot].IsEmpty() {
			// 打开中的合成器窗口只持有 9 个输入槽，输出槽仍保存在方块实体中。
			dropped = append(dropped, stackFromContainer(entity.Items[crafterOutputSlot]))
		}
		if err := w.RemoveBlockEntity(x, y, z); err != nil {
			slog.Error("清除合成器方块实体失败", "x", x, "y", y, "z", z, "error", err)
		}
	}
	s.containerTransferMu.Unlock()
	for _, viewer := range viewers {
		viewer.setConnContainer(nil)
		viewer.tryWrite(protocol.EncodeContainerClose(viewer.windowID))
	}
	for _, stack := range dropped {
		s.spawnContainerDrop(dim, stack, x, y, z)
	}
}

// clearCrafterRuntimeState 删除坐标处的合成器运行时状态（禁用槽位/上电沿锁存）。
// 只删除承载合成器状态的那条记录；容器窗口状态（container.crafter 为 nil）
// 不受影响。
func (s *Server) clearCrafterRuntimeState(dim world.Dimension, pos [3]int) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.containerMu.Lock()
	var viewersBuf [8]*session
	viewers := viewersBuf[:0]
	if container := s.containers[key]; container != nil && container.crafter != nil {
		delete(s.containers, key)
		container.mu.Lock()
		container.closed = true
		for viewer := range container.viewers {
			viewers = append(viewers, viewer)
		}
		clear(container.viewers)
		container.mu.Unlock()
	}
	s.containerMu.Unlock()
	for _, viewer := range viewers {
		viewer.setConnContainer(nil)
		viewer.tryWrite(protocol.EncodeContainerClose(viewer.windowID))
	}
}

// crafterMenuTypeID 返回合成器窗口菜单类型 ID（minecraft:crafter_3x3）。
var crafterMenuTypeID = sync.OnceValue(func() int32 {
	id, _ := registry.StaticEntryID("minecraft:menu", "minecraft:crafter_3x3")
	return id
})

// openCrafter 打开坐标 (x, y, z) 处的合成器窗口，同步 9 个输入槽与禁用槽位属性。
func (s *Server) openCrafter(player *session, x, y, z int) {
	menuType := crafterMenuTypeID()
	if menuType == 0 {
		return
	}
	s.closeAllWindows(player)
	dim := player.dimensionID()
	pos := [3]int{x, y, z}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	def := &containerDef{
		BlockEntityTypeID: crafterBlockEntityTypeID(),
		MenuType:          menuType,
		Slots:             crafterInputSlots,
		Title:             "Crafter",
	}
	key := containerKey{dim: dim, x: x, y: y, z: z}
	// 与 tickCrafter/漏斗搬运/closeContainer 串行化，防止打开窗口时读到过期块实体快照。
	s.containerTransferMu.Lock()
	s.containerMu.Lock()
	container := s.containers[key]
	if container == nil || container.crafter == nil {
		container = &containerState{
			dim:     dim,
			pos:     pos,
			def:     def,
			crafter: &crafterState{},
			viewers: make(map[*session]struct{}),
		}
		s.containers[key] = container
	}
	s.containerMu.Unlock()

	container.mu.Lock()
	container.def = def
	container.closed = false
	if len(container.slots) != crafterInputSlots {
		items := make([]item.Stack, crafterInputSlots)
		s.f33ContLoadContainerItems(w, pos, items)
		container.slots = items
	}
	container.viewers[player] = struct{}{}
	container.mu.Unlock()
	s.containerTransferMu.Unlock()

	player.setConnContainer(container)
	player.windowID = player.nextWindowID()
	player.windowState = 0
	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, def.Title)); err != nil {
		s.closeContainer(player, false)
		return
	}
	s.sendContainerContent(player, container)
	s.sendCrafterProperties(player, container)
}

// sendCrafterProperties 向合成器观察者下发 9 个输入槽的禁用状态（0=启用，1=禁用）
// 与触发属性（索引 9）。
func (s *Server) sendCrafterProperties(player *session, container *containerState) {
	if container == nil || container.crafter == nil {
		return
	}
	container.crafter.mu.Lock()
	disabled := container.crafter.disabled
	powered := container.crafter.powered
	container.crafter.mu.Unlock()
	for slot := 0; slot < crafterInputSlots; slot++ {
		var val int16
		if disabled&(uint16(1)<<uint(slot)) != 0 {
			val = 1
		}
		player.tryWrite(protocol.EncodeSetContainerProperty(player.windowID, int16(slot), val))
	}
	var trig int16
	if powered {
		trig = 1
	}
	player.tryWrite(protocol.EncodeSetContainerProperty(player.windowID, crafterOutputSlot, trig))
}

// flushCrafter 把合成器窗口的 9 个输入槽写回方块实体，同时保留输出槽（槽位 9）。
func (s *Server) flushCrafter(container *containerState) {
	s.flushCrafterState(container, false)
}

// flushCrafterState 在 containerTransferMu 下把活跃合成器窗口的 9 个输入槽
// 同步到方块实体（保留输出槽 9），仅在输入槽确实变化时写入；clearSlots 为
// true 时在同一临界区内清空窗口槽位副本（仅保留运行时状态）。
func (s *Server) flushCrafterState(container *containerState, clearSlots bool) {
	if container == nil || container.crafter == nil {
		return
	}
	w := s.worldFor(container.dim)
	s.containerTransferMu.Lock()
	defer s.containerTransferMu.Unlock()
	container.mu.Lock()
	if container.closed || len(container.slots) != crafterInputSlots {
		if clearSlots {
			container.slots = nil
			container.def = nil
		}
		container.mu.Unlock()
		return
	}
	var inputs [crafterInputSlots]item.Stack
	copy(inputs[:], container.slots)
	pos := container.pos
	if clearSlots {
		container.slots = nil
		container.def = nil
	}
	container.mu.Unlock()
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return
	}
	changed := false
	var itemsBuf [crafterSlots]world.ContainerItem
	for i := 0; i < crafterInputSlots; i++ {
		existing := item.Empty()
		if i < len(entity.Items) {
			existing = stackFromContainer(entity.Items[i])
		}
		if !existing.Equal(inputs[i]) {
			changed = true
		}
		itemsBuf[i] = containerItemFromStack(inputs[i])
	}
	if !changed {
		return
	}
	if len(entity.Items) > crafterOutputSlot {
		itemsBuf[crafterOutputSlot] = entity.Items[crafterOutputSlot]
	}
	if entity.TypeID == 0 {
		entity.TypeID = crafterBlockEntityTypeID()
	}
	items := make([]world.ContainerItem, crafterSlots)
	copy(items, itemsBuf[:])
	entity.Items = items
	if err := w.SetBlockEntity(pos[0], pos[1], pos[2], entity); err != nil {
		slog.Error("写回合成器窗口内容失败", "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
	}
}

// setCrafterSlotStateFromWindow 处理客户端发来的 Set Slot State（0x13）：
// 校验当前打开的合成器窗口与槽位范围，禁用槽位时按原版规则要求槽位为空，
// 更新 crafterState.disabled 位掩码并向所有观察者广播 Container Set Data。
func (s *Server) setCrafterSlotStateFromWindow(player *session, slotID, windowID int32, active bool) {
	if player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if slotID < 0 || slotID >= crafterInputSlots {
		return
	}
	if windowID != int32(player.windowID) {
		return
	}
	container := player.connContainer()
	if container == nil || container.crafter == nil {
		return
	}
	container.mu.Lock()
	if container.closed {
		container.mu.Unlock()
		return
	}
	dim, pos := container.dim, container.pos
	if player.dimensionID() != dim || !player.withinContainerReach(pos[0], pos[1], pos[2]) {
		container.mu.Unlock()
		s.closeContainer(player, true)
		return
	}
	if w := s.worldFor(dim); w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		container.mu.Unlock()
		s.closeContainer(player, true)
		return
	} else if blockName, ok := s.blockNameOf(w.BlockAtNoLoad(pos[0], pos[1], pos[2])); !ok || blockName != "minecraft:crafter" {
		container.mu.Unlock()
		s.closeContainer(player, true)
		return
	}
	// 原版 CrafterBlockEntity.setSlotState：非空槽位不能设为禁用。
	if !active && int(slotID) < len(container.slots) && !container.slots[slotID].IsEmpty() {
		container.mu.Unlock()
		return
	}
	var viewersBuf [8]*session
	viewers := viewersBuf[:0]
	if len(container.viewers) > len(viewersBuf) {
		viewers = make([]*session, 0, len(container.viewers))
	}
	for viewer := range container.viewers {
		viewers = append(viewers, viewer)
	}
	container.mu.Unlock()

	if !s.setCrafterSlotDisabled(dim, pos, int(slotID), !active) {
		return
	}
	var propVal int16
	if !active {
		propVal = 1
	}
	for _, viewer := range viewers {
		viewer.tryWrite(protocol.EncodeSetContainerProperty(viewer.windowID, int16(slotID), propVal))
	}
}

// applyRecipeResultComponents 把配方结果组件合并/应用到产物物品堆栈上。
// 保留目标堆栈已有但未在 comp 中覆盖的组件（兼容 crafting_transmute 继承场景）。
func applyRecipeResultComponents(stack item.Stack, comp *registry.ResultComponents) item.Stack {
	if comp == nil {
		return stack
	}
	if len(comp.StewEffects) > 0 {
		effects := make([]item.StewEffect, 0, len(comp.StewEffects))
		for _, effect := range comp.StewEffects {
			effects = append(effects, item.StewEffect{Effect: effect.Effect, Duration: effect.Duration})
		}
		stack = stack.WithSuspiciousStewEffects(effects)
	}
	if comp.CustomName != "" {
		stack.CustomName = comp.CustomName
	}
	if comp.HasDamage {
		stack.Damage = comp.Damage
	}
	if comp.HasRepairCost {
		stack.RepairCost = comp.RepairCost
	}
	if comp.PotionID > 0 {
		stack.PotionID = comp.PotionID
	}
	if comp.HasDyedColor {
		stack = stack.WithDyedColor(comp.DyedColor)
	}
	if comp.HasOminousBottleAmplifier {
		stack = stack.WithOminousBottleAmplifier(comp.OminousBottleAmplifier)
	}
	if comp.TrimMaterial != "" && comp.TrimPattern != "" {
		stack.TrimMaterial = comp.TrimMaterial
		stack.TrimPattern = comp.TrimPattern
	}
	for _, ench := range comp.Enchantments {
		stack = stack.WithEnchantment(ench.ID, ench.Level)
	}
	return stack
}

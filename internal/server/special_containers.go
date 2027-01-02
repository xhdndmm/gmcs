//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 特殊界面容器：讲台（Lectern）、织布机（Loom）与制图台（Cartography Table）。
//
// 槽位布局与规则对照 1.21.11 反编译的 LecternMenu / LoomMenu /
// CartographyTableMenu（菜单类型、按钮编号、数据槽、快速移动分支顺序）。
//
// 已知限制（记录于 docs/TODO.md）：
//   - 讲台不解析页面文本，只统计页数（成书看 written_book_content，书与笔看
//     writable_book_content）；页面渲染依赖客户端携带的组件。

// ---------- 公共辅助 ----------

// specialItemName 返回物品注册名。
func specialItemName(stack item.Stack) (string, bool) {
	return registry.ItemName(stack.ItemID)
}

// playerInventorySlot 把“标准玩家槽位区”的 0..35 下标映射到物品栏槽位
// （原版 addStandardInventorySlots：先 9..35 主背包，再 0..8 快捷栏）。
func playerInventorySlot(index int) int {
	return containerPlayerInvSlot(index)
}

// dyeColorByItemID caches itemID -> DyeColor ID (0..15).
var dyeColorByItemID = sync.OnceValue(func() map[int32]int32 {
	m := make(map[int32]int32, len(dyeColorNames))
	for id, name := range dyeColorNames {
		if itemID, err := registry.ItemID(name); err == nil {
			m[itemID] = int32(id)
		}
	}
	return m
})

// dyeColorOf 返回染料物品对应的 DyeColor ID（0–15）。
func dyeColorOf(stack item.Stack) (int32, bool) {
	if stack.IsEmpty() {
		return 0, false
	}
	color, ok := dyeColorByItemID()[stack.ItemID]
	return color, ok
}

// dyeColorNames 是 DyeColor ID → 染料物品名（顺序即注册表顺序）。
var dyeColorNames = [16]string{
	"minecraft:white_dye", "minecraft:orange_dye", "minecraft:magenta_dye", "minecraft:light_blue_dye",
	"minecraft:yellow_dye", "minecraft:lime_dye", "minecraft:pink_dye", "minecraft:gray_dye",
	"minecraft:light_gray_dye", "minecraft:cyan_dye", "minecraft:purple_dye", "minecraft:blue_dye",
	"minecraft:brown_dye", "minecraft:green_dye", "minecraft:red_dye", "minecraft:black_dye",
}

// isBannerItem 报告物品是否属于 minecraft:banners 标签。
func isBannerItem(stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
	_, ok := bannerItemIDSet()[stack.ItemID]
	return ok
}

var bannerItemIDSet = sync.OnceValue(func() map[int32]struct{} {
	entries := registry.SyncTagEntries("minecraft:item", "minecraft:banners")
	m := make(map[int32]struct{}, len(entries))
	for _, id := range entries {
		m[id] = struct{}{}
	}
	return m
})

var r2108PatternTagCache sync.Map // map[int32]string (empty string means not a pattern item)

// isPatternItem 返回旗帜图案物品提供的图案标签名。
func isPatternItem(stack item.Stack) (string, bool) {
	if stack.IsEmpty() {
		return "", false
	}
	if cached, ok := r2108PatternTagCache.Load(stack.ItemID); ok {
		tag := cached.(string)
		return tag, tag != ""
	}
	name, ok := specialItemName(stack)
	if !ok || len(name) <= len("_banner_pattern") || name[len(name)-len("_banner_pattern"):] != "_banner_pattern" {
		r2108PatternTagCache.Store(stack.ItemID, "")
		return "", false
	}
	short := name[len("minecraft:") : len(name)-len("_banner_pattern")]
	tag := "minecraft:pattern_item/" + short
	r2108PatternTagCache.Store(stack.ItemID, tag)
	return tag, true
}

// isLecternBook 报告物品是否属于 minecraft:lectern_books 标签。
func isLecternBook(stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
	_, ok := lecternBookItemIDSet()[stack.ItemID]
	return ok
}

var lecternBookItemIDSet = sync.OnceValue(func() map[int32]struct{} {
	entries := registry.SyncTagEntries("minecraft:item", "minecraft:lectern_books")
	m := make(map[int32]struct{}, len(entries))
	for _, id := range entries {
		m[id] = struct{}{}
	}
	return m
})

// lecternBookPages 返回讲台书籍的页数：成书取 written_book_content，书与笔取
// writable_book_content（原版 LecternBlockEntity.getPageCount 依次检查两种组件）。
// 组件缺失或损坏时按原版下限 1 页处理。
func lecternBookPages(book item.Stack) int32 {
	pages, ok := book.BookPageCount()
	if !ok || pages < 1 {
		return 1
	}
	return pages
}

// ---------- 讲台 ----------

const (
	lecternSlotBook       = 0
	lecternSlots          = 1
	lecternDataPage       = 0
	lecternButtonPrev     = 1
	lecternButtonNext     = 2
	lecternButtonTakeBook = 3
	lecternPageJumpStart  = 100
)

// lecternState 是一个打开的讲台窗口。
type lecternState struct {
	mu     sync.Mutex
	book   item.Stack
	page   int32 // 0 起
	pages  int32 // 总页数（至少 1）
	dim    world.Dimension
	pos    [3]int
	synced int32 // 最近一次同步给客户端的页码
}

// setBook 更新书与页数（页码按原版 clamp 到 [0, pages-1]）。
func (st *lecternState) setBook(book item.Stack) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.book = book
	st.pages = lecternBookPages(book)
	st.page = clampInt32(st.page, 0, st.pages-1)
	st.synced = st.page
}

// bookStack/pageInfo 返回当前书与页码。
func (st *lecternState) bookStack() item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.book
}

func (st *lecternState) pageInfo() (page, pages int32) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.page, st.pages
}

// setPage 设置页码并返回是否变化。
func (st *lecternState) setPage(page int32) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	page = clampInt32(page, 0, st.pages-1)
	if page == st.page {
		return false
	}
	st.page = page
	return true
}

// takePage 返回待同步的页码（未变化时 ok=false）。
func (st *lecternState) takePage() (int32, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.synced == st.page {
		return 0, false
	}
	st.synced = st.page
	return st.page, true
}

func (st *lecternState) removeBook() item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	book := st.book
	st.book = item.Empty()
	st.page = 0
	st.pages = 1
	st.synced = 0
	return book
}

func clampInt32(value, low, high int32) int32 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

// lecternSlotBacking 是讲台窗口的槽位访问层：只有 1 个只取不放的书槽。
type lecternSlotBacking struct {
	state *lecternState
}

func (b lecternSlotBacking) SlotCount() int { return lecternSlots }
func (b lecternSlotBacking) Get(int) item.Stack {
	return b.state.bookStack()
}
func (b lecternSlotBacking) Set(int, item.Stack) {}
func (b lecternSlotBacking) Supported(int) bool  { return false }
func (b lecternSlotBacking) CanPlace(int, item.Stack) bool {
	return false // 原版 LecternBlockEntity 的容器 setItem 为空操作
}

// openLectern 打开讲台窗口（右键已有书的讲台）。
func (s *Server) openLectern(player *session, x, y, z int) {
	s.closeAllWindows(player)
	dim := player.dimensionID()
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		return
	}
	state := &lecternState{dim: dim, pos: [3]int{x, y, z}}
	if len(entity.Items) > 0 {
		state.setBook(stackFromContainer(entity.Items[0]))
	}
	state.page = clampInt32(entity.LecternPage, 0, state.pages-1)
	// 打开时必须把当前页码同步给客户端（未变化也要发，客户端初始为 0）。
	state.synced = -1
	player.setLectern(state)
	menuType, ok := registry.StaticEntryID("minecraft:menu", "minecraft:lectern")
	if !ok {
		player.setLectern(nil)
		return
	}
	player.windowID = player.nextWindowID()
	player.windowState = 0
	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, "Lectern")); err != nil {
		player.setLectern(nil)
		return
	}
	s.sendLecternContent(player)
}

// sendLecternContent 下发书槽与页码数据槽。
func (s *Server) sendLecternContent(player *session) {
	state := player.getLectern()
	if state == nil {
		return
	}
	book := state.bookStack()
	var bookBuf [64]byte
	var cursorBuf [64]byte
	slots := [1][]byte{book.AppendSlot(bookBuf[:0])}
	if err := player.writePacket(protocol.EncodeContainerSetContent(
		player.windowID, player.windowState, slots[:], player.getCursor().AppendSlot(cursorBuf[:0]))); err != nil {
		return
	}
	if page, ok := state.takePage(); ok {
		player.tryWrite(protocol.EncodeSetContainerProperty(player.windowID, lecternDataPage, int16(page)))
	}
}

// closeLectern 关闭讲台窗口。书留在方块实体中；页码写回区块。
func (s *Server) closeLectern(player *session, sendClose bool) {
	state := player.getLectern()
	if state == nil {
		return
	}
	player.setLectern(nil)
	windowID := player.windowID
	s.releaseCursor(player)
	s.flushLectern(state)
	if sendClose {
		player.tryWrite(protocol.EncodeContainerClose(windowID))
	}
}

// flushLectern 把讲台书与页码写回方块实体。
func (s *Server) flushLectern(state *lecternState) {
	state.mu.Lock()
	dim, pos := state.dim, state.pos
	book := state.book
	page := state.page
	state.mu.Unlock()
	w := s.worldFor(dim)
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return
	}
	if book.IsEmpty() {
		entity.Items = nil
		entity.LecternPage = 0
	} else {
		entity.Items = []world.ContainerItem{containerItemFromStack(book)}
		entity.LecternPage = page
	}
	if err := w.SetBlockEntity(pos[0], pos[1], pos[2], entity); err != nil {
		return
	}
	// 书的变化由方块状态 has_book 反映（放置/取走时另行更新方块状态）。
}

// syncLecternWindowBook 在漏斗等非窗口路径改变讲台内容后，同步所有打开该
// 讲台的阅读窗口。原版 LecternMenu 直接读取 LecternBlockEntity 的实时内容；
// gmcs 的 lecternState 持有副本，不同步会让关闭/翻页时的 flushLectern 把旧书
// 写回方块实体（复制物品）或把已取出的书记回（物品丢失）。
func (s *Server) syncLecternWindowBook(dim world.Dimension, pos [3]int, book item.Stack) {
	var bookBuf [64]byte
	encodedBook := book.AppendSlot(bookBuf[:0])
	for _, player := range s.playerSnapshot() {
		state := player.getLectern()
		if state == nil {
			continue
		}
		state.mu.Lock()
		same := state.dim == dim && state.pos == pos
		state.mu.Unlock()
		if !same {
			continue
		}
		state.setBook(book)
		page, _ := state.pageInfo()
		player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, lecternSlotBook, encodedBook))
		player.tryWrite(protocol.EncodeSetContainerProperty(player.windowID, lecternDataPage, int16(page)))
	}
}

// handleLecternButton 处理讲台按钮（翻页/跳页/取书）。
func (s *Server) handleLecternButton(player *session, buttonID int32) {
	if player.isDead() {
		return
	}
	state := player.getLectern()
	if state == nil {
		return
	}
	if buttonID >= lecternPageJumpStart {
		if !s.lecternStillValid(player, state) {
			return
		}
		if state.setPage(buttonID - lecternPageJumpStart) {
			s.syncLecternPage(player, state)
		}
		return
	}
	page, pages := state.pageInfo()
	switch buttonID {
	case lecternButtonPrev:
		if !s.lecternStillValid(player, state) {
			return
		}
		if state.setPage(page - 1) {
			s.syncLecternPage(player, state)
		}
	case lecternButtonNext:
		if !s.lecternStillValid(player, state) {
			return
		}
		if state.setPage(page + 1) {
			s.syncLecternPage(player, state)
		}
	case lecternButtonTakeBook:
		// 原版 LecternMenu.clickMenuButton(BUTTON_TAKE_BOOK) 检查 player.mayBuild()
		// （生存/创造模式可取书，冒险/旁观模式禁止）；与命令方块所需的
		// canUseGameMasterBlocks（创造模式且具备 OP 权限）区分开。
		if !s.canTakeLecternBook(player) || !s.lecternStillValid(player, state) {
			return
		}
		_ = pages
		state.mu.Lock()
		dim, pos := state.dim, state.pos
		state.mu.Unlock()

		s.lecternMu.Lock()
		var book item.Stack
		if w := s.worldFor(dim); w != nil {
			if entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2]); err == nil && len(entity.Items) > 0 {
				book = stackFromContainer(entity.Items[0])
			}
		}
		_ = state.removeBook()
		if book.IsEmpty() {
			s.lecternMu.Unlock()
			var emptyBuf [8]byte
			player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, lecternSlotBook, item.Empty().AppendSlot(emptyBuf[:0])))
			s.syncLecternPage(player, state)
			return
		}
		s.setLecternBookState(player, state, false)
		s.flushLectern(state)
		s.lecternMu.Unlock()

		if remaining, changed := player.inventory.Add(book); remaining > 0 {
			left := book
			left.Count = remaining
			s.dropFromContainer(player, left)
		} else {
			var slotBuf [64]byte
			for _, slot := range changed {
				player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(slotBuf[:0])))
			}
		}
		s.syncLecternWindowBook(dim, pos, item.Empty())
	}
}

// syncLecternPage 把页码同步给客户端（数据槽 0）。
func (s *Server) syncLecternPage(player *session, state *lecternState) {
	if page, ok := state.takePage(); ok {
		player.tryWrite(protocol.EncodeSetContainerProperty(player.windowID, lecternDataPage, int16(page)))
	}
	s.flushLectern(state)
}

// setLecternBookState 设置讲台方块的 has_book 属性并广播。
func (s *Server) setLecternBookState(player *session, state *lecternState, hasBook bool) {
	state.mu.Lock()
	dim, pos := state.dim, state.pos
	state.mu.Unlock()
	s.setLecternBlockHasBook(dim, pos, hasBook)
}

// setLecternBlockHasBook 更新讲台方块状态（has_book），并播放开合音效。
func (s *Server) setLecternBlockHasBook(dim world.Dimension, pos [3]int, hasBook bool) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	name, ok := s.blockNameOf(current)
	if !ok || name != "minecraft:lectern" {
		return
	}
	has, ok := registry.LecternStateHasBook(current)
	if !ok || has == hasBook {
		return
	}
	target, ok := registry.LecternStateWithBook(current, hasBook)
	if !ok {
		return
	}
	if w.SetBlockLoaded(pos[0], pos[1], pos[2], target) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(target))
	}
}

// lecternAnalogSignal 实现原版 LecternBlockEntity.getRedstoneSignal：
// ratio = pages > 1 ? page/(pages-1) : 1；signal = floor(ratio*14) + (hasBook ? 1 : 0)。
func (s *Server) lecternAnalogSignal(w *world.World, pos [3]int) (int, bool) {
	name, ok := s.blockNameOf(s.blockIfLoaded(w, pos))
	if !ok || name != "minecraft:lectern" {
		return 0, false
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return 0, true
	}
	hasBook := len(entity.Items) > 0 && !entity.Items[0].IsEmpty()
	page, pages := int(entity.LecternPage), 1
	if hasBook {
		pages = int(lecternBookPages(stackFromContainer(entity.Items[0])))
	}
	ratio := 1.0
	if pages > 1 {
		ratio = math.Min(1, math.Max(0, float64(page)/float64(pages-1)))
	}
	signal := int(math.Floor(ratio*14)) + 1
	if !hasBook {
		signal = 0
	}
	return signal, true
}

// ---------- 织布机 ----------

const (
	loomBannerSlot  = 0
	loomDyeSlot     = 1
	loomPatternSlot = 2
	loomResultSlot  = 3
	loomSlots       = 40

	// loomMaxBannerLayers 是织布机允许的旗帜图案层数上限：已满 6 层的旗帜
	// 不再产出结果（原版依据：LoomMenu 在旗帜图案层数 ≥ 6 时清空结果槽，
	// 客户端也不再允许继续织入）。旗帜复制与盾牌装饰沿用同一上限，
	// 见 special_recipes.go。
	loomMaxBannerLayers = 6
)

// loomState 是一个打开的织布机窗口。
type loomState struct {
	mu      sync.Mutex
	banner  item.Stack
	dye     item.Stack
	pattern item.Stack
	// patterns 是当前可选图案（同步注册表 banner_pattern ID）。
	patterns []int32
	selected int32
	synced   int32
	dim      world.Dimension
	pos      [3]int
}

// patternByID 返回图案的注册名。
func patternByID(id int32) (string, bool) {
	names := registry.SyncEntryNames("minecraft:banner_pattern")
	if id < 0 || int(id) >= len(names) {
		return "", false
	}
	return names[id], true
}

// selectablePatterns 返回当前图案槽决定的可选图案列表
// （原版 LoomMenu#getSelectablePatterns：空槽 = no_item_required 标签，
// 否则为图案物品 provides_banner_patterns 指向的标签）。
func selectablePatterns(patternItem item.Stack) []int32 {
	if patternItem.IsEmpty() {
		return registry.SyncTagEntries("minecraft:banner_pattern", "minecraft:no_item_required")
	}
	tag, ok := isPatternItem(patternItem)
	if !ok {
		return nil
	}
	return registry.SyncTagEntries("minecraft:banner_pattern", tag)
}

// refresh 重新计算可选图案与结果（原版 slotsChanged）。
func (st *loomState) refresh() {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.banner.IsEmpty() || st.dye.IsEmpty() {
		st.patterns = nil
		st.selected = -1
		return
	}
	old := st.patterns
	oldSelected := st.selected
	valid := oldSelected >= 0 && int(oldSelected) < len(old)
	var previous int32 = -1
	if valid {
		previous = old[oldSelected]
	}
	st.patterns = selectablePatterns(st.pattern)
	switch {
	case len(st.patterns) == 1:
		st.selected = 0
	case !valid:
		st.selected = -1
	default:
		st.selected = -1
		for index, id := range st.patterns {
			if id == previous {
				st.selected = int32(index)
				break
			}
		}
	}
	if st.selected < 0 {
		return
	}
	if layers, ok := st.banner.BannerLayerCount(); !ok || layers >= loomMaxBannerLayers {
		st.selected = -1
	}
}

// result 返回当前结果槽内容。
func (st *loomState) result() item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	// selected 必须同时满足上下界：状态失步（例如以后的代码遗漏 refresh）时
	// 宁可返回空结果，也不能因下标越界 panic 掉整个服务器。
	if st.banner.IsEmpty() || st.dye.IsEmpty() || st.selected < 0 || int(st.selected) >= len(st.patterns) {
		return item.Empty()
	}
	pattern, ok := patternByID(st.patterns[st.selected])
	if !ok {
		return item.Empty()
	}
	color, ok := dyeColorOf(st.dye)
	if !ok {
		return item.Empty()
	}
	layers, ok := st.banner.BannerLayers()
	if !ok || len(layers) >= loomMaxBannerLayers {
		return item.Empty()
	}
	result := st.banner
	result.Count = 1
	layers = append(layers, item.BannerLayer{Pattern: pattern, Color: color})
	return result.WithBannerLayers(layers)
}

// setInput 更新输入槽并刷新（banner=0、dye=1、pattern=2）。
func (st *loomState) setInput(slot int, stack item.Stack) {
	st.mu.Lock()
	switch slot {
	case loomBannerSlot:
		st.banner = stack
	case loomDyeSlot:
		st.dye = stack
	case loomPatternSlot:
		st.pattern = stack
	}
	st.mu.Unlock()
	st.refresh()
}

func (st *loomState) input(slot int) item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	switch slot {
	case loomBannerSlot:
		return st.banner
	case loomDyeSlot:
		return st.dye
	default:
		return st.pattern
	}
}

// takeInputs atomically returns and clears all three loom input slots.
func (st *loomState) takeInputs() [3]item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	inputs := [3]item.Stack{st.banner, st.dye, st.pattern}
	st.banner = item.Empty()
	st.dye = item.Empty()
	st.pattern = item.Empty()
	st.patterns = nil
	st.selected = -1
	return inputs
}

// selection 返回待同步的选中下标（原版 DataSlot 0）。
func (st *loomState) selection() (int32, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.synced == st.selected {
		return 0, false
	}
	st.synced = st.selected
	return st.selected, true
}

// selectPattern 处理按钮点击（下标 = 列表中位置）。
func (st *loomState) selectPattern(index int32) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if index < 0 || int(index) >= len(st.patterns) {
		return false
	}
	st.selected = index
	return true
}

// consume 消耗一次合成（banner 1、dye 1、图案 1）。
func (st *loomState) consume() {
	st.mu.Lock()
	consumeOne := func(stack *item.Stack) {
		if stack.IsEmpty() {
			return
		}
		stack.Count--
		if stack.Count <= 0 {
			*stack = item.Empty()
		}
	}
	consumeOne(&st.banner)
	consumeOne(&st.dye)
	consumeOne(&st.pattern)
	st.mu.Unlock()
	st.refresh()
}

// loomSlotBacking 是织布机窗口的槽位访问层。
type loomSlotBacking struct {
	player *session
	state  *loomState
}

func (b loomSlotBacking) SlotCount() int { return loomSlots }
func (b loomSlotBacking) Get(index int) item.Stack {
	if index < 0 || index >= loomSlots {
		return item.Empty()
	}
	switch {
	case index < loomResultSlot:
		return b.state.input(index)
	case index == loomResultSlot:
		return b.state.result()
	default:
		return b.player.inventory.Get(playerInventorySlot(index - loomResultSlot - 1))
	}
}
func (b loomSlotBacking) Set(index int, stack item.Stack) {
	if index < 0 || index >= loomSlots {
		return
	}
	switch {
	case index < loomResultSlot:
		b.state.setInput(index, stack)
	case index == loomResultSlot:
	default:
		b.player.inventory.Set(playerInventorySlot(index-loomResultSlot-1), stack)
	}
}
func (b loomSlotBacking) Supported(index int) bool { return index != loomResultSlot }

// CanPlace 实现原版 loom 槽位限制。
func (b loomSlotBacking) CanPlace(slot int, stack item.Stack) bool {
	switch slot {
	case loomBannerSlot:
		return isBannerItem(stack)
	case loomDyeSlot:
		_, ok := dyeColorOf(stack)
		return ok
	case loomPatternSlot:
		_, ok := isPatternItem(stack)
		return ok
	}
	return true
}

// openLoom 打开织布机窗口。
func (s *Server) openLoom(player *session, x, y, z int) {
	s.closeAllWindows(player)
	state := &loomState{selected: -1, synced: -1, dim: player.dimensionID(), pos: [3]int{x, y, z}}
	player.setLoom(state)
	menuType, ok := registry.StaticEntryID("minecraft:menu", "minecraft:loom")
	if !ok {
		player.setLoom(nil)
		return
	}
	player.windowID = player.nextWindowID()
	player.windowState = 0
	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, "Loom")); err != nil {
		player.setLoom(nil)
		return
	}
	s.sendLoomContent(player)
}

// r2108EncodeContainerContentPacket encodes a ContainerSetContent packet using the shared slot scratch pool.
func r2108EncodeContainerContentPacket(windowID, windowState int32, backing slotBacking, cursor item.Stack) []byte {
	n := backing.SlotCount()
	sc := r2010AcquireSlotEncodeScratch(n)
	for i := 0; i < n; i++ {
		start := len(sc.buf)
		sc.buf = backing.Get(i).AppendSlot(sc.buf)
		sc.ranges[i] = [2]int{start, len(sc.buf)}
	}
	cursorStart := len(sc.buf)
	sc.buf = cursor.AppendSlot(sc.buf)
	carried := sc.buf[cursorStart:]
	for i, r := range sc.ranges {
		sc.slots[i] = sc.buf[r[0]:r[1]]
	}
	pkt := protocol.EncodeContainerSetContent(windowID, windowState, sc.slots, carried)
	r2010ReleaseSlotEncodeScratch(sc)
	return pkt
}

func (s *Server) sendLoomContent(player *session) {
	state := player.getLoom()
	if state == nil {
		return
	}
	backing := loomSlotBacking{player: player, state: state}
	_ = player.writePacket(r2108EncodeContainerContentPacket(player.windowID, player.windowState, backing, player.getCursor()))
	s.syncLoomSelection(player, state)
}

func (s *Server) syncLoomSelection(player *session, state *loomState) {
	if index, ok := state.selection(); ok {
		player.tryWrite(protocol.EncodeSetContainerProperty(player.windowID, 0, int16(index)))
	}
}

// closeLoom 关闭织布机窗口：三个输入槽归还背包（放不下则掉落）。
func (s *Server) closeLoom(player *session, sendClose bool) {
	state := player.getLoom()
	if state == nil {
		return
	}
	windowID := player.windowID
	s.releaseCursor(player)
	inputs := state.takeInputs()
	var slotBuf [64]byte
	for _, stack := range inputs {
		if !stack.IsEmpty() {
			remaining, changed := player.inventory.Add(stack)
			for _, index := range changed {
				player.tryWrite(protocol.EncodeSetPlayerInventory(int32(index), player.inventory.Get(index).AppendSlot(slotBuf[:0])))
			}
			if remaining > 0 {
				left := stack
				left.Count = remaining
				s.dropFromContainer(player, left)
			}
		}
	}
	// 输入归还完成后再清空窗口状态：外部以 getLoom()==nil 作为关闭完成
	// 的同步点，先清空会让调用方在物品入包前观察到空库存。
	player.setLoom(nil)
	if sendClose {
		player.tryWrite(protocol.EncodeContainerClose(windowID))
	}
}

// handleLoomButton 处理图案选择按钮。
func (s *Server) handleLoomButton(player *session, buttonID int32) {
	if player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	state := player.getLoom()
	if state == nil {
		return
	}
	if !s.loomStillValid(player, state) {
		s.closeLoom(player, true)
		return
	}
	if !state.selectPattern(buttonID) {
		return
	}
	s.syncLoomSelection(player, state)
	s.refreshLoomResult(player, state)
}

// refreshLoomResult 把结果槽内容发送给客户端。
func (s *Server) refreshLoomResult(player *session, state *loomState) {
	player.windowState++
	result := state.result()
	var slotBuf [64]byte
	player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, loomResultSlot, result.AppendSlot(slotBuf[:0])))
}

// loomResultClick 处理结果槽点击（取走产物并消耗输入）。
func (s *Server) loomResultClick(player *session, b loomSlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	moveResult := func() bool {
		result := b.state.result()
		if result.IsEmpty() {
			return false
		}
		if !quickMoveAreaWhole(b, working, result, loomResultSlot+1, loomSlots, true) {
			return false
		}
		b.state.consume()
		syncLoomInputs(working, b.state)
		return true
	}
	switch click.Mode {
	case protocol.ClickModePickup:
		result := b.state.result()
		if result.IsEmpty() {
			return cursor
		}
		switch {
		case cursor.IsEmpty():
			cursor = result
		case cursor.ItemID == result.ItemID && int64(cursor.Count)+int64(result.Count) <= int64(cursor.MaxStack()) && cursor.SameKind(result):
			cursor.Count += result.Count
		default:
			return cursor
		}
		b.state.consume()
		syncLoomInputs(working, b.state)
		return cursor
	case protocol.ClickModeQuickMove:
		for i := 0; i < 64; i++ {
			if !moveResult() {
				break
			}
		}
		return cursor
	case protocol.ClickModeThrow:
		result := b.state.result()
		if !result.IsEmpty() {
			b.state.consume()
			syncLoomInputs(working, b.state)
			s.dropFromContainer(player, result)
		}
		return cursor
	}
	return cursor
}

// syncLoomInputs 把消耗后的输入槽写回工作副本。
func syncLoomInputs(working []item.Stack, state *loomState) {
	for slot := 0; slot < loomResultSlot; slot++ {
		working[slot] = state.input(slot)
	}
}

// syncCartographyInputs 把消耗后的输入槽写回工作副本。
func syncCartographyInputs(working []item.Stack, state *cartographyState) {
	for slot := 0; slot < cartographyResultSlot; slot++ {
		working[slot] = state.input(slot)
	}
}

// ---------- 制图台 ----------

const (
	cartographyMapSlot      = 0
	cartographyAdditionSlot = 1
	cartographyResultSlot   = 2
	cartographySlots        = 39
)

// cartographyState 是一个打开的制图台窗口。
type cartographyState struct {
	mu       sync.Mutex
	mapItem  item.Stack
	addition item.Stack
	dim      world.Dimension
	pos      [3]int
	server   *Server
}

// mapDataSnapshot 返回当前地图输入的缩放与锁定状态。调用方必须持有 st.mu；
// 地图数据不存在或窗口未绑定服务器时 ok=false。
func (st *cartographyState) mapDataSnapshot() (scale int32, locked, ok bool) {
	id, hasID := st.mapItem.MapID()
	if !hasID || st.server == nil {
		return 0, false, false
	}
	st.server.mapMu.Lock()
	state := st.server.maps[id]
	if state == nil {
		st.server.mapMu.Unlock()
		return 0, false, false
	}
	scale = clampMapScale(state.Scale)
	locked = state.Locked
	st.server.mapMu.Unlock()
	return scale, locked, true
}

// cartographyResult 返回制图台结果（对照 CartographyTableMenu.setupResultSlot）：
//   - 纸：地图缩放（map_post_processing = SCALE），要求地图未锁定且
//     scale < mapMaxScale；
//   - 玻璃板：地图锁定（map_post_processing = LOCK），要求地图未锁定；
//   - 空地图：复制地图（数量 2）。
//
// 原版只看 filled_map 物品，并要求 MapItem.getSavedData 非空；仅携带
// map_id 组件的其它物品（例如用命令改出的纸）不能进入地图分支，克隆
// 同样要求地图数据存在。克隆不修改地图数据，结果与输入共享同一 MapID。
type r2108CartographyItemIDs struct {
	filledMap int32
	paper     int32
	glassPane int32
	emptyMap  int32
}

var r2108CartographyIDs = sync.OnceValue(func() r2108CartographyItemIDs {
	filledMap, _ := registry.ItemID("minecraft:filled_map")
	paper, _ := registry.ItemID("minecraft:paper")
	glassPane, _ := registry.ItemID("minecraft:glass_pane")
	emptyMap, _ := registry.ItemID("minecraft:map")
	return r2108CartographyItemIDs{
		filledMap: filledMap,
		paper:     paper,
		glassPane: glassPane,
		emptyMap:  emptyMap,
	}
})

func (st *cartographyState) result() item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.mapItem.IsEmpty() || st.addition.IsEmpty() {
		return item.Empty()
	}
	ids := r2108CartographyIDs()
	if ids.filledMap == 0 || st.mapItem.ItemID != ids.filledMap {
		return item.Empty()
	}
	if _, ok := st.mapItem.MapID(); !ok {
		return item.Empty()
	}
	additionID := st.addition.ItemID
	if additionID != ids.paper && additionID != ids.glassPane && additionID != ids.emptyMap {
		return item.Empty()
	}
	scale, locked, ok := st.mapDataSnapshot()
	if !ok {
		return item.Empty()
	}
	switch additionID {
	case ids.paper:
		if locked || scale >= mapMaxScale {
			return item.Empty()
		}
		result := st.mapItem
		result.Count = 1
		return result.WithMapPostProcessing(1) // SCALE
	case ids.glassPane:
		if locked {
			return item.Empty()
		}
		result := st.mapItem
		result.Count = 1
		return result.WithMapPostProcessing(0) // LOCK
	case ids.emptyMap:
		// 克隆只复制物品引用（同一 MapID），不创建或复制 MapState。
		result := st.mapItem
		result.Count = 2
		return result
	}
	return item.Empty()
}

func (st *cartographyState) setInput(slot int, stack item.Stack) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if slot == cartographyMapSlot {
		st.mapItem = stack
	} else if slot == cartographyAdditionSlot {
		st.addition = stack
	}
}

func (st *cartographyState) input(slot int) item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	if slot == cartographyMapSlot {
		return st.mapItem
	}
	return st.addition
}

// takeInputs atomically returns and clears both cartography input slots.
func (st *cartographyState) takeInputs() [2]item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	inputs := [2]item.Stack{st.mapItem, st.addition}
	st.mapItem = item.Empty()
	st.addition = item.Empty()
	return inputs
}

func (st *cartographyState) consume() {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, stack := range []*item.Stack{&st.mapItem, &st.addition} {
		if stack.IsEmpty() {
			continue
		}
		stack.Count--
		if stack.Count <= 0 {
			*stack = item.Empty()
		}
	}
}

type cartographySlotBacking struct {
	player *session
	state  *cartographyState
}

func (b cartographySlotBacking) SlotCount() int { return cartographySlots }
func (b cartographySlotBacking) Get(index int) item.Stack {
	if index < 0 || index >= cartographySlots {
		return item.Empty()
	}
	switch {
	case index < cartographyResultSlot:
		return b.state.input(index)
	case index == cartographyResultSlot:
		return b.state.result()
	default:
		return b.player.inventory.Get(playerInventorySlot(index - cartographyResultSlot - 1))
	}
}
func (b cartographySlotBacking) Set(index int, stack item.Stack) {
	if index < 0 || index >= cartographySlots {
		return
	}
	switch {
	case index < cartographyResultSlot:
		b.state.setInput(index, stack)
	case index == cartographyResultSlot:
	default:
		b.player.inventory.Set(playerInventorySlot(index-cartographyResultSlot-1), stack)
	}
}
func (b cartographySlotBacking) Supported(index int) bool { return index != cartographyResultSlot }

func (b cartographySlotBacking) CanPlace(slot int, stack item.Stack) bool {
	if stack.IsEmpty() {
		return true
	}
	ids := r2108CartographyIDs()
	switch slot {
	case cartographyMapSlot:
		// 原版地图槽只接受 filled_map，且结果需要 map_id。
		if ids.filledMap == 0 || stack.ItemID != ids.filledMap {
			return false
		}
		_, ok := stack.MapID()
		return ok
	case cartographyAdditionSlot:
		id := stack.ItemID
		return id != 0 && (id == ids.paper || id == ids.emptyMap || id == ids.glassPane)
	}
	return true
}

// openCartography 打开制图台窗口。
func (s *Server) openCartography(player *session, x, y, z int) {
	s.closeAllWindows(player)
	state := &cartographyState{server: s, dim: player.dimensionID(), pos: [3]int{x, y, z}}
	player.setCartography(state)
	menuType, ok := registry.StaticEntryID("minecraft:menu", "minecraft:cartography_table")
	if !ok {
		player.setCartography(nil)
		return
	}
	player.windowID = player.nextWindowID()
	player.windowState = 0
	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, "Cartography Table")); err != nil {
		player.setCartography(nil)
		return
	}
	s.sendCartographyContent(player)
}

func (s *Server) sendCartographyContent(player *session) {
	state := player.getCartography()
	if state == nil {
		return
	}
	backing := cartographySlotBacking{player: player, state: state}
	_ = player.writePacket(r2108EncodeContainerContentPacket(player.windowID, player.windowState, backing, player.getCursor()))
}

// closeCartography 关闭制图台窗口：输入槽归还背包。
func (s *Server) closeCartography(player *session, sendClose bool) {
	state := player.getCartography()
	if state == nil {
		return
	}
	player.setCartography(nil)
	windowID := player.windowID
	s.releaseCursor(player)
	inputs := state.takeInputs()
	var slotBuf [64]byte
	for _, stack := range inputs {
		if !stack.IsEmpty() {
			remaining, changed := player.inventory.Add(stack)
			for _, index := range changed {
				player.tryWrite(protocol.EncodeSetPlayerInventory(int32(index), player.inventory.Get(index).AppendSlot(slotBuf[:0])))
			}
			if remaining > 0 {
				left := stack
				left.Count = remaining
				s.dropFromContainer(player, left)
			}
		}
	}
	if sendClose {
		player.tryWrite(protocol.EncodeContainerClose(windowID))
	}
}

// cartographyResultClick 处理结果槽点击。
func (s *Server) cartographyResultClick(player *session, b cartographySlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	moveResult := func() bool {
		result := b.state.result()
		if result.IsEmpty() {
			return false
		}
		cleaned, flag, hasFlag := stripMapPostProcessing(result)
		// 统一使用剥离组件后的副本实放（quickMoveAreaWhole 仅整栈成功时写回），
		// 成功后再提交地图缩放/锁定与广播。
		if !quickMoveAreaWhole(b, working, cleaned, cartographyResultSlot+1, cartographySlots, true) {
			return false
		}
		b.state.consume()
		syncCartographyInputs(working, b.state)
		if hasFlag {
			if id, ok := result.MapID(); ok {
				s.commitMapPostProcessing(player, id, flag, cleaned)
			}
		}
		return true
	}
	switch click.Mode {
	case protocol.ClickModePickup:
		result := b.state.result()
		if result.IsEmpty() {
			return cursor
		}
		cleaned, flag, hasFlag := stripMapPostProcessing(result)
		switch {
		case cursor.IsEmpty():
			cursor = cleaned
		case cursor.ItemID == cleaned.ItemID && int64(cursor.Count)+int64(cleaned.Count) <= int64(cursor.MaxStack()) && cursor.SameKind(cleaned):
			cursor.Count += cleaned.Count
		default:
			return cursor
		}
		b.state.consume()
		syncCartographyInputs(working, b.state)
		if hasFlag {
			if id, ok := result.MapID(); ok {
				s.commitMapPostProcessing(player, id, flag, cleaned)
			}
		}
		return cursor
	case protocol.ClickModeQuickMove:
		for i := 0; i < 64; i++ {
			if !moveResult() {
				break
			}
		}
		return cursor
	case protocol.ClickModeThrow:
		result := b.state.result()
		if !result.IsEmpty() {
			cleaned, flag, hasFlag := stripMapPostProcessing(result)
			b.state.consume()
			syncCartographyInputs(working, b.state)
			if hasFlag {
				if id, ok := result.MapID(); ok {
					s.commitMapPostProcessing(player, id, flag, cleaned)
				}
			}
			s.dropFromContainer(player, cleaned)
		}
		return cursor
	}
	return cursor
}

// closeAllWindows 关闭玩家当前可能打开的全部窗口（打开新窗口前调用）。
func (s *Server) closeAllWindows(player *session) {
	if player.connContainer() != nil {
		s.closeContainer(player, false)
	}
	if player.getOpenCraft() != nil {
		s.closeCrafting(player, false)
	}
	if player.getStonecutter() != nil {
		s.closeStonecutter(player, false)
	}
	if player.getSmithing() != nil {
		s.closeSmithing(player, false)
	}
	if player.getAnvil() != nil {
		s.closeAnvil(player, false)
	}
	if player.getGrindstone() != nil {
		s.closeGrindstone(player, false)
	}
	if player.getEnchanting() != nil {
		s.closeEnchanting(player, false)
	}
	if player.getLoom() != nil {
		s.closeLoom(player, false)
	}
	if player.getCartography() != nil {
		s.closeCartography(player, false)
	}
	if player.getLectern() != nil {
		s.closeLectern(player, false)
	}
	if player.getOpenEnder() {
		s.closeEnderChest(player, false)
	}
}

// tryUseLectern 处理右键讲台：空讲台放入手持成书并打开，有书时直接打开。
func (s *Server) tryUseLectern(player *session, w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	hasBook, ok := registry.LecternStateHasBook(state)
	if !ok {
		return
	}
	if !hasBook {
		held := player.inventory.Get(player.selectedHotbarSlot())
		if held.IsEmpty() || !isLecternBook(held) {
			return
		}
		// 放入讲台：方块状态 has_book=true，方块实体保存书（页码 0）。
		target, ok := registry.LecternStateWithBook(state, true)
		if !ok {
			return
		}
		s.lecternMu.Lock()
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil {
			s.lecternMu.Unlock()
			return
		}
		prevEntity := entity
		book := held
		book.Count = 1
		entity.Items = []world.ContainerItem{containerItemFromStack(book)}
		entity.LecternPage = 0
		if err := w.SetBlockEntity(x, y, z, entity); err != nil {
			s.lecternMu.Unlock()
			return
		}
		if !w.SetBlockLoaded(x, y, z, target) {
			_ = w.SetBlockEntity(x, y, z, prevEntity)
			s.lecternMu.Unlock()
			return
		}
		s.lecternMu.Unlock()
		s.broadcastBlockUpdate(dim, x, y, z, int32(target))
		remaining := held
		remaining.Count--
		if remaining.Count <= 0 {
			remaining = item.Empty()
		}
		player.inventory.Set(player.selectedHotbarSlot(), remaining)
		var slotBuf [64]byte
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(player.selectedHotbarSlot()), remaining.AppendSlot(slotBuf[:0])))
		player.cancelUseItem()
	}
	s.openLectern(player, x, y, z)
}

// dropLecternBook 处理讲台被破坏：掉出书并清理方块实体。
func (s *Server) dropLecternBook(dim world.Dimension, breaker *session, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	s.lecternMu.Lock()
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil || len(entity.Items) == 0 {
		s.lecternMu.Unlock()
		return
	}
	book := stackFromContainer(entity.Items[0])
	_ = w.RemoveBlockEntity(x, y, z)
	s.lecternMu.Unlock()
	if !book.IsEmpty() {
		if breaker != nil {
			s.dropFromContainer(breaker, book)
		} else {
			s.spawnContainerDrop(dim, book, x, y, z)
		}
	}
	s.syncLecternWindowBook(dim, [3]int{x, y, z}, item.Empty())
}

// snapshotBacking 返回窗口全部槽位的副本。
func snapshotBacking(backing slotBacking) []item.Stack {
	working := make([]item.Stack, backing.SlotCount())
	for i := range working {
		working[i] = backing.Get(i)
	}
	return working
}

// applyWorking 把 working 中 [start, SlotCount) 的槽位写回 backing。
func applyWorking(backing slotBacking, start int, working []item.Stack) {
	for i := start; i < len(working); i++ {
		backing.Set(i, working[i])
	}
}

// ---------------------------------------------------------------------------
// 告示牌（Sign）
// ---------------------------------------------------------------------------
//
// 原版依据（1.21.11 反编译）：
//   - SignBlock.useItemOn：手持染料/发光墨囊/蜜脾时走 SignApplicator；
//     蜡封 / 他人正在编辑时返回 PASS。
//   - SignBlock.useWithoutItem：蜡封时播放 getSignInteractionFailedSoundEvent 并
//     CONSUME；否则在 mayBuild 且没有其他编辑者时 openTextEdit。
//   - SignBlock.openTextEdit：先发 Block Update，再发 Open Sign Editor。
//   - SignBlockEntity.updateSignText：校验 isWaxed、编辑者 UUID 与 level 后写入
//     文本；markUpdated 发送 Block Update + Block Entity Data（flags=3）。
//   - SignBlockEntity.saveAdditional：front_text/back_text 的 messages、color、
//     has_glowing_text 与根字段 is_waxed。
//
// 近似（受本批“不改存档格式”约束）：颜色、发光、蜡封与“谁在编辑”保存在本
// 文件的运行时表中，不写入 world.BlockEntity 的存储负载；服务器重启后这些
// 运行时状态丢失（告示牌文本本身仍由现有区块存储持久化）。原版把这些字段
// 存在方块实体 NBT 中。
//
// 原版编辑者 UUID 也存在 SignBlockEntity 中，并由 tick 在玩家走远/离线时清除；
// 这里改为服务器级运行时表，并在每次打开/提交时复核玩家在线、维度与距离。

// signDefaultColor 是原版 SignText 的默认文本颜色 DyeColor.BLACK（序号 15）。
const signDefaultColor uint8 = 15

// signTextMeta 是告示牌单侧的文本样式（原版 SignText.color / hasGlowingText）。
type signTextMeta struct {
	color   uint8 // DyeColor 序号：0 白 … 15 黑
	glowing bool
}

// signState 是一块告示牌的运行时状态：当前编辑者（零 UUID 表示无）与两侧样式。
type signState struct {
	editor        [16]byte
	front         signTextMeta
	back          signTextMeta
	frontFiltered [4]string
	backFiltered  [4]string
	waxed         bool
}

// signEditKey 标识一个维度内的告示牌位置。
type signEditKey struct {
	dim world.Dimension
	pos [3]int
}

// signEditTable 是一台服务器上的告示牌运行时状态表。
type signEditTable struct {
	mu    sync.Mutex
	signs map[signEditKey]*signState
}

// signEditTables 以 Server 为键保存告示牌运行时状态。Server 结构体定义在
// server.go 中，本批修改范围不包含该文件（与 leash.go 的绳结表同一做法）。
var signEditTables sync.Map // map[*Server]*signEditTable

func signEditTableFor(s *Server) *signEditTable {
	if existing, ok := signEditTables.Load(s); ok {
		return existing.(*signEditTable)
	}
	table := &signEditTable{signs: make(map[signEditKey]*signState)}
	actual, _ := signEditTables.LoadOrStore(s, table)
	return actual.(*signEditTable)
}

func signEditTableIfExists(s *Server) *signEditTable {
	if existing, ok := signEditTables.Load(s); ok {
		return existing.(*signEditTable)
	}
	return nil
}

// dropSignEditTable 在服务器关闭/测试清理时释放运行时表。
func dropSignEditTable(s *Server) {
	signEditTables.Delete(s)
}

func newSignState() *signState {
	meta := signTextMeta{color: signDefaultColor}
	return &signState{front: meta, back: meta}
}

func (t *signEditTable) get(key signEditKey) signState {
	if state, ok := t.getExisting(key); ok {
		return state
	}
	return *newSignState()
}

// getExisting 返回表中已有的告示牌状态；不存在时 ok=false，不创建零项。
func (t *signEditTable) getExisting(key signEditKey) (signState, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if state := t.signs[key]; state != nil {
		return *state, true
	}
	return signState{}, false
}

// signStateFromBlockEntity 从持久化方块实体恢复告示牌样式；未保存样式时用默认值。
func signStateFromBlockEntity(entity world.BlockEntity) signState {
	state := *newSignState()
	if entity.HasSignStyle {
		state.front = signTextMeta{color: entity.SignFrontColor, glowing: entity.SignFrontGlowing}
		state.back = signTextMeta{color: entity.SignBackColor, glowing: entity.SignBackGlowing}
		state.waxed = entity.SignWaxed
	}
	state.frontFiltered = entity.SignFrontFiltered
	state.backFiltered = entity.SignBackFiltered
	return state
}

// applySignStateToBlockEntity 把运行时样式写回方块实体字段，供区块存档/联合包。
func applySignStateToBlockEntity(entity *world.BlockEntity, state signState) {
	if entity == nil {
		return
	}
	entity.HasSignStyle = true
	entity.SignFrontColor = state.front.color
	entity.SignFrontGlowing = state.front.glowing
	entity.SignBackColor = state.back.color
	entity.SignBackGlowing = state.back.glowing
	entity.SignWaxed = state.waxed
	entity.SignFrontFiltered = state.frontFiltered
	entity.SignBackFiltered = state.backFiltered
}

// seedSignState 在运行时表尚无该项时从方块实体样式表初始化，保证重启/卸载
// 区块后的染料、发光墨囊、蜡封与 /data 查询仍保持原样式。
func (s *Server) seedSignState(w *world.World, dim world.Dimension, pos [3]int) {
	table := signEditTableFor(s)
	key := signEditKey{dim: dim, pos: pos}
	if _, ok := table.getExisting(key); ok {
		return
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return
	}
	if !entity.HasSignStyle && entity.SignFrontFiltered == ([4]string{}) && entity.SignBackFiltered == ([4]string{}) {
		return
	}
	state := signStateFromBlockEntity(entity)
	table.mutate(key, func(stored *signState) {
		stored.front = state.front
		stored.back = state.back
		stored.frontFiltered = state.frontFiltered
		stored.backFiltered = state.backFiltered
		stored.waxed = state.waxed
	})
}

func (t *signEditTable) mutate(key signEditKey, fn func(*signState)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.signs[key]
	if state == nil {
		state = newSignState()
		t.signs[key] = state
	}
	fn(state)
}

func (t *signEditTable) reset(key signEditKey) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.signs, key)
}

func (t *signEditTable) delete(key signEditKey) {
	t.reset(key)
}

// playerByUUID 返回在线会话；没有时返回 nil。
func (s *Server) playerByUUID(uuid [16]byte) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.players[uuid]
}

// activeSignEditor 返回仍然有效的编辑者 UUID：编辑者已离线、换维度或走远时
// 清除并返回零 UUID（对应原版 SignBlockEntity.tick 的过期清理）。
func (s *Server) activeSignEditor(table *signEditTable, key signEditKey, dim world.Dimension, pos [3]int) [16]byte {
	editor := table.get(key).editor
	if editor == ([16]byte{}) {
		return editor
	}
	player := s.playerByUUID(editor)
	stale := player == nil || !player.isJoined() || player.dimensionID() != dim
	if !stale {
		stale = !player.withinContainerReach(pos[0], pos[1], pos[2])
	}
	if stale {
		table.mutate(key, func(state *signState) {
			if state.editor == editor {
				state.editor = [16]byte{}
			}
		})
		return [16]byte{}
	}
	return editor
}

// signBlockEntityTypeID 返回告示牌方块对应的 block_entity_type 注册表 ID。
// 普通立式/墙式告示牌共用 minecraft:sign；悬挂告示牌共用
// minecraft:hanging_sign（1.21.11 注册表）。
func signBlockEntityTypeID(blockName string) (int32, bool) {
	typeName := "minecraft:sign"
	if strings.HasSuffix(blockName, "_hanging_sign") {
		typeName = "minecraft:hanging_sign"
	}
	return registry.StaticEntryID("minecraft:block_entity_type", typeName)
}

// signFacingYRot 把墙式告示牌的 facing 转成原版 Direction.toYRot() 角度：
// south=0、west=90、north=180、east=270。
func signFacingYRot(facing string) (float64, bool) {
	switch facing {
	case "south":
		return 0, true
	case "west":
		return 90, true
	case "north":
		return 180, true
	case "east":
		return 270, true
	}
	return 0, false
}

// signFrontSide 复刻 SignBlockEntity.isFacingFrontText：
//
//	angle = atan2(playerZ - (z+0.5), playerX - (x+0.5)) * 180/π - 90
//	abs(degreesDifference(yRotation, angle)) <= 90 → 正面
//
// 立式告示牌用 rotation×22.5°，墙式/悬挂告示牌用 facing。墙式告示牌原版会
// 用碰撞箱中心而不是方块中心；这里统一取方块中心（位置误差小于半格，属于
// 本批允许的近似）。状态属性缺失时按正面处理。
func signFrontSide(state uint16, player *session, pos [3]int) bool {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return true
	}
	yRot, ok := signOrientationYRot(name, state)
	if !ok {
		return true
	}
	x, _, z, _, _ := player.playerPosition()
	dx := x - (float64(pos[0]) + 0.5)
	dz := z - (float64(pos[2]) + 0.5)
	angle := math.Atan2(dz, dx)*180/math.Pi - 90
	diff := math.Mod(math.Abs(yRot-angle), 360)
	if diff > 180 {
		diff = 360 - diff
	}
	return diff <= 90
}

type r2108SignYRotEntry struct {
	yRot float64
	ok   bool
}

var (
	r2108SignYRotCache sync.Map // map[uint16]r2108SignYRotEntry
	r2108RotationStrs  = [16]string{
		"0", "1", "2", "3", "4", "5", "6", "7",
		"8", "9", "10", "11", "12", "13", "14", "15",
	}
	r2108WetStrs    = [2]string{"false", "true"}
	r2108FacingStrs = [4]string{"north", "south", "west", "east"}
)

// signOrientationYRot 解析告示牌状态的 rotation/facing。告示牌状态没有进入
// BlockPropertyStates 的反向属性表，因此用 SignState 对 16 个 rotation 与
// 4 个 facing 做小范围反查。
func signOrientationYRot(name string, state uint16) (float64, bool) {
	if cached, ok := r2108SignYRotCache.Load(state); ok {
		entry := cached.(r2108SignYRotEntry)
		return entry.yRot, entry.ok
	}
	props := make(map[string]string, 2)
	for rotation := 0; rotation < 16; rotation++ {
		props["rotation"] = r2108RotationStrs[rotation]
		for _, wet := range r2108WetStrs {
			props["waterlogged"] = wet
			if candidate, ok := registry.SignState(name, props); ok && candidate == state {
				entry := r2108SignYRotEntry{yRot: float64(rotation) * 22.5, ok: true}
				r2108SignYRotCache.Store(state, entry)
				return entry.yRot, true
			}
		}
	}
	delete(props, "rotation")
	for _, facing := range r2108FacingStrs {
		props["facing"] = facing
		for _, wet := range r2108WetStrs {
			props["waterlogged"] = wet
			if candidate, ok := registry.SignState(name, props); ok && candidate == state {
				yRot, ok := signFacingYRot(facing)
				r2108SignYRotCache.Store(state, r2108SignYRotEntry{yRot: yRot, ok: ok})
				return yRot, ok
			}
		}
	}
	r2108SignYRotCache.Store(state, r2108SignYRotEntry{})
	return 0, false
}

// signTextHasMessage 对应 SignText.hasMessage：任意一行非空才允许染料/发光墨囊。
func signTextHasMessage(lines [4]string) bool {
	for _, line := range lines {
		if line != "" {
			return true
		}
	}
	return false
}

type r2108SignApplicatorItemIDs struct {
	glowInkSac int32
	honeycomb  int32
}

var r2108SignApplicatorIDs = sync.OnceValue(func() r2108SignApplicatorItemIDs {
	glow, _ := registry.ItemID("minecraft:glow_ink_sac")
	comb, _ := registry.ItemID("minecraft:honeycomb")
	return r2108SignApplicatorItemIDs{glowInkSac: glow, honeycomb: comb}
})

// signApplicator 返回手持物品对应的 SignApplicator 类型与染料颜色。
// kind 取 "dye"、"glow"、"wax"；非告示牌可用物品时 ok=false。
func signApplicator(stack item.Stack) (kind string, color uint8, ok bool) {
	if stack.IsEmpty() {
		return "", 0, false
	}
	ids := r2108SignApplicatorIDs()
	if ids.glowInkSac != 0 && stack.ItemID == ids.glowInkSac {
		return "glow", 0, true
	}
	if ids.honeycomb != 0 && stack.ItemID == ids.honeycomb {
		return "wax", 0, true
	}
	colorID, ok := dyeColorOf(stack)
	if !ok {
		return "", 0, false
	}
	return "dye", uint8(colorID), true
}

// playSignSound 在告示牌中心播放方块类音效；注册表缺失时静默跳过。
func (s *Server) playSignSound(dim world.Dimension, pos [3]int, soundName string) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", soundName)
	if !ok {
		return
	}
	packet := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
		float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5, 1, 1, 0)
	s.writeToNearbyPlayers(packet, dim, float64(pos[0])+0.5, float64(pos[2])+0.5, nil)
}

var r2108SignColorNames = [16]string{
	"white", "orange", "magenta", "light_blue",
	"yellow", "lime", "pink", "gray",
	"light_gray", "cyan", "purple", "blue",
	"brown", "green", "red", "black",
}

// signColorName 把 DyeColor 序号转成原版 SignText.color 的字符串名（不带
// minecraft: 前缀与 _dye 后缀）。
func signColorName(color uint8) string {
	if int(color) >= len(r2108SignColorNames) {
		color = signDefaultColor
	}
	return r2108SignColorNames[color]
}

// signColorIndex 解析 /data 中告示牌文本颜色：接受 DyeColor 字符串（带或不带
// minecraft: 前缀、带或不带 _dye 后缀）与 0–15 数值。
func signColorIndex(raw string) (uint8, bool) {
	trimmed := strings.ToLower(strings.Trim(strings.TrimSpace(raw), `"'`))
	trimmed = strings.TrimPrefix(trimmed, "minecraft:")
	trimmed = strings.TrimSuffix(trimmed, "_dye")
	for i, short := range r2108SignColorNames {
		if trimmed == short {
			return uint8(i), true
		}
	}
	if parsed, err := strconv.Atoi(trimmed); err == nil && parsed >= 0 && parsed <= 15 {
		return uint8(parsed), true
	}
	return 0, false
}

// appendSignTextNBT 追加一侧的 front_text/back_text 复合体：
//
//	{ messages: [4×String], color: String, has_glowing_text: Byte }
//
// 1.21.11 的 ComponentSerialization.CODEC 把纯文本编码为 NBT String 本体
// （不是 JSON 字符串）；这里直接写行文本。
func appendSignTextNBT(dst []byte, name string, lines, filtered [4]string, meta signTextMeta) []byte {
	dst = append(dst, nbtTagCompound)
	dst = appendNBTName(dst, name)
	appendLines := func(field string, values [4]string) {
		dst = append(dst, nbtTagList)
		dst = appendNBTName(dst, field)
		dst = append(dst, nbtTagString)
		dst = appendInt32(dst, 4)
		for _, line := range values {
			dst = appendNBTStringPayload(dst, line)
		}
	}
	appendLines("messages", lines)
	if filtered != ([4]string{}) {
		appendLines("filtered_messages", filtered)
	}
	dst = appendNBTFieldString(dst, "color", signColorName(meta.color))
	dst = appendNBTFieldByte(dst, "has_glowing_text", byte(boolByte(meta.glowing)))
	dst = append(dst, nbtTagEnd)
	return dst
}

// encodeSignBlockEntityData 编码告示牌 Block Entity Data 包：
//
//	VarInt 0x06、packed BlockPos、VarInt 方块实体类型 ID、网络 NBT。
//
// NBT 字段对照 SignBlockEntity.saveAdditional/getUpdateTag：
// id、x、y、z、front_text、back_text、is_waxed。
func encodeSignBlockEntityData(typeID int32, pos [3]int, front, back, frontFiltered, backFiltered [4]string, state signState) []byte {
	packet := make([]byte, 0, 256)
	packet = protocol.AppendVarInt(packet, int32(protocol.PlayPacketIDBlockEntityData))
	packet = protocol.AppendInt64(packet, protocol.PackPosition(pos[0], pos[1], pos[2]))
	packet = protocol.AppendVarInt(packet, typeID)

	typeName, _ := registry.StaticEntryName("minecraft:block_entity_type", typeID)
	packet = append(packet, nbtTagCompound)
	packet = appendNBTFieldString(packet, "id", typeName)
	packet = appendNBTFieldInt(packet, "x", int32(pos[0]))
	packet = appendNBTFieldInt(packet, "y", int32(pos[1]))
	packet = appendNBTFieldInt(packet, "z", int32(pos[2]))
	packet = appendSignTextNBT(packet, "front_text", front, frontFiltered, state.front)
	packet = appendSignTextNBT(packet, "back_text", back, backFiltered, state.back)
	packet = appendNBTFieldByte(packet, "is_waxed", byte(boolByte(state.waxed)))
	return append(packet, nbtTagEnd)
}

// syncSignBlockEntity 把告示牌完整 NBT 发给同维度附近玩家。原版在
// markUpdated 中由 level.sendBlockUpdated(..., 3) 触发同样的数据包。
func (s *Server) syncSignBlockEntity(dim world.Dimension, pos [3]int, blockName string, entity world.BlockEntity, state signState) {
	typeID, ok := signBlockEntityTypeID(blockName)
	if !ok {
		return
	}
	packet := encodeSignBlockEntityData(typeID, pos, entity.FrontText, entity.BackText,
		entity.SignFrontFiltered, entity.SignBackFiltered, state)
	s.writeToNearbyPlayers(packet, dim, float64(pos[0])+0.5, float64(pos[2])+0.5, nil)
}

// markSignUpdated 广播方块更新并重发方块实体数据（原版 flags=3）。
func (s *Server) markSignUpdated(dim world.Dimension, pos [3]int, blockState uint16, blockName string, entity world.BlockEntity, state signState) {
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(blockState))
	s.syncSignBlockEntity(dim, pos, blockName, entity, state)
}

// beginSignEdit 记录编辑者并按原版 openTextEdit 顺序发送 Block Update 与
// Open Sign Editor。reset 为 true 时清除该位置旧的运行时样式（新放置的告示牌）。
func (s *Server) beginSignEdit(player *session, dim world.Dimension, pos [3]int, blockState uint16, front, reset bool) {
	table := signEditTableFor(s)
	key := signEditKey{dim: dim, pos: pos}
	if reset {
		table.reset(key)
	}
	table.mutate(key, func(state *signState) {
		state.editor = player.uuid
	})
	player.tryWrite(protocol.EncodeBlockUpdate(pos[0], pos[1], pos[2], int32(blockState)))
	player.tryWrite(protocol.EncodeOpenSignEditor(pos[0], pos[1], pos[2], front))
}

// openSignEditorAfterPlacement 在玩家放置告示牌后打开正面编辑器（原版
// SignItem.updateCustomBlockEntityTag：没有自定义方块实体数据时 openTextEdit(front=true)）。
func (s *Server) openSignEditorAfterPlacement(player *session, dim world.Dimension, pos [3]int, blockState uint16) {
	blockName, ok := s.blockNameOf(blockState)
	if !ok || !registry.IsSignName(blockName) {
		return
	}
	s.beginSignEdit(player, dim, pos, blockState, true, true)
}

// tryUseSign 处理告示牌右键：SignApplicator（染料/发光墨囊/蜜脾）或打开编辑器。
// 返回 true 表示本次交互已被消费。
func (s *Server) tryUseSign(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok || !registry.IsSignName(name) {
		return false
	}
	pos := [3]int{use.X, use.Y, use.Z}
	held := player.inventory.Get(player.selectedHotbarSlot())
	// 原版 ServerPlayerGameMode.useItemOn：潜行且任意一只手非空时跳过方块
	// useItemOn/useWithoutItem，直接进入物品 useOn（放置等）。
	if player.sneaking && !held.IsEmpty() {
		return false
	}
	s.seedSignState(w, dim, pos)
	table := signEditTableFor(s)
	key := signEditKey{dim: dim, pos: pos}
	state := table.get(key)

	editor := s.activeSignEditor(table, key, dim, pos)
	if editor != ([16]byte{}) && editor != player.uuid {
		// 原版 otherPlayerIsEditingSign：不消费，交给后续方块放置路径。
		return false
	}

	kind, color, applicator := signApplicator(held)

	// 蜡封告示牌：原版 useWithoutItem 播放交互失败音效并 CONSUME，不打开编辑器。
	if state.waxed {
		s.playSignSound(dim, pos, "minecraft:block.waxed_sign.interact_fail")
		return true
	}

	if applicator {
		if s.applySignApplicator(player, w, dim, pos, name, current, kind, color) {
			return true
		}
		// 染料/发光墨囊在空文本或无变化时不应用，继续走 useWithoutItem 打开编辑器。
	}

	// 冒险模式 mayBuild=false；handleUseItemOn 已在入口拒绝冒险/旁观。
	if player.gameModeID() != 0 && player.gameModeID() != 1 {
		return false
	}
	front := signFrontSide(current, player, pos)
	s.beginSignEdit(player, dim, pos, current, front, false)
	return true
}

// applySignApplicator 执行原版 SignApplicator.tryApplyToSign。
// 返回 false 表示这次点击没有产生样式变化（调用方继续打开编辑器）。
func (s *Server) applySignApplicator(player *session, w *world.World, dim world.Dimension, pos [3]int,
	blockName string, blockState uint16, kind string, color uint8) bool {
	s.seedSignState(w, dim, pos)
	table := signEditTableFor(s)
	key := signEditKey{dim: dim, pos: pos}
	state := table.get(key)
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return false
	}
	front := signFrontSide(blockState, player, pos)
	lines := entity.BackText
	meta := state.back
	if front {
		lines = entity.FrontText
		meta = state.front
	}

	switch kind {
	case "wax":
		if state.waxed {
			return false
		}
		state.waxed = true
		table.mutate(key, func(stored *signState) { stored.waxed = true })
		applySignStateToBlockEntity(&entity, state)
		_ = w.SetBlockEntity(pos[0], pos[1], pos[2], entity)
		// 原版 HoneycombItem.tryApplyToSign：setWaxed(true) + LevelEvent 3003。
		s.markSignUpdated(dim, pos, blockState, blockName, entity, state)
		s.broadcastWorldEvent(dim, pos, 3003, 0)
		s.consumeHeldItem(player)
		return true
	case "dye":
		if !signTextHasMessage(lines) || meta.color == color {
			return false
		}
		if front {
			state.front.color = color
		} else {
			state.back.color = color
		}
		table.mutate(key, func(stored *signState) {
			if front {
				stored.front.color = color
			} else {
				stored.back.color = color
			}
		})
		applySignStateToBlockEntity(&entity, state)
		_ = w.SetBlockEntity(pos[0], pos[1], pos[2], entity)
		s.markSignUpdated(dim, pos, blockState, blockName, entity, state)
		s.playSignSound(dim, pos, "minecraft:item.dye.use")
		s.consumeHeldItem(player)
		return true
	case "glow":
		if !signTextHasMessage(lines) || meta.glowing {
			return false
		}
		if front {
			state.front.glowing = true
		} else {
			state.back.glowing = true
		}
		table.mutate(key, func(stored *signState) {
			if front {
				stored.front.glowing = true
			} else {
				stored.back.glowing = true
			}
		})
		applySignStateToBlockEntity(&entity, state)
		_ = w.SetBlockEntity(pos[0], pos[1], pos[2], entity)
		s.markSignUpdated(dim, pos, blockState, blockName, entity, state)
		s.playSignSound(dim, pos, "minecraft:item.glow_ink_sac.use")
		s.consumeHeldItem(player)
		return true
	}
	return false
}

// signStripFormatting 复刻原版 ChatFormatting.stripFormatting：删除 § + 合法
// 格式码（0-9、a-f、k-o、r，大小写不敏感），防止客户端在告示牌文本里注入
// 旧式格式码。原版在 ServerGamePacketListenerImpl.handleSignUpdate 中先对四行
// 文本做该过滤，再交给 SignBlockEntity.updateSignText。
func signStripFormatting(line string) string {
	if !strings.Contains(line, "§") {
		return line
	}
	var builder strings.Builder
	builder.Grow(len(line))
	for i := 0; i < len(line); i++ {
		if line[i] == 0xC2 && i+2 < len(line) && line[i+1] == 0xA7 && signFormattingCode(rune(line[i+2])) {
			i += 2
			continue
		}
		builder.WriteByte(line[i])
	}
	return builder.String()
}

// signFormattingCode 报告字符是否是 ChatFormatting 的格式码
// （原版 STRIP_FORMATTING_PATTERN 的 (?i)§[0-9A-FK-OR] 字符集）。
func signFormattingCode(r rune) bool {
	switch {
	case r >= '0' && r <= '9':
		return true
	case r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		return true
	case r >= 'k' && r <= 'o', r >= 'K' && r <= 'O':
		return true
	case r == 'r', r == 'R':
		return true
	}
	return false
}

// handleSignUpdate 应用 Sign Update（0x3B）。
//
// 校验顺序对照 SignBlockEntity.updateSignText 与 ServerGamePacketListenerImpl：
// 方块仍存在且是告示牌、区块已加载、编辑者 UUID 匹配、未蜡封、没有走远；
// 然后写入正面/背面文本并 markUpdated（Block Update + Block Entity Data）。
func (s *Server) handleSignUpdate(player *session, update protocol.SignUpdate) {
	if player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	dim := player.dimensionID()
	w := s.worldFor(dim)
	if w == nil || !w.ChunkLoaded(update.X, update.Z) {
		return
	}
	pos := [3]int{update.X, update.Y, update.Z}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	blockName, ok := s.blockNameOf(current)
	if !ok || !registry.IsSignName(blockName) {
		return
	}
	s.seedSignState(w, dim, pos)
	table := signEditTableFor(s)
	key := signEditKey{dim: dim, pos: pos}
	state := table.get(key)
	if state.waxed {
		// 原版：Player {} just tried to change non-editable sign（仅日志）。
		return
	}
	editor := s.activeSignEditor(table, key, dim, pos)
	if editor != player.uuid {
		return
	}
	if !player.withinContainerReach(pos[0], pos[1], pos[2]) {
		table.mutate(key, func(stored *signState) { stored.editor = [16]byte{} })
		return
	}

	typeID, ok := signBlockEntityTypeID(blockName)
	if !ok {
		return
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return
	}
	if entity.TypeID != 0 && entity.TypeID != typeID {
		return
	}
	entity.TypeID = typeID
	lines := update.Lines
	for index := range lines {
		lines[index] = signStripFormatting(lines[index])
	}
	if update.Front {
		entity.FrontText = lines
		state.frontFiltered = [4]string{}
	} else {
		entity.BackText = lines
		state.backFiltered = [4]string{}
	}
	table.mutate(key, func(stored *signState) {
		if update.Front {
			stored.frontFiltered = [4]string{}
		} else {
			stored.backFiltered = [4]string{}
		}
	})
	applySignStateToBlockEntity(&entity, state)
	if err := w.SetBlockEntity(pos[0], pos[1], pos[2], entity); err != nil {
		return
	}
	table.mutate(key, func(stored *signState) { stored.editor = [16]byte{} })
	s.markSignUpdated(dim, pos, current, blockName, entity, table.get(key))
}

// removeSignBlockEntity 删除告示牌方块实体与运行时状态。原版 Level.setBlock
// 在方块实体类型变化时随方块一起移除旧实体；gmcs 的通用破坏路径不删除方块
// 实体，因此告示牌需要显式清理，避免文本残留在已破坏的位置。
func (s *Server) removeSignBlockEntity(dim world.Dimension, w *world.World, pos [3]int) {
	if w != nil {
		_ = w.RemoveBlockEntity(pos[0], pos[1], pos[2])
	}
	if table := signEditTableIfExists(s); table != nil {
		table.delete(signEditKey{dim: dim, pos: pos})
	}
}

// canTakeLecternBook 对应原版 Player.mayBuild()：生存与创造模式可从讲台取书，
// 冒险与旁观模式禁止。
func (s *Server) canTakeLecternBook(player *session) bool {
	if player == nil {
		return false
	}
	mode := player.gameModeID()
	return mode == uint8(config.GameModeSurvival) || mode == uint8(config.GameModeCreative)
}

// canUseGameMasterBlocks 对应原版 Player.canUseGameMasterBlocks()：
// 仅创造模式且具备管理员（OP）权限的玩家可操作命令方块/结构方块等。
func (s *Server) canUseGameMasterBlocks(player *session) bool {
	if player == nil {
		return false
	}
	return player.gameModeID() == uint8(config.GameModeCreative) && s.opLevel(player.name) >= 2
}

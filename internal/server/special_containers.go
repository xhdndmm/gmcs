//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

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
//   - 讲台的成书内容依赖客户端已有的 written_book_content 组件，服务器不解析
//     页面文本（只统计页数）。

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

// dyeColorOf 返回染料物品对应的 DyeColor ID（0–15）。
func dyeColorOf(stack item.Stack) (int32, bool) {
	name, ok := specialItemName(stack)
	if !ok {
		return 0, false
	}
	for id, color := range dyeColorNames {
		if name == color {
			return int32(id), true
		}
	}
	return 0, false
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
	return registry.ItemInTag("minecraft:banners", stack.ItemID)
}

// isPatternItem 返回旗帜图案物品提供的图案标签名。
func isPatternItem(stack item.Stack) (string, bool) {
	name, ok := specialItemName(stack)
	if !ok || len(name) <= len("_banner_pattern") || name[len(name)-len("_banner_pattern"):] != "_banner_pattern" {
		return "", false
	}
	short := name[len("minecraft:") : len(name)-len("_banner_pattern")]
	return "minecraft:pattern_item/" + short, true
}

// isLecternBook 报告物品是否属于 minecraft:lectern_books 标签。
func isLecternBook(stack item.Stack) bool {
	return registry.ItemInTag("minecraft:lectern_books", stack.ItemID)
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
	st.pages = 1
	if content, ok := book.WrittenBookContent(); ok && content.Pages > 0 {
		st.pages = content.Pages
	}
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
	entity, err := s.worldFor(dim).BlockEntityAt(x, y, z)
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
	if err := player.writePacket(protocol.EncodeContainerSetContent(
		player.windowID, player.windowState, [][]byte{book.AppendSlot(nil)}, player.getCursor().AppendSlot(nil))); err != nil {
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
	if w == nil {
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
		player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, lecternSlotBook, book.AppendSlot(nil)))
		player.tryWrite(protocol.EncodeSetContainerProperty(player.windowID, lecternDataPage, int16(page)))
	}
}

// handleLecternButton 处理讲台按钮（翻页/跳页/取书）。
func (s *Server) handleLecternButton(player *session, buttonID int32) {
	state := player.getLectern()
	if state == nil {
		return
	}
	if buttonID >= lecternPageJumpStart {
		if state.setPage(buttonID - lecternPageJumpStart) {
			s.syncLecternPage(player, state)
		}
		return
	}
	page, pages := state.pageInfo()
	switch buttonID {
	case lecternButtonPrev:
		if state.setPage(page - 1) {
			s.syncLecternPage(player, state)
		}
	case lecternButtonNext:
		if state.setPage(page + 1) {
			s.syncLecternPage(player, state)
		}
	case lecternButtonTakeBook:
		// 原版只有 canUseGameMasterBlocks（创造模式且有权限）能取书。
		if player.gameModeID() != 1 { // config.GameModeCreative
			return
		}
		_ = pages
		book := state.removeBook()
		if book.IsEmpty() {
			return
		}
		if remaining, changed := player.inventory.Add(book); remaining > 0 {
			left := book
			left.Count = remaining
			s.dropFromContainer(player, left)
		} else {
			for _, slot := range changed {
				player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(nil)))
			}
		}
		s.setLecternBookState(player, state, false)
		s.flushLectern(state)
		player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, lecternSlotBook, item.Empty().AppendSlot(nil)))
		s.syncLecternPage(player, state)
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
	if w.SetBlock(pos[0], pos[1], pos[2], target) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(target))
	}
}

func boolProp(value bool) string {
	if value {
		return "true"
	}
	return "false"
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
		if content, ok := stackFromContainer(entity.Items[0]).WrittenBookContent(); ok && content.Pages > 0 {
			pages = int(content.Pages)
		}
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
	if layers, ok := st.banner.BannerLayerCount(); !ok || layers >= 6 {
		st.selected = -1
	}
}

// result 返回当前结果槽内容。
func (st *loomState) result() item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.banner.IsEmpty() || st.dye.IsEmpty() || st.selected < 0 {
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
	if !ok || len(layers) >= 6 {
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
		return
	}
	s.sendLoomContent(player)
}

func (s *Server) sendLoomContent(player *session) {
	state := player.getLoom()
	if state == nil {
		return
	}
	backing := loomSlotBacking{player: player, state: state}
	slots := make([][]byte, 0, loomSlots)
	for i := 0; i < loomSlots; i++ {
		slots = append(slots, backing.Get(i).AppendSlot(nil))
	}
	_ = player.writePacket(protocol.EncodeContainerSetContent(
		player.windowID, player.windowState, slots, player.getCursor().AppendSlot(nil)))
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
	player.setLoom(nil)
	windowID := player.windowID
	s.releaseCursor(player)
	for slot := 0; slot < loomResultSlot; slot++ {
		stack := state.input(slot)
		if !stack.IsEmpty() {
			remaining, changed := player.inventory.Add(stack)
			for _, index := range changed {
				player.tryWrite(protocol.EncodeSetPlayerInventory(int32(index), player.inventory.Get(index).AppendSlot(nil)))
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

// handleLoomButton 处理图案选择按钮。
func (s *Server) handleLoomButton(player *session, buttonID int32) {
	state := player.getLoom()
	if state == nil || !state.selectPattern(buttonID) {
		return
	}
	s.syncLoomSelection(player, state)
	s.refreshLoomResult(player, state)
}

// refreshLoomResult 把结果槽内容发送给客户端。
func (s *Server) refreshLoomResult(player *session, state *loomState) {
	player.windowState++
	result := state.result()
	player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, loomResultSlot, result.AppendSlot(nil)))
}

// loomResultClick 处理结果槽点击（取走产物并消耗输入）。
func (s *Server) loomResultClick(player *session, b loomSlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	moveResult := func() bool {
		result := b.state.result()
		if result.IsEmpty() {
			return false
		}
		working := snapshotBacking(b)
		remaining, _ := quickMoveArea(b, working, result, loomResultSlot+1, loomSlots, true)
		if !remaining.IsEmpty() {
			return false
		}
		applyWorking(b, loomResultSlot+1, working)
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
		case cursor.ItemID == result.ItemID && cursor.Count+result.Count <= cursor.MaxStack() && cursor.SameKind(result):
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
			result = s.applyMapPostProcessing(player, result)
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
// 缩放/锁定必须读取服务端地图数据；地图数据不存在时不产生结果（原版
// MapItem.getSavedData 为 null）。克隆不修改地图数据，仍保留原有行为。
func (st *cartographyState) result() item.Stack {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.mapItem.IsEmpty() || st.addition.IsEmpty() {
		return item.Empty()
	}
	if _, ok := st.mapItem.MapID(); !ok {
		return item.Empty()
	}
	additionName, ok := specialItemName(st.addition)
	if !ok {
		return item.Empty()
	}
	switch additionName {
	case "minecraft:paper":
		scale, locked, ok := st.mapDataSnapshot()
		if !ok || locked || scale >= mapMaxScale {
			return item.Empty()
		}
		result := st.mapItem
		result.Count = 1
		return result.WithMapPostProcessing(1) // SCALE
	case "minecraft:glass_pane":
		_, locked, ok := st.mapDataSnapshot()
		if !ok || locked {
			return item.Empty()
		}
		result := st.mapItem
		result.Count = 1
		return result.WithMapPostProcessing(0) // LOCK
	case "minecraft:map":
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
	switch slot {
	case cartographyMapSlot:
		_, ok := stack.MapID()
		return ok
	case cartographyAdditionSlot:
		name, ok := specialItemName(stack)
		return ok && (name == "minecraft:paper" || name == "minecraft:map" || name == "minecraft:glass_pane")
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
	slots := make([][]byte, 0, cartographySlots)
	for i := 0; i < cartographySlots; i++ {
		slots = append(slots, backing.Get(i).AppendSlot(nil))
	}
	_ = player.writePacket(protocol.EncodeContainerSetContent(
		player.windowID, player.windowState, slots, player.getCursor().AppendSlot(nil)))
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
	for slot := 0; slot < cartographyResultSlot; slot++ {
		stack := state.input(slot)
		if !stack.IsEmpty() {
			remaining, changed := player.inventory.Add(stack)
			for _, index := range changed {
				player.tryWrite(protocol.EncodeSetPlayerInventory(int32(index), player.inventory.Get(index).AppendSlot(nil)))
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

// refreshCartographyResult 把结果槽内容发送给客户端。
func (s *Server) refreshCartographyResult(player *session, state *cartographyState) {
	player.windowState++
	result := state.result()
	player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, cartographyResultSlot, result.AppendSlot(nil)))
}

// cartographyResultClick 处理结果槽点击。
func (s *Server) cartographyResultClick(player *session, b cartographySlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	moveResult := func() bool {
		result := b.state.result()
		if result.IsEmpty() {
			return false
		}
		// 先试排确认背包能容纳结果：取走失败时不能改变地图缩放/锁定。
		trial := snapshotBacking(b)
		remaining, _ := quickMoveArea(b, trial, result, cartographyResultSlot+1, cartographySlots, true)
		if !remaining.IsEmpty() {
			return false
		}
		result = s.applyMapPostProcessing(player, result)
		working := snapshotBacking(b)
		remaining, _ = quickMoveArea(b, working, result, cartographyResultSlot+1, cartographySlots, true)
		if !remaining.IsEmpty() {
			return false
		}
		applyWorking(b, cartographyResultSlot+1, working)
		b.state.consume()
		syncCartographyInputs(working, b.state)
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
			cursor = s.applyMapPostProcessing(player, result)
		case cursor.ItemID == result.ItemID && cursor.Count+result.Count <= cursor.MaxStack() && cursor.SameKind(result):
			result = s.applyMapPostProcessing(player, result)
			cursor.Count += result.Count
		default:
			return cursor
		}
		b.state.consume()
		syncCartographyInputs(working, b.state)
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
			result = s.applyMapPostProcessing(player, result)
			b.state.consume()
			syncCartographyInputs(working, b.state)
			s.dropFromContainer(player, result)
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
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil {
			return
		}
		book := held
		book.Count = 1
		entity.Items = []world.ContainerItem{containerItemFromStack(book)}
		entity.LecternPage = 0
		if err := w.SetBlockEntity(x, y, z, entity); err != nil {
			return
		}
		if !w.SetBlock(x, y, z, target) {
			return
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(target))
		remaining := held
		remaining.Count--
		if remaining.Count <= 0 {
			remaining = item.Empty()
		}
		player.inventory.Set(player.selectedHotbarSlot(), remaining)
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(player.selectedHotbarSlot()), remaining.AppendSlot(nil)))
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
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil || len(entity.Items) == 0 {
		return
	}
	book := stackFromContainer(entity.Items[0])
	if !book.IsEmpty() {
		s.dropFromContainer(breaker, book)
	}
	_ = w.RemoveBlockEntity(x, y, z)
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

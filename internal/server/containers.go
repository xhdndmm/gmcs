//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 容器交互：箱子、陷阱箱、木桶、发射器、投掷器、漏斗与潜影盒的槽位内容，
// 以及窗口内点击（取放、Shift 快速移动、数字键交换、丢弃、拖拽、双击收集）。
//
// 权威状态：容器内容保存在区块的方块实体中（随区块持久化）；打开期间由
// 服务器侧的 containerState 持有并在每次修改后写回区块，因此崩溃或重启
// 不会丢失已确认的物品移动。
//
// 处理型容器（熔炉家族/酿造台/切石机/锻造台/铁砧/砂轮/附魔台等）各自的
// 运行时状态与点击钩子在对应文件中实现；末影箱按玩家独立存储（ender_chest.go）。
// 玩家物品栏窗口（window 0）的 2×2 合成格与合成结果由 crafting.go 处理。

// containerDef 描述一种容器方块对应的菜单与方块实体参数。
type containerDef struct {
	// BlockEntityTypeID 是方块实体类型 ID（minecraft:block_entity_type）。
	BlockEntityTypeID int32
	// MenuType 是打开窗口时的菜单类型 ID（minecraft:menu）。
	MenuType int32
	// DoubleMenuType 是双箱窗口的菜单类型（原版 ChestMenu.sixRows 使用
	// minecraft:generic_9x6，6 行 54 格）；0 表示该容器不参与双箱合并。
	DoubleMenuType int32
	// Slots 是容器槽位数。
	Slots int
	// Title 是窗口标题（纯文本；原版使用翻译键，此处直接显示名称）。
	Title string
	// CookKind 非零时表示处理型容器（熔炉/高炉/烟熏炉）。
	CookKind registry.CookingKind
	// IsFurnace 标记熔炉类容器（有燃烧/烹饪进度，独立 Tick）。
	IsFurnace bool
	// IsHopper 标记漏斗（槽位由 hopperState 权威持有，参与物品传输 Tick）。
	IsHopper bool
	// IsBrewing 标记酿造台（槽位由 brewingState 权威持有，参与酿造 Tick）。
	IsBrewing bool
	// IsShulkerBox 标记潜影盒：内容不散落到世界，破坏时随掉落物品的
	// minecraft:container 组件转移（见 block_drops.go 的 dropBlockItem）。
	IsShulkerBox bool
	// IsBeacon 标记信标窗口：唯一的支付槽只接受原版 BEACON_PAYMENT_ITEMS 且堆叠
	// 上限 1；支付物品进入槽位即扣除并激活，效果选择由窗口按钮包负责（见
	// blocks.go 的信标说明）。
	IsBeacon bool
}

// 铜箱子（1.21.11）：CopperChestBlock 继承 ChestBlock，构造函数使用
// BlockEntityType.CHEST；block_entity_type 注册表没有独立的 copper_chest
// 条目，因此 8 个氧化/打蜡变体共用 ChestBlockEntity 与 27 格 generic_9x3
// 菜单。相邻两格同变体（同方块名）箱子与 minecraft:chest 一样通过
// f33ContDoubleChestPartner 合并为 54 格并改用 generic_9x6 菜单（原版
// ChestBlock 的 DoubleBlockCombiner）；gmcs 不维护 chest 的 facing/type
// 属性，配对与槽位顺序为近似。
const (
	copperChestBlockName = "minecraft:copper_chest"
	copperChestSlots     = 27
)

// copperChestBlockNames 是铜箱子的全部氧化/打蜡变体。铜傀儡的源谓词
// （BlockTags.COPPER_CHESTS）与容器注册共用此列表，避免两处名称漂移。
var copperChestBlockNames = [...]string{
	"minecraft:copper_chest",
	"minecraft:exposed_copper_chest",
	"minecraft:weathered_copper_chest",
	"minecraft:oxidized_copper_chest",
	"minecraft:waxed_copper_chest",
	"minecraft:waxed_exposed_copper_chest",
	"minecraft:waxed_weathered_copper_chest",
	"minecraft:waxed_oxidized_copper_chest",
}

// containerKey 是容器在某个维度中的方块坐标。
type containerKey struct {
	dim     world.Dimension
	x, y, z int
}

// entityContainerPos 是实体容器在 containerKey 中使用的越界哨兵坐标。
// 方块坐标永远不会达到 int 最大值，因此 (id, sentinel, sentinel) 不会与
// 方块容器冲突；这样避免为 redstone/fluid/crop 等热路径共享的
// containerKey 增加字段（每个 map 键都会变大）。
const entityContainerPos = int(^uint(0) >> 1)

// entityContainerKey 返回实体容器（箱子船/箱子矿车/箱子驴等）的 map 键。
func entityContainerKey(dim world.Dimension, entityID int32) containerKey {
	return containerKey{dim: dim, x: int(entityID), y: entityContainerPos, z: entityContainerPos}
}

// containerState 是一个已打开的容器内容；服务器侧权威状态。
type containerState struct {
	mu  sync.Mutex
	dim world.Dimension
	pos [3]int
	def *containerDef
	// furnace 非空时表示熔炉类容器：槽位与进度由 furnaceState 权威持有。
	furnace *furnaceState
	// hopper 非空时表示漏斗：槽位由 hopperState 权威持有（与传输 Tick 共享）。
	hopper *hopperState
	// brewing 非空时表示酿造台：槽位与进度由 brewingState 权威持有（与酿造 Tick 共享）。
	brewing *brewingState
	// crafter 非空时表示合成器：合成器不是可打开的容器，这里只承载运行时状态
	// （禁用槽位与上电沿锁存），槽位内容保存在区块方块实体中（见 crafting.go）。
	crafter *crafterState
	slots   []item.Stack
	// vehicle 非空时表示箱子船库存（内容不写入区块方块实体）。
	vehicle *vehicle
	// mob 非空时表示箱子驴/骡/羊驼的骑乘容器窗口（槽位为
	// [鞍, body 装备, 库存...]，关闭时写回 mob 字段）。
	mob *mob
	// merchant 非空时表示村民/流浪商人交易窗口（3 个槽位 + 玩家背包）。
	merchant *merchantState
	// doubleChest 标记 54 格双箱：pos 与 pos2 是两半坐标（按坐标排序的主/副），
	// 槽位 0–26 属于 pos、27–53 属于 pos2。原版 ChestBlock 的
	// DoubleBlockCombiner 把相邻同类型箱子合并成 CompoundContainer（6 行菜单）；
	// gmcs 的方块状态表不含箱子的 facing/type 属性，配对规则见
	// f33ContDoubleChestPartner（近似）。
	doubleChest bool
	pos2        [3]int
	// viewers 是当前打开该容器的玩家会话。
	viewers map[*session]struct{}
	// windowProperties 记录每个观察者已下发的窗口属性（熔炉 4 项、酿造台
	// 2 项，切片下标即客户端属性编号）。属性只在值变化时下发，避免每 tick
	// 重发相同进度；观察者关闭窗口或重新登记时删除记录，因此关闭再打开会
	// 重新下发全部属性。
	windowProperties map[*session][]int16
	// closed 表示容器方块已被破坏（窗口数据不再有效）。
	closed bool
}

// connContainer 返回会话当前打开的容器。生产路径由会话 goroutine 串行
// 读写；windowMu 为测试/关闭路径提供 happens-before 边。
func (s *session) connContainer() *containerState {
	s.windowMu.Lock()
	container := s.openContainer
	s.windowMu.Unlock()
	return container
}

// findBlockEntityType 查询方块实体类型与菜单类型 ID。
func resolveContainerDef(blockName, blockEntityName, menuName, title string, slots int) (*containerDef, bool) {
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", blockEntityName)
	if !ok {
		return nil, false
	}
	menuType, ok := registry.StaticEntryID("minecraft:menu", menuName)
	if !ok {
		return nil, false
	}
	if _, ok := registry.BlockStateIDs[blockName]; !ok {
		return nil, false
	}
	return &containerDef{BlockEntityTypeID: typeID, MenuType: menuType, Slots: slots, Title: title}, true
}

// resolveContainerDefs 构建“方块名 → 容器定义”表；缺失注册表数据时跳过该
// 容器类型（宁可不支持，也不发送错误的协议数据）。
func (s *Server) resolveContainerDefs() {
	defs := make(map[string]*containerDef)
	add := func(blockName, blockEntityName, menuName, title string, slots int) {
		def, ok := resolveContainerDef(blockName, blockEntityName, menuName, title, slots)
		if !ok {
			slog.Warn("容器类型不可用：注册表数据缺失", "block", blockName)
			return
		}
		defs[blockName] = def
	}
	// 双箱窗口必须使用 6 行菜单（原版 ChestMenu.sixRows → minecraft:generic_9x6）：
	// 用 9x3 菜单发送 54 个容器槽位会让客户端按 27 格解码，协议失步。
	f33ContSetDoubleChestMenu := func(def *containerDef) {
		if menu, ok := registry.StaticEntryID("minecraft:menu", "minecraft:generic_9x6"); ok {
			def.DoubleMenuType = menu
		}
	}
	add("minecraft:chest", "minecraft:chest", "minecraft:generic_9x3", "Chest", 27)
	add("minecraft:trapped_chest", "minecraft:trapped_chest", "minecraft:generic_9x3", "Trapped Chest", 27)
	if def, ok := defs["minecraft:chest"]; ok {
		f33ContSetDoubleChestMenu(def)
	}
	if def, ok := defs["minecraft:trapped_chest"]; ok {
		f33ContSetDoubleChestMenu(def)
	}
	// 铜箱子：8 个氧化/打蜡变体共用同一个 ChestBlockEntity 与 27 格菜单。
	// 所有变体共用同一个 *containerDef 指针：containerStillValid 以定义指针
	// 判定窗口是否有效，而 CopperChestBlock.shouldChangedStateKeepBlockEntity
	// 对 COPPER_CHESTS 标签返回 true（氧化/打蜡保留方块实体），已打开的窗口
	// 不应因方块名变化而被关闭。
	if def, ok := resolveContainerDef(copperChestBlockName, "minecraft:chest", "minecraft:generic_9x3", "Chest", copperChestSlots); ok {
		f33ContSetDoubleChestMenu(def)
		for _, name := range copperChestBlockNames {
			if _, exists := registry.BlockStateIDs[name]; !exists {
				slog.Warn("容器类型不可用：注册表数据缺失", "block", name)
				continue
			}
			defs[name] = def
		}
	} else {
		slog.Warn("容器类型不可用：注册表数据缺失", "block", copperChestBlockName)
	}
	add("minecraft:barrel", "minecraft:barrel", "minecraft:generic_9x3", "Barrel", 27)
	add("minecraft:dispenser", "minecraft:dispenser", "minecraft:generic_3x3", "Dispenser", 9)
	add("minecraft:dropper", "minecraft:dropper", "minecraft:generic_3x3", "Dropper", 9)
	// 漏斗：槽位由 hopperState 权威持有（参与物品传输 Tick）。
	if def, ok := resolveContainerDef("minecraft:hopper", "minecraft:hopper", "minecraft:hopper", "Hopper", 5); ok {
		def.IsHopper = true
		defs["minecraft:hopper"] = def
	} else {
		slog.Warn("容器类型不可用：注册表数据缺失", "block", "minecraft:hopper")
	}
	// 熔炉类：3 槽（原料/燃料/产物）+ 36 背包；带燃烧/烹饪进度。
	addFurnace := func(blockName, blockEntityName, menuName, title string, kind registry.CookingKind) {
		def, ok := resolveContainerDef(blockName, blockEntityName, menuName, title, 3)
		if !ok {
			slog.Warn("熔炉类型不可用：注册表数据缺失", "block", blockName)
			return
		}
		def.CookKind = kind
		def.IsFurnace = true
		defs[blockName] = def
	}
	addFurnace("minecraft:furnace", "minecraft:furnace", "minecraft:furnace", "Furnace", registry.CookingSmelting)
	addFurnace("minecraft:blast_furnace", "minecraft:blast_furnace", "minecraft:blast_furnace", "Blast Furnace", registry.CookingBlasting)
	addFurnace("minecraft:smoker", "minecraft:smoker", "minecraft:smoker", "Smoker", registry.CookingSmoking)
	// 酿造台：5 槽（3 瓶子 + 材料 + 燃料）；槽位由 brewingState 权威持有。
	if def, ok := resolveContainerDef("minecraft:brewing_stand", "minecraft:brewing_stand", "minecraft:brewing_stand", "Brewing Stand", brewingSlots); ok {
		def.IsBrewing = true
		defs["minecraft:brewing_stand"] = def
	} else {
		slog.Warn("容器类型不可用：注册表数据缺失", "block", "minecraft:brewing_stand")
	}
	// 信标：只有 1 个支付槽；Set Beacon Effect 包用于选择主/副效果（见 blocks.go 的
	// handleSetBeaconEffect）。
	if def, ok := resolveContainerDef(beaconBlockName, "minecraft:beacon", "minecraft:beacon", "Beacon", 1); ok {
		def.IsBeacon = true
		defs[beaconBlockName] = def
	} else {
		slog.Warn("容器类型不可用：注册表数据缺失", "block", beaconBlockName)
	}
	for _, name := range []string{
		"minecraft:shulker_box",
		"minecraft:white_shulker_box", "minecraft:orange_shulker_box", "minecraft:magenta_shulker_box",
		"minecraft:light_blue_shulker_box", "minecraft:yellow_shulker_box", "minecraft:lime_shulker_box",
		"minecraft:pink_shulker_box", "minecraft:gray_shulker_box", "minecraft:light_gray_shulker_box",
		"minecraft:cyan_shulker_box", "minecraft:purple_shulker_box", "minecraft:blue_shulker_box",
		"minecraft:brown_shulker_box", "minecraft:green_shulker_box", "minecraft:red_shulker_box",
		"minecraft:black_shulker_box",
	} {
		add(name, "minecraft:shulker_box", "minecraft:shulker_box", "Shulker Box", shulkerBoxSlots)
		if def, ok := defs[name]; ok {
			def.IsShulkerBox = true
		}
	}
	s.containerDefs = defs
}

// containerForState 返回方块状态对应的容器定义（非容器方块返回 nil）。
func (s *Server) containerForState(state uint16) (*containerDef, string, bool) {
	name, ok := s.blockNameOf(state)
	if !ok {
		return nil, "", false
	}
	def, ok := s.containerDefs[name]
	return def, name, ok
}

// f33ContMergeableChestBlockName 报告方块名是否参与双箱合并：普通箱子、陷阱箱与
// 8 个铜箱子变体（原版 ChestBlock 家族；木桶/潜影盒等不合并）。
func f33ContMergeableChestBlockName(name string) bool {
	if name == "minecraft:chest" || name == "minecraft:trapped_chest" {
		return true
	}
	_, ok := copperChestNameSet[name]
	return ok
}

// f33ContDoubleChestPartner 返回与 (pos, name) 可合并成双箱的另一半坐标。
//
// 原版依据：ChestBlock.getChestType 与 DoubleBlockCombiner 只把同一方块、
// 沿 facing 垂直轴相邻、且 type 为 left/right 的两格合并成 CompoundContainer。
// gmcs 的方块状态表（registry.BlockPropertyStates）不包含箱子，读不到
// facing/type 属性，因此这里按“同一方块名 + 水平相邻（Y 相同）+ 唯一候选”
// 判定（近似）：两侧都有箱子（T 形）时不合并，避免选出与原版 left/right
// 不同的一侧；放置路径也不写 type 属性。
func (s *Server) f33ContDoubleChestPartner(dim world.Dimension, pos [3]int, name string) ([3]int, bool) {
	if !f33ContMergeableChestBlockName(name) {
		return [3]int{}, false
	}
	w := s.worldFor(dim)
	if w == nil {
		return [3]int{}, false
	}
	partner, ok := s.f33ContUniqueChestNeighbor(w, pos, name)
	if !ok {
		return [3]int{}, false
	}
	// 必须双向唯一：一排 3 个以上箱子时每端都只能看见中间一个邻居，但中间
	// 能看见两个；要求邻居也只认这个方向，避免同一格被两对双箱同时占用。
	back, ok := s.f33ContUniqueChestNeighbor(w, partner, name)
	if !ok || back != pos {
		return [3]int{}, false
	}
	return partner, true
}

// f33ContUniqueChestNeighbor 返回 pos 唯一同方块的水平邻居（Y 相同）；
// 没有邻居或有多个邻居时 ok=false。
func (s *Server) f33ContUniqueChestNeighbor(w *world.World, pos [3]int, name string) ([3]int, bool) {
	var found [3]int
	count := 0
	for _, offset := range [4][3]int{{0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
		neighbor := [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]}
		neighborName, ok := s.blockNameOf(w.BlockAtNoLoad(neighbor[0], neighbor[1], neighbor[2]))
		if !ok || neighborName != name {
			continue
		}
		found = neighbor
		count++
		if count > 1 {
			return [3]int{}, false
		}
	}
	return found, count == 1
}

// f33ContContainerPosLess 给出双箱主/副半格的确定顺序（X → Z）。统一排序保证
// 从任意一半打开窗口或漏斗访问时槽位顺序一致（原版按 chest 的 type 属性区分
// left/right，本实现不维护该属性，属于近似）。
func f33ContContainerPosLess(a, b [3]int) bool {
	if a[0] != b[0] {
		return a[0] < b[0]
	}
	return a[2] < b[2]
}

// f33ContLoadContainerItems 把坐标处方块实体的槽位读入 dst（从 dst[0] 开始；
// dst 长度即槽位数）。方块实体缺失时保持 dst 不变（视为空容器）。
func (s *Server) f33ContLoadContainerItems(w *world.World, pos [3]int, dst []item.Stack) {
	if w == nil || len(dst) == 0 {
		return
	}
	state, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return
	}
	for i := range dst {
		if i < len(state.Items) && !state.Items[i].IsEmpty() {
			dst[i] = stackFromContainer(state.Items[i])
		}
	}
}

// openContainer 打开 (x, y, z) 处的容器：加载内容、登记视图、发送窗口数据。
// 由会话 goroutine 调用。
func (s *Server) openContainer(player *session, x, y, z int, def *containerDef, blockName string) {
	// 关闭上一个窗口（原版同一时间只允许一个容器窗口）。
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
	if player.getLectern() != nil {
		// 讲台窗口同样独占：不关闭会让旧讲台状态继续接收新窗口编号的按钮包
		// （翻页被误触发），书与页码也不会写回方块实体。
		s.closeLectern(player, false)
	}

	dim := player.dimensionID()
	// 双箱：相邻同类型箱子合并为 54 格（原版 DoubleBlockCombiner →
	// CompoundContainer；配对规则与槽位顺序见 f33ContDoubleChestPartner）。
	primary, secondary := [3]int{x, y, z}, [3]int{}
	hasPartner := false
	if partner, ok := s.f33ContDoubleChestPartner(dim, primary, blockName); ok && def.DoubleMenuType != 0 {
		secondary, hasPartner = partner, true
		if f33ContContainerPosLess(secondary, primary) {
			primary, secondary = secondary, primary
		}
	}
	// 与进行中的漏斗搬运事务串行化：载入内容与登记视图期间不允许搬运写回，
	// 否则窗口内的副本会覆盖搬运结果（或反之）。
	s.containerTransferMu.Lock()
	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		s.containerTransferMu.Unlock()
		return
	}
	if _, err := gameWorld.BlockEntityAt(primary[0], primary[1], primary[2]); err != nil {
		s.containerTransferMu.Unlock()
		slog.Debug("无法读取容器内容", "name", player.name, "error", err)
		return
	}
	slots := def.Slots
	if hasPartner {
		slots = def.Slots * 2
	}
	items := make([]item.Stack, slots)
	s.f33ContLoadContainerItems(gameWorld, primary, items[:def.Slots])
	if hasPartner {
		s.f33ContLoadContainerItems(gameWorld, secondary, items[def.Slots:])
	}

	container := s.registerViewerAt(dim, primary, secondary, hasPartner, def, items, player)
	s.containerTransferMu.Unlock()
	if def.IsFurnace {
		container.furnace = s.registerFurnace(dim, x, y, z)
		if container.furnace != nil {
			// 槽位统一由 furnaceState 持有（Tick 与窗口共用一份状态）。
			container.slots = container.furnace.slots[:]
		}
	}
	if def.IsHopper {
		container.hopper = s.registerHopper(dim, x, y, z)
		if container.hopper != nil {
			// 槽位统一由 hopperState 持有（传输 Tick 与窗口共用一份状态）。
			container.slots = container.hopper.slots[:]
		}
	}
	if def.IsBrewing {
		container.brewing = s.registerBrewing(dim, x, y, z)
		if container.brewing != nil {
			// 槽位统一由 brewingState 持有（酿造 Tick 与窗口共用一份状态）。
			container.slots = container.brewing.slots[:]
		}
	}
	player.setConnContainer(container)
	player.windowID = player.nextWindowID()
	player.windowState = 0

	menuType := def.MenuType
	if container.doubleChest {
		// 双箱使用 6 行菜单（原版 ChestMenu.sixRows → generic_9x6）。
		menuType = def.DoubleMenuType
	}
	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, def.Title)); err != nil {
		return
	}
	s.sendContainerContent(player, container)
	if container.brewing != nil {
		// 打开窗口时下发初始酿造进度与燃料次数。
		s.sendBrewingProperties(player, container)
	}
	if container.furnace != nil {
		// 打开窗口时下发初始燃烧剩余/总量与烹饪进度/总时长。
		s.sendFurnaceProperties(player, container)
	}
	// 开合动画广播给附近所有玩家（包括打开者本人）。
	s.broadcastContainerAction(container, true, nil)
}

// releaseCursor 在窗口关闭时处理光标物品：先放回物品栏，放不下则掉落到世界
// （与原版 AbstractContainerMenu#removed 的 dropOrPlaceInInventory 一致），
// 并把清空后的光标同步给客户端。由会话 goroutine 调用。
func (s *Server) releaseCursor(player *session) {
	cursor := player.getCursor()
	if cursor.IsEmpty() {
		return
	}
	var slotBuf [64]byte
	player.setCursor(item.Empty())
	player.tryWrite(protocol.EncodeSetCursorItem(item.Empty().AppendSlot(slotBuf[:0])))
	remaining, changed := player.inventory.Add(cursor)
	for _, slot := range changed {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(slotBuf[:0])))
	}
	if remaining > 0 {
		cursor.Count = remaining
		s.dropFromContainer(player, cursor)
	}
}

// registerViewer 把玩家加入容器的观察者集合；容器已在打开状态时复用同一状态。
// 该入口用于不合并的单格容器（测试与既有调用方保持原签名）。
func (s *Server) registerViewer(dim world.Dimension, x, y, z int, def *containerDef, items []item.Stack, player *session) *containerState {
	return s.registerViewerAt(dim, [3]int{x, y, z}, [3]int{}, false, def, items, player)
}

// registerViewerAt 登记容器观察者；hasSecondary 为真时把双箱的两半坐标都映射到
// 同一份 54 格状态，因此从任意一半打开窗口/漏斗访问都会命中同一权威副本
// （原版 CompoundContainer 的两半共享查看者计数与内容）。
// 若该坐标已有单箱窗口（例如另一半窗口仍开着），复用已有状态而不创建第二份
// 副本（此时窗口降级为 27 格，避免物品复制）。
func (s *Server) registerViewerAt(dim world.Dimension, primary, secondary [3]int, hasSecondary bool, def *containerDef, items []item.Stack, player *session) *containerState {
	primaryKey := containerKey{dim: dim, x: primary[0], y: primary[1], z: primary[2]}
	secondaryKey := containerKey{dim: dim, x: secondary[0], y: secondary[1], z: secondary[2]}

	s.containerMu.Lock()
	container := s.containers[primaryKey]
	if container == nil && hasSecondary {
		container = s.containers[secondaryKey]
	}
	if container != nil {
		// 已关闭（方块被破坏/爆炸）的副本不能复用：否则新窗口会拿到
		// closed=true 的旧 54 格状态并在第一次点击时立即关闭。清理它
		// 在双箱两半坐标上的映射后重新创建。
		container.mu.Lock()
		closed := container.closed
		container.mu.Unlock()
		if closed {
			if container.doubleChest {
				for _, at := range [2][3]int{container.pos, container.pos2} {
					key := containerKey{dim: dim, x: at[0], y: at[1], z: at[2]}
					if s.containers[key] == container {
						delete(s.containers, key)
					}
				}
			}
			container = nil
		}
	}
	if container == nil || container.crafter != nil {
		// 该坐标可能残留合成器的运行时状态（合成器不是可打开的容器）：
		// 新的容器窗口必须使用全新的窗口状态。
		container = &containerState{
			dim: dim, pos: primary, def: def, slots: items, viewers: make(map[*session]struct{}),
			doubleChest: hasSecondary, pos2: secondary,
		}
		s.containers[primaryKey] = container
		if hasSecondary {
			s.containers[secondaryKey] = container
		}
	}
	s.containerMu.Unlock()

	container.mu.Lock()
	container.viewers[player] = struct{}{}
	// 重新登记观察者时丢弃旧属性记录：新窗口必须重新收到全部属性。
	delete(container.windowProperties, player)
	pos, pos2, doubleChest := container.pos, container.pos2, container.doubleChest
	container.mu.Unlock()
	// 陷阱箱打开时向相邻方块/红石供电（原版 ChestBlockEntity.startOpen →
	// level.updateNeighborsAt，TrappedChestBlock.getSignal 读取打开人数）。
	s.updateTrappedChestSignal(dim, pos)
	if doubleChest {
		s.updateTrappedChestSignal(dim, pos2)
	}
	return container
}

// registerEntityViewer 把玩家加入实体容器（箱子船/箱子矿车/箱子驴等）的
// 观察者集合。实体容器以 (维度, 实体 ID) 为键，同一实体的多个观察者共享
// 同一份槽位，避免各自持有一份副本造成复制/丢失物品。
func (s *Server) registerEntityViewer(dim world.Dimension, entityID int32, def *containerDef, items []item.Stack, m *mob, v *vehicle, player *session) *containerState {
	key := entityContainerKey(dim, entityID)
	s.containerMu.Lock()
	container := s.containers[key]
	if container == nil {
		container = &containerState{
			dim: dim, def: def, slots: items, viewers: make(map[*session]struct{}),
			mob: m, vehicle: v,
		}
		s.containers[key] = container
	}
	s.containerMu.Unlock()

	container.mu.Lock()
	container.viewers[player] = struct{}{}
	container.mu.Unlock()
	return container
}

// containerMapKey 返回当前容器在 s.containers 中的键。
func containerMapKey(container *containerState) containerKey {
	if container.mob != nil {
		return entityContainerKey(container.dim, container.mob.ID)
	}
	if container.vehicle != nil {
		return entityContainerKey(container.dim, container.vehicle.ID)
	}
	return containerKey{
		dim: container.dim, x: container.pos[0], y: container.pos[1], z: container.pos[2],
	}
}

// closeEntityContainer 标记实体容器已失效（实体被移除/死亡）。已在窗口内的
// 玩家在仍有效检查时收到关闭包；这里不写回内容，避免把已掉落/已删除的
// 库存重新创建。
func (s *Server) closeEntityContainer(dim world.Dimension, entityID int32) {
	if entityID == 0 {
		return
	}
	s.containerMu.Lock()
	container := s.containers[entityContainerKey(dim, entityID)]
	s.containerMu.Unlock()
	if container == nil {
		return
	}
	container.mu.Lock()
	container.closed = true
	container.mu.Unlock()
}

// closeWindowOutOfReach 在玩家离开窗口方块的交互距离时关闭窗口
// （原版 ServerPlayer#tick 中 `if (containerMenu != inventoryMenu &&
// !containerMenu.stillValid(this)) closeContainer()`）。由会话读循环在每个
// 数据包处理后调用，因此不会跨 goroutine 修改会话状态；没有窗口时开销为
// 一次原子读。
func (s *Server) closeWindowOutOfReach(player *session) {
	switch {
	case player.connContainer() != nil:
		container := player.connContainer()
		if container.vehicle != nil || container.mob != nil {
			if !s.entityContainerStillValid(player, container) {
				s.closeContainer(player, true)
			}
		} else if container.merchant != nil {
			if !s.merchantStillValid(player, container.merchant) {
				s.closeContainer(player, true)
			}
		} else {
			container.mu.Lock()
			cdim, cpos := container.dim, container.pos
			container.mu.Unlock()
			if player.dimensionID() != cdim || !player.withinContainerReach(cpos[0], cpos[1], cpos[2]) {
				s.closeContainer(player, true)
			}
		}
	case player.getAnvil() != nil:
		if state := player.getAnvil(); !s.anvilStillValid(player, state) {
			s.closeAnvil(player, true)
		}
	case player.getGrindstone() != nil:
		if state := player.getGrindstone(); !s.grindstoneStillValid(player, state) {
			s.closeGrindstone(player, true)
		}
	case player.getEnchanting() != nil:
		if state := player.getEnchanting(); !s.enchantingStillValid(player, state) {
			s.closeEnchanting(player, true)
		}
	case player.getLoom() != nil:
		if state := player.getLoom(); !s.loomStillValid(player, state) {
			s.closeLoom(player, true)
		}
	case player.getCartography() != nil:
		if state := player.getCartography(); !s.cartographyStillValid(player, state) {
			s.closeCartography(player, true)
		}
	case player.getLectern() != nil:
		if state := player.getLectern(); !s.lecternStillValid(player, state) {
			s.closeLectern(player, true)
		}
	case player.getStonecutter() != nil:
		state := player.getStonecutter()
		state.mu.Lock()
		dim, pos := state.dim, state.pos
		state.mu.Unlock()
		if player.dimensionID() != dim || !player.withinContainerReach(pos[0], pos[1], pos[2]) {
			s.closeStonecutter(player, true)
		}
	case player.getSmithing() != nil:
		state := player.getSmithing()
		state.mu.Lock()
		dim, pos := state.dim, state.pos
		state.mu.Unlock()
		if player.dimensionID() != dim || !player.withinContainerReach(pos[0], pos[1], pos[2]) {
			s.closeSmithing(player, true)
		}
	case player.getOpenCraft() != nil:
		state := player.getOpenCraft()
		state.mu.Lock()
		dim, pos, hasPos := state.dim, state.pos, state.hasPos
		state.mu.Unlock()
		// 工作台/切石机等窗口只校验距离（方块被破坏时由方块更新路径关闭）。
		if hasPos && (player.dimensionID() != dim || !player.withinContainerReach(pos[0], pos[1], pos[2])) {
			s.closeCrafting(player, true)
		}
	}
}

// entityContainerStillValid 报告实体容器（箱子船/箱子矿车/箱子驴等）是否仍
// 有效：实体仍存在、未死亡、同维度且在交互距离内。
func (s *Server) entityContainerStillValid(player *session, container *containerState) bool {
	container.mu.Lock()
	closed := container.closed
	m, v := container.mob, container.vehicle
	container.mu.Unlock()
	if closed || player == nil {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	dim := player.dimensionID()
	if m != nil {
		s.entityMu.Lock()
		current := s.mobs[m.ID]
		if current != m || m.Dead || m.Dim != dim || !m.Chest {
			s.entityMu.Unlock()
			return false
		}
		x, y, z := m.X, m.Y, m.Z
		s.entityMu.Unlock()
		return math.Hypot(px-x, pz-z) <= playerEntityInteractionRange(player) && math.Abs(py-y) <= 3
	}
	if v != nil {
		s.entityMu.Lock()
		current := s.vehicles[v.ID]
		if current != v || v.Dim != dim {
			s.entityMu.Unlock()
			return false
		}
		x, y, z := v.X, v.Y, v.Z
		s.entityMu.Unlock()
		return math.Hypot(px-x, pz-z) <= playerEntityInteractionRange(player) && math.Abs(py-y) <= 3
	}
	return false
}

// setConnContainer 设置当前打开的原版容器窗口（受 windowMu 保护）。
func (s *session) setConnContainer(container *containerState) {
	s.windowMu.Lock()
	s.openContainer = container
	s.windowMu.Unlock()
}

// closeContainer 关闭玩家当前的容器窗口：退出观察者集合，最后一个观察者
// 离开时把内容写回区块并移除服务器侧状态。sendClose 表示是否向客户端发送
// Close Container（客户端主动关闭时为 false）。
// 由会话 goroutine 调用。
func (s *Server) closeContainer(player *session, sendClose bool) {
	container := player.connContainer()
	if container == nil {
		return
	}
	player.setConnContainer(nil)
	s.releaseCursor(player)
	player.drag = nil
	windowID := player.windowID

	container.mu.Lock()
	delete(container.viewers, player)
	delete(container.windowProperties, player)
	empty := len(container.viewers) == 0
	closed := container.closed
	container.mu.Unlock()

	if !closed {
		// 容器仍有效：把内容写回区块（熔炉/酿造台额外写回进度）。
		switch {
		case container.furnace != nil:
			s.flushFurnace(container.furnace)
		case container.brewing != nil:
			s.flushBrewing(container.brewing)
		case container.merchant != nil:
			s.closeMerchant(player, container)
		case container.crafter != nil:
			s.flushCrafterState(container, empty)
		default:
			s.flushContainer(container)
		}
	}
	if empty {
		if !closed && container.crafter != nil {
			// 合成器已在 flushCrafterState 中与方块实体同步并清空窗口槽位副本（仅保留运行时状态）。
		} else {
			key := containerMapKey(container)
			s.containerMu.Lock()
			// 仅当映射仍指向同一状态时删除（避免与重新打开竞态）。
			if s.containers[key] == container {
				delete(s.containers, key)
			}
			// 双箱的两半坐标都映射到同一状态，必须一并删除；否则再次打开时会
			// 复用已关闭的 54 格副本（幽灵窗口）。
			if container.doubleChest {
				partnerKey := containerKey{dim: container.dim, x: container.pos2[0], y: container.pos2[1], z: container.pos2[2]}
				if s.containers[partnerKey] == container {
					delete(s.containers, partnerKey)
				}
			}
			s.containerMu.Unlock()
		}
	}
	if sendClose {
		player.tryWrite(protocol.EncodeContainerClose(windowID))
	}
	if !closed && container.vehicle == nil && container.mob == nil && container.merchant == nil {
		s.broadcastContainerAction(container, false, nil)
	}
	// 最后一个观察者离开时陷阱箱停止供电：原版 ChestBlockEntity.stopOpen 同样
	// 调用 level.updateNeighborsAt 让相邻红石重新读取 getSignal。
	if empty && !closed && container.vehicle == nil && container.mob == nil && container.merchant == nil {
		s.updateTrappedChestSignal(container.dim, container.pos)
		if container.doubleChest {
			s.updateTrappedChestSignal(container.dim, container.pos2)
		}
	}
}

// destroyContainer 处理容器方块被破坏：关闭所有观察窗口并把内容掉落到世界。
// breaker 是破坏方块的会话（为 nil 表示非玩家来源，如爆炸）。
//
// 其他会话的窗口只发送关闭包（不直接改它们的会话状态：窗口字段由各会话
// 串行访问）；它们的读循环会在下一个数据包时经 stillValid 校验清理状态。
func (s *Server) destroyContainer(dim world.Dimension, breaker *session, x, y, z int, def *containerDef) {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.containerMu.Lock()
	container := s.containers[key]
	if s.containers[key] == container {
		delete(s.containers, key)
	}
	if container != nil && container.doubleChest {
		// 双箱两半坐标映射到同一状态；破坏任意一半都要注销两个键（被破坏的
		// 那一半可能就是副箱 pos2，不能只按 pos2 删除）。
		for _, at := range [2][3]int{container.pos, container.pos2} {
			partnerKey := containerKey{dim: dim, x: at[0], y: at[1], z: at[2]}
			if s.containers[partnerKey] == container {
				delete(s.containers, partnerKey)
			}
		}
	}
	s.containerMu.Unlock()

	var (
		doubleContents []item.Stack
		doublePrimary  [3]int
		doublePartner  [3]int
	)
	if container != nil {
		container.mu.Lock()
		container.closed = true
		if container.doubleChest {
			// 双箱：54 格内容全部属于同一个 CompoundContainer，破坏一半时
			// 先拷出全部内容（后续清空副本不会丢失）。
			doublePrimary, doublePartner = container.pos, container.pos2
			doubleContents = append([]item.Stack(nil), container.slots...)
		}
		// 内容已掉落到世界：清空服务器侧副本，关闭窗口时不会写回物品。
		switch {
		case container.hopper != nil:
			// 漏斗槽位由 hopperState 权威持有（与传输 Tick 共用），在其锁内清空。
			container.hopper.mu.Lock()
			for i := range container.hopper.slots {
				container.hopper.slots[i] = item.Empty()
			}
			container.hopper.mu.Unlock()
		case container.furnace != nil:
			// 熔炉槽位同理由 furnaceState 权威持有（与燃烧 Tick 共用）。
			container.furnace.mu.Lock()
			for i := range container.furnace.slots {
				container.furnace.slots[i] = item.Empty()
			}
			container.furnace.dirty = true
			container.furnace.mu.Unlock()
		case container.brewing != nil:
			// 酿造台槽位同理由 brewingState 权威持有（与酿造 Tick 共用）。
			container.brewing.mu.Lock()
			for i := range container.brewing.slots {
				container.brewing.slots[i] = item.Empty()
			}
			container.brewing.dirty = true
			container.brewing.mu.Unlock()
		default:
			for i := range container.slots {
				container.slots[i] = item.Empty()
			}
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
		for _, viewer := range viewers {
			if viewer == breaker {
				continue
			}
			viewer.tryWrite(protocol.EncodeContainerClose(viewer.windowID))
		}
		if breaker != nil && breaker.connContainer() == container {
			s.closeContainer(breaker, true)
		}
		s.broadcastContainerAction(container, false, nil)
	}
	if container != nil && container.doubleChest {
		// 双箱：原版破坏任意一半会连带破坏另一半并掉落 54 格内容
		// （ChestBlock.onRemove → DoubleBlockCombiner）。gmcs 不联动破坏另一半
		// 方块，但必须把合并库存全部掉落到被破坏的半格中心并清除两半的方块
		// 实体，否则窗口里的物品会直接丢失（近似：另一半方块保留为空箱子）。
		w := s.worldFor(dim)
		if w != nil {
			for _, stack := range doubleContents {
				if stack.IsEmpty() {
					continue
				}
				vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
				vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
				s.spawnItem(dim, stack, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, vx, 0.2, vz, itemPickupDelayPlayer)
			}
			for _, pos := range [2][3]int{doublePrimary, doublePartner} {
				if err := w.RemoveBlockEntity(pos[0], pos[1], pos[2]); err != nil {
					slog.Error("清除双箱方块实体失败", "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
				}
			}
		}
		return
	}
	if !def.IsShulkerBox {
		s.dropContainerContents(dim, x, y, z, def)
		return
	}
	// 潜影盒：内容不散落到世界，而是留到掉落物生成时写进物品的
	// minecraft:container 组件（原版 loot_table/blocks/shulker_box 的
	// copy_components：方块实体内容 → 掉落物品组件）。
	//
	// 不产生掉落的破坏路径（创造模式、doTileDrops 关闭）必须在这些直接丢弃内容，
	// 否则带内容的方块实体会残留在空气位置，同坐标重新放置容器时变成幽灵物品。
	// 这里的判定与 mining.go 的掉落门控一致（潜影盒 requires=false，因此
	// miningHasCorrectToolForDrops 恒为 true）。
	if !s.rules.doTileDrops.Load() || (breaker != nil && breaker.gameModeID() == uint8(config.GameModeCreative)) {
		if w := s.worldFor(dim); w != nil {
			if err := w.RemoveBlockEntity(x, y, z); err != nil {
				slog.Error("清除潜影盒内容失败", "x", x, "y", y, "z", z, "error", err)
			}
		}
	}
}

// shulkerBoxSlots 是潜影盒的槽位数（原版 ShulkerBoxBlockEntity.CONTAINER_SIZE）。
const shulkerBoxSlots = 27

// isShulkerBoxBlockName 报告方块名是否为潜影盒（无色或 16 色）。
func isShulkerBoxBlockName(name string) bool {
	return name == "minecraft:shulker_box" || strings.HasSuffix(name, "_shulker_box")
}

// isShulkerBoxItem 报告物品是否为潜影盒（原版 ShulkerBoxBlockEntity.canPlaceItem：
// 任何潜影盒都不能放进潜影盒，避免递归存储）。
func isShulkerBoxItem(itemID int32) bool {
	if registry.ItemInTag("minecraft:shulker_boxes", itemID) {
		return true
	}
	name, ok := registry.ItemName(itemID)
	return ok && isShulkerBoxBlockName(name)
}

// shulkerBoxBlockEntityType 返回潜影盒方块实体类型 ID。
func shulkerBoxBlockEntityType() (int32, bool) {
	return registry.StaticEntryID("minecraft:block_entity_type", "minecraft:shulker_box")
}

// takeShulkerBoxContents 取出潜影盒方块实体的 27 槽内容并清空方块实体。
// 非潜影盒方块返回 (nil, false)；潜影盒返回 27 个槽位（空槽为空堆栈），
// 调用方据此判断是否写 container 组件（空盒不写）。
func (s *Server) takeShulkerBoxContents(dim world.Dimension, state uint16, x, y, z int) ([]item.Stack, bool) {
	name, ok := s.blockNameOf(state)
	if !ok || !isShulkerBoxBlockName(name) {
		return nil, false
	}
	slots := make([]item.Stack, shulkerBoxSlots)
	w := s.worldFor(dim)
	if w == nil {
		return slots, true
	}
	if entity, err := w.BlockEntityAt(x, y, z); err == nil {
		for i := 0; i < len(slots) && i < len(entity.Items); i++ {
			if !entity.Items[i].IsEmpty() {
				slots[i] = stackFromContainer(entity.Items[i])
			}
		}
	}
	if err := w.RemoveBlockEntity(x, y, z); err != nil {
		slog.Error("清除潜影盒方块实体失败", "x", x, "y", y, "z", z, "error", err)
	}
	return slots, true
}

// restoreShulkerBoxContents 在放置潜影盒后把物品的 container 组件恢复为方块实体
// 内容（原版：潜影盒放置时内容跟随物品进入方块）。空盒/无组件时写入全空内容，
// 由 world.BlockEntity.Empty 语义清掉同坐标的残留方块实体（不留幽灵内容）。
func (s *Server) restoreShulkerBoxContents(w *world.World, dim world.Dimension, x, y, z int, stack item.Stack) {
	if w == nil || stack.IsEmpty() {
		return
	}
	slots, ok := stack.ContainerContents()
	if !ok {
		return // 负载损坏：不覆盖，避免把内容静默丢弃
	}
	typeID, ok := shulkerBoxBlockEntityType()
	if !ok {
		return
	}
	items := make([]world.ContainerItem, shulkerBoxSlots)
	for i := 0; i < len(items) && i < len(slots); i++ {
		items[i] = containerItemFromStack(slots[i])
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{TypeID: typeID, Items: items}); err != nil {
		slog.Error("恢复潜影盒内容失败", "dimension", dim, "x", x, "y", y, "z", z, "error", err)
	}
}

// 收纳袋（minecraft:bundle）：内容保存在物品的 minecraft:bundle_contents 组件
// （ID 48），不是潜影盒使用的 minecraft:container（ID 73）。
//
// 本服务器实现的交互（客户端界面不实现）：
//   - 主手收纳袋 + 副手非空且不是收纳袋 → 按容量把副手物品尽量存入；
//   - 主手收纳袋 + 副手空 → 取出选中条目的一件（未选中时为最后存入的条目），
//     优先放回背包，背包满则掉落到玩家脚下，并开始每 2 tick 一件的长按取出；
//   - 窗口右键：光标物品点入收纳袋 / 光标收纳袋把槽位物品存入（见
//     clickBundleContainer）；
//   - 副手收纳袋不响应右键（方向只定义主手收纳袋）。
//
// 与原版 1.21.11（反编译 BundleItem）的差异：原版右键是“按住使用、每 2 tick
// 丢出一件、最长 200 tick”，存入只能通过容器的叠加点击；本实现按功能规格保留
// “一次右键立即取出一件”，再按原版节奏继续长按取出；拒绝嵌套收纳袋（原版
// 允许嵌套，权重 1/16 + 内容权重）；物品冷却不实现。
//
// 音效为近似：原版在开始使用（drop_contents）、取出（remove_one）与点击存入
// （insert/insert_fail）时使用 SoundSource.PLAYERS 的事件，这里按成功/失败
// 对应播放 insert/insert_fail/remove_one。
func (s *Server) useBundle(player *session, slot int, stack item.Stack) {
	const other = item.SlotOffhand
	var slotBuf [64]byte
	source := player.inventory.Get(other)
	if source.IsEmpty() {
		bundle, taken, ok := s.takeBundleItem(player, slot, stack)
		if !ok {
			return
		}
		player.inventory.Set(slot, bundle)
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), bundle.AppendSlot(slotBuf[:0])))
		s.playBundleSound(player, bundleSoundRemoveOne)
		s.givePlayerItem(player, taken)
		// 原版 BundleItem.onUseTick 每 2 tick 再取一件，最长 200 tick；首件已在
		// 上面立即取出（功能规格差异）。
		if remaining, valid := bundle.BundleContents(); valid && len(remaining) > 0 {
			player.startBundleUse(slot, time.Now())
		}
		return
	}
	player.stopBundleUse()
	bundle, rest, moved, ok := stack.BundleInsert(source)
	if !ok {
		return
	}
	if moved <= 0 {
		// 原版点不进去时播放 insert_fail（BundleItem.overrideOtherStackedOnMe）。
		s.playBundleSound(player, bundleSoundInsertFail)
		return
	}
	player.clearBundleSelection(slot)
	player.inventory.Set(slot, bundle)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), bundle.AppendSlot(slotBuf[:0])))
	s.playBundleSound(player, bundleSoundInsert)
	player.inventory.Set(other, rest)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(other), rest.AppendSlot(slotBuf[:0])))
}

// 收纳袋音效事件（1.21.11 sound_event 注册表）。
const (
	bundleSoundInsert     = "minecraft:item.bundle.insert"
	bundleSoundInsertFail = "minecraft:item.bundle.insert_fail"
	bundleSoundRemoveOne  = "minecraft:item.bundle.remove_one"
)

// playBundleSound 向附近玩家广播收纳袋音效（原版 BundleItem 使用
// SoundSource.PLAYERS）。缺少注册表条目时静默跳过。
func (s *Server) playBundleSound(player *session, soundName string) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", soundName)
	if !ok {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	s.writeToNearbyPlayers(
		protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer, x, y, z, 1, 1, 0),
		player.dimensionID(), x, z, nil)
}

// takeBundleItem 从槽位收纳袋取出选中条目的一件物品；选中下标失效（内容被
// 替换、条目已取空）时回退到内容列表首项（原版“最后存入”）。取出后若选中
// 条目已不存在，清除该槽位的选择。
func (s *Server) takeBundleItem(player *session, slot int, stack item.Stack) (bundle, taken item.Stack, ok bool) {
	index := player.bundleSelectedIndex(slot)
	bundle, taken, ok = stack.BundleTakeAt(index)
	if !ok {
		player.clearBundleSelection(slot)
		index = 0
		bundle, taken, ok = stack.BundleTakeAt(0)
		if !ok {
			return stack, item.Empty(), false
		}
	}
	if remaining, valid := bundle.BundleContents(); !valid || index >= len(remaining) {
		player.clearBundleSelection(slot)
	}
	return bundle, taken, true
}

// bundleSelectedIndex 返回槽位收纳袋的选中条目下标（无选择时 0 = 最后存入）。
func (s *session) bundleSelectedIndex(slot int) int {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	if index, ok := s.bundleSelection[slot]; ok {
		return index
	}
	return 0
}

// setBundleSelectedIndex 记录槽位的选中条目下标。
func (s *session) setBundleSelectedIndex(slot, index int) {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	if s.bundleSelection == nil {
		s.bundleSelection = make(map[int]int)
	}
	s.bundleSelection[slot] = index
}

// clearBundleSelection 清除槽位的选中条目。
func (s *session) clearBundleSelection(slot int) {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	delete(s.bundleSelection, slot)
}

// handleSelectBundleItem 记录玩家在收纳袋界面选中的条目（原版
// ServerboundSelectBundleItemPacket 的服务端语义：按槽位保存 bundle_contents
// 列表下标）。
//
// 与原版差异：slot 使用物品栏槽位（接入该网络包时需按窗口槽位映射）；协议层
// 尚未解析 ServerboundSelectBundleItemPacket，因此该入口目前由测试直接调用，
// 作为接入该数据包时的服务端入口。索引越界、空条目或槽位不是收纳袋时返回
// false 且不改变选择。
func (s *Server) handleSelectBundleItem(player *session, slot, index int) bool {
	stack := player.inventory.Get(slot)
	if !stack.IsBundle() {
		return false
	}
	items, valid := stack.BundleContents()
	if !valid || index < 0 || index >= len(items) || items[index].IsEmpty() {
		return false
	}
	player.setBundleSelectedIndex(slot, index)
	return true
}

// clickBundleContainer 处理收纳袋相关的窗口右键点击（原版 1.21.11 BundleItem
// 的 overrideStackedOnOther / overrideOtherStackedOnMe 近似）：
//   - 光标持有收纳袋（数量 1）+ 右键有物品的槽位 → 把槽位物品尽量存入；
//   - 光标持有普通物品 + 右键收纳袋槽位 → 把光标物品尽量存入。
//
// 与原版差异：原版由客户端 tooltip 选择条目（ServerboundSelectBundleItemPacket），
// 点击路径这里固定取内容列表首项；原版还能用光标收纳袋右键空槽位取出一件，
// 本实现保留普通右键放置收纳袋的行为（世界右键已可取出一件）。存入复用
// BundleInsert 的权重/堆叠合并语义。返回 handled=true 时调用方跳过普通点击。
func (s *Server) clickBundleContainer(player *session, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) (item.Stack, bool) {
	if click.Mode != protocol.ClickModePickup || click.MouseButton != 1 {
		return cursor, false
	}
	slot := int(click.Slot)
	switch {
	case cursor.IsBundle() && cursor.Count == 1 && !working[slot].IsEmpty():
		bundle, rest, moved, ok := cursor.BundleInsert(working[slot])
		if !ok {
			return cursor, false
		}
		if moved <= 0 {
			s.playBundleSound(player, bundleSoundInsertFail)
			return cursor, true
		}
		working[slot] = rest
		s.playBundleSound(player, bundleSoundInsert)
		return bundle, true
	case working[slot].IsBundle() && working[slot].Count == 1 && !cursor.IsEmpty():
		bundle, rest, moved, ok := working[slot].BundleInsert(cursor)
		if !ok {
			return cursor, false
		}
		if moved <= 0 {
			s.playBundleSound(player, bundleSoundInsertFail)
			return cursor, true
		}
		working[slot] = bundle
		s.playBundleSound(player, bundleSoundInsert)
		return rest, true
	}
	return cursor, false
}

// broadcastContainerAction 向附近玩家广播箱子开合动画（Block Action）。
// 原版中参数 B 是观察者数量，这里取当前窗口观察者数。
func (s *Server) broadcastContainerAction(container *containerState, open bool, except *session) {
	blockName, ok := s.blockNameForContainer(container)
	if !ok {
		return
	}
	// F45：箱子/木桶/潜影盒/末影箱的开合音效（原版 BlockSetType）。
	s.playContainerOpenCloseSoundF45(container.dim, container.pos, blockName, open)
	blockID, ok := registry.StaticEntryID("minecraft:block", blockName)
	if !ok {
		return
	}
	container.mu.Lock()
	viewers := len(container.viewers)
	doubleChest, pos2 := container.doubleChest, container.pos2
	container.mu.Unlock()

	var paramA uint8
	if open {
		paramA = 1
	}
	paramB := uint8(min(viewers, 255))
	packet := protocol.EncodeBlockAction(container.pos[0], container.pos[1], container.pos[2], paramA, paramB, blockID)
	// 双箱两半各自播放开合动画（原版 ChestBlock.triggerEvent 对 CompoundContainer
	// 的两个 BlockEntity 分别广播 Block Action）。
	var partnerPacket []byte
	if doubleChest {
		partnerPacket = protocol.EncodeBlockAction(pos2[0], pos2[1], pos2[2], paramA, paramB, blockID)
	}
	// 只发给同维度附近的玩家（距离与方块更新一致）。
	cx := float64(container.pos[0]) + 0.5
	cz := float64(container.pos[2]) + 0.5
	const maxRangeSq = mobMoveBroadcastRange * mobMoveBroadcastRange
	for _, other := range s.playerSnapshot() {
		if other == except || !other.isJoined() || other.dimensionID() != container.dim {
			continue
		}
		px, _, pz, _, _ := other.playerPosition()
		dx, dz := px-cx, pz-cz
		if dx*dx+dz*dz > maxRangeSq {
			continue
		}
		other.tryWrite(packet)
		if partnerPacket != nil {
			other.tryWrite(partnerPacket)
		}
	}
}

// blockNameForContainer 返回容器方块当前的名字（用于 Block Action 的方块 ID）。
// 铜箱子 8 个变体共用一个 containerDef，不能只靠定义指针反查（map 迭代顺序
// 不确定会选中错误的氧化等级）；方块容器优先读取坐标处的实际方块状态。
func (s *Server) blockNameForContainer(container *containerState) (string, bool) {
	if container.vehicle == nil && container.mob == nil && container.merchant == nil {
		gameWorld := s.worldFor(container.dim)
		if gameWorld == nil {
			return "", false
		}
		name, ok := s.blockNameOf(gameWorld.BlockAtNoLoad(
			container.pos[0], container.pos[1], container.pos[2]))
		if !ok {
			return "", false
		}
		def, known := s.containerDefs[name]
		return name, known && def == container.def
	}
	for name, def := range s.containerDefs {
		if def == container.def {
			return name, true
		}
	}
	return "", false
}

// sendWindowProperties 把窗口属性同步给单个观察者：props 按客户端属性编号
// 排列，只下发与上次不同的项（首次下发全部）。记录按观察者保存，关闭窗口或
// 重新登记观察者时清除，因此关闭再打开会重新下发全部属性。
func (s *Server) sendWindowProperties(container *containerState, viewer *session, props []int16) {
	windowID := viewer.windowID
	container.mu.Lock()
	if container.windowProperties == nil {
		container.windowProperties = make(map[*session][]int16)
	}
	last := container.windowProperties[viewer]
	if len(last) == len(props) {
		same := true
		for i, v := range props {
			if last[i] != v {
				same = false
				break
			}
		}
		if same {
			container.mu.Unlock()
			return
		}
	}
	var changedBuf [8]int
	changed := changedBuf[:0]
	for index, value := range props {
		if index >= len(last) || last[index] != value {
			changed = append(changed, index)
		}
	}
	if cap(last) >= len(props) {
		next := last[:len(props)]
		copy(next, props)
		container.windowProperties[viewer] = next
	} else {
		next := make([]int16, len(props))
		copy(next, props)
		container.windowProperties[viewer] = next
	}
	container.mu.Unlock()
	for _, index := range changed {
		viewer.tryWrite(protocol.EncodeSetContainerProperty(windowID, int16(index), props[index]))
	}
}

// broadcastWindowProperties 把窗口属性同步给容器的全部观察者（逐个比较，
// 只下发变化项）。
func (s *Server) broadcastWindowProperties(container *containerState, props []int16) {
	container.mu.Lock()
	if len(container.viewers) == 0 {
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
	for _, viewer := range viewers {
		s.sendWindowProperties(container, viewer, props)
	}
}

// r1507EncodeSlotBacking encodes all slots of backing into a single packed
// byte buffer and returns per-slot sub-slices to avoid one allocation per slot.
func r1507EncodeSlotBacking(backing slotBacking) [][]byte {
	n := backing.SlotCount()
	if n == 0 {
		return nil
	}
	var ranges [96][2]int
	var rangeSlice [][2]int
	if n <= len(ranges) {
		rangeSlice = ranges[:n]
	} else {
		rangeSlice = make([][2]int, n)
	}
	buf := make([]byte, 0, n*4)
	for i := 0; i < n; i++ {
		start := len(buf)
		buf = backing.Get(i).AppendSlot(buf)
		rangeSlice[i] = [2]int{start, len(buf)}
	}
	slots := make([][]byte, n)
	for i, r := range rangeSlice {
		slots[i] = buf[r[0]:r[1]]
	}
	return slots
}

type r2010SlotEncodeScratch struct {
	buf    []byte
	ranges [][2]int
	slots  [][]byte
}

var r2010SlotEncodePool = sync.Pool{
	New: func() any {
		return &r2010SlotEncodeScratch{
			buf:    make([]byte, 0, 512),
			ranges: make([][2]int, 0, 96),
			slots:  make([][]byte, 0, 96),
		}
	},
}

func r2010AcquireSlotEncodeScratch(n int) *r2010SlotEncodeScratch {
	sc := r2010SlotEncodePool.Get().(*r2010SlotEncodeScratch)
	sc.buf = sc.buf[:0]
	if cap(sc.ranges) < n {
		sc.ranges = make([][2]int, n)
	} else {
		sc.ranges = sc.ranges[:n]
	}
	if cap(sc.slots) < n {
		sc.slots = make([][]byte, n)
	} else {
		sc.slots = sc.slots[:n]
	}
	return sc
}

func r2010ReleaseSlotEncodeScratch(sc *r2010SlotEncodeScratch) {
	if cap(sc.buf) > 65536 || cap(sc.ranges) > 256 || cap(sc.slots) > 256 {
		return
	}
	clear(sc.slots)
	sc.buf = sc.buf[:0]
	sc.ranges = sc.ranges[:0]
	sc.slots = sc.slots[:0]
	r2010SlotEncodePool.Put(sc)
}

// sendContainerContent 把容器窗口的全部槽位内容发送给玩家（打开时调用）。
func (s *Server) sendContainerContent(player *session, container *containerState) {
	container.mu.Lock()
	containerSlots := len(container.slots)
	total := containerSlots + 36
	sc := r2010AcquireSlotEncodeScratch(total)
	defer r2010ReleaseSlotEncodeScratch(sc)
	buf := sc.buf
	rangeSlice := sc.ranges
	for i, stack := range container.slots {
		start := len(buf)
		buf = stack.AppendSlot(buf)
		rangeSlice[i] = [2]int{start, len(buf)}
	}
	container.mu.Unlock()
	// 玩家物品栏部分（主背包 + 快捷栏）。
	for index := 0; index < 36; index++ {
		stack := player.inventory.Get(containerPlayerInvSlot(index))
		start := len(buf)
		buf = stack.AppendSlot(buf)
		rangeSlice[containerSlots+index] = [2]int{start, len(buf)}
	}
	sc.buf = buf
	slots := sc.slots
	for i, r := range rangeSlice {
		slots[i] = buf[r[0]:r[1]]
	}
	var cursorBuf [64]byte
	_ = player.writePacket(protocol.EncodeContainerSetContent(
		player.windowID, player.windowState, slots, player.getCursor().AppendSlot(cursorBuf[:0])))
}

// containerPlayerInvSlot 把容器菜单中玩家部分的槽位（0–35）映射到物品栏槽位：
// 0–26 → 主背包（9–35），27–35 → 快捷栏（0–8）。
func containerPlayerInvSlot(index int) int {
	if index < 27 {
		return index + item.SlotMainStart
	}
	return index - 27
}

// stackFromContainer 把容器槽位数据转换为物品堆栈（保留全部组件覆盖）。
func stackFromContainer(slot world.ContainerItem) item.Stack {
	stack := item.Stack{
		ItemID: slot.ItemID, Count: slot.Count, PotionID: slot.PotionID,
		Damage: slot.Damage, RepairCost: slot.RepairCost, CustomName: slot.CustomName,
	}
	if len(slot.Enchantments) > 0 {
		stack.Enchantments = make([]item.EnchantmentEntry, len(slot.Enchantments))
		for i, ench := range slot.Enchantments {
			stack.Enchantments[i] = item.EnchantmentEntry{ID: ench.ID, Level: ench.Level}
		}
	}
	if item.IsValidTrim(slot.TrimPattern, slot.TrimMaterial) {
		stack.TrimPattern = slot.TrimPattern
		stack.TrimMaterial = slot.TrimMaterial
	}
	for _, component := range slot.Components {
		stack = stack.WithComponent(component.ID, component.Data)
	}
	return stack
}

// containerItemFromStack 把物品堆栈转换为容器槽位数据（保留全部组件覆盖）。
func containerItemFromStack(stack item.Stack) world.ContainerItem {
	slot := world.ContainerItem{
		ItemID: stack.ItemID, Count: stack.Count, PotionID: stack.PotionID,
		Damage: stack.Damage, RepairCost: stack.RepairCost, CustomName: stack.CustomName,
		TrimPattern: stack.TrimPattern, TrimMaterial: stack.TrimMaterial,
	}
	if len(stack.Enchantments) > 0 {
		slot.Enchantments = make([]world.EnchantedItem, len(stack.Enchantments))
		for i, ench := range stack.Enchantments {
			slot.Enchantments[i] = world.EnchantedItem{ID: ench.ID, Level: ench.Level}
		}
	}
	if len(stack.Components) > 0 {
		slot.Components = make([]world.StoredComponent, len(stack.Components))
		for i, component := range stack.Components {
			slot.Components[i] = world.StoredComponent{ID: component.ID, Data: component.Data}
		}
	}
	return slot
}

// flushContainer 把容器内容写回区块的方块实体并标记待保存。
func (s *Server) flushContainer(container *containerState) {
	container.mu.Lock()
	if container.merchant != nil {
		// 交易窗口没有方块实体；交易状态由 merchantState 写回 mob。
		container.mu.Unlock()
		return
	}
	if container.vehicle != nil {
		vehicle := container.vehicle
		storage := append([]item.Stack(nil), container.slots...)
		container.mu.Unlock()
		// 载具库存由 entityMu 保护（载具攻击/持久化路径也读取它）。
		s.entityMu.Lock()
		vehicle.Storage = storage
		s.entityMu.Unlock()
		return
	}
	if container.mob != nil {
		m := container.mob
		slots := append([]item.Stack(nil), container.slots...)
		container.mu.Unlock()
		// 骑乘容器槽位布局：[0] 鞍、[1] body 装备、[2..] 库存。
		// 库存与装备由 entityMu 保护；实体已被移除/死亡时不再写回。
		s.entityMu.Lock()
		if s.mobs[m.ID] != m || m.Dead {
			s.entityMu.Unlock()
			return
		}
		if len(slots) >= 2 {
			m.Saddle = isItem(slots[0], "minecraft:saddle")
			m.Equipment[protocol.EquipmentBody] = slots[1]
			storageSlots := mobChestStorageSlots(m)
			storage := make([]item.Stack, storageSlots)
			copy(storage, slots[2:])
			m.Storage = storage
		}
		equipment := encodeEquipmentPacket(m.ID, &m.Equipment)
		dim, x, z := m.Dim, m.X, m.Z
		s.entityMu.Unlock()
		if equipment != nil {
			s.broadcastToNearby(dim, equipment, x, z, s.playerSnapshot())
		}
		return
	}
	if container.def == nil {
		container.mu.Unlock()
		return
	}
	dim := container.dim
	pos := container.pos
	typeID := container.def.BlockEntityTypeID
	doubleChest, pos2 := container.doubleChest, container.pos2
	half := container.def.Slots
	var (
		items  []world.ContainerItem
		items0 []world.ContainerItem
		items1 []world.ContainerItem
	)
	if doubleChest {
		items0 = make([]world.ContainerItem, half)
		items1 = make([]world.ContainerItem, half)
		for i := 0; i < half && i < len(container.slots); i++ {
			items0[i] = containerItemFromStack(container.slots[i])
		}
		for i := 0; i < half && half+i < len(container.slots); i++ {
			items1[i] = containerItemFromStack(container.slots[half+i])
		}
	} else {
		items = make([]world.ContainerItem, len(container.slots))
		for i, stack := range container.slots {
			items[i] = containerItemFromStack(stack)
		}
	}
	container.mu.Unlock()

	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		return
	}
	if doubleChest {
		// 双箱：前 def.Slots 个槽位写回主箱，后 def.Slots 个写回副箱
		// （原版 CompoundContainer 的两半各自持有 27 格 BlockEntity 库存）。
		for part, target := range [2][3]int{pos, pos2} {
			partItems := items0
			if part == 1 {
				partItems = items1
			}
			if err := gameWorld.SetBlockEntity(target[0], target[1], target[2], world.BlockEntity{
				TypeID: typeID,
				Items:  partItems,
			}); err != nil {
				slog.Error("保存双箱内容失败", "x", target[0], "y", target[1], "z", target[2], "error", err)
			}
		}
		return
	}
	if err := gameWorld.SetBlockEntity(pos[0], pos[1], pos[2], world.BlockEntity{
		TypeID: typeID,
		Items:  items,
	}); err != nil {
		slog.Error("保存容器内容失败", "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
	}
}

// dropContainerContents 把容器内容掉落到世界中并清空方块实体
// （方块被破坏时调用）。由会话 goroutine 调用。
func (s *Server) dropContainerContents(dim world.Dimension, x, y, z int, def *containerDef) {
	w := s.worldFor(dim)
	state, err := w.BlockEntityAt(x, y, z)
	if err != nil || len(state.Items) == 0 {
		return
	}
	for _, slot := range state.Items {
		if slot.IsEmpty() {
			continue
		}
		stack := stackFromContainer(slot)
		s.spawnContainerDrop(dim, stack, x, y, z)
	}
	if err := w.RemoveBlockEntity(x, y, z); err != nil {
		slog.Error("清除容器内容失败", "x", x, "y", y, "z", z, "error", err)
	}
}

// containerSlotBacking 是容器窗口的槽位访问层。
type containerSlotBacking struct {
	server    *Server
	player    *session
	container *containerState
}

// slotBacking 是窗口槽位的通用访问接口（用于统一处理窗口 0 与容器窗口）。
type slotBacking interface {
	SlotCount() int
	Get(index int) item.Stack
	Set(index int, stack item.Stack)
	// Supported 报告槽位是否可交互（窗口 0 的合成格不可）。
	Supported(index int) bool
}

// atomicCommitBacking 是共享状态窗口（普通容器、熔炉、漏斗、酿造台）的原子
// CAS 提交接口：在对应状态锁内校验窗口未关闭且本次修改涉及的共享槽位未被并发
// 改动，冲突时放弃提交并由调用方触发全窗口重同步。
type atomicCommitBacking interface {
	sharedSlotCount() int
	commitShared(before, working []item.Stack) (committed []int, ok bool)
	afterSharedCommit(committed []int, working []item.Stack)
}

// SlotCount 返回窗口槽位总数（容器 + 玩家背包 + 快捷栏）。
func (b containerSlotBacking) SlotCount() int {
	return len(b.container.slots) + 36
}

func (b containerSlotBacking) sharedSlotCount() int {
	if b.container == nil {
		return 0
	}
	return len(b.container.slots)
}

func (b containerSlotBacking) commitShared(before, working []item.Stack) ([]int, bool) {
	if b.container == nil {
		return nil, true
	}
	containerSlots := len(b.container.slots)
	b.container.mu.Lock()
	if b.container.closed {
		b.container.mu.Unlock()
		return nil, false
	}
	for i := 0; i < containerSlots && i < len(working); i++ {
		if !working[i].Equal(before[i]) && !b.container.slots[i].Equal(before[i]) {
			b.container.mu.Unlock()
			return nil, false
		}
	}
	var committed []int
	for i := 0; i < containerSlots && i < len(working); i++ {
		if !working[i].Equal(before[i]) {
			b.container.slots[i] = working[i]
			committed = append(committed, i)
		}
	}
	b.container.mu.Unlock()
	return committed, true
}

func (b containerSlotBacking) afterSharedCommit(committed []int, working []item.Stack) {
	if len(committed) > 0 && b.server != nil {
		b.server.flushContainer(b.container)
		for _, idx := range committed {
			b.server.broadcastContainerSlot(b.container, idx, working[idx], b.player)
		}
	}
}

// Get 返回槽位内容。
func (b containerSlotBacking) Get(index int) item.Stack {
	if index < len(b.container.slots) {
		b.container.mu.Lock()
		defer b.container.mu.Unlock()
		return b.container.slots[index]
	}
	return b.player.inventory.Get(containerPlayerInvSlot(index - len(b.container.slots)))
}

type slotSnapshotter interface {
	snapshotInto(dst []item.Stack)
}

func (b containerSlotBacking) snapshotInto(dst []item.Stack) {
	b.container.mu.Lock()
	n := copy(dst, b.container.slots)
	b.container.mu.Unlock()
	for i := n; i < len(dst); i++ {
		dst[i] = b.player.inventory.Get(containerPlayerInvSlot(i - n))
	}
}

// Set 设置槽位内容；容器部分立即写回区块。
func (b containerSlotBacking) Set(index int, stack item.Stack) {
	if index < len(b.container.slots) {
		b.container.mu.Lock()
		if b.container.closed {
			b.container.mu.Unlock()
			return
		}
		changed := !b.container.slots[index].Equal(stack)
		b.container.slots[index] = stack
		b.container.mu.Unlock()
		if changed {
			b.server.flushContainer(b.container)
			// 其他观察者也需要看到本次变更。
			b.server.broadcastContainerSlot(b.container, index, stack, b.player)
		}
		return
	}
	b.player.inventory.Set(containerPlayerInvSlot(index-len(b.container.slots)), stack)
}

// Supported 报告槽位是否可交互。
func (b containerSlotBacking) Supported(int) bool { return true }

// f33ContContainerSlotCount 返回窗口里容器自身占用的槽位数（其后的槽位都是
// 玩家物品栏）。正常路径取 len(slots)（双箱为 54、骑乘容器含 2 个装备槽）；
// 测试可能只构造 def 而不填 slots，此时退回 def.Slots。
func (b containerSlotBacking) f33ContContainerSlotCount() int {
	if n := len(b.container.slots); n > 0 {
		return n
	}
	if b.container.def != nil {
		return b.container.def.Slots
	}
	return 0
}

// CanPlace 限制信标支付槽只能放入支付物品（原版 BeaconMenu 支付槽 mayPlace），
// 潜影盒槽拒绝嵌套潜影盒（原版 ShulkerBoxBlockEntity.canPlaceItem），
// 并限制骑乘容器前两格：鞍槽只接受鞍，body 槽只接受该生物可装备的
// 马铠/羊驼地毯。
func (b containerSlotBacking) CanPlace(slot int, stack item.Stack) bool {
	// 原版容器槽位的 canPlaceItem 只约束它自己的槽位；把潜影盒嵌套限制/
	// 信标支付限制错误地应用到玩家背包，会导致窗口打开时无法把自己的
	// 潜影盒放回背包（边界 bug）。
	if slot < 0 || slot >= b.f33ContContainerSlotCount() {
		return true
	}
	if b.container.def.IsShulkerBox && isShulkerBoxItem(stack.ItemID) {
		return false
	}
	if b.container.mob != nil {
		switch slot {
		case 0:
			return mobChestSaddleAllowed(b.container.mob.Kind) && isItem(stack, "minecraft:saddle")
		case 1:
			return mobChestBodyAllowed(b.container.mob.Kind, stack)
		default:
			return true
		}
	}
	if !b.container.def.IsBeacon || slot != beaconPaymentSlot {
		return true
	}
	return isBeaconPaymentItem(stack)
}

// SlotLimit 限制信标支付槽的堆叠上限为 1（原版 BeaconMenu 支付槽 getMaxStackSize）。
// 骑乘容器的鞍/body 装备槽同样是单物品装备槽。
func (b containerSlotBacking) SlotLimit(slot int) int32 {
	if b.container.mob != nil && (slot == 0 || slot == 1) {
		return 1
	}
	if b.container.def.IsBeacon && slot == beaconPaymentSlot {
		return beaconSlotLimit
	}
	return 0
}

// broadcastContainerSlot 把单个槽位变更发送给容器的其他观察者。
func (s *Server) broadcastContainerSlot(container *containerState, index int, stack item.Stack, except *session) {
	if index < math.MinInt16 || index > math.MaxInt16 {
		slog.Warn("broadcastContainerSlot: slot index out of int16 range", "index", index)
		return
	}
	container.mu.Lock()
	if len(container.viewers) == 0 {
		container.mu.Unlock()
		return
	}
	if len(container.viewers) == 1 && except != nil {
		if _, ok := container.viewers[except]; ok {
			container.mu.Unlock()
			return
		}
	}
	var viewersBuf [8]*session
	viewers := viewersBuf[:0]
	if len(container.viewers) > len(viewersBuf) {
		viewers = make([]*session, 0, len(container.viewers))
	}
	for viewer := range container.viewers {
		if viewer != except {
			viewers = append(viewers, viewer)
		}
	}
	container.mu.Unlock()
	if len(viewers) == 0 {
		return
	}
	var slotBuf [64]byte
	encoded := stack.AppendSlot(slotBuf[:0])
	for _, viewer := range viewers {
		viewer.tryWrite(protocol.EncodeSetContainerSlot(viewer.windowID, viewer.windowState, int16(index), encoded))
	}
}

// 玩家物品栏窗口（window 0）的槽位布局（与原版 InventoryMenu 一致）：
//
//	0 合成结果、1–4 合成格、5 头盔、6 胸甲、7 护腿、8 靴子、
//	9–35 主背包、36–44 快捷栏、45 副手。
const playerMenuSlots = 46

// playerInvForMenuSlot 把窗口 0 的槽位映射到物品栏槽位。
func playerInvForMenuSlot(index int) (int, bool) {
	switch {
	case index >= 5 && index <= 8:
		return 44 - index, true // 5→39（头盔）… 8→36（靴子）
	case index >= 9 && index <= 35:
		return index, true
	case index >= 36 && index <= 44:
		return index - 36, true
	case index == 45:
		return item.SlotOffhand, true
	}
	return 0, false
}

// loomResultSlotClick 报告这次点击是否为织布机窗口的结果槽点击。
// 织布机结果槽下标与锻造台相同（3），因此只看下标无法区分两者：
// 必须同时判定窗口类型，否则点击会被锻造台分支先匹配。
func loomResultSlotClick(backing slotBacking, click protocol.ContainerClick) bool {
	if click.Slot != loomResultSlot {
		return false
	}
	_, ok := backing.(loomSlotBacking)
	return ok
}

// handleContainerClick 处理窗口点击（Container Click 包）。
// 由会话读循环调用。
func (s *Server) handleContainerClick(player *session, click protocol.ContainerClick) {
	if player.dead.Load() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	var (
		backing       slotBacking
		windowID      int32
		openContainer *containerState
	)
	switch {
	case click.WindowID == protocol.PlayerInventoryWindowID:
		backing = craftSlotBacking{player: player, state: player.invCraftState(), windowZero: true}
		windowID = protocol.PlayerInventoryWindowID
	case player.getOpenCraft() != nil && click.WindowID == player.windowID:
		state := player.getOpenCraft()
		if !s.craftStillValid(player, state) {
			s.closeCrafting(player, true)
			return
		}
		backing = craftSlotBacking{player: player, state: state}
		windowID = player.windowID
	case player.getOpenEnder() && click.WindowID == player.windowID:
		backing = enderSlotBacking{player: player}
		windowID = player.windowID
	case player.getStonecutter() != nil && click.WindowID == player.windowID:
		state := player.getStonecutter()
		if !s.stonecutterStillValid(player, state) {
			s.closeStonecutter(player, true)
			return
		}
		backing = stonecutterSlotBacking{player: player, state: state}
		windowID = player.windowID
	case player.getSmithing() != nil && click.WindowID == player.windowID:
		state := player.getSmithing()
		if !s.smithingStillValid(player, state) {
			s.closeSmithing(player, true)
			return
		}
		backing = smithingSlotBacking{player: player, state: state}
		windowID = player.windowID
	case player.getAnvil() != nil && click.WindowID == player.windowID:
		state := player.getAnvil()
		// 方块仍是铁砧且在交互距离内时窗口有效（原版 ItemCombinerMenu.stillValid）。
		if !s.anvilStillValid(player, state) {
			s.closeAnvil(player, true)
			return
		}
		backing = anvilSlotBacking{player: player, state: state}
		windowID = player.windowID
	case player.getGrindstone() != nil && click.WindowID == player.windowID:
		state := player.getGrindstone()
		// 方块仍是砂轮机且在交互距离内时窗口有效（原版 ItemCombinerMenu.stillValid）。
		if !s.grindstoneStillValid(player, state) {
			s.closeGrindstone(player, true)
			return
		}
		backing = grindstoneSlotBacking{player: player, state: state}
		windowID = player.windowID
	case player.getEnchanting() != nil && click.WindowID == player.windowID:
		state := player.getEnchanting()
		// 方块仍是附魔台且在交互距离内时窗口有效（原版 EnchantmentMenu.stillValid）。
		if !s.enchantingStillValid(player, state) {
			s.closeEnchanting(player, true)
			return
		}
		backing = enchantingSlotBacking{player: player, state: state}
		windowID = player.windowID
	case player.getLoom() != nil && click.WindowID == player.windowID:
		state := player.getLoom()
		if !s.loomStillValid(player, state) {
			s.closeLoom(player, true)
			return
		}
		backing = loomSlotBacking{player: player, state: state}
		windowID = player.windowID
	case player.getCartography() != nil && click.WindowID == player.windowID:
		state := player.getCartography()
		if !s.cartographyStillValid(player, state) {
			s.closeCartography(player, true)
			return
		}
		backing = cartographySlotBacking{player: player, state: state}
		windowID = player.windowID
	case player.getLectern() != nil && click.WindowID == player.windowID:
		state := player.getLectern()
		if !s.lecternStillValid(player, state) {
			s.closeLectern(player, true)
			return
		}
		backing = lecternSlotBacking{state: state}
		windowID = player.windowID
	case player.connContainer() != nil && click.WindowID == player.windowID:
		openContainer = player.connContainer()
		container := openContainer
		// 容器方块已被破坏：清理窗口状态（内容已掉落）。
		container.mu.Lock()
		closed := container.closed
		container.mu.Unlock()
		if closed {
			s.closeContainer(player, true)
			return
		}
		if (container.vehicle != nil || container.mob != nil) && !s.entityContainerStillValid(player, container) {
			s.closeContainer(player, true)
			return
		}
		if container.merchant != nil && !s.merchantStillValid(player, container.merchant) {
			s.closeContainer(player, true)
			return
		}
		// 箱子船/箱子矿车/箱子驴没有方块；窗口只要求实体仍存在。方块容器
		// 继续做维度与距离校验。
		if container.vehicle == nil && container.mob == nil && container.merchant == nil &&
			(player.dimensionID() != container.dim ||
				!player.withinContainerReach(container.pos[0], container.pos[1], container.pos[2])) {
			s.closeContainer(player, true)
			return
		}
		if container.merchant != nil {
			backing = merchantSlotBacking{server: s, player: player, container: container}
		} else if container.furnace != nil {
			backing = furnaceSlotBacking{server: s, player: player, container: container, state: container.furnace}
		} else if container.hopper != nil {
			// 漏斗槽位由 hopperState 权威持有（与传输 Tick 共享同一份状态）。
			backing = hopperSlotBacking{server: s, player: player, container: container, state: container.hopper}
		} else if container.brewing != nil {
			// 酿造台槽位由 brewingState 权威持有（与酿造 Tick 共享同一份状态）。
			backing = brewingSlotBacking{server: s, player: player, container: container, state: container.brewing}
		} else {
			backing = containerSlotBacking{server: s, player: player, container: container}
		}
		windowID = player.windowID
	default:
		return
	}

	// 用 StateID 检测客户端槽位状态是否与服务器同步：失步时客户端会按过期的
	// 窗口内容继续点击，放大差异。这里不应用失步的点击，而是重发整个窗口内容
	// （全部槽位 + 光标）让客户端回到服务端状态。StateID 0 是每个窗口的初始
	// 状态，也是未跟踪状态号的旧客户端（以及本仓库既有集成测试）发送的值，
	// 因此始终接受；已知限制：从未应用过首次槽位更新的客户端不会被重同步。
	// 槽位 -999（窗口外）走同一校验。未知窗口在上面的 default 已直接返回。
	if click.StateID != 0 && click.StateID != player.windowState {
		s.resyncWindowContents(player, windowID, backing, openContainer)
		return
	}

	slotCount := backing.SlotCount()
	var (
		beforeBuf  [96]item.Stack
		workingBuf [96]item.Stack
		before     []item.Stack
		working    []item.Stack
	)
	if slotCount <= len(beforeBuf) {
		before = beforeBuf[:slotCount]
		working = workingBuf[:slotCount]
	} else {
		before = make([]item.Stack, slotCount)
		working = make([]item.Stack, slotCount)
	}
	if snap, ok := backing.(slotSnapshotter); ok {
		snap.snapshotInto(before)
	} else {
		for i := range before {
			before[i] = backing.Get(i)
		}
	}
	copy(working, before)
	cursor := player.getCursor()
	var (
		furnaceAwardXP    bool
		furnaceXPState    *furnaceState
		furnaceDropResult item.Stack
		pendingThrowDrop  item.Stack
	)

	// 原版 doClick：拖拽进行中收到其他模式的点击时，只重置拖拽状态并丢弃该次点击。
	if click.Mode != protocol.ClickModeQuickCraft && player.drag != nil {
		player.drag = nil
		return
	}

	switch {
	case click.Slot == 0:
		if craft, ok := backing.(craftSlotBacking); ok {
			cursor = s.craftResultClick(player, craft, working, cursor, click)
			break
		}
		cursor, pendingThrowDrop = s.applyContainerClickDeferred(player, backing, working, cursor, click)
	case click.Slot == furnaceResultSlot: // 2：熔炉/铁砧/砂轮/商人的结果槽
		if merchant, ok := backing.(merchantSlotBacking); ok {
			cursor = s.merchantResultClick(player, merchant, working, cursor, click)
			break
		}
		if furnace, ok := backing.(furnaceSlotBacking); ok {
			cursor, furnaceAwardXP, furnaceDropResult = s.furnaceResultClick(player, furnace, working, cursor, click)
			furnaceXPState = furnace.state
			break
		}
		if anvil, ok := backing.(anvilSlotBacking); ok {
			cursor = s.anvilResultClick(player, anvil, working, cursor, click)
			break
		}
		if grindstone, ok := backing.(grindstoneSlotBacking); ok {
			cursor = s.grindstoneResultClick(player, grindstone, working, cursor, click)
			break
		}
		cursor, pendingThrowDrop = s.applyContainerClickDeferred(player, backing, working, cursor, click)
	case click.Slot == stonecutterResultSlot:
		if stonecutter, ok := backing.(stonecutterSlotBacking); ok {
			cursor = s.stonecutterResultClick(player, stonecutter, working, cursor, click)
			break
		}
		cursor, pendingThrowDrop = s.applyContainerClickDeferred(player, backing, working, cursor, click)
	// 织布机结果槽与锻造台结果槽下标相同（3）：该分支必须同时判定窗口类型
	// 并排在锻造台分支之前，否则锻造台分支会先匹配，把织布机的结果槽点击落到
	// 通用路径（结果槽不可放入，点击被整体丢弃）。
	case loomResultSlotClick(backing, click):
		cursor = s.loomResultClick(player, backing.(loomSlotBacking), working, cursor, click)
	case click.Slot == smithingResultSlot:
		if smithing, ok := backing.(smithingSlotBacking); ok {
			cursor = s.smithingResultClick(player, smithing, working, cursor, click)
			break
		}
		cursor, pendingThrowDrop = s.applyContainerClickDeferred(player, backing, working, cursor, click)
	case click.Slot == cartographyResultSlot:
		if cartography, ok := backing.(cartographySlotBacking); ok {
			cursor = s.cartographyResultClick(player, cartography, working, cursor, click)
			break
		}
		cursor, pendingThrowDrop = s.applyContainerClickDeferred(player, backing, working, cursor, click)
	default:
		cursor, pendingThrowDrop = s.applyContainerClickDeferred(player, backing, working, cursor, click)
	}
	switch b := backing.(type) {
	case craftSlotBacking:
		working[0] = b.resultOf(working) // 结果槽随合成格刷新
	case stonecutterSlotBacking:
		// 输入变化后同步选中下标（类型变化会清空选择）与结果槽。
		b.state.setInput(working[stonecutterInputSlot])
		s.syncStonecutterSelection(player, b.state)
		working[stonecutterResultSlot] = b.state.resultStack()
	case smithingSlotBacking:
		// 输入变化后同步输入再刷新结果槽（结果依赖当前输入）。
		for i := 0; i < 3; i++ {
			b.state.setInput(i, working[i])
		}
		working[smithingResultSlot] = b.state.resultStack()
	case anvilSlotBacking:
		// 输入/名称变化后重算结果与成本（结果槽随工作副本刷新）。
		b.state.setInputs(working[anvilInputSlot], working[anvilAdditionSlot])
		working[anvilResultSlot] = s.refreshAnvil(player, b.state).result
	case grindstoneSlotBacking:
		// 输入变化后重算结果（结果槽随工作副本刷新）。
		b.state.setInputs(working[grindstoneInputSlot], working[grindstoneAdditionSlot])
		working[grindstoneResultSlot] = b.state.refreshResult()
	case enchantingSlotBacking:
		// 输入变化后重算选项（原版 slotsChanged）并同步数据槽。
		b.state.setInput(enchantingInputSlot, working[enchantingInputSlot])
		b.state.setInput(enchantingLapisSlot, working[enchantingLapisSlot])
		s.refreshEnchantingOptions(b.state)
		s.sendEnchantingProperties(player, b.state)
	case loomSlotBacking:
		// 输入变化后按原版 slotsChanged 重算可选图案与结果。
		for slot := 0; slot < loomResultSlot; slot++ {
			b.state.setInput(slot, working[slot])
		}
		s.syncLoomSelection(player, b.state)
		working[loomResultSlot] = b.state.result()
	case cartographySlotBacking:
		for slot := 0; slot < cartographyResultSlot; slot++ {
			b.state.setInput(slot, working[slot])
		}
		working[cartographyResultSlot] = b.state.result()
	case merchantSlotBacking:
		working[merchantResultSlot] = b.OutputFor(working)
	}

	// 共享容器原子 CAS 提交：持锁校验容器未关闭且本次修改涉及的共享槽位未被并发
	// 修改（防止多人/漏斗/熔炉/酿造台并发点击产生 TOCTOU 刷物或吞物）。冲突时
	// 放弃提交（且不发放熔炉经验或丢弃物品）并重同步。
	sharedCount := 0
	if atomic, isShared := backing.(atomicCommitBacking); isShared {
		sharedCount = atomic.sharedSlotCount()
		committedSharedSlots, ok := atomic.commitShared(before, working)
		if !ok {
			s.resyncWindowContents(player, windowID, backing, openContainer)
			return
		}
		atomic.afterSharedCommit(committedSharedSlots, working)
	}
	if furnaceAwardXP && furnaceXPState != nil {
		s.awardFurnaceXP(player, furnaceXPState)
	}
	if !furnaceDropResult.IsEmpty() {
		s.dropFromContainer(player, furnaceDropResult)
	}
	if !pendingThrowDrop.IsEmpty() {
		s.dropFromContainer(player, pendingThrowDrop)
	}

	// 只有真正下发槽位更新时才推进状态号：windowState 必须等于最后发给
	// 客户端的槽位状态号，否则下一次合法点击会被误判为失步（例如空点击）。
	var slotBuf [64]byte
	stateSent := false
	for i := range working {
		if !working[i].Equal(before[i]) {
			if !stateSent {
				player.windowState++
				stateSent = true
			}
			if i >= sharedCount {
				backing.Set(i, working[i])
			}
			player.tryWrite(protocol.EncodeSetContainerSlot(windowID, player.windowState, int16(i), working[i].AppendSlot(slotBuf[:0])))
		}
	}
	if !cursor.Equal(player.getCursor()) {
		player.setCursor(cursor)
		player.tryWrite(protocol.EncodeSetCursorItem(cursor.AppendSlot(slotBuf[:0])))
	}
	// 信标：支付物品进入支付槽即生效（近似原版 GUI 的确认按钮，见 blocks.go）。
	if simple, ok := backing.(containerSlotBacking); ok {
		s.activateBeaconFromSlot(player, simple.container)
	}
}

// resyncWindowContents 重发整个窗口内容（全部槽位 + 光标），用于客户端槽位
// 状态号与服务端不一致时把客户端拉回服务端状态。各窗口的发送函数先在对应
// 状态锁内拷贝槽位、释放锁后再写包；本函数不持任何容器锁（避免与容器 Tick/
// 关闭路径互等）。container 非空表示容器窗口（箱子/漏斗/熔炉/酿造台/商人）。
func (s *Server) resyncWindowContents(player *session, windowID int32, backing slotBacking, container *containerState) {
	if container != nil {
		s.sendContainerContent(player, container)
		return
	}
	switch b := backing.(type) {
	case craftSlotBacking:
		if b.windowZero {
			player.tryWrite(player.inventoryContentPacket())
			return
		}
		s.sendCraftContent(player, b)
	case enderSlotBacking:
		s.sendWindowSlots(player, windowID, b)
	case stonecutterSlotBacking:
		s.sendStonecutterContent(player)
	case smithingSlotBacking:
		s.sendSmithingContent(player)
	case anvilSlotBacking:
		s.sendAnvilContent(player)
	case grindstoneSlotBacking:
		s.sendGrindstoneContent(player)
	case enchantingSlotBacking:
		s.sendEnchantingContent(player)
	case loomSlotBacking:
		s.sendLoomContent(player)
	case cartographySlotBacking:
		s.sendCartographyContent(player)
	case lecternSlotBacking:
		s.sendLecternContent(player)
	default:
		s.sendWindowSlots(player, windowID, backing)
	}
}

// sendWindowSlots 按当前槽位快照发送整个窗口内容（末影箱等没有专用发送函数
// 的窗口）。槽位与光标均由会话串行访问，调用点不持容器锁。
func (s *Server) sendWindowSlots(player *session, windowID int32, backing slotBacking) {
	n := backing.SlotCount()
	var cursorBuf [64]byte
	if n == 0 {
		player.tryWrite(protocol.EncodeContainerSetContent(
			windowID, player.windowState, nil, player.getCursor().AppendSlot(cursorBuf[:0])))
		return
	}
	sc := r2010AcquireSlotEncodeScratch(n)
	defer r2010ReleaseSlotEncodeScratch(sc)
	buf := sc.buf
	rangeSlice := sc.ranges
	for i := 0; i < n; i++ {
		start := len(buf)
		buf = backing.Get(i).AppendSlot(buf)
		rangeSlice[i] = [2]int{start, len(buf)}
	}
	sc.buf = buf
	slots := sc.slots
	for i, r := range rangeSlice {
		slots[i] = buf[r[0]:r[1]]
	}
	player.tryWrite(protocol.EncodeContainerSetContent(
		windowID, player.windowState, slots, player.getCursor().AppendSlot(cursorBuf[:0])))
}

// slotPlacer 是可选接口：窗口 backing 可限制可放入槽位的物品
// （原版 Slot.mayPlace）。仅“放入/交换”路径调用；取出不受限。
type slotPlacer interface {
	CanPlace(slot int, stack item.Stack) bool
}

// slotLimiter 是可选接口：窗口 backing 可限制槽位的堆叠数量上限
// （原版 Slot.getMaxStackSize；附魔台输入槽为 1）。仅“放入/合并/快速移动”
// 路径调用；<= 0 表示使用物品自身的堆叠上限。
type slotLimiter interface {
	SlotLimit(slot int) int32
}

// ---------- 雕纹书架 ----------
//
// 雕纹书架（minecraft:chiseled_bookshelf）没有窗口：右键直接放入/取出书。
// 内容保存在方块实体的 6 个槽位里（随区块持久化），最后交互的槽位决定比较器
// 输出（槽位 0–5 → 1–6）。权威状态是方块实体本身，服务器不保留运行时副本；
// 读改写事务用 containerTransferMu 与“打开窗口/漏斗搬运”串行化。方块状态的
// facing 与 slot_0_occupied…slot_5_occupied 是方块实体的可视投影：每次写回
// 方块实体后由 saveChiseledBookshelf 同步并广播，客户端据此显示书。
//
// 已知限制：
//   - 命中槽位的横向映射在点击面与 facing 不同时仍使用“被点击的水平面即
//     正面”的近似（原版 getHitSlot 对非正面点击返回空）；
//   - /fill 等命令路径不清理方块实体（与箱子类容器一致，由容器路径负责）。

const (
	// chiseledBookshelfName 是雕纹书架的方块名。
	chiseledBookshelfName = "minecraft:chiseled_bookshelf"
	// chiseledBookshelfSlots 是雕纹书架的槽位数
	// （原版 ChiseledBookShelfBlockEntity.SLOT_COUNT = 6）。
	chiseledBookshelfSlots = 6
	// chiseledBookshelfColumns 是正面每排的槽位数（原版 3 列 × 2 排 = 6 槽）。
	chiseledBookshelfColumns = 3
	// bookshelfBooksTag 是能放入雕纹书架的物品标签（原版 ItemTags.BOOKSHELF_BOOKS：
	// 书/成书/书与笔/附魔书/知识之书）。
	bookshelfBooksTag = "minecraft:bookshelf_books"
)

// chiseledBookshelfSlotProps 是方块状态中的 6 个槽位占用属性名
// （1.21.11 reports/blocks.json：slot_0_occupied … slot_5_occupied）。
var chiseledBookshelfSlotProps = [chiseledBookshelfSlots]string{
	"slot_0_occupied",
	"slot_1_occupied",
	"slot_2_occupied",
	"slot_3_occupied",
	"slot_4_occupied",
	"slot_5_occupied",
}

// chiseledBookshelfBlockEntity 返回雕纹书架的方块实体类型 ID。注册表是全局静态
// 数据，因此包级缓存一次；缺失时返回 false，雕纹书架交互整体禁用
// （宁可不支持，也不写错误的协议数据）。
var chiseledBookshelfBlockEntity = sync.OnceValue(func() chiseledBookshelfEntity {
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", chiseledBookshelfName)
	return chiseledBookshelfEntity{typeID: typeID, ok: ok}
})

// chiseledBookshelfEntity 是雕纹书架方块实体类型 ID 的解析结果。
type chiseledBookshelfEntity struct {
	typeID int32
	ok     bool
}

// isBookshelfBook 报告物品能否放入雕纹书架
// （原版 ChiseledBookShelfBlockEntity.canPlaceItem → ItemTags.BOOKSHELF_BOOKS）。
func isBookshelfBook(stack item.Stack) bool {
	return !stack.IsEmpty() && registry.ItemInTag(bookshelfBooksTag, stack.ItemID)
}

// bookshelfContents 读取雕纹书架的 6 个槽位与最后交互槽位（1 基：0 表示从未
// 交互，1–6 对应槽位 0–5）。方块实体读取失败时返回 false。
func (s *Server) bookshelfContents(w *world.World, pos [3]int) ([chiseledBookshelfSlots]item.Stack, int32, bool) {
	var slots [chiseledBookshelfSlots]item.Stack
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return slots, 0, false
	}
	for i := range slots {
		if i < len(entity.Items) {
			slots[i] = stackFromContainer(entity.Items[i])
		}
	}
	return slots, entity.ChiseledBookshelfLastSlot, true
}

// saveChiseledBookshelf 把 6 个槽位与最后交互槽位写回方块实体，并把方块状态
// 的占用位同步为实体内容（facing 保持不变）。
// 调用方必须持有 containerTransferMu（或独自拥有该方块实体）。
func (s *Server) saveChiseledBookshelf(dim world.Dimension, pos [3]int, slots *[chiseledBookshelfSlots]item.Stack, lastSlot int32) bool {
	blockEntity := chiseledBookshelfBlockEntity()
	if !blockEntity.ok {
		return false
	}
	w := s.worldFor(dim)
	if w == nil {
		return false
	}
	items := make([]world.ContainerItem, chiseledBookshelfSlots)
	for i := range slots {
		items[i] = containerItemFromStack(slots[i])
	}
	err := w.SetBlockEntity(pos[0], pos[1], pos[2], world.BlockEntity{
		TypeID:                    blockEntity.typeID,
		Items:                     items,
		ChiseledBookshelfLastSlot: lastSlot,
	})
	if err != nil {
		slog.Error("保存雕纹书架内容失败", "dimension", dim, "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
		return false
	}
	s.syncChiseledBookshelfState(dim, w, pos, slots)
	return true
}

type r2206BookshelfTableData struct {
	facingByState []int8 // 1..4 = north, south, west, east; 0 = not a bookshelf
	byFacingMask  [4][64]uint16
}

var r2206BookshelfStateTable = sync.OnceValue(func() *r2206BookshelfTableData {
	data := &r2206BookshelfTableData{}
	base, ok := registry.BlockStateIDs[chiseledBookshelfName]
	if !ok {
		return data
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.End < r.Start {
		return data
	}
	var tmp [65536]int8
	maxID := 0
	for st := r.Start; ; st++ {
		name, props, ok := registry.StateProps(st)
		if ok && name == chiseledBookshelfName {
			if fi, valid := horizontalFacingOrdinal(props["facing"]); valid {
				mask := 0
				for i, prop := range chiseledBookshelfSlotProps {
					if props[prop] == "true" {
						mask |= 1 << i
					}
				}
				tmp[st] = int8(fi + 1)
				data.byFacingMask[fi][mask] = st
				if int(st) > maxID {
					maxID = int(st)
				}
			}
		}
		if st == r.End {
			break
		}
	}
	if maxID > 0 {
		data.facingByState = make([]int8, maxID+1)
		copy(data.facingByState, tmp[:maxID+1])
	}
	return data
})

// chiseledBookshelfState 返回保留 current 的 facing、按 slots 占用情况设置
// slot_0_occupied…slot_5_occupied 的状态 ID。current 必须是雕纹书架的属性
// 状态；返回值 ok=false 表示状态表缺少雕纹书架或 facing 属性。
func chiseledBookshelfState(current uint16, slots *[chiseledBookshelfSlots]item.Stack) (uint16, bool) {
	tbl := r2206BookshelfStateTable()
	if int(current) < len(tbl.facingByState) {
		if fi := tbl.facingByState[current]; fi > 0 {
			mask := 0
			for i := range slots {
				if !slots[i].IsEmpty() {
					mask |= 1 << i
				}
			}
			if next := tbl.byFacingMask[fi-1][mask]; next != 0 {
				return next, true
			}
		}
	}
	name, props, ok := registry.StateProps(current)
	if !ok || name != chiseledBookshelfName {
		return 0, false
	}
	facing, ok := props["facing"]
	if !ok {
		return 0, false
	}
	next := make(map[string]string, chiseledBookshelfSlots+1)
	next["facing"] = facing
	for i, slotProp := range chiseledBookshelfSlotProps {
		next[slotProp] = strconv.FormatBool(!slots[i].IsEmpty())
	}
	return registry.BlockStateWithProps(chiseledBookshelfName, next)
}

// syncChiseledBookshelfState 把方块状态的占用位同步为方块实体内容并广播
// 方块更新，让客户端显示/隐藏书。方块实体是内容权威来源；状态同步失败只
// 记录日志，不回滚已经保存的实体内容。
func (s *Server) syncChiseledBookshelfState(dim world.Dimension, w *world.World, pos [3]int, slots *[chiseledBookshelfSlots]item.Stack) bool {
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	next, ok := chiseledBookshelfState(current, slots)
	if !ok {
		slog.Error("雕纹书架方块状态无法同步", "x", pos[0], "y", pos[1], "z", pos[2], "state", current)
		return false
	}
	if next == current {
		return true
	}
	if !w.SetBlock(pos[0], pos[1], pos[2], next) {
		slog.Error("保存雕纹书架方块状态失败", "dimension", dim, "x", pos[0], "y", pos[1], "z", pos[2], "state", next)
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	return true
}

// mutateChiseledBookshelf 在 containerTransferMu 下对雕纹书架执行一次
// “读 → 改写 → 写回”事务（与原版对 BlockEntity 的同步修改等价）。
// mutate 修改槽位数组并返回（最后交互的槽位，内容是否变更）；返回 -1 表示
// 不更新最后交互槽位。返回 false 表示方块实体不可读/写（调用方应放弃交互）。
func (s *Server) mutateChiseledBookshelf(dim world.Dimension, pos [3]int, mutate func(*[chiseledBookshelfSlots]item.Stack) (int, bool)) bool {
	w := s.worldFor(dim)
	if w == nil {
		return false
	}
	if !chiseledBookshelfBlockEntity().ok {
		return false
	}
	s.containerTransferMu.Lock()
	defer s.containerTransferMu.Unlock()
	slots, lastSlot, ok := s.bookshelfContents(w, pos)
	if !ok {
		return false
	}
	slot, changed := mutate(&slots)
	if !changed {
		return true
	}
	if slot >= 0 && slot < chiseledBookshelfSlots {
		lastSlot = int32(slot + 1)
	}
	return s.saveChiseledBookshelf(dim, pos, &slots, lastSlot)
}

// bookshelfColumnForFacing 返回点击位置在正面朝向 front 的方块上沿局部横轴
// 三等分的列号（0–2，观察者站在正面时的从左到右）。front 为空或非水平时
// 退回 north；光标落在 [0,1) 之外时返回 false。雕纹书架与架子共用这套列映射。
func bookshelfColumnForFacing(front string, use protocol.UseItemOn) (int, bool) {
	// blockFaceOffsets 的顺序：0 down、1 up、2 north、3 south、4 west、5 east。
	if use.Direction >= 2 && use.Direction <= 5 {
		face := faceNames[use.Direction]
		if front == "" || face != front {
			front = face
		}
	}
	if front != "north" && front != "south" && front != "west" && front != "east" {
		front = "north"
	}
	var columnPos float64
	switch front {
	case "north": // 正面朝北，观察者看向 +Z，右手边为 -X。
		columnPos = 1 - float64(use.CursorX)
	case "south": // 观察者看向 -Z，右手边为 +X。
		columnPos = float64(use.CursorX)
	case "west": // 观察者看向 +X，右手边为 +Z。
		columnPos = float64(use.CursorZ)
	case "east": // 观察者看向 -X，右手边为 -Z。
		columnPos = 1 - float64(use.CursorZ)
	}
	if columnPos < 0 || columnPos >= 1 {
		return 0, false
	}
	return int(columnPos * chiseledBookshelfColumns), true
}

// bookshelfHitSlotForFacing 返回在正面朝向 front 的雕纹书架上点击某面命中的
// 槽位（0–5）。
//
// 原版 ChiseledBookShelfBlock.getHitSlot 要求点击面等于方块 facing，并按该面的
// 局部横轴三等分、纵向两等分：y < 0.5 为下排（槽位 0–2），y ≥ 0.5 为上排
// （槽位 3–5），列按“观察者站在正面时的从左到右”编号。这里在点击水平面与
// front 一致时使用该映射；不一致时保留原有“被点击水平面即正面”的近似，
// 避免改变现有交互。front 为空或非水平时退回 north。
func bookshelfHitSlotForFacing(front string, use protocol.UseItemOn) (int, bool) {
	if use.CursorY < 0 || use.CursorY >= 1 {
		return 0, false
	}
	column, ok := bookshelfColumnForFacing(front, use)
	if !ok {
		return 0, false
	}
	row := 0
	if use.CursorY >= 0.5 {
		row = 1
	}
	return row*chiseledBookshelfColumns + column, true
}

// bookshelfHitSlot 是 bookshelfHitSlotForFacing 的点击面近似版本：把被点击的
// 水平面当作正面；点击上/下面时退回 north。
func bookshelfHitSlot(use protocol.UseItemOn) (int, bool) {
	front := ""
	if use.Direction >= 2 && use.Direction <= 5 {
		front = faceNames[use.Direction]
	}
	return bookshelfHitSlotForFacing(front, use)
}

// tryUseChiseledBookshelf 实现雕纹书架的右键放入/取出（原版
// ChiseledBookShelfBlock 的 useItemOn/useWithoutItem）：命中槽位有书则取出，
// 空槽且手持书架书则放入 1 本；空槽 + 非书不改变内容但仍视为已处理
// （原版返回 CONSUME，抑制方块放置）。返回 true 表示交互已被处理。
func (s *Server) tryUseChiseledBookshelf(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if name, ok := s.blockNameOf(current); !ok || name != chiseledBookshelfName {
		return false
	}
	// 从方块状态读取 facing；状态表缺失时退回点击面近似（bookshelfHitSlot）。
	front := ""
	if tbl := r2206BookshelfStateTable(); int(current) < len(tbl.facingByState) && tbl.facingByState[current] > 0 {
		front = horizontalFacings[tbl.facingByState[current]-1]
	} else if stateName, props, ok := registry.StateProps(current); ok && stateName == chiseledBookshelfName {
		front = props["facing"]
	}
	slot, ok := bookshelfHitSlotForFacing(front, use)
	if !ok {
		return false // 未命中槽位：交给后续方块放置流程（原版 getHitSlot 为空）
	}
	pos := [3]int{use.X, use.Y, use.Z}
	held := player.inventory.Get(player.selectedHotbarSlot())
	var (
		taken    item.Stack
		inserted bool
	)
	if !s.mutateChiseledBookshelf(player.dimensionID(), pos, func(slots *[chiseledBookshelfSlots]item.Stack) (int, bool) {
		if stack := slots[slot]; !stack.IsEmpty() {
			taken = stack
			slots[slot] = item.Empty()
			return slot, true
		}
		if !isBookshelfBook(held) {
			return -1, false
		}
		book := held
		book.Count = 1
		slots[slot] = book
		inserted = true
		return slot, true
	}) {
		return false
	}
	switch {
	case !taken.IsEmpty():
		s.givePlayerItem(player, taken)
	case inserted:
		// 放入 1 本（原版 itemStack.consumeAndReturn(1, player)）。
		remaining := held
		remaining.Count--
		if remaining.Count <= 0 {
			remaining = item.Empty()
		}
		var slotBuf [64]byte
		player.inventory.Set(player.selectedHotbarSlot(), remaining)
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(player.selectedHotbarSlot()), remaining.AppendSlot(slotBuf[:0])))
		player.cancelUseItem()
	}
	return true
}

// givePlayerItem 把物品放入玩家背包（先并入同类未满堆叠、再放空槽位），放不下
// 的部分掉落到玩家脚下（原版 Inventory.placeItemBackInInventory）。
// 调用方：雕纹书架取书（ChiseledBookShelfBlock.takeBook）与收纳袋取物。
func (s *Server) givePlayerItem(player *session, stack item.Stack) {
	var slotBuf [64]byte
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

// dropChiseledBookshelfContents 把雕纹书架 6 个槽位的书掉落到世界并删除方块实体
// （原版 ChiseledBookShelfBlock 移除时 Containers.dropContents）。
func (s *Server) dropChiseledBookshelfContents(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		return
	}
	for _, slot := range entity.Items {
		if slot.IsEmpty() {
			continue
		}
		stack := stackFromContainer(slot)
		s.spawnContainerDrop(dim, stack, x, y, z)
	}
	if err := w.RemoveBlockEntity(x, y, z); err != nil {
		slog.Error("清除雕纹书架方块实体失败", "x", x, "y", y, "z", z, "error", err)
	}
}

// bookshelfAnalogSignal 返回雕纹书架的比较器输出强度（原版
// ChiseledBookShelfBlock.getAnalogOutputSignal：BlockEntity 的最后交互槽位 + 1，
// 从未交互为 0）。注意原版即使该槽位已空也保持该值。
func (s *Server) bookshelfAnalogSignal(w *world.World, pos [3]int) int {
	_, lastSlot, ok := s.bookshelfContents(w, pos)
	if !ok || lastSlot <= 0 || lastSlot > chiseledBookshelfSlots {
		return 0
	}
	return int(lastSlot)
}

// acquireChiseledBookshelfTarget 以事务方式获取雕纹书架的 6 个槽位（供漏斗/
// 投掷器搬运）：与交互/窗口路径共用 containerTransferMu，槽位在提交时写回
// 方块实体。locked 为 true 时调用方已持有 containerTransferMu。
func (s *Server) acquireChiseledBookshelfTarget(dim world.Dimension, pos [3]int, locked bool) *transferTarget {
	if !chiseledBookshelfBlockEntity().ok {
		return nil
	}
	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	if !locked {
		s.containerTransferMu.Lock()
	}
	slots, lastSlot, ok := s.bookshelfContents(w, pos)
	if !ok {
		if !locked {
			s.containerTransferMu.Unlock()
		}
		return nil
	}
	items := make([]item.Stack, chiseledBookshelfSlots)
	copy(items, slots[:])
	return &transferTarget{
		kind:  transferChiseledBookshelf,
		items: items,
		inner: &bookshelfTransferCommit{server: s, dim: dim, pos: pos, locked: locked, lastSlot: lastSlot},
	}
}

// bookshelfTransferCommit 提交对雕纹书架的搬运事务。
type bookshelfTransferCommit struct {
	server *Server
	dim    world.Dimension
	pos    [3]int
	// locked 为 true 时 containerTransferMu 由外层持有，close 不解锁。
	locked   bool
	lastSlot int32
}

func (c *bookshelfTransferCommit) apply(target *transferTarget) {
	// 原版槽位的 setItem/removeItem 都会把最后交互槽位更新为被改动的槽位；
	// 一次搬运只改动一个槽位，取最后一个改动槽位即可。
	lastSlot := c.lastSlot
	if n := len(target.touched); n > 0 {
		lastSlot = int32(target.touched[n-1] + 1)
	}
	var slots [chiseledBookshelfSlots]item.Stack
	copy(slots[:], target.items)
	c.server.saveChiseledBookshelf(c.dim, c.pos, &slots, lastSlot)
}

func (c *bookshelfTransferCommit) setHopperCooldown(int64) {}

func (c *bookshelfTransferCommit) close() {
	if !c.locked {
		c.server.containerTransferMu.Unlock()
	}
}

// updateTrappedChestSignal 在陷阱箱观察者数量变化后刷新相邻红石：
// 原版 ChestBlockEntity.startOpen/stopOpen 调用 level.updateNeighborsAt(pos, block)，
// 相邻红石线/二极管因此重新查询 TrappedChestBlock.getSignal（打开人数 > 0 → 15）。
func (s *Server) updateTrappedChestSignal(dim world.Dimension, pos [3]int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	name, ok := s.blockNameOf(w.BlockAtNoLoad(pos[0], pos[1], pos[2]))
	if !ok || name != "minecraft:trapped_chest" {
		return
	}
	s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
}

// trappedChestOpen 报告指定位置的陷阱箱是否有玩家打开窗口。原版
// TrappedChestBlock.getSignal 在打开人数 > 0 时返回 15；容器窗口的 viewers
// 是服务端权威状态。调用方不得持有 containerMu/container.mu。
func (s *Server) trappedChestOpen(dim world.Dimension, pos [3]int) bool {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container == nil {
		return false
	}
	container.mu.Lock()
	open := len(container.viewers) > 0
	container.mu.Unlock()
	return open
}

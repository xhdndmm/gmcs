//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
	"math"
)

// 1.21.11（协议 774）配方相关数据包。
//
// 1.21.2 起配方系统重做：服务端先通过 Update Recipes（0x83）下发配方属性集
// （RecipePropertySet：smithing_* 与 *_input 的物品集合；切石机配方单独列出），
// 再按玩家通过 Recipe Book Add（0x48）下发已解锁的配方显示条目；
// 客户端点击配方时发送 Place Recipe（0x26）请求服务端把原料放入合成格
// （可选“尽可能多次合成”）。
const (
	// PlayPacketIDUpdateRecipes 是 Update Recipes（属性集 + 切石机配方，0x83）。
	PlayPacketIDUpdateRecipes = 0x83
	// PlayPacketIDRecipeBookAdd 是 Recipe Book Add（0x48）。
	PlayPacketIDRecipeBookAdd = 0x48
	// PlayPacketIDPlaceGhostRecipe 是 Place Ghost Recipe（0x3D）：
	// 原料不足时把配方以“幽灵”形式显示在合成格（不消耗物品）。
	PlayPacketIDPlaceGhostRecipe = 0x3D
	// PlayPacketIDRecipeBookRemove 是 Recipe Book Remove（0x49）。
	PlayPacketIDRecipeBookRemove = 0x49
	// PlayPacketIDRecipeBookSettings 是 Recipe Book Settings（0x4A）。
	PlayPacketIDRecipeBookSettings = 0x4A

	// PlayServerboundPacketIDContainerButtonClick 是 Container Button Click（0x10）。
	PlayServerboundPacketIDContainerButtonClick = 0x10
	// PlayServerboundPacketIDPlaceRecipe 是 Place Recipe（0x26，配方书点击）。
	PlayServerboundPacketIDPlaceRecipe = 0x26
	// PlayServerboundPacketIDRecipeBookChangeSettings 是配方书开关/过滤设置（0x2D）。
	PlayServerboundPacketIDRecipeBookChangeSettings = 0x2D
	// PlayServerboundPacketIDRecipeBookSeenRecipe 是配方书查看记录（0x2E）。
	PlayServerboundPacketIDRecipeBookSeenRecipe = 0x2E
)

// SlotDisplay 的类型 ID（Update Recipes / Recipe Book Add 的显示条目）。
// 见 1.21.11 协议 SlotDisplay 枚举。
const (
	SlotDisplayEmpty         = 0
	SlotDisplayAnyFuel       = 1
	SlotDisplayItem          = 2
	SlotDisplayItemStack     = 3
	SlotDisplayTag           = 4
	SlotDisplaySmithingTrim  = 5
	SlotDisplayWithRemainder = 6
	SlotDisplayComposite     = 7
)

// RecipeDisplay 的类型 ID（1.21.11 协议 RecipeDisplay 枚举）。
const (
	RecipeDisplayCraftingShapeless = 0
	RecipeDisplayCraftingShaped    = 1
	RecipeDisplayFurnace           = 2
	RecipeDisplayStonecutter       = 3
	RecipeDisplaySmithing          = 4
)

// RecipeBookCategory 是配方书分类（1.21.11 协议枚举）。
const (
	RecipeCategoryCraftingBuildingBlocks = 0
	RecipeCategoryCraftingRedstone       = 1
	RecipeCategoryCraftingEquipment      = 2
	RecipeCategoryCraftingMisc           = 3
	RecipeCategoryFurnaceFood            = 4
	RecipeCategoryFurnaceBlocks          = 5
	RecipeCategoryFurnaceMisc            = 6
	RecipeCategoryBlastFurnaceBlocks     = 7
	RecipeCategoryBlastFurnaceMisc       = 8
	RecipeCategorySmokerFood             = 9
	RecipeCategoryStonecutter            = 10
	RecipeCategorySmithing               = 11
	RecipeCategoryCampfire               = 12
)

func putSlotDisplayItem(dst []byte, off int, itemID int32) int {
	dst[off] = SlotDisplayItem
	return r1501PutVarInt(dst, off+1, itemID)
}

func putSlotDisplayItemStack(dst []byte, off int, itemID, count int32) int {
	dst[off] = SlotDisplayItemStack
	off = r1501PutVarInt(dst, off+1, count)
	off = r1501PutVarInt(dst, off, itemID)
	dst[off] = 0
	dst[off+1] = 0
	return off + 2
}

func putSlotDisplayIngredient(dst []byte, off int, items []int32) int {
	switch len(items) {
	case 0:
		dst[off] = SlotDisplayEmpty
		return off + 1
	case 1:
		return putSlotDisplayItem(dst, off, items[0])
	default:
		dst[off] = SlotDisplayComposite
		off = r1501PutVarInt(dst, off+1, int32(len(items)))
		for _, id := range items {
			off = putSlotDisplayItem(dst, off, id)
		}
		return off
	}
}

func putSlotDisplayStation(dst []byte, off int, itemID int32) int {
	if itemID == 0 {
		dst[off] = SlotDisplayEmpty
		return off + 1
	}
	return putSlotDisplayItem(dst, off, itemID)
}

func slotDisplayIngredientSize(items []int32) int {
	switch len(items) {
	case 0:
		return 1
	case 1:
		return 1 + varIntSize(items[0])
	default:
		n := 1 + varIntSize(int32(len(items)))
		for _, id := range items {
			n += 1 + varIntSize(id)
		}
		return n
	}
}

func recipeDisplaySize(display *RecipeDisplay) int {
	n := varIntSize(display.Type)
	resultSize := 1 + varIntSize(display.ResultCount) + varIntSize(display.ResultItem) + 2
	stationSize := 1
	if display.CraftingStation != 0 {
		stationSize = 1 + varIntSize(display.CraftingStation)
	}
	switch display.Type {
	case RecipeDisplayCraftingShapeless:
		n += varIntSize(int32(len(display.Ingredients)))
		for _, ing := range display.Ingredients {
			n += slotDisplayIngredientSize(ing)
		}
		n += resultSize + stationSize
	case RecipeDisplayCraftingShaped:
		n += varIntSize(display.Width) + varIntSize(display.Height) + varIntSize(int32(len(display.Ingredients)))
		for _, ing := range display.Ingredients {
			n += slotDisplayIngredientSize(ing)
		}
		n += resultSize + stationSize
	case RecipeDisplayFurnace:
		var ing []int32
		if len(display.Ingredients) > 0 {
			ing = display.Ingredients[0]
		}
		n += slotDisplayIngredientSize(ing) + 1 + resultSize + stationSize + varIntSize(display.Duration) + 4
	case RecipeDisplayStonecutter:
		var ing []int32
		if len(display.Ingredients) > 0 {
			ing = display.Ingredients[0]
		}
		n += slotDisplayIngredientSize(ing) + resultSize + stationSize
	case RecipeDisplaySmithing:
		n += slotDisplayIngredientSize(display.Template) + slotDisplayIngredientSize(display.Base) + slotDisplayIngredientSize(display.Addition) + resultSize + stationSize
	}
	return n
}

// PropertySetEntry 是 Update Recipes 中的一条配方属性集
// （原版 RecipePropertySet：注册键 + 物品集合）。
//
// 客户端用它构造锻造台槽位过滤（smithing_*）与配方书筛选（*_input）；
// 物品为不带偏移的注册表 ID（原版 Item.HOLDER_CODEC 为无内联回退的
// holderRegistry，已用官方 1.21.11 服务端 Update Recipes 数据包实测确认）。
type PropertySetEntry struct {
	Name  string
	Items []int32
}

// StonecutterRecipeEntry 是 Update Recipes 的切石机配方项：
// 输入为显式物品集合（HolderSet），输出为物品堆栈显示。
type StonecutterRecipeEntry struct {
	Input       []int32
	ResultItem  int32
	ResultCount int32
}

// EncodeUpdateRecipes 编码 Update Recipes（0x83）。
//
// propertySets 为配方属性集（原版服务器发送 7 条：smithing_base/template/addition、
// furnace_input、blast_furnace_input、smoker_input、campfire_input；
// 客户端锻造台槽位的 mayPlace 与配方书筛选依赖它们，缺失会让槽位拒绝放入）；
// stonecutter 为切石机配方（输入集合 + 结果显示），客户端按输入物品过滤后
// 的顺序与数组一致（Container Button Click 的按钮编号即过滤后下标）。
func EncodeUpdateRecipes(propertySets []PropertySetEntry, stonecutter []StonecutterRecipeEntry) []byte {
	size := varIntSize(int32(PlayPacketIDUpdateRecipes)) + varIntSize(int32(len(propertySets)))
	for i := range propertySets {
		set := &propertySets[i]
		size += varIntSize(int32(len(set.Name))) + len(set.Name) + varIntSize(int32(len(set.Items)))
		for _, item := range set.Items {
			size += varIntSize(item)
		}
	}
	size += varIntSize(int32(len(stonecutter)))
	for i := range stonecutter {
		entry := &stonecutter[i]
		size += varIntSize(int32(len(entry.Input)) + 1)
		for _, id := range entry.Input {
			size += varIntSize(id)
		}
		size += 1 + varIntSize(entry.ResultCount) + varIntSize(entry.ResultItem) + 2
	}
	packet := make([]byte, size)
	off := r1501PutVarInt(packet, 0, int32(PlayPacketIDUpdateRecipes))
	off = r1501PutVarInt(packet, off, int32(len(propertySets)))
	for i := range propertySets {
		set := &propertySets[i]
		off = r1501PutString(packet, off, set.Name)
		off = r1501PutVarInt(packet, off, int32(len(set.Items)))
		for _, item := range set.Items {
			off = r1501PutVarInt(packet, off, item)
		}
	}
	off = r1501PutVarInt(packet, off, int32(len(stonecutter)))
	for i := range stonecutter {
		entry := &stonecutter[i]
		// ID Set（HolderSet）：显式列表为 VarInt(数量+1) + 每项注册表 ID。
		// 0 保留给标签（Tag）形式，物品 ID 本身不带偏移。
		off = r1501PutVarInt(packet, off, int32(len(entry.Input))+1)
		for _, id := range entry.Input {
			off = r1501PutVarInt(packet, off, id)
		}
		off = putSlotDisplayItemStack(packet, off, entry.ResultItem, entry.ResultCount)
	}
	return packet
}

// RecipeBookAddItem 是 Recipe Book Add 的一条条目。
type RecipeBookAddItem struct {
	// DisplayID 是显示编号（客户端在 Place Recipe 中回传该编号）。
	DisplayID int32
	// Category 是配方书分类（RecipeCategory* 常量）。
	Category int32
	// Flags：bit0 = notification，bit1 = highlight（本实现统一为 0）。
	Flags uint8
	// HasRequirements 表示是否发送 craftingRequirements。
	HasRequirements bool
	// Requirements 是配方每次合成所需的原料集合（按原料格/条目重复列出）。
	Requirements [][]int32
	// Display 是配方显示内容。
	Display RecipeDisplay
}

// RecipeDisplay 是配方显示内容（仅覆盖本服务器发送的类型）。
type RecipeDisplay struct {
	// Type 是 RecipeDisplay* 常量。
	Type int32
	// Width/Height 仅 crafting_shaped 使用。
	Width  int32
	Height int32
	// Ingredients 是原料物品集合列表（有序；shapeless/烹饪/切石机为 1 项）。
	Ingredients [][]int32
	// ResultItem/ResultCount 是产物。
	ResultItem  int32
	ResultCount int32
	// CraftingStation 为 0 时不显示工作台图标，否则为工作台物品 ID。
	CraftingStation int32
	// Duration/Experience 仅 furnace 使用。
	Duration   int32
	Experience float32
	// Template/Base/Addition 仅 smithing 使用（Addition 为空表示无添加物槽）。
	Template []int32
	Base     []int32
	Addition []int32
}

func appendRecipeDisplay(dst []byte, display RecipeDisplay) []byte {
	n := recipeDisplaySize(&display)
	base := len(dst)
	if cap(dst)-base < n {
		next := make([]byte, base+n)
		copy(next, dst)
		dst = next
	} else {
		dst = dst[:base+n]
	}
	putRecipeDisplay(dst, base, &display)
	return dst
}

func putRecipeDisplay(dst []byte, off int, display *RecipeDisplay) int {
	off = r1501PutVarInt(dst, off, display.Type)
	switch display.Type {
	case RecipeDisplayCraftingShapeless:
		off = r1501PutVarInt(dst, off, int32(len(display.Ingredients)))
		for _, ingredient := range display.Ingredients {
			off = putSlotDisplayIngredient(dst, off, ingredient)
		}
		off = putSlotDisplayItemStack(dst, off, display.ResultItem, display.ResultCount)
		off = putSlotDisplayStation(dst, off, display.CraftingStation)
	case RecipeDisplayCraftingShaped:
		off = r1501PutVarInt(dst, off, display.Width)
		off = r1501PutVarInt(dst, off, display.Height)
		off = r1501PutVarInt(dst, off, int32(len(display.Ingredients)))
		for _, ingredient := range display.Ingredients {
			off = putSlotDisplayIngredient(dst, off, ingredient)
		}
		off = putSlotDisplayItemStack(dst, off, display.ResultItem, display.ResultCount)
		off = putSlotDisplayStation(dst, off, display.CraftingStation)
	case RecipeDisplayFurnace:
		var ingredient []int32
		if len(display.Ingredients) > 0 {
			ingredient = display.Ingredients[0]
		}
		off = putSlotDisplayIngredient(dst, off, ingredient)
		dst[off] = SlotDisplayAnyFuel
		off++
		off = putSlotDisplayItemStack(dst, off, display.ResultItem, display.ResultCount)
		off = putSlotDisplayStation(dst, off, display.CraftingStation)
		off = r1501PutVarInt(dst, off, display.Duration)
		binary.BigEndian.PutUint32(dst[off:off+4], math.Float32bits(display.Experience))
		off += 4
	case RecipeDisplayStonecutter:
		var ingredient []int32
		if len(display.Ingredients) > 0 {
			ingredient = display.Ingredients[0]
		}
		off = putSlotDisplayIngredient(dst, off, ingredient)
		off = putSlotDisplayItemStack(dst, off, display.ResultItem, display.ResultCount)
		off = putSlotDisplayStation(dst, off, display.CraftingStation)
	case RecipeDisplaySmithing:
		if len(display.Template) == 1 {
			off = putSlotDisplayItem(dst, off, display.Template[0])
		} else {
			off = putSlotDisplayIngredient(dst, off, display.Template)
		}
		off = putSlotDisplayIngredient(dst, off, display.Base)
		if len(display.Addition) == 0 {
			dst[off] = SlotDisplayEmpty
			off++
		} else {
			off = putSlotDisplayIngredient(dst, off, display.Addition)
		}
		off = putSlotDisplayItemStack(dst, off, display.ResultItem, display.ResultCount)
		off = putSlotDisplayStation(dst, off, display.CraftingStation)
	}
	return off
}

// EncodeRecipeBookAdd 编码 Recipe Book Add（0x48）。
func EncodeRecipeBookAdd(entries []RecipeBookAddItem, replace bool) []byte {
	size := 1 + varIntSize(int32(len(entries))) + 1
	for i := range entries {
		entry := &entries[i]
		size += varIntSize(entry.DisplayID) + recipeDisplaySize(&entry.Display) + 1 + varIntSize(entry.Category) + 1 + 1
		if entry.HasRequirements {
			size += varIntSize(int32(len(entry.Requirements)))
			for _, ingredient := range entry.Requirements {
				size += varIntSize(int32(len(ingredient)) + 1)
				for _, id := range ingredient {
					size += varIntSize(id)
				}
			}
		}
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDRecipeBookAdd
	off := r1501PutVarInt(packet, 1, int32(len(entries)))
	for i := range entries {
		entry := &entries[i]
		off = r1501PutVarInt(packet, off, entry.DisplayID)
		off = putRecipeDisplay(packet, off, &entry.Display)
		packet[off] = 0 // group：无分组
		off++
		off = r1501PutVarInt(packet, off, entry.Category)
		if entry.HasRequirements {
			packet[off] = 1
			off++
			off = r1501PutVarInt(packet, off, int32(len(entry.Requirements)))
			for _, ingredient := range entry.Requirements {
				// Ingredient.CONTENTS_STREAM_CODEC 使用 HolderSet：数量+1 后跟物品 ID。
				off = r1501PutVarInt(packet, off, int32(len(ingredient))+1)
				for _, id := range ingredient {
					off = r1501PutVarInt(packet, off, id)
				}
			}
		} else {
			packet[off] = 0
			off++
		}
		packet[off] = entry.Flags
		off++
	}
	if replace {
		packet[off] = 1
	}
	return packet
}

// RecipeBookSetting 是一类配方书的显示设置（打开 / 过滤）。
type RecipeBookSetting struct {
	Open      bool
	Filtering bool
}

// EncodeRecipeBookSettings 编码 Recipe Book Settings（0x4A）。
func EncodeRecipeBookSettings(crafting, furnace, blast, smoker RecipeBookSetting) []byte {
	packet := make([]byte, 9)
	packet[0] = PlayPacketIDRecipeBookSettings
	if crafting.Open {
		packet[1] = 1
	}
	if crafting.Filtering {
		packet[2] = 1
	}
	if furnace.Open {
		packet[3] = 1
	}
	if furnace.Filtering {
		packet[4] = 1
	}
	if blast.Open {
		packet[5] = 1
	}
	if blast.Filtering {
		packet[6] = 1
	}
	if smoker.Open {
		packet[7] = 1
	}
	if smoker.Filtering {
		packet[8] = 1
	}
	return packet
}

// EncodeRecipeBookRemove 编码 Recipe Book Remove（0x49）。
func EncodeRecipeBookRemove(displayIDs []int32) []byte {
	size := 1 + varIntSize(int32(len(displayIDs)))
	for _, id := range displayIDs {
		size += varIntSize(id)
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDRecipeBookRemove
	off := r1501PutVarInt(packet, 1, int32(len(displayIDs)))
	for _, id := range displayIDs {
		off = r1501PutVarInt(packet, off, id)
	}
	return packet
}

// ParseContainerButtonClick 解析 Container Button Click（0x10）：
// 窗口 ID + 按钮编号（切石机为选中配方下标）。
func ParseContainerButtonClick(packet []byte) (windowID int32, buttonID int32, err error) {
	if len(packet) == 3 && packet[0] == PlayServerboundPacketIDContainerButtonClick && packet[1] < 0x80 && packet[2] < 0x80 {
		return int32(packet[1]), int32(packet[2]), nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDContainerButtonClick {
		return 0, 0, fmt.Errorf("invalid container button click packet")
	}
	if windowID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, err
	}
	if buttonID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, err
	}
	if offset != len(packet) {
		return 0, 0, fmt.Errorf("container button click packet has %d trailing bytes", len(packet)-offset)
	}
	return windowID, buttonID, nil
}

// ParsePlaceRecipe 解析 Place Recipe（0x26）：窗口 ID、配方显示编号、是否尽可能多次。
func ParsePlaceRecipe(packet []byte) (windowID int32, displayID int32, makeAll bool, err error) {
	if len(packet) == 4 && packet[0] == PlayServerboundPacketIDPlaceRecipe && packet[1] < 0x80 && packet[2] < 0x80 && packet[3] <= 1 {
		return int32(packet[1]), int32(packet[2]), packet[3] == 1, nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDPlaceRecipe {
		return 0, 0, false, fmt.Errorf("invalid place recipe packet")
	}
	if windowID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, false, err
	}
	if displayID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, false, err
	}
	if offset >= len(packet) {
		return 0, 0, false, fmt.Errorf("配方请求缺少 makeAll 字段")
	}
	value := packet[offset]
	if value != 0 && value != 1 {
		return 0, 0, false, fmt.Errorf("makeAll 字段非法：%d", value)
	}
	if offset+1 != len(packet) {
		return 0, 0, false, fmt.Errorf("place recipe packet has %d trailing bytes", len(packet)-offset-1)
	}
	return windowID, displayID, value == 1, nil
}

// ParseRecipeBookChangeSettings 解析配方书开关/过滤设置（0x2D）。
func ParseRecipeBookChangeSettings(packet []byte) (bookID int32, open, filtering bool, err error) {
	if len(packet) == 4 && packet[0] == PlayServerboundPacketIDRecipeBookChangeSettings && packet[1] < 0x80 {
		return int32(packet[1]), packet[2] != 0, packet[3] != 0, nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDRecipeBookChangeSettings {
		return 0, false, false, fmt.Errorf("invalid recipe book change settings packet")
	}
	if bookID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, false, false, err
	}
	if offset+2 > len(packet) {
		return 0, false, false, fmt.Errorf("配方书设置字段缺失")
	}
	if offset+2 != len(packet) {
		return 0, false, false, fmt.Errorf("recipe book change settings packet has %d trailing bytes", len(packet)-offset-2)
	}
	return bookID, packet[offset] != 0, packet[offset+1] != 0, nil
}

// EncodePlaceGhostRecipe 编码 Place Ghost Recipe（0x3D）：
// VarInt 窗口 ID + RecipeDisplay 流编码（1.21.11 客户端
// ClientboundPlaceGhostRecipePacket 的字段是 RecipeDisplay，不是显示编号）。
func EncodePlaceGhostRecipe(windowID int32, display RecipeDisplay) []byte {
	size := varIntSize(PlayPacketIDPlaceGhostRecipe) + varIntSize(windowID) + recipeDisplaySize(&display)
	packet := make([]byte, size)
	packet[0] = PlayPacketIDPlaceGhostRecipe
	off := r1501PutVarInt(packet, 1, windowID)
	putRecipeDisplay(packet, off, &display)
	return packet
}

// ParseRecipeBookSeenRecipe 解析配方书查看记录（0x2E）：配方显示编号。
func ParseRecipeBookSeenRecipe(packet []byte) (displayID int32, err error) {
	if len(packet) == 2 && packet[0] == PlayServerboundPacketIDRecipeBookSeenRecipe && packet[1] < 0x80 {
		return int32(packet[1]), nil
	}
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDRecipeBookSeenRecipe {
		return 0, fmt.Errorf("invalid recipe book seen recipe packet")
	}
	if displayID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, err
	}
	if offset != len(packet) {
		return 0, fmt.Errorf("recipe book seen recipe packet has %d trailing bytes", len(packet)-offset)
	}
	return displayID, nil
}

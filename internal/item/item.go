//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// Package item 提供物品堆栈模型、玩家物品栏与协议编解码辅助。
package item

import (
	"bytes"
	"fmt"
	"slices"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// Stack 是一个物品堆栈。
//
// 携带的组件覆盖：耐久损耗（minecraft:damage）、自定义名称
// （minecraft:custom_name）、附魔（minecraft:enchantments）、铁砧累积惩罚
// （minecraft:repair_cost）、药水内容（minecraft:potion_contents）与纹饰
// （minecraft:trim）；其余组件由客户端使用物品默认组件（来自 Known Packs
// 的内置数据）；堆叠上限按官方物品数据（registry.MaxStackSize）处理，
// 其余组件派生属性暂不校验。
type Stack struct {
	// ItemID 是物品的注册表 ID（客户端内置全局 ID）。
	ItemID int32
	// Count 是物品数量；<= 0 表示空堆栈。
	Count int32
	// PotionID 是药水内容（minecraft:potion_contents）覆盖：
	// 0 表示未覆盖（药水物品等效于水瓶，其余物品无组件）；
	// N > 0 表示药水注册表 ID N-1（registry.PotionWater 等）。
	PotionID int32
	// Damage 是耐久损耗（minecraft:damage）：0 表示未损耗（不发送组件）。
	Damage int32
	// RepairCost 是铁砧累积惩罚（minecraft:repair_cost）：0 表示无（不发送组件）。
	RepairCost int32
	// CustomName 是自定义名称（minecraft:custom_name）：空表示无组件。
	CustomName string
	// Enchantments 是附魔（minecraft:enchantments）：nil 或空表示无组件；
	// 必须按附魔 ID 升序排列（SameKind 按顺序比较，各写入路径都保持有序）。
	Enchantments []EnchantmentEntry
	// TrimPattern 是纹饰图案（minecraft:trim 的 pattern，如 "minecraft:bolt"）：
	// 空表示无纹饰组件。
	TrimPattern string
	// TrimMaterial 是纹饰材质（minecraft:trim 的 material，如 "minecraft:gold"）：
	// 与 TrimPattern 同时非空才写出组件。
	TrimMaterial string
	// Components 保存其余数据组件的原始网络负载（不含组件 ID），按 ID 升序、
	// 无重复。用于旗帜图案、成书内容、地图、烟花、染料等当前尚无专用字段
	// 的组件：服务器只负责按原版编解码边界透明保存与转发，语义由使用方
	// （配方/容器）通过 item.Component* 辅助函数解析。
	Components []RawComponent
}

// RawComponent 是一个数据组件的原始网络负载（组件 ID + 不含 ID 的负载）。
// Data 视为只读：Stack 的方法总是复制后再修改。
type RawComponent struct {
	ID   int32
	Data []byte
}

// componentIDSorted 把 Components 按 ID 排序并去重；非法条目（ID <= 0、
// 负载过大）被丢弃，防止损坏存档/恶意客户端造成协议异常。
func normalizeComponents(entries []RawComponent) []RawComponent {
	if len(entries) == 0 {
		return nil
	}
	out := make([]RawComponent, 0, min(len(entries), 64))
	for _, entry := range entries {
		if len(out) >= 64 {
			break
		}
		if entry.ID <= 0 || len(entry.Data) > maxRawComponentSize {
			continue
		}
		data := make([]byte, len(entry.Data))
		copy(data, entry.Data)
		out = append(out, RawComponent{ID: entry.ID, Data: data})
	}
	if len(out) <= 1 {
		return out
	}
	slices.SortStableFunc(out, func(a, b RawComponent) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		}
		return 0
	})
	dedup := out[:0]
	for _, entry := range out {
		if n := len(dedup); n > 0 && dedup[n-1].ID == entry.ID {
			continue
		}
		dedup = append(dedup, entry)
	}
	return dedup
}

// maxRawComponentSize 是单一数据组件负载的存储上限（远大于原版任何组件）。
const maxRawComponentSize = 1 << 20

// Component 返回指定 ID 的原始组件负载；不存在时 ok=false。
func (s Stack) Component(id int32) ([]byte, bool) {
	for _, entry := range s.Components {
		if entry.ID == id {
			return entry.Data, true
		}
		if entry.ID > id {
			break
		}
	}
	return nil, false
}

// componentsNormalized reports whether entries is already sorted strictly by ID,
// capped at 64, and within maxRawComponentSize.
func componentsNormalized(entries []RawComponent) bool {
	if len(entries) > 64 {
		return false
	}
	var prev int32
	for i, entry := range entries {
		if entry.ID <= 0 || len(entry.Data) > maxRawComponentSize {
			return false
		}
		if i > 0 && entry.ID <= prev {
			return false
		}
		prev = entry.ID
	}
	return true
}

// WithComponent 返回把指定 ID 的原始组件设为 payload 的副本。
func (s Stack) WithComponent(id int32, payload []byte) Stack {
	return s.withComponent(id, payload, true)
}

func (s Stack) withComponent(id int32, payload []byte, copyPayload bool) Stack {
	if componentsNormalized(s.Components) {
		clone := s
		validNew := id > 0 && len(payload) <= maxRawComponentSize
		// Find insertion/replacement index.
		insertAt := len(s.Components)
		replaced := false
		for i, entry := range s.Components {
			if entry.ID == id {
				insertAt = i
				replaced = true
				break
			}
			if entry.ID > id {
				insertAt = i
				break
			}
		}
		if !validNew {
			if !replaced {
				return s
			}
			out := make([]RawComponent, len(s.Components)-1)
			copy(out, s.Components[:insertAt])
			copy(out[insertAt:], s.Components[insertAt+1:])
			if len(out) == 0 {
				out = nil
			}
			clone.Components = out
			return clone
		}
		if !replaced && len(s.Components) >= 64 {
			return s
		}
		data := payload
		if copyPayload {
			data = make([]byte, len(payload))
			copy(data, payload)
		}
		if replaced {
			out := make([]RawComponent, len(s.Components))
			copy(out, s.Components)
			out[insertAt] = RawComponent{ID: id, Data: data}
			clone.Components = out
			return clone
		}
		out := make([]RawComponent, len(s.Components)+1)
		copy(out, s.Components[:insertAt])
		out[insertAt] = RawComponent{ID: id, Data: data}
		copy(out[insertAt+1:], s.Components[insertAt:])
		clone.Components = out
		return clone
	}
	clone := s
	entries := make([]RawComponent, 0, len(s.Components)+1)
	replaced := false
	for _, entry := range s.Components {
		if entry.ID == id {
			entries = append(entries, RawComponent{ID: id, Data: payload})
			replaced = true
			continue
		}
		entries = append(entries, entry)
	}
	if !replaced {
		entries = append(entries, RawComponent{ID: id, Data: payload})
	}
	clone.Components = normalizeComponents(entries)
	return clone
}

// WithoutComponent 返回移除指定 ID 组件的副本。
func (s Stack) WithoutComponent(id int32) Stack {
	if len(s.Components) == 0 {
		return s
	}
	idx := -1
	normalized := len(s.Components) <= 64
	var prev int32
	for i, entry := range s.Components {
		if entry.ID <= 0 || len(entry.Data) > maxRawComponentSize || (i > 0 && entry.ID <= prev) {
			normalized = false
		}
		prev = entry.ID
		if entry.ID == id && idx < 0 {
			idx = i
		}
	}
	if idx < 0 {
		return s
	}
	clone := s
	if normalized {
		if len(s.Components) == 1 {
			clone.Components = nil
			return clone
		}
		out := make([]RawComponent, len(s.Components)-1)
		copy(out, s.Components[:idx])
		copy(out[idx:], s.Components[idx+1:])
		clone.Components = out
		return clone
	}
	entries := make([]RawComponent, 0, len(s.Components))
	for _, entry := range s.Components {
		if entry.ID != id {
			entries = append(entries, entry)
		}
	}
	clone.Components = normalizeComponents(entries)
	return clone
}

// EnchantmentEntry 是一个附魔条目（附魔注册表 ID 与等级）。
type EnchantmentEntry struct {
	ID    int32
	Level int32
}

// Empty 返回空堆栈。
func Empty() Stack {
	return Stack{}
}

// IsEmpty 报告堆栈是否为空。
func (s Stack) IsEmpty() bool {
	return s.Count <= 0
}

// MaxStack 返回该物品的堆叠上限（来自官方物品数据；未知物品按 64）。
func (s Stack) MaxStack() int32 {
	return registry.MaxStackSize(s.ItemID)
}

// FromName 按命名空间 ID 与数量创建堆栈。
func FromName(name string, count int32) (Stack, error) {
	if count <= 0 {
		return Stack{}, fmt.Errorf("物品数量必须为正数（%d）", count)
	}
	id, err := registry.ItemID(name)
	if err != nil {
		return Stack{}, err
	}
	return Stack{ItemID: id, Count: count}, nil
}

// SameKind 报告两个堆栈是否同类（同物品且同组件覆盖）。
// 物品合并、堆叠与拖拽收集必须用它而非仅比较 ItemID：
// 不同药水的 potion 物品共享同一 ItemID，附魔/耐久/改名/纹饰/铁砧惩罚不同的
// 工具也不能堆叠。
func (s Stack) SameKind(other Stack) bool {
	return s.ItemID == other.ItemID && s.PotionID == other.PotionID &&
		s.Damage == other.Damage && s.RepairCost == other.RepairCost &&
		s.CustomName == other.CustomName && slices.Equal(s.Enchantments, other.Enchantments) &&
		s.TrimPattern == other.TrimPattern && s.TrimMaterial == other.TrimMaterial &&
		rawComponentsEqual(s.Components, other.Components)
}

// rawComponentsEqual 比较两组原始组件（按 ID 与负载逐字节）。
func rawComponentsEqual(a, b []RawComponent) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || !bytes.Equal(a[i].Data, b[i].Data) {
			return false
		}
	}
	return true
}

// Equal 报告两个堆栈是否完全相等（含全部组件与数量）。
// Enchantments 是切片，Stack 不再可直接用 == 比较，此类判断一律用本方法。
func (s Stack) Equal(other Stack) bool {
	return s.ItemID == other.ItemID && s.Count == other.Count &&
		s.PotionID == other.PotionID && s.Damage == other.Damage &&
		s.RepairCost == other.RepairCost && s.CustomName == other.CustomName &&
		slices.Equal(s.Enchantments, other.Enchantments) &&
		s.TrimPattern == other.TrimPattern && s.TrimMaterial == other.TrimMaterial &&
		rawComponentsEqual(s.Components, other.Components)
}

// EqualStacks 报告两个堆栈切片是否逐项相等（用于物品栏快照比较）。
func EqualStacks(a, b []Stack) bool {
	return slices.EqualFunc(a, b, func(x, y Stack) bool { return x.Equal(y) })
}

// EnchantmentLevel 返回指定附魔的等级（未附魔为 0）。
func (s Stack) EnchantmentLevel(id int32) int32 {
	for _, entry := range s.Enchantments {
		if entry.ID == id {
			return entry.Level
		}
		if entry.ID > id {
			break
		}
	}
	return 0
}

const maxEnchantments = 64

// WithEnchantment 返回把指定附魔设为给定等级的堆栈副本（含并发安全考量，
// 总是新建切片）。等级 <= 0 表示移除该附魔。
func (s Stack) WithEnchantment(id, level int32) Stack {
	if id < 0 {
		return s
	}
	idx := -1
	for i, entry := range s.Enchantments {
		if entry.ID == id {
			idx = i
			break
		}
		if entry.ID > id {
			break
		}
	}
	if level <= 0 {
		if idx < 0 {
			return s
		}
		entries := make([]EnchantmentEntry, len(s.Enchantments)-1)
		copy(entries, s.Enchantments[:idx])
		copy(entries[idx:], s.Enchantments[idx+1:])
		if len(entries) == 0 {
			entries = nil
		}
		clone := s
		clone.Enchantments = entries
		return clone
	}
	if idx >= 0 {
		entries := make([]EnchantmentEntry, len(s.Enchantments))
		copy(entries, s.Enchantments)
		entries[idx] = EnchantmentEntry{ID: id, Level: level}
		clone := s
		clone.Enchantments = entries
		return clone
	}
	if len(s.Enchantments) >= maxEnchantments {
		return s
	}
	insertAt := len(s.Enchantments)
	for i, entry := range s.Enchantments {
		if entry.ID > id {
			insertAt = i
			break
		}
	}
	entries := make([]EnchantmentEntry, len(s.Enchantments)+1)
	copy(entries, s.Enchantments[:insertAt])
	entries[insertAt] = EnchantmentEntry{ID: id, Level: level}
	copy(entries[insertAt+1:], s.Enchantments[insertAt:])
	clone := s
	clone.Enchantments = entries
	return clone
}

// HoverName 返回物品的服务端悬停名（原版 ItemStack.getHoverName().getString()）：
// 自定义名称优先，否则为服务端语言文件中的物品名。
func (s Stack) HoverName() string {
	if s.CustomName != "" {
		return s.CustomName
	}
	if display, ok := registry.ItemDisplayName(s.ItemID); ok {
		return display
	}
	if name, ok := registry.ItemName(s.ItemID); ok {
		return name
	}
	return ""
}

// 物品组件类型 ID（reports/registries.json 的 minecraft:data_component_type，1.21.11）。
const (
	damageComponentID             = 3
	customNameComponentID         = 6
	enchantmentsComponentID       = 13
	repairCostComponentID         = 19
	storedEnchantmentsComponentID = 41
	potionContentsComponentID     = 49
	trimComponentID               = 54
)

// AppendSlot 按 1.21.11 的 Slot 结构把堆栈追加到 dst。
//
// Slot 结构：count（VarInt）；count != 0 时依次为 itemId（VarInt）、
// 添加的组件数、移除的组件数、组件的补丁数据。组件按类型 ID 升序写出：
// damage（VarInt）、custom_name（NBT 文本组件）、enchantments（自定义结构）、
// repair_cost（VarInt）、stored_enchantments（附魔书）、potion_contents
// （自定义结构，见 appendPotionContents）、trim（Holder 对）以及
// Stack.Components 中保存的原始网络负载（旗帜图案/成书/地图等）。
// 附魔组件与原版一致按物品选择：
// 附魔书使用 stored_enchantments（41），其余物品使用 enchantments（13）。
func (s Stack) AppendSlot(dst []byte) []byte {
	if s.IsEmpty() {
		return append(dst, 0)
	}
	if !s.hasAnyComponent() {
		if s.Count < 0x80 && s.ItemID >= 0 && s.ItemID < 0x80 {
			return append(dst, byte(s.Count), byte(s.ItemID), 0, 0)
		}
		if s.Count < 0x80 && s.ItemID >= 0x80 && s.ItemID < 0x4000 {
			return append(dst, byte(s.Count), byte(s.ItemID|0x80), byte(s.ItemID>>7), 0, 0)
		}
		dst = protocol.AppendVarInt(dst, s.Count)
		dst = protocol.AppendVarInt(dst, s.ItemID)
		return append(dst, 0, 0) // 添加/移除的组件数均为 0
	}
	dst = protocol.AppendVarInt(dst, s.Count)
	dst = protocol.AppendVarInt(dst, s.ItemID)
	if len(s.Components) == 0 {
		return s.appendTypedComponents(dst)
	}
	return s.appendMixedComponents(dst)
}

func (s Stack) appendMixedComponents(dst []byte) []byte {
	var hasStoredEnch bool
	if len(s.Enchantments) > 0 {
		hasStoredEnch = registry.HasStoredEnchantments(s.ItemID)
	}
	var trimMaterialID, trimPatternID int32
	var hasTrim bool
	if s.TrimPattern != "" && s.TrimMaterial != "" {
		trimMaterialID, trimPatternID, hasTrim = s.trimHolders()
	}
	var idsBuf [16]int32
	ids := idsBuf[:0]
	if s.Damage > 0 {
		ids = append(ids, damageComponentID)
	}
	if s.CustomName != "" {
		ids = append(ids, customNameComponentID)
	}
	if len(s.Enchantments) > 0 {
		if hasStoredEnch {
			ids = append(ids, storedEnchantmentsComponentID)
		} else {
			ids = append(ids, enchantmentsComponentID)
		}
	}
	if s.RepairCost > 0 {
		ids = append(ids, repairCostComponentID)
	}
	if s.PotionID > 0 {
		ids = append(ids, potionContentsComponentID)
	}
	if hasTrim {
		ids = append(ids, trimComponentID)
	}
	for _, entry := range s.Components {
		ids = append(ids, entry.ID)
	}
	if len(ids) == 0 {
		return append(dst, 0, 0)
	}
	if len(ids) > 1 {
		slices.Sort(ids)
		out := ids[:1]
		for _, id := range ids[1:] {
			if id != out[len(out)-1] {
				out = append(out, id)
			}
		}
		ids = out
	}
	dst = protocol.AppendVarInt(dst, int32(len(ids)))
	dst = protocol.AppendVarInt(dst, 0) // 移除的组件数
	for _, id := range ids {
		if s.hasDedicatedComponent(id, hasStoredEnch, hasTrim) {
			switch id {
			case damageComponentID:
				dst = protocol.AppendVarInt(dst, id)
				dst = protocol.AppendVarInt(dst, s.Damage)
			case customNameComponentID:
				dst = protocol.AppendVarInt(dst, id)
				dst = protocol.AppendNBTString(dst, s.CustomName)
			case enchantmentsComponentID:
				dst = appendEnchantments(dst, enchantmentsComponentID, s.Enchantments)
			case storedEnchantmentsComponentID:
				dst = appendEnchantments(dst, storedEnchantmentsComponentID, s.Enchantments)
			case repairCostComponentID:
				dst = protocol.AppendVarInt(dst, id)
				dst = protocol.AppendVarInt(dst, s.RepairCost)
			case potionContentsComponentID:
				dst = appendPotionContents(dst, s.PotionID-1)
			case trimComponentID:
				dst = protocol.AppendVarInt(dst, trimComponentID)
				dst = protocol.AppendVarInt(dst, trimMaterialID+1) // Holder：注册表 ID + 1
				dst = protocol.AppendVarInt(dst, trimPatternID+1)  // Holder：注册表 ID + 1
			}
			continue
		}
		if payload, ok := s.Component(id); ok {
			dst = protocol.AppendVarInt(dst, id)
			dst = append(dst, payload...)
		}
	}
	return dst
}

func (s Stack) hasDedicatedComponent(id int32, hasStoredEnch, hasTrim bool) bool {
	switch id {
	case damageComponentID:
		return s.Damage > 0
	case customNameComponentID:
		return s.CustomName != ""
	case enchantmentsComponentID:
		return len(s.Enchantments) > 0 && !hasStoredEnch
	case storedEnchantmentsComponentID:
		return len(s.Enchantments) > 0 && hasStoredEnch
	case repairCostComponentID:
		return s.RepairCost > 0
	case potionContentsComponentID:
		return s.PotionID > 0
	case trimComponentID:
		return hasTrim
	default:
		return false
	}
}

// appendTypedComponents writes the component patch (added count, removed count=0,
// and ascending component entries) when s.Components is empty. It avoids
// building/sorting an ID list and resolves trimHolders/HasStoredEnchantments once.
func (s Stack) appendTypedComponents(dst []byte) []byte {
	var count int32
	if s.Damage > 0 {
		count++
	}
	if s.CustomName != "" {
		count++
	}
	var hasStoredEnch bool
	if len(s.Enchantments) > 0 {
		hasStoredEnch = registry.HasStoredEnchantments(s.ItemID)
		count++
	}
	if s.RepairCost > 0 {
		count++
	}
	if s.PotionID > 0 {
		count++
	}
	var trimMaterialID, trimPatternID int32
	var hasTrim bool
	if s.TrimPattern != "" && s.TrimMaterial != "" {
		trimMaterialID, trimPatternID, hasTrim = s.trimHolders()
		if hasTrim {
			count++
		}
	}
	dst = protocol.AppendVarInt(dst, count)
	dst = protocol.AppendVarInt(dst, 0) // 移除的组件数
	if count == 0 {
		return dst
	}
	// Emit in strictly ascending component ID order: 3, 6, 13, 19, 41, 49, 54.
	if s.Damage > 0 {
		dst = protocol.AppendVarInt(dst, damageComponentID)
		dst = protocol.AppendVarInt(dst, s.Damage)
	}
	if s.CustomName != "" {
		dst = protocol.AppendVarInt(dst, customNameComponentID)
		dst = protocol.AppendNBTString(dst, s.CustomName)
	}
	if len(s.Enchantments) > 0 && !hasStoredEnch {
		dst = appendEnchantments(dst, enchantmentsComponentID, s.Enchantments)
	}
	if s.RepairCost > 0 {
		dst = protocol.AppendVarInt(dst, repairCostComponentID)
		dst = protocol.AppendVarInt(dst, s.RepairCost)
	}
	if len(s.Enchantments) > 0 && hasStoredEnch {
		dst = appendEnchantments(dst, storedEnchantmentsComponentID, s.Enchantments)
	}
	if s.PotionID > 0 {
		dst = appendPotionContents(dst, s.PotionID-1)
	}
	if hasTrim {
		dst = protocol.AppendVarInt(dst, trimComponentID)
		dst = protocol.AppendVarInt(dst, trimMaterialID+1) // Holder：注册表 ID + 1
		dst = protocol.AppendVarInt(dst, trimPatternID+1)  // Holder：注册表 ID + 1
	}
	return dst
}

// hasAnyComponent reports whether the stack may have any non-default component.
func (s Stack) hasAnyComponent() bool {
	return s.Damage > 0 || s.CustomName != "" || len(s.Enchantments) > 0 ||
		s.RepairCost > 0 || s.PotionID > 0 ||
		(s.TrimPattern != "" && s.TrimMaterial != "") ||
		len(s.Components) > 0
}

// componentIDs 返回当前堆栈要写出的全部组件 ID（升序、无重复）：
// 专用字段 + Stack.Components。同一 ID 以专用字段为准。
func (s Stack) componentIDs() []int32 {
	if !s.hasAnyComponent() {
		return nil
	}
	return s.appendComponentIDs(make([]int32, 0, 6+len(s.Components)))
}

func (s Stack) appendComponentIDs(ids []int32) []int32 {
	start := len(ids)
	if s.Damage > 0 {
		ids = append(ids, damageComponentID)
	}
	if s.CustomName != "" {
		ids = append(ids, customNameComponentID)
	}
	if len(s.Enchantments) > 0 {
		if registry.HasStoredEnchantments(s.ItemID) {
			ids = append(ids, storedEnchantmentsComponentID)
		} else {
			ids = append(ids, enchantmentsComponentID)
		}
	}
	if s.RepairCost > 0 {
		ids = append(ids, repairCostComponentID)
	}
	if s.PotionID > 0 {
		ids = append(ids, potionContentsComponentID)
	}
	if _, _, hasTrim := s.trimHolders(); hasTrim {
		ids = append(ids, trimComponentID)
	}
	for _, entry := range s.Components {
		ids = append(ids, entry.ID)
	}
	if len(ids)-start <= 1 {
		return ids
	}
	slices.Sort(ids)
	out := ids[:1]
	for _, id := range ids[1:] {
		if id != out[len(out)-1] {
			out = append(out, id)
		}
	}
	return out
}

// appendComponent 追加单个组件（组件 ID + 负载）。调用方保证 ID 来自
// componentIDs，因此这里总是能写出内容。
//
// 专用字段为空、但 Components 中保存了同 ID 的原始负载时优先写原始负载：
// 它可能来自 Set Creative Slot 的客户端补丁，无法用专用字段精确表达
// （例如复合文本组件的 custom_name）。专用字段有值时仍以专用字段为准，
// 保证服务器修改（附魔/耐久/改名）后的编码一致。
func (s Stack) appendComponent(dst []byte, id int32) []byte {
	if len(s.Components) > 0 {
		if payload, ok := s.rawComponentPayload(id); ok {
			dst = protocol.AppendVarInt(dst, id)
			return append(dst, payload...)
		}
	}
	switch id {
	case damageComponentID:
		dst = protocol.AppendVarInt(dst, id)
		return protocol.AppendVarInt(dst, s.Damage)
	case customNameComponentID:
		dst = protocol.AppendVarInt(dst, id)
		return protocol.AppendNBTString(dst, s.CustomName)
	case enchantmentsComponentID:
		return appendEnchantments(dst, enchantmentsComponentID, s.Enchantments)
	case storedEnchantmentsComponentID:
		return appendEnchantments(dst, storedEnchantmentsComponentID, s.Enchantments)
	case repairCostComponentID:
		dst = protocol.AppendVarInt(dst, id)
		return protocol.AppendVarInt(dst, s.RepairCost)
	case potionContentsComponentID:
		return appendPotionContents(dst, s.PotionID-1)
	case trimComponentID:
		trimMaterialID, trimPatternID, _ := s.trimHolders()
		dst = protocol.AppendVarInt(dst, trimComponentID)
		dst = protocol.AppendVarInt(dst, trimMaterialID+1) // Holder：注册表 ID + 1
		return protocol.AppendVarInt(dst, trimPatternID+1) // Holder：注册表 ID + 1
	}
	payload, ok := s.Component(id)
	if !ok {
		return dst // 理论上不可达；保持负载自洽而不是写出空组件
	}
	dst = protocol.AppendVarInt(dst, id)
	return append(dst, payload...)
}

// rawComponentPayload 返回该组件应原样写出的负载。专用字段已经表达了
// 同一组件时返回 false，由 appendComponent 的 switch 写出专用字段。
func (s Stack) rawComponentPayload(id int32) ([]byte, bool) {
	switch id {
	case damageComponentID:
		if s.Damage > 0 {
			return nil, false
		}
	case customNameComponentID:
		if s.CustomName != "" {
			return nil, false
		}
	case enchantmentsComponentID:
		if len(s.Enchantments) > 0 && !registry.HasStoredEnchantments(s.ItemID) {
			return nil, false
		}
	case storedEnchantmentsComponentID:
		if len(s.Enchantments) > 0 && registry.HasStoredEnchantments(s.ItemID) {
			return nil, false
		}
	case repairCostComponentID:
		if s.RepairCost > 0 {
			return nil, false
		}
	case potionContentsComponentID:
		if s.PotionID > 0 {
			return nil, false
		}
	case trimComponentID:
		if _, _, hasTrim := s.trimHolders(); hasTrim {
			return nil, false
		}
	}
	return s.Component(id)
}

// trimHolders 解析纹饰组件的两个 Holder 注册表 ID（未加 1 的原始 ID）。
// 图案或材质缺失/未知（不在同步注册表内）时 has 为 false，不写组件。
func (s Stack) trimHolders() (materialID, patternID int32, has bool) {
	if s.TrimPattern == "" || s.TrimMaterial == "" {
		return 0, 0, false
	}
	materialID, okMaterial := registry.TrimMaterialID(s.TrimMaterial)
	patternID, okPattern := registry.TrimPatternID(s.TrimPattern)
	return materialID, patternID, okMaterial && okPattern
}

// IsValidTrim 报告纹饰图案/材质名是否合法：两者都为空（无纹饰）或都在
// 同步注册表内。用于读取持久化数据时丢弃非法值。
func IsValidTrim(pattern, material string) bool {
	if pattern == "" && material == "" {
		return true
	}
	if pattern == "" || material == "" {
		return false
	}
	if _, ok := registry.TrimPatternID(pattern); !ok {
		return false
	}
	_, ok := registry.TrimMaterialID(material)
	return ok
}

// appendEnchantments 追加一个附魔组件（enchantments 13 或 stored_enchantments 41）：
// 组件 ID（VarInt）+ ItemEnchantments 的网络编码。
//
// 网络编码（对照 1.21.11 反编译的 ItemEnchantments.STREAM_CODEC =
// ByteBufCodecs.map(sizeFunction, Enchantments.HOLDER_CODEC, VAR_INT)）：
// VarInt 条目数 + 条目数 ×（Holder<Enchantment>：VarInt(注册表 ID)；
// 等级：VarInt）。Enchantment.HOLDER_CODEC 使用不带内联回退的 holderRegistry，
// 即裸注册表 ID（无 +1）。
//
// 注：该格式已用官方 1.21.11 服务端实测对齐——/give 一把
// mending 1 + sharpness 5 的钻石剑，Set Container Slot 中附魔组件负载为
// 02 17 01 21 05（mending=23、sharpness=33，均为裸 ID）。
func appendEnchantments(dst []byte, componentID int, entries []EnchantmentEntry) []byte {
	dst = protocol.AppendVarInt(dst, int32(componentID))
	dst = protocol.AppendVarInt(dst, int32(len(entries)))
	for _, entry := range entries {
		dst = protocol.AppendVarInt(dst, entry.ID) // Holder：裸注册表 ID
		dst = protocol.AppendVarInt(dst, entry.Level)
	}
	return dst
}

// appendPotionContents 追加一个 minecraft:potion_contents 组件：
// 组件 ID（VarInt）+ PotionContents.STREAM_CODEC 负载。
//
// 负载结构（对照 1.21.11 反编译的 PotionContents.STREAM_CODEC）：
// optional(potion)：bool + VarInt(注册表 ID)；
// optional(customColor)：bool；
// customEffects：VarInt 列表长度；
// optional(customName)：bool。
// 这里只携带药水种类，其余字段均为空。
//
// Potion.HOLDER_CODEC 为不带内联回退的 holderRegistry：
// 写裸注册表 ID（无 +1）。该格式已用官方 1.21.11 服务端实测对齐——
// /give 一瓶 swiftness 药水（注册表 ID 13），槽位负载为 01 0d 00 00 00。
func appendPotionContents(dst []byte, potionID int32) []byte {
	dst = protocol.AppendVarInt(dst, potionContentsComponentID)
	dst = append(dst, 1)                       // optional(potion) 存在
	dst = protocol.AppendVarInt(dst, potionID) // Holder：裸注册表 ID
	dst = append(dst, 0)                       // optional(customColor) 为空
	dst = protocol.AppendVarInt(dst, 0)        // customEffects 空列表
	return append(dst, 0)                      // optional(customName) 为空
}

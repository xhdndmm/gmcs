//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// 战利品表加载与抽取（S3.21、S3.22-25）。
//
// 本文件把数据包 loot_table/*.json 解析为内存表示，提供按 id 的注册表，
// 并实现确定性抽取（rollLootTable）。当前支持的架构子集：
//   - 表：type（可选，原样保留）与 pools（至少一个），未知字段忽略；
//   - 池：rolls（必填）、bonus_rolls（可选，缺省恒为 0）、entries（必填，
//     允许空列表）、conditions/functions；
//   - 数值提供器：JSON 数字常量、minecraft:constant、minecraft:uniform；
//   - 条目：minecraft:item（name 必填）、minecraft:empty、minecraft:tag
//     （name 必填，从物品标签中随机选一个成员）、
//     minecraft:alternatives / minecraft:group（递归 children，最多 16 层）；
//     其它类型明确报错；
//   - 条件/函数：保留原始 json.RawMessage 与对应的 condition/function 名称；
//     抽取时求值 minecraft:random_chance、minecraft:killed_by_player、
//     minecraft:entity_properties、minecraft:survives_explosion、
//     minecraft:set_count（含 add）、minecraft:set_damage（含 add）、
//     minecraft:enchant_randomly（含 options 附魔标签）与
//     minecraft:set_name（custom_name 纯文本近似），其它条件/函数按保守
//     策略处理（见后文注释）。
//
// weight/quality 遵循原版默认语义：weight 缺省为 1、quality 缺省为 0，
// 抽取时条目权重为 max(1, weight + quality*luck)。
//
// bonus_rolls 按原版 LootPool 语义换算为额外抽取次数：
// floor(bonus_rolls.getFloat(context) * luck)，因此只有 luck 非零时才生效，
// 负 luck 可能减少抽取次数，最终总次数不小于 0。物品标签来自客户端内置
// 静态标签表（registry.SyncTagEntries）；标签不存在或没有任何成员时不产出
// 掉落。tag 条目固定按原版 expand=false 语义随机选一个成员，expand 字段
// 未建模。

const (
	lootEntryItem         = "minecraft:item"
	lootEntryEmpty        = "minecraft:empty"
	lootEntryTag          = "minecraft:tag"
	lootEntryAlternatives = "minecraft:alternatives"
	lootEntryGroup        = "minecraft:group"

	lootNumberProviderConstant = "minecraft:constant"
	lootNumberProviderUniform  = "minecraft:uniform"

	lootFunctionSetCount        = "minecraft:set_count"
	lootFunctionSetDamage       = "minecraft:set_damage"
	lootFunctionEnchantRandomly = "minecraft:enchant_randomly"
	lootFunctionSetName         = "minecraft:set_name"

	lootConditionRandomChance      = "minecraft:random_chance"
	lootConditionKilledByPlayer    = "minecraft:killed_by_player"
	lootConditionEntityProperties  = "minecraft:entity_properties"
	lootConditionSurvivesExplosion = "minecraft:survives_explosion"

	// maxLootEntryDepth 限制 children 递归深度，避免恶意 JSON 造成过深递归。
	maxLootEntryDepth = 16

	// lootMaxInt32 是数值提供器与权重求值的上限，避免极端数值溢出。
	lootMaxInt32 int32 = 1<<31 - 1
)

// lootTable 是解析后的战利品表。
type lootTable struct {
	Type  string
	Pools []lootPool
}

// lootPool 是战利品池；Rolls 是基础抽取次数，BonusRolls 按 luck 追加或
// 削减抽取次数（见 rollLootBonusRolls）。
type lootPool struct {
	Rolls              lootNumberProvider
	BonusRolls         lootNumberProvider
	Entries            []lootEntry
	Conditions         []lootCondition
	Functions          []lootFunction
	r2010TotalWeight   int64
	r2010PrefixWeights []int64
}

// lootEntry 是池中的一个条目；Children 仅用于 alternatives/group。
type lootEntry struct {
	Type              string
	Name              string
	Weight            int32
	Quality           int32
	Children          []lootEntry
	Functions         []lootFunction
	Conditions        []lootCondition
	r1507ItemID       int32
	r1507ItemResolved bool
}

// lootFunction 是解析后的战利品函数；Raw 保留原始 JSON 对象供扩展/回退使用。
type lootFunction struct {
	Type          string
	Raw           json.RawMessage
	preParsed     bool
	hasConditions bool
	provider      lootNumberProvider
	add           bool
	customName    string
	setNameSkip   bool
}

// lootCondition 是解析后的战利品条件；Raw 保留原始 JSON 对象供扩展/回退使用。
type lootCondition struct {
	Type      string
	Raw       json.RawMessage
	hasChance bool
	chance    float64
}

// lootNumberProvider 是抽取次数/数量的数值提供器。
//
// Type 为 minecraft:constant 时使用 Value；为 minecraft:uniform 时在
// [Min, Max] 区间内取值（Min <= Max）。
type lootNumberProvider struct {
	Type  string
	Value float64
	Min   float64
	Max   float64
}

// lootTableJSON 是 JSON 解码的中间结构（未知字段由 encoding/json 忽略）。
type lootTableJSON struct {
	Type  string         `json:"type"`
	Pools []lootPoolJSON `json:"pools"`
}

// lootPoolJSON 中 Entries 使用指针以区分“缺少 entries 字段”和空列表。
type lootPoolJSON struct {
	Rolls      json.RawMessage   `json:"rolls"`
	BonusRolls json.RawMessage   `json:"bonus_rolls"`
	Entries    *[]lootEntryJSON  `json:"entries"`
	Conditions []json.RawMessage `json:"conditions"`
	Functions  []json.RawMessage `json:"functions"`
}

type lootEntryJSON struct {
	Type       string            `json:"type"`
	Name       string            `json:"name"`
	Weight     *int32            `json:"weight"`
	Quality    *int32            `json:"quality"`
	Children   []lootEntryJSON   `json:"children"`
	Functions  []json.RawMessage `json:"functions"`
	Conditions []json.RawMessage `json:"conditions"`
}

type lootNumberProviderJSON struct {
	Type  string   `json:"type"`
	Value *float64 `json:"value"`
	Min   *float64 `json:"min"`
	Max   *float64 `json:"max"`
}

// parseLootTable 解析并校验一张战利品表。未知字段被忽略以容忍数据包演进，
// 但结构错误、未知条目/数值提供器类型与非法区间会返回错误。
func parseLootTable(data []byte) (lootTable, error) {
	var wire lootTableJSON
	if err := UnmarshalStrictJSON(data, &wire); err != nil {
		return lootTable{}, fmt.Errorf("解析战利品表 JSON：%w", err)
	}
	if len(wire.Pools) == 0 {
		return lootTable{}, fmt.Errorf("战利品表缺少 pools")
	}
	table := lootTable{Type: wire.Type, Pools: make([]lootPool, 0, len(wire.Pools))}
	for i := range wire.Pools {
		pool, err := parseLootPool(wire.Pools[i])
		if err != nil {
			return lootTable{}, fmt.Errorf("第 %d 个战利品池：%w", i, err)
		}
		table.Pools = append(table.Pools, pool)
	}
	return table, nil
}

func parseLootPool(wire lootPoolJSON) (lootPool, error) {
	if len(wire.Rolls) == 0 {
		return lootPool{}, fmt.Errorf("缺少 rolls")
	}
	rolls, err := parseLootNumberProvider(wire.Rolls, "rolls")
	if err != nil {
		return lootPool{}, err
	}
	if wire.Entries == nil {
		return lootPool{}, fmt.Errorf("缺少 entries")
	}
	// bonus_rolls 与原版一致是可选项，缺省为恒定 0（不追加抽取次数）。
	bonusRolls := lootNumberProvider{Type: lootNumberProviderConstant, Value: 0}
	if len(bytes.TrimSpace(wire.BonusRolls)) > 0 {
		if bonusRolls, err = parseLootNumberProvider(wire.BonusRolls, "bonus_rolls"); err != nil {
			return lootPool{}, err
		}
	}
	pool := lootPool{
		Rolls:      rolls,
		BonusRolls: bonusRolls,
		Entries:    make([]lootEntry, 0, len(*wire.Entries)),
	}
	for i := range *wire.Entries {
		entry, err := parseLootEntry((*wire.Entries)[i], 0)
		if err != nil {
			return lootPool{}, fmt.Errorf("第 %d 个条目：%w", i, err)
		}
		pool.Entries = append(pool.Entries, entry)
	}
	if pool.Conditions, err = parseLootConditions(wire.Conditions); err != nil {
		return lootPool{}, err
	}
	if pool.Functions, err = parseLootFunctions(wire.Functions); err != nil {
		return lootPool{}, err
	}
	if len(pool.Entries) > 1 {
		prefix := make([]int64, len(pool.Entries))
		var total int64
		for i := range pool.Entries {
			w := int64(pool.Entries[i].Weight)
			if w < 1 {
				w = 1
			} else if w > int64(lootMaxInt32) {
				w = int64(lootMaxInt32)
			}
			total += w
			prefix[i] = total
		}
		if total > int64(lootMaxInt32) {
			total = int64(lootMaxInt32)
		}
		pool.r2010TotalWeight = total
		pool.r2010PrefixWeights = prefix
	}
	return pool, nil
}

func parseLootEntry(wire lootEntryJSON, depth int) (lootEntry, error) {
	if depth > maxLootEntryDepth {
		return lootEntry{}, fmt.Errorf("children 嵌套超过 %d 层", maxLootEntryDepth)
	}
	entry := lootEntry{
		Type:    wire.Type,
		Name:    wire.Name,
		Weight:  1,
		Quality: 0,
	}
	switch wire.Type {
	case lootEntryItem:
		if wire.Name == "" {
			return lootEntry{}, fmt.Errorf("minecraft:item 条目缺少 name")
		}
		if stack, err := item.FromName(wire.Name, 1); err == nil {
			entry.r1507ItemID = stack.ItemID
		} else {
			entry.r1507ItemID = -1
		}
		entry.r1507ItemResolved = true
	case lootEntryEmpty:
	case lootEntryTag:
		entry.Name = normalizeLootItemTag(wire.Name)
		if entry.Name == "" {
			return lootEntry{}, fmt.Errorf("minecraft:tag 条目缺少 name")
		}
	case lootEntryAlternatives, lootEntryGroup:
		if len(wire.Children) == 0 {
			return lootEntry{}, fmt.Errorf("%s 条目缺少 children", wire.Type)
		}
		entry.Children = make([]lootEntry, 0, len(wire.Children))
		for i := range wire.Children {
			child, err := parseLootEntry(wire.Children[i], depth+1)
			if err != nil {
				return lootEntry{}, fmt.Errorf("第 %d 个 child：%w", i, err)
			}
			entry.Children = append(entry.Children, child)
		}
	case "":
		return lootEntry{}, fmt.Errorf("条目缺少 type")
	default:
		return lootEntry{}, fmt.Errorf("不支持的条目类型 %q", wire.Type)
	}
	if wire.Weight != nil {
		if *wire.Weight < 0 {
			return lootEntry{}, fmt.Errorf("条目权重不能为负数：%d", *wire.Weight)
		}
		entry.Weight = *wire.Weight
	}
	if wire.Quality != nil {
		entry.Quality = *wire.Quality
	}
	var err error
	if entry.Conditions, err = parseLootConditions(wire.Conditions); err != nil {
		return lootEntry{}, err
	}
	if entry.Functions, err = parseLootFunctions(wire.Functions); err != nil {
		return lootEntry{}, err
	}
	return entry, nil
}

// parseLootNumberProvider 接受 JSON 数字常量或 {"type": ...} 对象。
func parseLootNumberProvider(raw json.RawMessage, field string) (lootNumberProvider, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return lootNumberProvider{}, fmt.Errorf("%s 缺少数值", field)
	}
	if raw[0] != '{' {
		if bytes.Equal(raw, []byte("null")) {
			return lootNumberProvider{}, fmt.Errorf("%s 不能为 null", field)
		}
		var value float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return lootNumberProvider{}, fmt.Errorf("%s 必须是数字或数值提供器对象：%w", field, err)
		}
		return lootNumberProvider{Type: lootNumberProviderConstant, Value: value}, nil
	}
	var wire lootNumberProviderJSON
	if err := json.Unmarshal(raw, &wire); err != nil {
		return lootNumberProvider{}, fmt.Errorf("解析 %s 数值提供器：%w", field, err)
	}
	switch wire.Type {
	case lootNumberProviderConstant:
		if wire.Value == nil {
			return lootNumberProvider{}, fmt.Errorf("%s 的 minecraft:constant 缺少 value", field)
		}
		return lootNumberProvider{Type: lootNumberProviderConstant, Value: *wire.Value}, nil
	case lootNumberProviderUniform:
		if wire.Min == nil || wire.Max == nil {
			return lootNumberProvider{}, fmt.Errorf("%s 的 minecraft:uniform 缺少 min 或 max", field)
		}
		if *wire.Min > *wire.Max {
			return lootNumberProvider{}, fmt.Errorf("%s 的 minecraft:uniform 区间非法：min %v 大于 max %v", field, *wire.Min, *wire.Max)
		}
		return lootNumberProvider{Type: lootNumberProviderUniform, Min: *wire.Min, Max: *wire.Max}, nil
	case "":
		return lootNumberProvider{}, fmt.Errorf("%s 的数值提供器缺少 type", field)
	default:
		return lootNumberProvider{}, fmt.Errorf("%s 使用不支持的数值提供器 %q", field, wire.Type)
	}
}

func parseLootConditions(raws []json.RawMessage) ([]lootCondition, error) {
	if len(raws) == 0 {
		return nil, nil
	}
	conditions := make([]lootCondition, 0, len(raws))
	for i, raw := range raws {
		name, preserved, err := parseLootPayload(raw, "condition")
		if err != nil {
			return nil, fmt.Errorf("第 %d 个 condition：%w", i, err)
		}
		cond := lootCondition{Type: name, Raw: preserved}
		if name == lootConditionRandomChance {
			var wire lootConditionJSON
			if json.Unmarshal(preserved, &wire) == nil {
				cond.hasChance = true
				cond.chance = wire.Chance
			}
		}
		conditions = append(conditions, cond)
	}
	return conditions, nil
}

func parseLootFunctions(raws []json.RawMessage) ([]lootFunction, error) {
	if len(raws) == 0 {
		return nil, nil
	}
	functions := make([]lootFunction, 0, len(raws))
	for i, raw := range raws {
		name, preserved, err := parseLootPayload(raw, "function")
		if err != nil {
			return nil, fmt.Errorf("第 %d 个 function：%w", i, err)
		}
		fn := lootFunction{
			Type:          name,
			Raw:           preserved,
			hasConditions: bytes.Contains(preserved, []byte(`"conditions"`)),
		}
		switch name {
		case lootFunctionSetCount:
			var wire lootSetCountJSON
			if json.Unmarshal(preserved, &wire) == nil && len(wire.Count) > 0 {
				if provider, err := parseLootNumberProvider(wire.Count, "count"); err == nil {
					fn.preParsed = true
					fn.provider = provider
					fn.add = wire.Add
				}
			}
		case lootFunctionSetDamage:
			var wire lootSetDamageJSON
			if json.Unmarshal(preserved, &wire) == nil && len(wire.Damage) > 0 {
				if provider, err := parseLootNumberProvider(wire.Damage, "damage"); err == nil {
					fn.preParsed = true
					fn.provider = provider
					fn.add = wire.Add
				}
			}
		case lootFunctionSetName:
			var wire lootSetNameJSON
			if json.Unmarshal(preserved, &wire) == nil {
				fn.preParsed = true
				if entity := bytes.TrimSpace(wire.Entity); len(entity) > 0 && !bytes.Equal(entity, []byte("null")) {
					fn.setNameSkip = true
				} else {
					switch strings.TrimSpace(wire.Target) {
					case "", "custom_name":
						if text, ok := lootTextComponentText(wire.Name); ok && text != "" {
							fn.customName = text
						} else {
							fn.setNameSkip = true
						}
					default:
						fn.setNameSkip = true
					}
				}
			}
		}
		functions = append(functions, fn)
	}
	return functions, nil
}

// parseLootPayload 校验条件/函数是带名称的 JSON 对象，并原样保留其字节。
// 原版条件使用 "condition" 键、函数使用 "function" 键。
func parseLootPayload(raw json.RawMessage, kind string) (string, json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return "", nil, fmt.Errorf("%s 必须是 JSON 对象", kind)
	}
	var header map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &header); err != nil {
		return "", nil, fmt.Errorf("解析 %s：%w", kind, err)
	}
	var name string
	if value, ok := header[kind]; !ok || json.Unmarshal(value, &name) != nil || name == "" {
		return "", nil, fmt.Errorf("%s 缺少 %q", kind, kind)
	}
	preserved := make(json.RawMessage, len(trimmed))
	copy(preserved, trimmed)
	return name, preserved, nil
}

// lootRollContext 是抽取战利品表的上下文。
//
// OnFire 与 EntityType 供 minecraft:entity_properties 条件判定；EntityType
// 为空表示实体类型未知。Luck 同时影响条目权重（quality*luck）与
// bonus_rolls 的额外抽取次数。ExplosionRadius 供
// minecraft:survives_explosion 判定；<=0 表示上下文没有爆炸半径参数，
// 与原版缺少该参数时条件恒通过一致。
type lootRollContext struct {
	KilledByPlayer  bool
	Luck            int32
	OnFire          bool
	IsBaby          bool
	IsDirectDamage  bool
	EntityType      string
	EntityNBT       string
	BlockName       string
	BlockProperties map[string]string
	BlockNBT        string
	Tool            item.Stack
	ExplosionRadius float64
}

// rollLootTable 抽取一张战利品表并返回生成的物品堆栈。
//
// 顺序与原版一致：先判定池条件，再按 rolls + bonus_rolls 求值的总次数重复
// "按权重选条目 -> 展开条目"；条目条件在选中后判定，因此条件不满足的条目
// 仍可能消耗一次权重抽取。条目函数在生成堆栈时应用，池函数对每个产出的
// 堆栈应用，最后按物品最大堆叠数拆分。
//
// 抽取使用 Server 的确定性随机源：相同的 randState/表/上下文产生相同结果。
func rollLootTable(server *Server, table lootTable, ctx lootRollContext) []item.Stack {
	var drops []item.Stack
	if len(table.Pools) > 0 {
		drops = make([]item.Stack, 0, len(table.Pools))
	}
	var entryBuf [4]item.Stack
	const maxLootTableTotalStacks = 4096
	for i := range table.Pools {
		if len(drops) >= maxLootTableTotalStacks {
			break
		}
		pool := &table.Pools[i]
		if !lootConditionsPass(server, pool.Conditions, ctx) {
			continue
		}
		rolls := int64(rollLootNumber(server, pool.Rolls)) +
			int64(rollLootBonusRolls(server, pool.BonusRolls, ctx.Luck))
		if rolls < 0 {
			rolls = 0
		}
		if rolls > maxLootPoolRolls {
			rolls = maxLootPoolRolls
		}
		for roll := int32(0); roll < int32(rolls); roll++ {
			if len(drops) >= maxLootTableTotalStacks {
				break
			}
			entry, ok := r2010SelectLootEntryFromPoolPtr(server, pool, ctx)
			if !ok {
				continue
			}
			stacks := appendLootEntryStacksPtr(entryBuf[:0], server, entry, ctx)
			for _, stack := range stacks {
				if len(drops) >= maxLootTableTotalStacks {
					break
				}
				stack = applyLootFunctionsCtx(server, pool.Functions, stack, ctx)
				drops = appendSplitLootStack(drops, stack)
				if len(drops) > maxLootTableTotalStacks {
					drops = drops[:maxLootTableTotalStacks]
					break
				}
			}
		}
	}
	return drops
}

func r2010SelectLootEntryFromPool(server *Server, pool *lootPool, ctx lootRollContext) (lootEntry, bool) {
	entry, ok := r2010SelectLootEntryFromPoolPtr(server, pool, ctx)
	if !ok {
		return lootEntry{}, false
	}
	return *entry, true
}

func r2010SelectLootEntryFromPoolPtr(server *Server, pool *lootPool, ctx lootRollContext) (*lootEntry, bool) {
	entries := pool.Entries
	if ctx.Luck == 0 && len(pool.r2010PrefixWeights) == len(entries) && pool.r2010TotalWeight > 0 {
		roll := int64(server.nextInt(int(pool.r2010TotalWeight)))
		prefix := pool.r2010PrefixWeights
		if len(prefix) <= 8 {
			for i, p := range prefix {
				if roll < p {
					return &entries[i], true
				}
			}
			return &entries[len(entries)-1], true
		}
		lo, hi := 0, len(prefix)-1
		for lo < hi {
			mid := (lo + hi) >> 1
			if roll < prefix[mid] {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		return &entries[lo], true
	}
	return selectLootEntryPtr(server, entries, ctx)
}

// rollLootNumber 把数值提供器求值为非负整数：小数向下取整，uniform 在闭区间
// [min,max] 内均匀取值。解析器已拒绝 min>max，这里仍做防御性交换。
func rollLootNumber(server *Server, provider lootNumberProvider) int32 {
	switch provider.Type {
	case lootNumberProviderConstant:
		return lootNumberValue(provider.Value)
	case lootNumberProviderUniform:
		low := lootNumberValue(provider.Min)
		high := lootNumberValue(provider.Max)
		if low > high {
			low, high = high, low
		}
		if low == high {
			return low
		}
		span := int64(high) - int64(low) + 1
		if span > int64(lootMaxInt32) {
			span = int64(lootMaxInt32)
		}
		return low + int32(server.nextInt(int(span)))
	default:
		return 0
	}
}

// rollLootFloat 求值浮点数值提供器：constant 直接返回，uniform 按
// nextRandomFloat24 在 [min,max) 内均匀取值。解析器已拒绝 min>max，这里
// 仍做防御性交换；NaN 视为 0。
func rollLootFloat(server *Server, provider lootNumberProvider) float64 {
	switch provider.Type {
	case lootNumberProviderConstant:
		return lootNumberFloatValue(provider.Value)
	case lootNumberProviderUniform:
		low, high := provider.Min, provider.Max
		if low > high {
			low, high = high, low
		}
		return lootNumberFloatValue(low + (high-low)*server.nextRandomFloat24())
	default:
		return 0
	}
}

// rollLootBonusRolls 求值 pool.bonus_rolls 带来的额外抽取次数。
//
// 原版 LootPool 的总抽取次数为
//
//	rolls + floor(bonus_rolls.getFloat(context) * luck)
//
// 因此 bonus_rolls 只在 luck 非零时生效，负 luck 可能减少抽取次数。浮点
// 提供器总是求值（即使 luck 为 0），以保持与原版一致的随机数消耗顺序。
func rollLootBonusRolls(server *Server, provider lootNumberProvider, luck int32) int32 {
	if luck == 0 && provider.Type == lootNumberProviderConstant {
		return 0
	}
	extra := math.Floor(rollLootFloat(server, provider) * float64(luck))
	if math.IsNaN(extra) {
		return 0
	}
	if extra >= float64(lootMaxInt32) {
		return lootMaxInt32
	}
	if extra <= -float64(lootMaxInt32) {
		return -lootMaxInt32
	}
	return int32(extra)
}

// lootNumberFloatValue 把 NaN/Inf 归一为 0，其余值（含负数）原样返回，交由
// 调用方按各自语义裁剪。
func lootNumberFloatValue(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return value
}

// lootNumberValue 将浮点数值限制到 [0, MaxInt32] 并向下取整；NaN 视为 0。
func lootNumberValue(value float64) int32 {
	if !(value > 0) {
		return 0
	}
	if value >= float64(lootMaxInt32) {
		return lootMaxInt32
	}
	return int32(math.Floor(value))
}

// lootEntryWeight 返回条目在给定幸运值下的选择权重。原版语义为
// weight + quality*luck；参与抽取的条目权重至少为 1（因此全 empty 的池会
// 选中 empty 而不是无结果）。
func lootEntryWeight(entry lootEntry, luck int32) int64 {
	return lootEntryWeightPtr(&entry, luck)
}

func lootEntryWeightPtr(entry *lootEntry, luck int32) int64 {
	weight := int64(entry.Weight) + int64(entry.Quality)*int64(luck)
	if weight < 1 {
		weight = 1
	}
	if weight > int64(lootMaxInt32) {
		weight = int64(lootMaxInt32)
	}
	return weight
}

// selectLootEntry 按权重选择一个条目；entries 非空时总会返回一个条目。
func selectLootEntry(server *Server, entries []lootEntry, ctx lootRollContext) (lootEntry, bool) {
	entry, ok := selectLootEntryPtr(server, entries, ctx)
	if !ok {
		return lootEntry{}, false
	}
	return *entry, true
}

func selectLootEntryPtr(server *Server, entries []lootEntry, ctx lootRollContext) (*lootEntry, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	if len(entries) == 1 {
		total := lootEntryWeightPtr(&entries[0], ctx.Luck)
		_ = server.nextInt(int(total))
		return &entries[0], true
	}
	var total int64
	if ctx.Luck == 0 {
		for i := range entries {
			w := int64(entries[i].Weight)
			if w < 1 {
				w = 1
			} else if w > int64(lootMaxInt32) {
				w = int64(lootMaxInt32)
			}
			total += w
		}
		if total > int64(lootMaxInt32) {
			total = int64(lootMaxInt32)
		}
		roll := int64(server.nextInt(int(total)))
		for i := range entries {
			w := int64(entries[i].Weight)
			if w < 1 {
				w = 1
			} else if w > int64(lootMaxInt32) {
				w = int64(lootMaxInt32)
			}
			roll -= w
			if roll < 0 {
				return &entries[i], true
			}
		}
		return &entries[len(entries)-1], true
	}
	for i := range entries {
		total += lootEntryWeightPtr(&entries[i], ctx.Luck)
	}
	if total > int64(lootMaxInt32) {
		total = int64(lootMaxInt32)
	}
	roll := int64(server.nextInt(int(total)))
	for i := range entries {
		roll -= lootEntryWeightPtr(&entries[i], ctx.Luck)
		if roll < 0 {
			return &entries[i], true
		}
	}
	return &entries[len(entries)-1], true
}

// lootConditionJSON 是受支持条件的字段子集；未知字段忽略。
type lootConditionJSON struct {
	Chance float64 `json:"chance"`
}

// lootEntityPropertiesJSON 是 minecraft:entity_properties 的字段子集。
type lootEntityPropertiesJSON struct {
	Predicate json.RawMessage `json:"predicate"`
}

// lootConditionsPass 依次判定条件列表，全部满足才通过。
func lootConditionsPass(server *Server, conditions []lootCondition, ctx lootRollContext) bool {
	for i := range conditions {
		if !lootConditionPass(server, conditions[i], ctx) {
			return false
		}
	}
	return true
}

// lootConditionPass 判定单个条件。
//
// 未实现的条件返回 false：数据包出现未知条件时不发放该条目，属于保守选择
// （宁可少给，也不错误多发）。random_chance 在 chance<=0 / chance>=1 时
// 直接短路，不消耗随机数。
func lootConditionPass(server *Server, condition lootCondition, ctx lootRollContext) bool {
	return lootConditionPassDepth(server, condition, ctx, 0)
}

func lootConditionPassDepth(server *Server, condition lootCondition, ctx lootRollContext, depth int) bool {
	if depth > maxLootConditionDepth {
		return false
	}
	switch condition.Type {
	case lootConditionRandomChance:
		chance := condition.chance
		if !condition.hasChance {
			var wire lootConditionJSON
			if err := json.Unmarshal(condition.Raw, &wire); err != nil {
				return false
			}
			chance = wire.Chance
		}
		if !finiteFloat64(chance) || chance <= 0 {
			return false
		}
		if chance >= 1 {
			return true
		}
		return server.nextRandomFloat24() < chance
	case lootConditionKilledByPlayer:
		return ctx.KilledByPlayer
	case lootConditionEntityProperties:
		return lootEntityPropertiesPass(server, condition.Raw, ctx)
	case lootConditionSurvivesExplosion:
		return lootSurvivesExplosion(server, ctx)
	default:
		return lootConditionPassExtended(server, condition, ctx, depth)
	}
}

// lootSurvivesExplosion 判定 minecraft:survives_explosion（1.21.11 官方
// 方块战利品表使用的条件名；对应 LootItemSurvivesExplosionCondition）。
// 原版语义：上下文没有爆炸半径参数时恒通过；否则以 1/radius 的概率通过，
// 且无论结果如何都消耗一次 nextFloat。本实现沿用 random_chance 的约定，
// 在概率为 0/1 的极端半径下短路，不消耗随机数。
func lootSurvivesExplosion(server *Server, ctx lootRollContext) bool {
	if !(ctx.ExplosionRadius > 0) {
		return true
	}
	chance := 1 / ctx.ExplosionRadius
	if chance >= 1 {
		return true
	}
	if chance <= 0 {
		return false
	}
	return server.nextRandomFloat24() <= chance
}

// lootEntityPropertiesPass 判定 minecraft:entity_properties 的谓词子集：
// predicate.type、predicate.flags.is_on_fire 与 predicate.type_specific.type。
// 任一可识别字段不匹配即失败；谓词中出现未知键时同样返回 false，避免把
// 尚未理解的约束当成满足（宁可少给，也不错误多发）。
func lootEntityPropertiesPass(server *Server, raw json.RawMessage, ctx lootRollContext) bool {
	var wire lootEntityPropertiesJSON
	if err := json.Unmarshal(raw, &wire); err != nil {
		return false
	}
	predicate, ok := parseLootJSONObject(wire.Predicate)
	if !ok {
		return false
	}
	for key := range predicate {
		switch key {
		case "type", "flags", "type_specific", "nbt", "location":
		default:
			return false
		}
	}
	if value, ok := predicate["type"]; ok {
		if !lootMatchesNamedOrTag(server, "minecraft:entity_type", value, ctx.EntityType) {
			return false
		}
	}
	if value, ok := predicate["flags"]; ok {
		if !lootEntityFlagsMatchCtx(value, ctx) {
			return false
		}
	}
	if value, ok := predicate["type_specific"]; ok {
		if !lootEntityTypeSpecificMatch(value, ctx.EntityType) {
			return false
		}
	}
	if value, ok := predicate["nbt"]; ok {
		var wantNBT string
		if err := json.Unmarshal(value, &wantNBT); err != nil || !lootNBTSubsetMatch(ctx.EntityNBT, wantNBT) {
			return false
		}
	}
	if value, ok := predicate["location"]; ok {
		locPred, ok := parseLootJSONObject(value)
		if !ok {
			return false
		}
		if blockRaw, exists := locPred["block"]; exists {
			if !lootBlockPredicateMatch(server, blockRaw, ctx) {
				return false
			}
		}
	}
	return true
}

func lootEntityFlagsMatchCtx(raw json.RawMessage, ctx lootRollContext) bool {
	flags, ok := parseLootJSONObject(raw)
	if !ok {
		return false
	}
	for key, value := range flags {
		var want bool
		if err := json.Unmarshal(value, &want); err != nil {
			return false
		}
		switch key {
		case "is_on_fire":
			if ctx.OnFire != want {
				return false
			}
		case "is_baby":
			if ctx.IsBaby != want {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// parseLootJSONObject 把 raw 解析为 JSON 对象；缺失、null、数组等非对象
// 形状返回 false。
func parseLootJSONObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil {
		return nil, false
	}
	return object, true
}

// lootEntityTypeMatches 要求谓词中的 type 与上下文实体类型完全一致；
// 数组、空字符串等尚未支持的形状按保守策略返回 false。
func lootEntityTypeMatches(raw json.RawMessage, entityType string) bool {
	var want string
	if err := json.Unmarshal(raw, &want); err != nil || want == "" {
		return false
	}
	return entityType == want
}

// lootEntityTypeSpecificMatch 只识别 type_specific.type；其它变体字段
// （如 player 的游戏模式）尚未建模，出现时返回 false。
func lootEntityTypeSpecificMatch(raw json.RawMessage, entityType string) bool {
	specific, ok := parseLootJSONObject(raw)
	if !ok {
		return false
	}
	for key := range specific {
		if key != "type" {
			return false
		}
	}
	value, ok := specific["type"]
	if !ok {
		return true
	}
	return lootEntityTypeMatches(value, entityType)
}

// lootEntryStacks 生成一个条目的物品堆栈；先判定条目自身条件。
func lootEntryStacks(server *Server, entry lootEntry, ctx lootRollContext) []item.Stack {
	return appendLootEntryStacksPtr(nil, server, &entry, ctx)
}

func appendLootEntryStacks(dst []item.Stack, server *Server, entry lootEntry, ctx lootRollContext) []item.Stack {
	return appendLootEntryStacksPtr(dst, server, &entry, ctx)
}

func appendLootEntryStacksPtr(dst []item.Stack, server *Server, entry *lootEntry, ctx lootRollContext) []item.Stack {
	if !lootConditionsPass(server, entry.Conditions, ctx) {
		return dst
	}
	return appendLootEntryStacksAfterConditionsPtr(dst, server, entry, ctx)
}

// appendLootEntryStacksAfterConditions 在条目自身条件已判定后展开条目并追加到 dst。
// alternatives 取第一个条件满足的 child（child 条件只判定一次）；group 产出
// 所有条件满足的 child。容器条目的函数会应用到其产出的每个堆栈。
func appendLootEntryStacksAfterConditions(dst []item.Stack, server *Server, entry lootEntry, ctx lootRollContext) []item.Stack {
	return appendLootEntryStacksAfterConditionsPtr(dst, server, &entry, ctx)
}

func appendLootEntryStacksAfterConditionsPtr(dst []item.Stack, server *Server, entry *lootEntry, ctx lootRollContext) []item.Stack {
	start := len(dst)
	switch entry.Type {
	case lootEntryItem:
		if entry.r1507ItemResolved {
			if entry.r1507ItemID < 0 {
				return dst
			}
			dst = append(dst, item.Stack{ItemID: entry.r1507ItemID, Count: 1})
			break
		}
		stack, err := item.FromName(entry.Name, 1)
		if err != nil {
			// 未知/不合法的物品名直接跳过，避免数据包错误导致 panic。
			return dst
		}
		dst = append(dst, stack)
	case lootEntryEmpty:
		return dst
	case lootEntryTag:
		stack, ok := randomLootTagStack(server, entry.Name)
		if !ok {
			return dst
		}
		dst = append(dst, stack)
	case lootEntryAlternatives:
		for i := range entry.Children {
			child := &entry.Children[i]
			if !lootConditionsPass(server, child.Conditions, ctx) {
				continue
			}
			dst = appendLootEntryStacksAfterConditionsPtr(dst, server, child, ctx)
			break
		}
		if len(dst) == start {
			return dst
		}
	case lootEntryGroup:
		for i := range entry.Children {
			dst = appendLootEntryStacksPtr(dst, server, &entry.Children[i], ctx)
		}
		if len(dst) == start {
			return dst
		}
	default:
		return dst
	}
	for i := start; i < len(dst); i++ {
		dst[i] = applyLootFunctionsCtx(server, entry.Functions, dst[i], ctx)
	}
	return dst
}

// normalizeLootItemTag 规范化物品标签名：去除首尾空白，缺少命名空间时补
// minecraft:。静态标签表以 "minecraft:xxx" 为键。
func normalizeLootItemTag(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	return name
}

// randomLootTagStack 从物品标签中随机选一个成员，生成数量为 1 的堆栈。
// 标签不存在或没有任何成员时返回 false（不产出掉落）；成员 ID 不是有效
// 物品或为 air 时同样跳过，避免生成无效堆栈。
func randomLootTagStack(server *Server, tagName string) (item.Stack, bool) {
	members := server.resolveDatapackItemTagIDs(tagName)
	if len(members) == 0 {
		return item.Stack{}, false
	}
	id := members[server.nextInt(len(members))]
	if id <= 0 {
		return item.Stack{}, false
	}
	if _, ok := registry.ItemName(id); !ok {
		return item.Stack{}, false
	}
	return item.Stack{ItemID: id, Count: 1}, true
}

// lootSetCountJSON 是 minecraft:set_count 的字段子集。Add 为 true 时把
// count 累加到堆栈现有数量上（原版 SetCountFunction.add，1.21.11 默认
// false）；否则替换现有数量。
type lootSetCountJSON struct {
	Count json.RawMessage `json:"count"`
	Add   bool            `json:"add"`
}

// lootSetDamageJSON 是 minecraft:set_damage 的字段子集。Add 为 true 时在
// 现有损耗上累加（原版 SetItemDamageFunction.add，1.21.11 默认 false）。
type lootSetDamageJSON struct {
	Damage json.RawMessage `json:"damage"`
	Add    bool            `json:"add"`
}

// lootEnchantRandomlyJSON 是 minecraft:enchant_randomly 的字段子集。
// Options 缺省（或为 null）表示从全部附魔中选择；OnlyCompatible 缺省为 true。
type lootEnchantRandomlyJSON struct {
	Options        json.RawMessage `json:"options"`
	OnlyCompatible *bool           `json:"only_compatible"`
}

// lootSetNameJSON 是 minecraft:set_name 的字段子集。Entity 非空时原版从
// 上下文实体复制名称；Target 选择写入的组件（custom_name/item_name）。
// 本实现未建模实体名称来源与 item_name 组件，仅在两者为缺省/custom_name
// 时把 name 的纯文本写入 Stack.CustomName。
type lootSetNameJSON struct {
	Name   json.RawMessage `json:"name"`
	Entity json.RawMessage `json:"entity"`
	Target string          `json:"target"`
}

func applyLootFunctionsCtx(server *Server, functions []lootFunction, stack item.Stack, ctx lootRollContext) item.Stack {
	for i := range functions {
		fn := &functions[i]
		if (!fn.preParsed || fn.hasConditions) && !lootFunctionConditionsPass(server, fn.Raw, ctx) {
			continue
		}
		stack = applyLootFunctionCtxPtr(server, fn, stack, ctx)
	}
	return stack
}

// applyLootFunction 应用单个函数。
//
// 当前实现 minecraft:set_count（含 add）、minecraft:set_damage（含 add）、
// minecraft:enchant_randomly（含 options 附魔标签）与 minecraft:set_name
// （仅 custom_name 纯文本近似）；looting_enchant 等其它函数在解析时保留，
// 抽取时忽略，即不修改堆栈。set_count 的结果数量<=0 时返回空堆栈。
func applyLootFunctionCtx(server *Server, function lootFunction, stack item.Stack, ctx lootRollContext) item.Stack {
	return applyLootFunctionCtxPtr(server, &function, stack, ctx)
}

func applyLootFunctionCtxPtr(server *Server, function *lootFunction, stack item.Stack, ctx lootRollContext) item.Stack {
	switch function.Type {
	case lootFunctionSetCount:
		if function.preParsed {
			return applyLootSetCountProvider(server, function.provider, function.add, stack)
		}
		return applyLootSetCount(server, function.Raw, stack)
	case lootFunctionSetDamage:
		if function.preParsed {
			return applyLootSetDamageProvider(server, function.provider, function.add, stack)
		}
		return applyLootSetDamage(server, function.Raw, stack)
	case lootFunctionEnchantRandomly:
		return applyLootEnchantRandomly(server, function.Raw, stack)
	case lootFunctionSetName:
		if function.preParsed {
			if function.setNameSkip {
				return stack
			}
			stack.CustomName = function.customName
			return stack
		}
		return applyLootSetName(function.Raw, stack)
	default:
		return applyLootFunctionExtended(server, *function, stack, ctx)
	}
}

// applyLootSetCount 应用 minecraft:set_count。add=true 时把抽取值累加到
// 堆栈现有数量（原版 SetCountFunction：setCount(getCount() + count)），
// 否则替换。结果超过 lootMaxInt32 时做防溢出夹取；<=0 返回空堆栈。
func applyLootSetCount(server *Server, raw json.RawMessage, stack item.Stack) item.Stack {
	var wire lootSetCountJSON
	if err := json.Unmarshal(raw, &wire); err != nil || len(wire.Count) == 0 {
		return stack
	}
	provider, err := parseLootNumberProvider(wire.Count, "count")
	if err != nil {
		return stack
	}
	return applyLootSetCountProvider(server, provider, wire.Add, stack)
}

func applyLootSetCountProvider(server *Server, provider lootNumberProvider, add bool, stack item.Stack) item.Stack {
	count := int64(rollLootNumber(server, provider))
	if add {
		count += int64(stack.Count)
	}
	if count <= 0 {
		return item.Empty()
	}
	if count > int64(maxLootStackCount) {
		count = int64(maxLootStackCount)
	}
	stack.Count = int32(count)
	return stack
}

// applyLootSetDamage 应用 minecraft:set_damage。damage 是 0..1 的损耗比例：
// 0 表示不损失，1 表示达到最大有效损耗 maxDamage-1。add=true 时把该比例
// 对应的损耗累加到现有 Damage 上（原版 SetItemDamageFunction.add 的近似；
// 原版按 max_damage 换算，本文件沿用既有近似以避免 max_damage 的“已损坏”
// 状态）。物品不可损坏（注册表无耐久上限）时保持堆栈不变。
func applyLootSetDamage(server *Server, raw json.RawMessage, stack item.Stack) item.Stack {
	var wire lootSetDamageJSON
	if err := json.Unmarshal(raw, &wire); err != nil || len(wire.Damage) == 0 {
		return stack
	}
	provider, err := parseLootNumberProvider(wire.Damage, "damage")
	if err != nil {
		return stack
	}
	return applyLootSetDamageProvider(server, provider, wire.Add, stack)
}

func applyLootSetDamageProvider(server *Server, provider lootNumberProvider, add bool, stack item.Stack) item.Stack {
	maxDamage, ok := registry.MaxDamage(stack.ItemID)
	if !ok || maxDamage <= 0 {
		return stack
	}
	fraction := rollLootFloat(server, provider)
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	damage := int64(math.Floor(fraction * float64(maxDamage-1)))
	if add {
		damage += int64(stack.Damage)
	}
	if damage < 0 {
		damage = 0
	}
	if damage > int64(maxDamage-1) {
		damage = int64(maxDamage - 1)
	}
	stack.Damage = int32(damage)
	return stack
}

// applyLootSetName 应用 minecraft:set_name 的默认 custom_name 目标。
// 原版 SetNameFunction 允许 name 为任意文本组件、entity 指定名称复制来源、
// target 选择 custom_name/item_name；本实现仅在未指定 entity 且 target 为
// 缺省或 custom_name 时，把 name 的纯文本写入 Stack.CustomName。样式
// （color/bold 等）与 extra 子组件未建模，属于展示近似；translate 等
// 无法用纯字符串表达的组件保守忽略。
func applyLootSetName(raw json.RawMessage, stack item.Stack) item.Stack {
	var wire lootSetNameJSON
	if err := json.Unmarshal(raw, &wire); err != nil {
		return stack
	}
	if entity := bytes.TrimSpace(wire.Entity); len(entity) > 0 && !bytes.Equal(entity, []byte("null")) {
		return stack
	}
	switch strings.TrimSpace(wire.Target) {
	case "", "custom_name":
	default:
		return stack
	}
	name, ok := lootTextComponentText(wire.Name)
	if !ok || name == "" {
		return stack
	}
	stack.CustomName = name
	return stack
}

// lootTextComponentText 提取 JSON 文本组件的纯文本：接受 JSON 字符串与
// 带 "text" 字符串字段的对象；其它形状（translate、数组、NBT 等）返回
// false，避免静默写入错误名称。
func lootTextComponentText(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", false
	}
	switch trimmed[0] {
	case '"':
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return "", false
		}
		return text, true
	case '{':
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &fields); err != nil {
			return "", false
		}
		value, ok := fields["text"]
		if !ok {
			return "", false
		}
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return "", false
		}
		return text, true
	default:
		return "", false
	}
}

// applyLootEnchantRandomly 应用 minecraft:enchant_randomly。
//
// options 缺省时从全部附魔中选；提供时只考虑列表内或附魔标签展开后的
// 附魔（未知名称跳过；形状非法或没有任何可用成员时不修改堆栈）。
// only_compatible 缺省为 true，此时只保留 supported_items 含该物品的附魔
// （原版 Enchantment.canEnchant）；为 false 时跳过该过滤。等级在
// [1, max_level] 内均匀取值（原版 EnchantRandomlyFunction 语义；options
// 本身不携带等级区间）。
//
// 普通书与原版一致先转换为附魔书，附魔书（stored_enchantments）接受任意
// 附魔；其它物品没有候选附魔时返回原堆栈。
func applyLootEnchantRandomly(server *Server, raw json.RawMessage, stack item.Stack) item.Stack {
	if stack.IsEmpty() {
		return stack
	}
	var wire lootEnchantRandomlyJSON
	if err := json.Unmarshal(raw, &wire); err != nil {
		return stack
	}
	// 原版 EnchantRandomlyFunction：普通书先转换为附魔书，否则附魔会以
	// minecraft:enchantments 组件编码到普通书上（正确组件是 stored_enchantments）。
	if stack.ItemID == enchantingBookItemID() {
		if book, err := item.FromName("minecraft:enchanted_book", stack.Count); err == nil {
			stack = book
		}
	}
	onlyCompatible := true
	if wire.OnlyCompatible != nil {
		onlyCompatible = *wire.OnlyCompatible
	}
	options, restricted := lootEnchantOptionsForServer(server, wire.Options)
	var candBuf [64]int32
	candidates := appendLootEnchantCandidates(candBuf[:0], options, restricted, stack.ItemID, onlyCompatible)
	if len(candidates) == 0 {
		return stack
	}
	enchantID := candidates[server.nextInt(len(candidates))]
	maxLevel, ok := registry.EnchantmentMaxLevel(enchantID)
	if !ok || maxLevel < 1 {
		return stack
	}
	// 原版：Mth.nextInt(random, 1, max_level)，即使 max_level 为 1 也消耗一次随机数。
	return stack.WithEnchantment(enchantID, 1+int32(server.nextInt(int(maxLevel))))
}

// lootEnchantOptions 解析 options 字段：返回附魔 ID 列表与「是否限制了候选
// 集合」。缺省或 null 返回 (nil, false)，表示从全部附魔中选择；顶层为
// "#minecraft:xxx" 时按原版 HolderSet 标签语义展开 minecraft:enchantment
// 标签；形状非法（如顶层裸附魔 ID、未建模的内联标签）返回 (nil, true)，
// 调用方据此不发放附魔，遵循本文件「宁可少给」的策略。
func lootEnchantOptions(raw json.RawMessage) ([]int32, bool) {
	return lootEnchantOptionsForServer(nil, raw)
}

func lootEnchantOptionsForServer(server *Server, raw json.RawMessage) ([]int32, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, false
	}
	if trimmed[0] == '"' {
		var name string
		if err := json.Unmarshal(trimmed, &name); err != nil {
			return nil, true
		}
		return lootEnchantTagOptionsForServer(server, name), true
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return nil, true
	}
	ids := make([]int32, 0, len(entries))
	for _, entry := range entries {
		if id, ok := lootEnchantOptionID(entry); ok {
			ids = append(ids, id)
		}
	}
	return ids, true
}

func lootEnchantTagOptionsForServer(server *Server, name string) []int32 {
	name = strings.TrimSpace(name)
	if !strings.HasPrefix(name, "#") {
		return nil
	}
	tag := strings.TrimSpace(strings.TrimPrefix(name, "#"))
	if tag == "" {
		return nil
	}
	if !strings.Contains(tag, ":") {
		tag = "minecraft:" + tag
	}
	if server != nil {
		return server.resolveDatapackEnchantmentTagIDs(tag)
	}
	return append([]int32(nil), registry.SyncTagEntries("minecraft:enchantment", tag)...)
}

// lootEnchantOptionID 解析单个选项：附魔 ID 字符串或 {"id": "..."} 形式的
// Holder（1.21 数据包接受这两种写法）。其它形状与未知附魔返回 false。
func lootEnchantOptionID(raw json.RawMessage) (int32, bool) {
	var name string
	if err := json.Unmarshal(raw, &name); err != nil {
		var holder struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &holder); err != nil {
			return 0, false
		}
		name = holder.ID
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, false
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	return registry.EnchantmentID(name)
}

var allEnchantmentIDs = sync.OnceValue(func() []int32 {
	ids := make([]int32, registry.EnchantmentCount)
	for id := int32(0); id < registry.EnchantmentCount; id++ {
		ids[id] = id
	}
	return ids
})

// lootEnchantCandidates 返回可施加到物品的候选附魔：restricted 为 false 时
// 枚举全部附魔注册表 ID，再按 only_compatible 过滤 supported_items；附魔书
// 接受任意附魔（原版附魔书特例）。注册表中不存在的 ID 一律跳过。
func lootEnchantCandidates(options []int32, restricted bool, itemID int32, onlyCompatible bool) []int32 {
	if !restricted {
		options = allEnchantmentIDs()
	}
	return appendLootEnchantCandidates(make([]int32, 0, len(options)), options, true, itemID, onlyCompatible)
}

func appendLootEnchantCandidates(dst []int32, options []int32, restricted bool, itemID int32, onlyCompatible bool) []int32 {
	if !restricted {
		options = allEnchantmentIDs()
	}
	for _, id := range options {
		if _, ok := registry.EnchantmentMaxLevel(id); !ok {
			continue
		}
		if onlyCompatible && !lootEnchantCompatible(id, itemID) {
			continue
		}
		dst = append(dst, id)
	}
	return dst
}

// lootEnchantCompatible 报告附魔能否作用于物品。附魔书携带
// stored_enchantments 组件，与原版附魔书特例一致接受任意附魔。
func lootEnchantCompatible(enchantID, itemID int32) bool {
	if registry.HasStoredEnchantments(itemID) {
		return true
	}
	return registry.EnchantmentSupported(enchantID, itemID)
}

// appendSplitLootStack 把超过物品最大堆叠数的堆栈拆成多个堆栈并直接追加到 dst，
// 避免常见单堆叠掉落的临时切片分配。
func appendSplitLootStack(dst []item.Stack, stack item.Stack) []item.Stack {
	if stack.IsEmpty() {
		return dst
	}
	maxStack := stack.MaxStack()
	if maxStack < 1 {
		maxStack = 1
	}
	if stack.Count <= maxStack {
		return append(dst, stack)
	}
	const maxLootSplitStacks = 1024
	remaining := stack.Count
	if remaining > int32(maxLootStackCount) {
		remaining = int32(maxLootStackCount)
	}
	splits := 0
	for remaining > 0 && splits < maxLootSplitStacks {
		part := stack
		part.Count = remaining
		if part.Count > maxStack {
			part.Count = maxStack
		}
		dst = append(dst, part)
		remaining -= part.Count
		splits++
	}
	return dst
}

// splitLootStack 把超过物品最大堆叠数的堆栈拆成多个堆栈。
func splitLootStack(stack item.Stack) []item.Stack {
	return appendSplitLootStack(nil, stack)
}

// normalizeLootTableID 去除首尾空白；没有命名空间时补上 minecraft:。
func normalizeLootTableID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", fmt.Errorf("战利品表 id 不能为空")
	}
	if !strings.Contains(id, ":") {
		id = "minecraft:" + id
	}
	return id, nil
}

// registerLootTable 注册一张战利品表；重复注册返回错误。
func (s *Server) registerLootTable(id string, table lootTable) error {
	normalized, err := normalizeLootTableID(id)
	if err != nil {
		return err
	}
	if len(table.Pools) == 0 {
		return fmt.Errorf("战利品表 %q 缺少 pools", normalized)
	}
	s.lootMu.Lock()
	defer s.lootMu.Unlock()
	if s.lootTables == nil {
		s.lootTables = make(map[string]lootTable)
	}
	if _, exists := s.lootTables[normalized]; exists {
		return fmt.Errorf("战利品表 %q 已注册", normalized)
	}
	s.lootTables[normalized] = table
	return nil
}

// lootTableByID 按 id 查找战利品表；id 同样会被规范化。
func (s *Server) lootTableByID(id string) (lootTable, bool) {
	normalized, err := normalizeLootTableID(id)
	if err != nil {
		return lootTable{}, false
	}
	s.lootMu.Lock()
	defer s.lootMu.Unlock()
	table, ok := s.lootTables[normalized]
	return table, ok
}

// lootDatapackLoadedMarker 是 lootTables 中的内部哨兵键，记录世界目录下的
// 数据包战利品表是否已经惰性加载过。正常 id 经 normalizeLootTableID 规范化
// 后必含命名空间，不会与该键冲突。
const lootDatapackLoadedMarker = "\x00loot-datapack-loaded"

// lootDatapackLoadMu 串行化数据包战利品表的首次扫描；后到的并发查询在
// 取得锁后通过哨兵键确认加载已完成，不再重复扫描。
var lootDatapackLoadMu sync.Mutex

// mobLootTableID 返回生物对应的实体战利品表 id：minecraft:zombie ->
// minecraft:entities/zombie；无命名空间的名称按 minecraft 处理。
func mobLootTableID(mobName string) string {
	if namespace, path, ok := strings.Cut(mobName, ":"); ok {
		return namespace + ":entities/" + path
	}
	return "minecraft:entities/" + mobName
}

// ensureLootTablesLoaded 在首次查询实体战利品表时加载世界目录下的数据包
// 战利品表（每服务器一次），复用 loadLootTableDatapack。加载失败时记录
// 警告，已成功注册的表保持可用，缺失的表回退到硬编码掉落。
func (s *Server) ensureLootTablesLoaded() {
	s.lootMu.Lock()
	_, loaded := s.lootTables[lootDatapackLoadedMarker]
	s.lootMu.Unlock()
	if loaded {
		return
	}

	lootDatapackLoadMu.Lock()
	defer lootDatapackLoadMu.Unlock()
	s.lootMu.Lock()
	_, loaded = s.lootTables[lootDatapackLoadedMarker]
	s.lootMu.Unlock()
	if loaded {
		return
	}

	if err := s.loadLootTableDatapack(s.config.WorldDir); err != nil {
		slog.Warn("加载战利品表数据包失败", "dir", s.config.WorldDir, "error", err)
	}
	if err := s.loadDatapackTags(s.config.WorldDir); err != nil {
		slog.Warn("加载数据包标签失败", "dir", s.config.WorldDir, "error", err)
	}
	s.lootMu.Lock()
	if s.lootTables == nil {
		s.lootTables = make(map[string]lootTable)
	}
	if _, exists := s.lootTables["minecraft:chests/buried_treasure"]; !exists {
		if bt, err := parseLootTable([]byte(defaultBuriedTreasureLootJSON)); err == nil {
			s.lootTables["minecraft:chests/buried_treasure"] = bt
		}
	}
	s.lootTables[lootDatapackLoadedMarker] = lootTable{}
	s.lootMu.Unlock()
}

// loadLootTableJSON 解析并注册一张战利品表。与 registerLootTable 不同，
// 同一 id 的再次加载会覆盖旧表（对应数据包重载/高优先级包覆盖语义）；
// 解析失败时注册表保持不变。
func (s *Server) loadLootTableJSON(id string, data []byte) error {
	table, err := parseLootTable(data)
	if err != nil {
		return fmt.Errorf("加载战利品表 %q：%w", id, err)
	}
	normalized, err := normalizeLootTableID(id)
	if err != nil {
		return err
	}
	s.lootMu.Lock()
	defer s.lootMu.Unlock()
	if s.lootTables == nil {
		s.lootTables = make(map[string]lootTable)
	}
	s.lootTables[normalized] = table
	return nil
}

// loadLootTableDatapack 扫描 root/datapacks/<pack>/data/<namespace>/loot_table/
// 下的全部 .json 战利品表，并以 <namespace>:<相对路径去掉 .json> 注册。
// 仅支持未压缩的数据包目录；缺失 datapacks 目录视为空注册表。
// 某个文件解析失败时返回错误且该表不会注册，已有注册表保持不变。
func (s *Server) loadLootTableDatapack(root string) error {
	datapacksDir := filepath.Join(root, "datapacks")
	packs, err := os.ReadDir(datapacksDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, pack := range packs {
		packPath := filepath.Join(datapacksDir, pack.Name())
		if pack.IsDir() {
			if err := s.readLootTablePack(packPath); err != nil {
				return err
			}
		} else if isZipDatapackFile(pack.Name()) {
			if err := s.readLootTableZipPack(packPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// readLootTablePack 读取单个数据包的 data/<namespace> 目录。
func (s *Server) readLootTablePack(packDir string) error {
	dataDir := filepath.Join(packDir, "data")
	namespaces, err := os.ReadDir(dataDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, namespace := range namespaces {
		if !namespace.IsDir() {
			continue
		}
		if err := s.readLootTableNamespace(filepath.Join(dataDir, namespace.Name()), namespace.Name()); err != nil {
			return err
		}
	}
	return nil
}

// readLootTableNamespace 递归读取 <namespace>/loot_table 下的 .json 文件。
// 同一 ID 出现在多个数据包时，后扫描的数据包覆盖先扫描的；os.ReadDir 按
// 名称排序，因此字典序靠后的数据包优先。
func (s *Server) readLootTableNamespace(namespaceDir, namespace string) error {
	lootDir := filepath.Join(namespaceDir, "loot_table")
	var budget datapackReadBudget
	return filepath.WalkDir(lootDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == lootDir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 || !strings.HasSuffix(entry.Name(), ".json") {
			return nil
		}
		data, err := readDatapackFileLimited(path, &budget)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(lootDir, path)
		if err != nil {
			return err
		}
		id := namespace + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json")
		if err := s.loadLootTableJSON(id, data); err != nil {
			return fmt.Errorf("解析战利品表 %s：%w", path, err)
		}
		return nil
	})
}

// defaultBuriedTreasureLootJSON 对齐 1.21.11 原版 chests/buried_treasure.json，
// 包含海洋之心与 4 种箱子产出的鹦鹉螺铠（铜/铁/金/钻石；下界合金通过锻造台升级）。
const defaultBuriedTreasureLootJSON = `{
  "type": "minecraft:chest",
  "pools": [
    {"rolls": 1, "entries": [{"type": "minecraft:item", "name": "minecraft:heart_of_the_sea"}]},
    {"rolls": 1, "entries": [
      {"type": "minecraft:empty", "weight": 148},
      {"type": "minecraft:item", "name": "minecraft:copper_nautilus_armor", "weight": 20},
      {"type": "minecraft:item", "name": "minecraft:iron_nautilus_armor", "weight": 10},
      {"type": "minecraft:item", "name": "minecraft:golden_nautilus_armor", "weight": 5},
      {"type": "minecraft:item", "name": "minecraft:diamond_nautilus_armor", "weight": 2}
    ]}
  ]
}`

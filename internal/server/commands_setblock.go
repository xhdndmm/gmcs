//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// handleSetBlockCommand 实现 /setblock <x> <y> <z> <blockstate>。
//
// 坐标支持绝对整数与 ~ 相对坐标（按玩家位置向下取整）。方块状态支持：
//   - 裸方块名：取默认状态；
//   - 柱状方块 [axis=x|y|z]（使用 registry.PlacementAxis）；
//   - 树叶 [distance=1..7,persistent=true|false,waterlogged=true|false]；
//   - 台阶/半砖、门/活板门/栅栏门/告示牌/梯子/栅栏/玻璃板/墙的完整放置属性；
//   - registry.BlockPropertyStates 中登记的其他属性方块（缺省属性取默认值）。
//
// 与原版 /setblock 的 replace 模式一样不产生掉落；新方块不会创建方块实体，
// 旧方块实体数据会被清除。该命令主要用于本地测试。
// r1610LowerASCII returns s lowercased with zero allocations when s is already
// lowercase ASCII. Falls back to strings.ToLower for non-ASCII input.
func r1610LowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			b := make([]byte, len(s))
			copy(b, s[:i])
			for j := i; j < len(s); j++ {
				ch := s[j]
				if ch >= 0x80 {
					return strings.ToLower(s)
				}
				if ch >= 'A' && ch <= 'Z' {
					ch += 'a' - 'A'
				}
				b[j] = ch
			}
			return string(b)
		}
		if c >= 0x80 {
			return strings.ToLower(s)
		}
	}
	return s
}

// r1610TrimSpace trims ASCII whitespace with zero allocations when there are
// no non-ASCII bytes at the edges. Falls back to strings.TrimSpace otherwise.
func r1610TrimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end {
		c := s[start]
		if c >= 0x80 {
			return strings.TrimSpace(s)
		}
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' && c != '\v' && c != '\f' {
			break
		}
		start++
	}
	for end > start {
		c := s[end-1]
		if c >= 0x80 {
			return strings.TrimSpace(s)
		}
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' && c != '\v' && c != '\f' {
			break
		}
		end--
	}
	return s[start:end]
}

// r1610SplitFields splits s on ASCII whitespace into dst, returning a slice of
// fields. If there are more fields than len(dst) or any non-ASCII whitespace is
// encountered, it falls back to strings.Fields to preserve exact behavior.
func r1610SplitFields(s string, dst []string) []string {
	n := 0
	i := 0
	for i < len(s) {
		for i < len(s) {
			c := s[i]
			if c >= 0x80 {
				return strings.Fields(s)
			}
			if c != ' ' && c != '\t' && c != '\n' && c != '\r' && c != '\v' && c != '\f' {
				break
			}
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		for i < len(s) {
			c := s[i]
			if c >= 0x80 {
				return strings.Fields(s)
			}
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
				break
			}
			i++
		}
		if n >= len(dst) {
			return strings.Fields(s)
		}
		dst[n] = s[start:i]
		n++
	}
	return dst[:n]
}

// r1610HasSuffixFold reports whether s ends with lowercase ASCII suffix,
// matching ASCII letters case-insensitively without allocating.
func r1610HasSuffixFold(s, suffix string) bool {
	if len(s) < len(suffix) {
		return false
	}
	off := len(s) - len(suffix)
	for i := 0; i < len(suffix); i++ {
		c := s[off+i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != suffix[i] {
			return false
		}
	}
	return true
}

func (s *Server) handleSetBlockCommand(player *session, source commandSource, argument string) {
	var fieldBuf [6]string
	fields := r1610SplitFields(argument, fieldBuf[:])
	if len(fields) < 4 || len(fields) > 5 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/setblock <x> <y> <z> <方块状态> [replace|keep|destroy]"))
		return
	}
	mode := "replace"
	if len(fields) == 5 {
		mode = r1610LowerASCII(fields[4])
		if mode != "replace" && mode != "keep" && mode != "destroy" {
			player.tryWrite(protocol.EncodeSystemChat("未知模式：" + mode + "（replace/keep/destroy）"))
			return
		}
	}
	x, y, z, err := commandBlockPositionFrom(source, fields[0], fields[1], fields[2])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	state, err := parseBlockStateSpec(fields[3])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("方块状态无效：" + err.Error()))
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"Y 坐标超出世界范围（%d..%d）", world.WorldMinY, world.WorldMinY+world.WorldHeight-1)))
		return
	}
	dim := source.dim
	w := s.worldFor(dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}
	old := w.BlockAt(x, y, z)
	if mode == "keep" && old != world.AirBlock && old != state {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("(%d, %d, %d) 已有方块，keep 模式未修改。", x, y, z)))
		return
	}
	if old != state {
		if old != world.AirBlock {
			if mode == "destroy" && s.rules.doTileDrops.Load() {
				s.dropDestroyedBlockLoot(dim, player, x, y, z, old)
			}
			s.unregisterFarm(dim, x, y, z)
			_ = w.RemoveBlockEntity(x, y, z)
		}
		if !w.SetBlock(x, y, z, state) {
			player.tryWrite(protocol.EncodeSystemChat("设置方块失败：区块不可用。"))
			return
		}
		if isCommandBlockState(state) {
			if be, err := w.BlockEntityAt(x, y, z); err != nil || be.TypeID == 0 {
				if typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:command_block"); ok {
					_ = w.SetBlockEntity(x, y, z, world.BlockEntity{TypeID: typeID})
				}
			}
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(state))
		s.updateRedstoneAround(dim, x, y, z)
		s.updateFluidsAround(dim, x, y, z)
		s.updateStairsAround(dim, w, x, y, z)
		// 仅当把旧原木/树叶替换为空气时触发树叶衰减。若在任意 setblock
		// 后都调用，把原木直接替换成树叶会让新树叶当场衰减消失。
		if state == world.AirBlock {
			s.decayLeavesAround(dim, w, x, y, z, old)
		}
		if name, ok := s.blockNameOf(state); ok && name == hopperBlockName {
			s.registerHopper(dim, x, y, z)
		}
		s.pushEntitiesUp(dim, w, x, y, z, state)
	}
	name, _ := s.blockNameOf(state)
	if name == "" {
		name = fmt.Sprintf("state#%d", state)
	}
	if old == state {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"(%d, %d, %d) 已经是 %s。", x, y, z, name)))
		return
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
		"已将 (%d, %d, %d) 设为 %s。", x, y, z, name)))
}

// dropDestroyedBlockLoot 在 /setblock ... destroy 移除旧方块前生成掉落物。
// 与 /fill ... destroy 一致：方块本身走掉落表，容器内容物单独掉落到坐标中心；
// 潜影盒则把内容写进掉落物品的 container 组件。
func (s *Server) dropDestroyedBlockLoot(dim world.Dimension, breaker *session, x, y, z int, old uint16) {
	var held item.Stack
	if breaker != nil {
		held = breaker.inventory.Get(breaker.selectedHotbarSlot())
	}
	var shulkerDef *containerDef
	if def, _, ok := s.containerForState(old); ok {
		switch {
		case def.IsFurnace:
			s.destroyFurnace(dim, breaker, x, y, z, def)
		case def.IsHopper:
			s.destroyHopper(dim, breaker, x, y, z, def)
		case def.IsBrewing:
			s.destroyBrewing(dim, breaker, x, y, z, def)
		case def.IsShulkerBox:
			shulkerDef = def
		default:
			s.destroyContainer(dim, breaker, x, y, z, def)
		}
	}
	if shulkerDef != nil {
		// 先读方块实体生成带内容的掉落，再关闭容器状态。
		s.dropBlockItem(dim, old, x, y, z, held)
		s.destroyContainer(dim, breaker, x, y, z, shulkerDef)
		return
	}
	for _, drop := range s.blockDrops(old, held) {
		if stack, err := item.FromName(drop.Item, drop.Count); err == nil {
			s.spawnItem(dim, stack, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 0, 0.2, 0, itemPickupDelayPlayer)
		}
	}
}

// commandBlockPosition 解析三个方块坐标，支持绝对、~ 相对与 ^ 局部坐标。
func commandBlockPosition(player *session, xText, yText, zText string) (int, int, int, error) {
	return commandBlockPositionFrom(commandSourceForSession(player), xText, yText, zText)
}

// commandBlockPositionFrom 使用指定命令来源解析方块坐标。
func commandBlockPositionFrom(source commandSource, xText, yText, zText string) (int, int, int, error) {
	x, y, z, err := parseCommandPositionFrom(source, xText, yText, zText)
	if err != nil {
		return 0, 0, 0, err
	}
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		x < -2147483648 || x > 2147483647 || y < -2147483648 || y > 2147483647 || z < -2147483648 || z > 2147483647 {
		return 0, 0, 0, fmt.Errorf("坐标超出范围")
	}
	return int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)), nil
}

// commandBlockFilter 是 /fill replace 与 /clone filtered 的方块谓词（对齐原版
// BlockPredicateArgument）：
//   - minecraft:oak_log：匹配该方块的全部状态（不限于默认状态）；
//   - minecraft:oak_log[axis=x]：匹配该方块且满足给定属性子集的状态；
//   - #minecraft:logs / #minecraft:logs[axis=y]：匹配标签内方块（及可选属性子集）。
type commandBlockFilter struct {
	blockName  string
	exactState uint16
	tag        string
	props      map[string]string
	byTag      bool
}

// parseCommandBlockFilter 解析方块谓词（方块名/带属性子集/方块标签）。
func parseCommandBlockFilter(spec string) (commandBlockFilter, error) {
	trimmed := r1610LowerASCII(r1610TrimSpace(spec))
	if trimmed == "" {
		return commandBlockFilter{}, fmt.Errorf("方块状态为空")
	}
	if strings.HasPrefix(trimmed, "#") {
		rest := trimmed[1:]
		tagPart := rest
		var props map[string]string
		if open := strings.IndexByte(rest, '['); open >= 0 {
			if !strings.HasSuffix(rest, "]") {
				return commandBlockFilter{}, fmt.Errorf("属性列表缺少 ]")
			}
			tagPart = r1610TrimSpace(rest[:open])
			parsed, err := parseBlockStateProps(rest[open+1 : len(rest)-1])
			if err != nil {
				return commandBlockFilter{}, err
			}
			props = parsed
		}
		tag := r1610QualifyBlockNameLower(tagPart)
		if tag == "" {
			return commandBlockFilter{}, fmt.Errorf("方块标签为空")
		}
		return commandBlockFilter{tag: tag, props: props, byTag: true}, nil
	}
	if open := strings.IndexByte(trimmed, '['); open >= 0 {
		if !strings.HasSuffix(trimmed, "]") {
			return commandBlockFilter{}, fmt.Errorf("属性列表缺少 ]")
		}
		namePart := r1610TrimSpace(trimmed[:open])
		props, err := parseBlockStateProps(trimmed[open+1 : len(trimmed)-1])
		if err != nil {
			return commandBlockFilter{}, err
		}
		name := r1610QualifyBlockNameLower(namePart)
		if name == "" {
			return commandBlockFilter{}, fmt.Errorf("方块名为空")
		}
		defaultID, err := registry.BlockStateID(name)
		if err != nil {
			return commandBlockFilter{}, err
		}
		state, err := r1610ResolveBlockState(name, defaultID, props)
		if err != nil {
			return commandBlockFilter{}, err
		}
		return commandBlockFilter{blockName: name, exactState: state, props: props}, nil
	}
	if strings.ContainsAny(trimmed, "]=") {
		return commandBlockFilter{}, fmt.Errorf("属性列表缺少 [")
	}
	name := r1610QualifyBlockNameLower(trimmed)
	if name == "" {
		return commandBlockFilter{}, fmt.Errorf("方块名为空")
	}
	if _, err := registry.BlockStateID(name); err != nil {
		return commandBlockFilter{}, err
	}
	return commandBlockFilter{blockName: name}, nil
}

// matches 报告方块状态是否满足该谓词。
func (f commandBlockFilter) matches(state uint16) bool {
	if f.byTag {
		if !registry.BlockTagContains(f.tag, state) {
			return false
		}
		if len(f.props) == 0 {
			return true
		}
		return blockStateMatchesProps(state, f.props)
	}
	name, ok := registry.BlockNameByState(state)
	if !ok || name != f.blockName {
		return false
	}
	if len(f.props) == 0 {
		return true
	}
	if _, actual, ok := registry.StateProps(state); ok {
		for key, want := range f.props {
			if actual[key] != want {
				return false
			}
		}
		return true
	}
	// PlacementAxis 类方块（原木/菌柄/玄武岩等）只有一个 axis 属性，直接按轴状态匹配。
	if len(f.props) == 1 {
		if axis, ok := f.props["axis"]; ok {
			if states, ok := registry.PlacementAxis[name]; ok {
				switch axis {
				case "x":
					return state == states[0]
				case "y":
					return state == states[1]
				case "z":
					return state == states[2]
				}
			}
		}
	}
	return state == f.exactState
}

func blockStateMatchesProps(state uint16, want map[string]string) bool {
	_, actual, ok := registry.StateProps(state)
	if !ok {
		if len(want) == 1 {
			if axis, ok := want["axis"]; ok {
				if name, ok := registry.BlockNameByState(state); ok {
					if states, ok := registry.PlacementAxis[name]; ok {
						switch axis {
						case "x":
							return state == states[0]
						case "y":
							return state == states[1]
						case "z":
							return state == states[2]
						}
					}
				}
			}
		}
		return false
	}
	for key, val := range want {
		if actual[key] != val {
			return false
		}
	}
	return true
}

// parseBlockStateSpec 解析命令中的方块状态文本，返回注册表状态 ID。
func parseBlockStateSpec(spec string) (uint16, error) {
	spec = r1610LowerASCII(r1610TrimSpace(spec))
	if spec == "" {
		return 0, fmt.Errorf("方块状态为空")
	}
	namePart := spec
	var props map[string]string
	if open := strings.IndexByte(spec, '['); open >= 0 {
		if !strings.HasSuffix(spec, "]") {
			return 0, fmt.Errorf("属性列表缺少 ]")
		}
		namePart = r1610TrimSpace(spec[:open])
		rawProps := spec[open+1 : len(spec)-1]
		parsed, err := parseBlockStateProps(rawProps)
		if err != nil {
			return 0, err
		}
		props = parsed
	} else if strings.ContainsAny(spec, "]=") {
		return 0, fmt.Errorf("属性列表缺少 [")
	}
	name := r1610QualifyBlockNameLower(namePart)
	if name == "" {
		return 0, fmt.Errorf("方块名为空")
	}
	defaultID, err := registry.BlockStateID(name)
	if err != nil {
		return 0, err
	}
	if len(props) == 0 {
		return defaultID, nil
	}
	return r1610ResolveBlockState(name, defaultID, props)
}

func r1610ResolveBlockState(name string, defaultID uint16, props map[string]string) (uint16, error) {
	if len(props) == 1 {
		if axis, ok := props["axis"]; ok {
			if states, ok := registry.PlacementAxis[name]; ok {
				switch axis {
				case "x":
					return states[0], nil
				case "y":
					return states[1], nil
				case "z":
					return states[2], nil
				default:
					return 0, fmt.Errorf("%s 的 axis 只能是 x/y/z", name)
				}
			}
		}
	}
	if isLeafName(name) {
		if state, ok := leafStateWithProps(defaultID, props); ok {
			return state, nil
		}
	}
	if name == "minecraft:light" {
		for key := range props {
			if key != "level" && key != "waterlogged" {
				return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
			}
		}
		level := 15
		if raw, ok := props["level"]; ok {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				return 0, fmt.Errorf("方块 %s 的 level 不是整数: %s", name, raw)
			}
			level = parsed
		}
		waterlogged := false
		if raw, ok := props["waterlogged"]; ok {
			parsed, err := strconv.ParseBool(raw)
			if err != nil {
				return 0, fmt.Errorf("方块 %s 的 waterlogged 不是布尔值: %s", name, raw)
			}
			waterlogged = parsed
		}
		state, ok := registry.LightBlockState(level, waterlogged)
		if !ok {
			return 0, fmt.Errorf("方块 %s 的 level 超出范围 0..15: %d", name, level)
		}
		return state, nil
	}
	merged := props
	if _, defaults, ok := registry.StateProps(defaultID); ok && len(defaults) > 0 {
		merged = make(map[string]string, len(defaults)+len(props))
		for key, value := range defaults {
			merged[key] = value
		}
		for key, value := range props {
			merged[key] = value
		}
	}
	// 墙/栅栏/玻璃板/梯子/告示牌不在 BlockPropertyStates；用放置表反查完整形态。
	if registry.IsWallName(name) {
		if state, ok := registry.WallState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	if registry.IsFenceName(name) {
		if state, ok := registry.FenceState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	if registry.IsPaneName(name) {
		if state, ok := registry.PaneState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	if registry.IsLadderName(name) {
		if state, ok := registry.LadderState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	if registry.IsSignName(name) {
		if state, ok := registry.SignState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	// 门/活板门/栅栏门不在 BlockPropertyStates；用放置表反查完整形态。
	if registry.IsDoorName(name) {
		if state, ok := registry.DoorState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	if registry.IsTrapdoorName(name) {
		if state, ok := registry.TrapdoorState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	if registry.IsFenceGateName(name) {
		if state, ok := registry.FenceGateState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	// 台阶/半砖不在 BlockPropertyStates（那是一个刻意保持较小的运行时
	// 属性表）；用放置表反查完整形态，支持 shape/facing/waterlogged 等属性。
	if registry.IsStairName(name) {
		if state, ok := registry.StairState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	if registry.IsSlabName(name) {
		if state, ok := registry.SlabState(name, merged); ok {
			return state, nil
		}
		return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
	}
	if state, ok := registry.BlockStateWithProps(name, merged); ok {
		return state, nil
	}
	return 0, fmt.Errorf("方块 %s 不支持属性 %s", name, formatBlockProps(props))
}

// parseBlockStateProps 解析 [a=b,c=d] 中的属性表。
func parseBlockStateProps(raw string) (map[string]string, error) {
	if r1610TrimSpace(raw) == "" {
		return nil, fmt.Errorf("属性列表为空")
	}
	count := strings.Count(raw, ",") + 1
	if count > 64 {
		return nil, fmt.Errorf("属性数量过多")
	}
	props := make(map[string]string, count)
	rest := raw
	for {
		var pair string
		if comma := strings.IndexByte(rest, ','); comma >= 0 {
			pair = rest[:comma]
			rest = rest[comma+1:]
		} else {
			pair = rest
			rest = ""
		}
		key, value, ok := strings.Cut(r1610TrimSpace(pair), "=")
		if !ok {
			return nil, fmt.Errorf("属性 %q 缺少 =", pair)
		}
		key = r1610TrimSpace(key)
		value = r1610TrimSpace(value)
		if key == "" || value == "" {
			return nil, fmt.Errorf("属性 %q 缺少名称或值", pair)
		}
		if _, exists := props[key]; exists {
			return nil, fmt.Errorf("属性 %s 重复", key)
		}
		props[key] = value
		if count--; count == 0 {
			break
		}
	}
	return props, nil
}

// leafStateWithProps 按树叶状态布局计算状态 ID：
// distance(1..7) 为主序，persistent(true,false) 次之，waterlogged(true,false) 最后，
// 共 7×2×2=28 个状态（已用 LeafPersistentStates 与默认状态核对）。
func leafStateWithProps(defaultID uint16, props map[string]string) (uint16, bool) {
	r, ok := registry.BlockStateRangeOf(defaultID)
	if !ok || r.End-r.Start != 27 {
		return 0, false
	}
	distance := 7
	persistent := false
	waterlogged := false
	for key, value := range props {
		switch key {
		case "distance":
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 || parsed > 7 {
				return 0, false
			}
			distance = parsed
		case "persistent":
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return 0, false
			}
			persistent = parsed
		case "waterlogged":
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return 0, false
			}
			waterlogged = parsed
		default:
			return 0, false
		}
	}
	index := (distance - 1) * 4
	if !persistent {
		index += 2
	}
	if !waterlogged {
		index++
	}
	return r.Start + uint16(index), true
}

// r1610QualifyBlockNameLower assumes name is already trimmed and lowercased.
func r1610QualifyBlockNameLower(name string) string {
	if name == "" {
		return ""
	}
	if strings.IndexByte(name, ':') < 0 {
		return "minecraft:" + name
	}
	return name
}

// qualifyBlockName 补全默认命名空间并转小写。
func qualifyBlockName(name string) string {
	return r1610QualifyBlockNameLower(r1610LowerASCII(r1610TrimSpace(name)))
}

// formatBlockProps 把属性表格式化为便于报错的 k=v 文本。
func formatBlockProps(props map[string]string) string {
	keys := make([]string, 0, len(props))
	for key := range props {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+props[key])
	}
	return strings.Join(parts, ",")
}

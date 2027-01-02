//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// commandBlockStateMatchesSpec 判定当前方块状态是否匹配命令方块谓词
// `<方块>[属性=值,...]`（属性是子集匹配；不带属性时只比较方块名）。
func commandBlockStateMatchesSpec(state uint16, spec string) (bool, error) {
	name, actual, hasProps := registry.StateProps(state)
	if !hasProps {
		var ok bool
		name, ok = registry.BlockNameByState(state)
		if !ok {
			return false, nil
		}
	}
	spec = r1610LowerASCII(r1610TrimSpace(spec))
	if spec == "" {
		return false, fmt.Errorf("方块状态为空")
	}
	namePart := spec
	var props map[string]string
	if open := strings.IndexByte(spec, '['); open >= 0 {
		if !strings.HasSuffix(spec, "]") {
			return false, fmt.Errorf("属性列表缺少 ]")
		}
		namePart = r1610TrimSpace(spec[:open])
		parsed, err := parseBlockStateProps(spec[open+1 : len(spec)-1])
		if err != nil {
			return false, err
		}
		props = parsed
	} else if strings.ContainsAny(spec, "]=") {
		return false, fmt.Errorf("属性列表缺少 [")
	}
	wantName := r1610QualifyBlockNameLower(namePart)
	if wantName == "" {
		return false, fmt.Errorf("方块名为空")
	}
	if _, err := registry.BlockStateID(wantName); err != nil {
		return false, fmt.Errorf("未知方块：%s", namePart)
	}
	if name != wantName && !strings.EqualFold(name, wantName) {
		return false, nil
	}
	if len(props) == 0 {
		return true, nil
	}
	if hasProps {
		for key, value := range props {
			if actual[key] != value {
				return false, nil
			}
		}
		return true, nil
	}
	// 楼梯/门等专用放置表状态：校验属性合法性后，用完整默认合并状态反查
	// 精确 ID 作为回退（无法按部分属性反查时只匹配完整默认形态）。
	parsedState, err := parseBlockStateSpec(spec)
	if err != nil {
		return false, err
	}
	return state == parsedState, nil
}

// executeCondition 实现 /execute if|unless 的常用条件。返回 consumed 表示
// 消耗的 token 数；matched 表示条件是否成立。
func (s *Server) executeCondition(actor *session, source commandSource, tokens []string, negate bool) (matched, consumed bool, err error) {
	return s.executeConditionWithExecutor(actor, actor, source, tokens, negate)
}

func (s *Server) executeConditionWithExecutor(executor, actor *session, source commandSource, tokens []string, negate bool) (matched, consumed bool, err error) {
	if len(tokens) < 2 {
		return false, false, fmt.Errorf("用法：/execute if|unless <block|entity|score> ...")
	}
	kind := r1610LowerASCII(tokens[1])
	switch kind {
	case "block":
		if len(tokens) < 6 {
			return false, false, fmt.Errorf("用法：/execute if|unless block <x> <y> <z> <方块>")
		}
		x, y, z, parseErr := parseCommandPositionFrom(source, tokens[2], tokens[3], tokens[4])
		if parseErr != nil {
			return false, false, fmt.Errorf("坐标无效：%w", parseErr)
		}
		w := s.worldFor(source.dim)
		if w == nil {
			return false, false, fmt.Errorf("目标维度不可用")
		}
		bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
		if !w.ChunkLoaded(bx>>4, bz>>4) {
			return negate, true, nil
		}
		want := r1610TrimSpace(tokens[5])
		state := w.BlockAtNoLoad(bx, by, bz)
		ok := false
		if strings.HasPrefix(want, "#") {
			name, _ := s.blockNameOf(state)
			if stateID, idErr := registry.BlockStateID(name); idErr == nil {
				ok = registry.BlockTagContains(strings.TrimPrefix(want, "#"), stateID)
			}
		} else {
			matched, matchErr := commandBlockStateMatchesSpec(state, want)
			if matchErr != nil {
				return false, false, matchErr
			}
			ok = matched
		}
		return ok != negate, true, nil
	case "items":
		if len(tokens) >= 3 && strings.EqualFold(tokens[2], "block") {
			if len(tokens) < 8 {
				return false, false, fmt.Errorf("用法：/execute if|unless items block <x> <y> <z> <槽位> <物品谓词>")
			}
			x, y, z, parseErr := commandBlockPositionFrom(source, tokens[3], tokens[4], tokens[5])
			if parseErr != nil {
				return false, false, fmt.Errorf("坐标无效：%w", parseErr)
			}
			if _, ok := world.SectionIndex(y); !ok {
				return false, false, fmt.Errorf("Y 坐标超出世界范围")
			}
			w := s.worldFor(source.dim)
			if w == nil {
				return false, false, fmt.Errorf("目标维度不可用")
			}
			if !w.ChunkLoaded(x>>4, z>>4) {
				return negate, true, nil
			}
			def, blockName, ok := s.containerForState(w.BlockAtNoLoad(x, y, z))
			if !ok || def == nil {
				return false, false, fmt.Errorf("该方块不是容器：%s", blockName)
			}
			slotText := r1610LowerASCII(strings.TrimPrefix(r1610TrimSpace(tokens[6]), "container."))
			slot, parseErr := strconv.Atoi(slotText)
			if parseErr != nil || slot < 0 || slot >= def.Slots {
				return false, false, fmt.Errorf("无效容器槽位：%s", tokens[6])
			}
			stack := s.commandBlockContainerSlot(w, source.dim, x, y, z, slot)
			matched, predicateErr := executeItemPredicate(stack, tokens[7])
			if predicateErr != nil {
				return false, false, predicateErr
			}
			return matched != negate, true, nil
		}
		if len(tokens) < 6 || !strings.EqualFold(tokens[2], "entity") {
			return false, false, fmt.Errorf("用法：/execute if|unless items entity <目标> <槽位> <物品谓词> | block <x> <y> <z> <槽位> <物品谓词>")
		}
		targets, resolveErr := s.resolveCommandEntitiesFrom(actor, source, tokens[3])
		if resolveErr != nil || len(targets) == 0 {
			return negate, true, nil
		}
		slotName := tokens[4]
		matchedTarget := false
		var stack item.Stack
		for _, candidate := range targets {
			switch candidate.kind {
			case commandEntityPlayer:
				if candidate.player == nil {
					continue
				}
				slot, ok := executeItemSlot(candidate.player, slotName)
				if !ok {
					return false, false, fmt.Errorf("未知槽位：%s", slotName)
				}
				stack = candidate.player.inventory.Get(slot)
				matchedTarget = true
			case commandEntityMob:
				slot, ok := executeMobEquipmentSlot(slotName)
				if !ok {
					return false, false, fmt.Errorf("未知生物装备槽位：%s", slotName)
				}
				s.entityMu.Lock()
				m := s.mobs[candidate.id]
				if m != nil && m == candidate.mob && !m.Dead {
					stack = m.Equipment[slot]
					matchedTarget = true
				}
				s.entityMu.Unlock()
			default:
				continue
			}
			if matchedTarget {
				break
			}
		}
		if !matchedTarget {
			return negate, true, nil
		}
		matched, predicateErr := executeItemPredicate(stack, tokens[5])
		if predicateErr != nil {
			return false, false, predicateErr
		}
		return matched != negate, true, nil
	case "blocks":
		if len(tokens) < 11 {
			return false, false, fmt.Errorf("用法：/execute if|unless blocks <起点> <终点> <目标起点> [all|masked]")
		}
		ax, ay, az, parseErr := commandBlockPositionFrom(source, tokens[2], tokens[3], tokens[4])
		if parseErr != nil {
			return false, false, fmt.Errorf("起点坐标无效：%w", parseErr)
		}
		bx, by, bz, parseErr := commandBlockPositionFrom(source, tokens[5], tokens[6], tokens[7])
		if parseErr != nil {
			return false, false, fmt.Errorf("终点坐标无效：%w", parseErr)
		}
		ox, oy, oz, parseErr := commandBlockPositionFrom(source, tokens[8], tokens[9], tokens[10])
		if parseErr != nil {
			return false, false, fmt.Errorf("目标坐标无效：%w", parseErr)
		}
		if ax > bx {
			ax, bx = bx, ax
		}
		if ay > by {
			ay, by = by, ay
		}
		if az > bz {
			az, bz = bz, az
		}
		const maxBlocksVolume = int64(32768)
		sx64 := int64(bx) - int64(ax) + 1
		sy64 := int64(by) - int64(ay) + 1
		sz64 := int64(bz) - int64(az) + 1
		if sx64 <= 0 || sy64 <= 0 || sz64 <= 0 ||
			sx64 > maxBlocksVolume ||
			sy64 > maxBlocksVolume/sx64 ||
			sz64 > maxBlocksVolume/(sx64*sy64) {
			return false, false, fmt.Errorf("区域过大（最大 32768 格）")
		}
		sx, sy, sz := int(sx64), int(sy64), int(sz64)
		mode := "all"
		if len(tokens) > 11 {
			switch strings.ToLower(tokens[11]) {
			case "all":
			case "masked":
				mode = "masked"
			default:
				return false, false, fmt.Errorf("模式必须是 all 或 masked")
			}
		}
		w := s.worldFor(source.dim)
		if w == nil {
			return false, false, fmt.Errorf("目标维度不可用")
		}
		for cz := az >> 4; cz <= bz>>4; cz++ {
			for cx := ax >> 4; cx <= bx>>4; cx++ {
				if !w.ChunkLoaded(cx, cz) {
					return false, false, fmt.Errorf("源区域包含未加载的区块")
				}
			}
		}
		for cz := oz >> 4; cz <= (oz+sz-1)>>4; cz++ {
			for cx := ox >> 4; cx <= (ox+sx-1)>>4; cx++ {
				if !w.ChunkLoaded(cx, cz) {
					return false, false, fmt.Errorf("目标区域包含未加载的区块")
				}
			}
		}
		matched := true
		for y := 0; y < sy && matched; y++ {
			for z := 0; z < sz && matched; z++ {
				for x := 0; x < sx; x++ {
					sourceState := w.BlockAtNoLoad(ax+x, ay+y, az+z)
					if mode == "masked" && sourceState == world.AirBlock {
						continue
					}
					if w.BlockAtNoLoad(ox+x, oy+y, oz+z) != sourceState {
						matched = false
						break
					}
				}
			}
		}
		return matched != negate, true, nil
	case "loaded":
		if len(tokens) < 5 {
			return false, false, fmt.Errorf("用法：/execute if|unless loaded <x> <y> <z>")
		}
		x, _, z, parseErr := parseCommandPositionFrom(source, tokens[2], tokens[3], tokens[4])
		if parseErr != nil {
			return false, false, fmt.Errorf("坐标无效：%w", parseErr)
		}
		w := s.worldFor(source.dim)
		if w == nil {
			return false, false, fmt.Errorf("目标维度不可用")
		}
		ok := w.ChunkLoaded(int(math.Floor(x))>>4, int(math.Floor(z))>>4)
		return ok != negate, true, nil
	case "biome":
		if len(tokens) < 6 {
			return false, false, fmt.Errorf("用法：/execute if|unless biome <x> <y> <z> <群系>")
		}
		bx, _, bz, parseErr := commandBlockPositionFrom(source, tokens[2], tokens[3], tokens[4])
		if parseErr != nil {
			return false, false, fmt.Errorf("坐标无效：%w", parseErr)
		}
		w := s.worldFor(source.dim)
		if w == nil {
			return false, false, fmt.Errorf("目标维度不可用")
		}
		if !w.ChunkLoaded(bx>>4, bz>>4) {
			return negate, true, nil
		}
		biome, ok := w.BiomeAt(bx, bz)
		if !ok {
			return negate, true, nil
		}
		want := qualifyEntityName(tokens[5])
		wantID, found := registry.SyncEntryID("minecraft:worldgen/biome", want)
		if !found {
			return false, false, fmt.Errorf("未知群系：%s", tokens[5])
		}
		return (int32(biome) == wantID) != negate, true, nil
	case "dimension":
		if len(tokens) < 3 {
			return false, false, fmt.Errorf("用法：/execute if|unless dimension <维度>")
		}
		want := strings.ToLower(strings.TrimSpace(tokens[2]))
		if strings.IndexByte(want, ':') < 0 {
			want = "minecraft:" + want
		}
		return (dimensionName(source.dim) == want) != negate, true, nil
	case "function":
		if len(tokens) < 3 {
			return false, false, fmt.Errorf("用法：/execute if|unless function <函数>")
		}
		matched, err := s.executeFunctionCondition(executor, actor, source, tokens[2])
		if err != nil {
			return false, false, err
		}
		return matched != negate, true, nil
	case "predicate":
		if len(tokens) < 3 {
			return false, false, fmt.Errorf("用法：/execute if|unless predicate <谓词>")
		}
		matched, err := s.evaluateExecutePredicate(actor, source, tokens[2])
		if err != nil {
			return false, false, err
		}
		return matched != negate, true, nil
	case "stopwatch":
		if len(tokens) < 4 {
			return false, false, fmt.Errorf("用法：/execute if|unless stopwatch <id> <范围>")
		}
		matched, err := s.evaluateExecuteStopwatch(tokens[2], tokens[3])
		if err != nil {
			return false, false, err
		}
		return matched != negate, true, nil
	case "entity":
		if len(tokens) < 3 {
			return false, false, fmt.Errorf("用法：/execute if|unless entity <目标>")
		}
		entities, resolveErr := s.resolveCommandEntitiesFrom(actor, source, tokens[2])
		if resolveErr != nil {
			if strings.Contains(resolveErr.Error(), "没有匹配的目标") {
				return negate, true, nil
			}
			return false, false, resolveErr
		}
		return (len(entities) > 0) != negate, true, nil
	case "data":
		// if data entity <目标> <路径> | if data block <x> <y> <z> <路径>
		if len(tokens) < 3 {
			return false, false, fmt.Errorf("用法：/execute if|unless data <entity|block> ...")
		}
		switch strings.ToLower(tokens[2]) {
		case "entity":
			if len(tokens) < 5 {
				return false, false, fmt.Errorf("用法：/execute if|unless data entity <目标> <路径>")
			}
			entities, resolveErr := s.resolveCommandEntitiesFrom(actor, source, tokens[3])
			if resolveErr != nil {
				if strings.Contains(resolveErr.Error(), "没有匹配的目标") {
					return negate, true, nil
				}
				return false, false, resolveErr
			}
			if len(entities) == 0 {
				return negate, true, nil
			}
			if _, _, pathErr := selectCommandData(commandEntityData(entities[0]), tokens[4]); pathErr != nil {
				return negate, true, nil
			}
			return !negate, true, nil
		case "block":
			if len(tokens) < 7 {
				return false, false, fmt.Errorf("用法：/execute if|unless data block <x> <y> <z> <路径>")
			}
			bx, by, bz, parseErr := commandBlockPositionFrom(source, tokens[3], tokens[4], tokens[5])
			if parseErr != nil {
				return false, false, fmt.Errorf("坐标无效：%w", parseErr)
			}
			w := s.worldFor(source.dim)
			if w == nil {
				return false, false, fmt.Errorf("目标维度不可用")
			}
			if !w.ChunkLoaded(bx>>4, bz>>4) {
				return negate, true, nil
			}
			entity, blockErr := w.BlockEntityAt(bx, by, bz)
			if blockErr != nil {
				return false, false, fmt.Errorf("读取方块实体失败：%w", blockErr)
			}
			if _, _, pathErr := selectCommandData(blockEntityData(entity), tokens[6]); pathErr != nil {
				return negate, true, nil
			}
			return !negate, true, nil
		default:
			return false, false, fmt.Errorf("用法：/execute if|unless data <entity|block> ...")
		}
	case "score":
		// if score <target> <objective> <op> <target> <objective>
		if len(tokens) < 7 {
			return false, false, fmt.Errorf("用法：/execute if|unless score <目标> <记分项> <运算符> <目标> <记分项>")
		}
		left, err := s.resolveCommandEntitiesFrom(actor, source, tokens[2])
		if err != nil || len(left) == 0 {
			return negate, true, nil
		}
		right, err := s.resolveCommandEntitiesFrom(actor, source, tokens[5])
		if err != nil || len(right) == 0 {
			return negate, true, nil
		}
		op := tokens[4]
		leftScore := s.scoreboardScore(left[0].name, tokens[3])
		rightScore := s.scoreboardScore(right[0].name, tokens[6])
		ok := compareScore(leftScore, op, rightScore)
		return ok != negate, true, nil
	default:
		return false, false, fmt.Errorf("不支持的 execute 条件：%s", kind)
	}
}

// commandBlockContainerSlot 读取方块容器指定槽位（优先打开中的运行时容器，
// 否则从方块实体 Items 读取）。
func (s *Server) commandBlockContainerSlot(w *world.World, dim world.Dimension, x, y, z, slot int) item.Stack {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container != nil {
		container.mu.Lock()
		if slot >= 0 && slot < len(container.slots) {
			stack := container.slots[slot]
			container.mu.Unlock()
			if !stack.IsEmpty() {
				return stack
			}
		} else {
			container.mu.Unlock()
		}
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil || slot < 0 || slot >= len(entity.Items) {
		return item.Empty()
	}
	return stackFromContainer(entity.Items[slot])
}

// executeMobEquipmentSlot 把物品谓词槽位名映射到生物装备槽索引。
func executeMobEquipmentSlot(text string) (int, bool) {
	switch r1610LowerASCII(r1610TrimSpace(text)) {
	case "weapon.mainhand":
		return protocol.EquipmentMainHand, true
	case "weapon.offhand":
		return protocol.EquipmentOffHand, true
	case "armor.head":
		return protocol.EquipmentHead, true
	case "armor.chest":
		return protocol.EquipmentChest, true
	case "armor.legs":
		return protocol.EquipmentLegs, true
	case "armor.feet":
		return protocol.EquipmentFeet, true
	case "armor.body", "body":
		return protocol.EquipmentBody, true
	}
	return 0, false
}

func executeItemSlot(target *session, text string) (int, bool) {
	text = r1610LowerASCII(r1610TrimSpace(text))
	switch text {
	case "weapon.mainhand":
		return target.selectedHotbarSlot(), true
	case "weapon.offhand":
		return item.SlotOffhand, true
	case "armor.head":
		return item.SlotHead, true
	case "armor.chest":
		return item.SlotChest, true
	case "armor.legs":
		return item.SlotLegs, true
	case "armor.feet":
		return item.SlotFeet, true
	}
	if strings.HasPrefix(text, "hotbar.") {
		index, err := strconv.Atoi(strings.TrimPrefix(text, "hotbar."))
		if err == nil && index >= 0 && index <= 8 {
			return item.SlotHotbarStart + index, true
		}
		return 0, false
	}
	if strings.HasPrefix(text, "inventory.") {
		index, err := strconv.Atoi(strings.TrimPrefix(text, "inventory."))
		if err == nil && index >= 0 && index <= 26 {
			return item.SlotMainStart + index, true
		}
		return 0, false
	}
	if strings.HasPrefix(text, "container.") {
		index, err := strconv.Atoi(strings.TrimPrefix(text, "container."))
		if err == nil && index >= 0 && index < item.InventorySlots {
			return index, true
		}
		return 0, false
	}
	return 0, false
}

func executeItemPredicate(stack item.Stack, predicate string) (bool, error) {
	predicate = r1610TrimSpace(predicate)
	if predicate == "" {
		return false, fmt.Errorf("物品谓词不能为空")
	}
	if strings.Contains(predicate, "[") || strings.Contains(predicate, "{") {
		return false, fmt.Errorf("物品谓词组件暂不支持：%s", predicate)
	}
	if predicate == "*" {
		return !stack.IsEmpty(), nil
	}
	if strings.HasPrefix(predicate, "#") {
		return !stack.IsEmpty() && registry.ItemInTag(strings.TrimPrefix(predicate, "#"), stack.ItemID), nil
	}
	want, err := registry.ItemID(qualifyEntityName(predicate))
	if err != nil {
		return false, fmt.Errorf("未知物品：%s", predicate)
	}
	return !stack.IsEmpty() && stack.ItemID == want, nil
}

func (s *Server) scoreboardScore(target, objective string) int32 {
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	if scores := s.scores[objective]; scores != nil {
		return scores[target]
	}
	return 0
}

const maxCommandScoreFilterEntries = 64

func parseCommandScoresFilter(expression string) (map[string]string, bool) {
	expression = r1610TrimSpace(expression)
	if len(expression) < 2 || expression[0] != '{' || expression[len(expression)-1] != '}' {
		return nil, false
	}
	body := r1610TrimSpace(expression[1 : len(expression)-1])
	if body == "" {
		return make(map[string]string), true
	}
	hint := strings.Count(body, ",") + 1
	if hint > maxCommandScoreFilterEntries {
		hint = maxCommandScoreFilterEntries
	}
	fields := make(map[string]string, hint)
	count := 0
	for pos := 0; pos <= len(body); {
		field, next := r1410NextTopLevel(body, ',', pos)
		count++
		if count > maxCommandScoreFilterEntries {
			return nil, false
		}
		objective, rawRange, ok := strings.Cut(field, "=")
		objective = r1610TrimSpace(objective)
		if !ok || objective == "" {
			return nil, false
		}
		fields[objective] = r1610TrimSpace(rawRange)
		if next < 0 {
			break
		}
		pos = next
	}
	return fields, true
}

func (s *Server) commandScoresMatchParsed(target string, fields map[string]string) bool {
	if len(fields) == 0 {
		return true
	}
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	for objective, rawRange := range fields {
		score, ok := s.scores[objective][target]
		if !ok || !scoreboardRangeContains(rawRange, score) {
			return false
		}
	}
	return true
}

func scoreboardRangeContains(raw string, score int32) bool {
	raw = r1610TrimSpace(raw)
	if raw == "" {
		return false
	}
	if lowerText, upperText, rangeSyntax := strings.Cut(raw, ".."); rangeSyntax {
		if lowerText != "" {
			lower, err := strconv.ParseInt(lowerText, 10, 32)
			if err != nil || score < int32(lower) {
				return false
			}
		}
		if upperText != "" {
			upper, err := strconv.ParseInt(upperText, 10, 32)
			if err != nil || score > int32(upper) {
				return false
			}
		}
		return true
	}
	value, err := strconv.ParseInt(raw, 10, 32)
	return err == nil && score == int32(value)
}

func compareScore(left int32, op string, right int32) bool {
	switch op {
	case "=", "==":
		return left == right
	case ">":
		return left > right
	case "<":
		return left < right
	case ">=":
		return left >= right
	case "<=":
		return left <= right
	case "!=":
		return left != right
	}
	return false
}

// parseExecuteCondition 是给 /execute 主循环使用的 token 适配器。
func (s *Server) parseExecuteCondition(actor *session, source commandSource, tokens []string, negate bool) (bool, int, error) {
	return s.parseExecuteConditionWithExecutor(actor, actor, source, tokens, negate)
}

func (s *Server) parseExecuteConditionWithExecutor(executor, actor *session, source commandSource, tokens []string, negate bool) (bool, int, error) {
	if len(tokens) < 2 {
		return false, 0, fmt.Errorf("用法：/execute if|unless <条件>")
	}
	switch r1610LowerASCII(tokens[1]) {
	case "block":
		if len(tokens) < 6 {
			return false, 0, fmt.Errorf("用法：/execute if|unless block <x> <y> <z> <方块>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:6], negate)
		return matched, 6, err
	case "blocks":
		if len(tokens) < 11 {
			return false, 0, fmt.Errorf("用法：/execute if|unless blocks <起点> <终点> <目标起点> [all|masked]")
		}
		consumed := 11
		if len(tokens) > 11 && !strings.EqualFold(tokens[11], "run") {
			consumed = 12
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:consumed], negate)
		return matched, consumed, err
	case "items":
		if len(tokens) >= 3 && strings.EqualFold(tokens[2], "block") {
			if len(tokens) < 8 {
				return false, 0, fmt.Errorf("用法：/execute if|unless items block <x> <y> <z> <槽位> <物品谓词>")
			}
			matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:8], negate)
			return matched, 8, err
		}
		if len(tokens) < 6 {
			return false, 0, fmt.Errorf("用法：/execute if|unless items entity <目标> <槽位> <物品谓词>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:6], negate)
		return matched, 6, err
	case "loaded":
		if len(tokens) < 5 {
			return false, 0, fmt.Errorf("用法：/execute if|unless loaded <x> <y> <z>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:5], negate)
		return matched, 5, err
	case "biome":
		if len(tokens) < 6 {
			return false, 0, fmt.Errorf("用法：/execute if|unless biome <x> <y> <z> <群系>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:6], negate)
		return matched, 6, err
	case "dimension":
		if len(tokens) < 3 {
			return false, 0, fmt.Errorf("用法：/execute if|unless dimension <维度>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:3], negate)
		return matched, 3, err
	case "function":
		if len(tokens) < 3 {
			return false, 0, fmt.Errorf("用法：/execute if|unless function <函数>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:3], negate)
		return matched, 3, err
	case "predicate":
		if len(tokens) < 3 {
			return false, 0, fmt.Errorf("用法：/execute if|unless predicate <谓词>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:3], negate)
		return matched, 3, err
	case "stopwatch":
		if len(tokens) < 4 {
			return false, 0, fmt.Errorf("用法：/execute if|unless stopwatch <id> <范围>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:4], negate)
		return matched, 4, err
	case "entity":
		if len(tokens) < 3 {
			return false, 0, fmt.Errorf("用法：/execute if|unless entity <目标>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:3], negate)
		return matched, 3, err
	case "score":
		if len(tokens) < 7 {
			return false, 0, fmt.Errorf("用法：/execute if|unless score <目标> <记分项> <运算符> <目标> <记分项>")
		}
		matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:7], negate)
		return matched, 7, err
	case "data":
		if len(tokens) < 4 {
			return false, 0, fmt.Errorf("用法：/execute if|unless data <entity|block> ...")
		}
		switch r1610LowerASCII(tokens[2]) {
		case "entity":
			if len(tokens) < 5 {
				return false, 0, fmt.Errorf("用法：/execute if|unless data entity <目标> <路径>")
			}
			matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:5], negate)
			return matched, 5, err
		case "block":
			if len(tokens) < 7 {
				return false, 0, fmt.Errorf("用法：/execute if|unless data block <x> <y> <z> <路径>")
			}
			matched, _, err := s.executeConditionWithExecutor(executor, actor, source, tokens[:7], negate)
			return matched, 7, err
		default:
			return false, 0, fmt.Errorf("用法：/execute if|unless data <entity|block> ...")
		}
	}
	return false, 0, fmt.Errorf("不支持的 execute 条件：%s", tokens[1])
}

var _ = strconv.Itoa

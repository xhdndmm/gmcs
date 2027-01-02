//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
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

// 这里实现 /data merge|modify|remove 的实体/方块实体常用字段子集，并支持
// Compound 点路径与列表下标（如 Items[0].Count、Inventory[0].count）。
// 未实现的 NBT 路径明确报错，不伪造成功。

func (s *Server) handleDataMutation(player *session, source commandSource, fields []string) bool {
	if len(fields) < 2 {
		return false
	}
	action := r1101LowerASCII(fields[0])
	if action != "merge" && action != "modify" && action != "remove" {
		return false
	}
	if len(fields) < 4 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data " + action + " entity|block ..."))
		return true
	}
	if strings.EqualFold(fields[1], "block") {
		return s.handleDataBlockMutation(player, source, action, fields)
	}
	if strings.EqualFold(fields[1], "storage") {
		return s.handleDataStorageMutation(player, source, action, fields)
	}
	if !strings.EqualFold(fields[1], "entity") {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data " + action + " entity|block|storage ..."))
		return true
	}
	entities, err := s.resolveCommandEntitiesFrom(player, source, fields[2])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return true
	}
	if len(entities) != 1 {
		player.tryWrite(protocol.EncodeSystemChat("目标选择器必须匹配单个实体。"))
		return true
	}
	entity := entities[0]
	switch action {
	case "merge":
		if len(fields) != 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data merge entity <目标> <NBT>"))
			return true
		}
		values, err := parseSimpleSNBT(fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		for _, key := range orderedCommandEntityFields(values) {
			action := "set"
			if strings.EqualFold(key, "Inventory") ||
				(entity.kind == commandEntityMob && entity.isMannequin() && strings.EqualFold(key, "equipment")) ||
				(entity.kind == commandEntityMob && entity.mob != nil && entity.mob.Kind == mobArmorStand &&
					(strings.EqualFold(key, "equipment") || strings.EqualFold(key, "pose"))) {
				action = "merge"
			}
			if err := s.setCommandEntityField(entity, key, values[key], action); err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return true
			}
		}
		player.tryWrite(protocol.EncodeSystemChat("已合并实体数据。"))
	case "remove":
		if len(fields) != 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data remove entity <目标> <路径>"))
			return true
		}
		if err := s.removeCommandEntityField(entity, fields[3]); err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		player.tryWrite(protocol.EncodeSystemChat("已移除实体数据。"))
	case "modify":
		if len(fields) < 6 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data modify entity <目标> <路径> <set|append|prepend|merge|insert> ..."))
			return true
		}
		operation := r1101LowerASCII(fields[4])
		insertIndex := -1
		valueIndex := 5
		switch operation {
		case "set", "append", "prepend", "merge":
		case "insert":
			if len(fields) < 7 {
				player.tryWrite(protocol.EncodeSystemChat("用法：/data modify entity <目标> <路径> insert <下标> <值>"))
				return true
			}
			parsed, err := strconv.Atoi(fields[5])
			if err != nil || parsed < 0 {
				player.tryWrite(protocol.EncodeSystemChat("插入下标无效：" + fields[5]))
				return true
			}
			insertIndex = parsed
			valueIndex = 6
		default:
			player.tryWrite(protocol.EncodeSystemChat("不支持的 /data modify 操作：" + fields[4]))
			return true
		}
		value := fields[valueIndex]
		if strings.EqualFold(value, "from") {
			// 原版 DataCommands.modify 的 from 形式：
			// /data modify entity <目标> <路径> <操作> from entity|block ...
			resolved, err := s.commandDataModifySource(player, source, fields[valueIndex:])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return true
			}
			value = resolved
		} else if len(fields) != valueIndex+1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data modify entity <目标> <路径> <操作> <值>"))
			return true
		}
		if err := s.setCommandEntityFieldAt(entity, fields[3], value, operation, insertIndex); err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		player.tryWrite(protocol.EncodeSystemChat("已修改实体数据。"))
	}
	return true
}

// orderedCommandEntityFields 保证有依赖的字段按固定顺序合并：
// block_state 必须先于 block_state_properties，item 必须先于 item_display。
func orderedCommandEntityFields(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	priority := func(key string) int {
		switch {
		case strings.EqualFold(key, "block_state"), strings.EqualFold(key, "item"):
			return 0
		case strings.EqualFold(key, "block_state_properties"), strings.EqualFold(key, "item_display"):
			return 1
		default:
			return 2
		}
	}
	slices.SortStableFunc(keys, func(a, b string) int {
		if c := cmp.Compare(priority(a), priority(b)); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	return keys
}

// handleDataBlockMutation 实现 /data merge|modify|remove block 的方块实体
// 子集。当前支持容器 Items 与 LootTable；未知字段明确报错，不伪造成功。
func (s *Server) handleDataBlockMutation(player *session, source commandSource, action string, fields []string) bool {
	if len(fields) < 6 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data " + action + " block <x> <y> <z> ..."))
		return true
	}
	x, y, z, err := commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return true
	}
	w := s.worldFor(source.dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return true
	}
	if !w.ChunkLoaded(x>>4, z>>4) {
		player.tryWrite(protocol.EncodeSystemChat("目标区块未加载。"))
		return true
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("读取方块实体失败：" + err.Error()))
		return true
	}
	if entity.TypeID == 0 {
		player.tryWrite(protocol.EncodeSystemChat("该方块没有可修改的方块实体数据。"))
		return true
	}
	blockState := w.BlockAtNoLoad(x, y, z)
	blockName, _ := s.blockNameOf(blockState)
	isSign := registry.IsSignName(blockName)
	signKey := signEditKey{dim: source.dim, pos: [3]int{x, y, z}}
	table := signEditTableFor(s)
	if isSign {
		s.seedSignState(w, source.dim, signKey.pos)
	}

	switch action {
	case "merge":
		if len(fields) != 6 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data merge block <x> <y> <z> <NBT>"))
			return true
		}
		values, err := parseSimpleSNBT(fields[5])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		for key, value := range values {
			if isSign && (strings.EqualFold(key, "front_text") || strings.EqualFold(key, "back_text")) {
				state := table.get(signKey)
				if _, err := applyCommandSignField(&state, &entity, key, value, "merge", -1); err != nil {
					player.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return true
				}
				table.mutate(signKey, func(stored *signState) { *stored = state })
				continue
			}
			if err := applyBlockEntityField(&entity, key, value, "set"); err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return true
			}
		}
		player.tryWrite(protocol.EncodeSystemChat("已合并方块实体数据。"))
	case "remove":
		if len(fields) != 6 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data remove block <x> <y> <z> <路径>"))
			return true
		}
		if isSign {
			if handled, err := applyCommandSignFieldPath(s, table, signKey, &entity, fields[5], "", "remove", -1); handled {
				if err != nil {
					player.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return true
				}
				goto applied
			}
		}
		if err := removeBlockEntityField(&entity, fields[5]); err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		player.tryWrite(protocol.EncodeSystemChat("已移除方块实体数据。"))
	case "modify":
		if len(fields) < 8 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data modify block <x> <y> <z> <路径> <set|append|prepend|merge|insert> ..."))
			return true
		}
		operation := r1101LowerASCII(fields[6])
		insertIndex := -1
		valueIndex := 7
		switch operation {
		case "set", "append", "prepend", "merge":
		case "insert":
			if len(fields) < 9 {
				player.tryWrite(protocol.EncodeSystemChat("用法：/data modify block <x> <y> <z> <路径> insert <下标> <值>"))
				return true
			}
			parsed, err := strconv.Atoi(fields[7])
			if err != nil || parsed < 0 {
				player.tryWrite(protocol.EncodeSystemChat("插入下标无效：" + fields[7]))
				return true
			}
			insertIndex = parsed
			valueIndex = 8
		default:
			player.tryWrite(protocol.EncodeSystemChat("不支持的 /data modify 操作：" + fields[6]))
			return true
		}
		value := fields[valueIndex]
		if strings.EqualFold(value, "from") {
			resolved, err := s.commandDataModifySource(player, source, fields[valueIndex:])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return true
			}
			value = resolved
		} else if len(fields) != valueIndex+1 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data modify block <x> <y> <z> <路径> <操作> <值>"))
			return true
		}
		if isSign {
			if handled, err := applyCommandSignFieldPath(s, table, signKey, &entity, fields[5], value, operation, insertIndex); handled {
				if err != nil {
					player.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return true
				}
				goto applied
			}
		}
		if err := applyBlockEntityFieldAt(&entity, fields[5], value, operation, insertIndex); err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		player.tryWrite(protocol.EncodeSystemChat("已修改方块实体数据。"))
	}
applied:
	if isSign {
		applySignStateToBlockEntity(&entity, table.get(signKey))
	}
	if err := w.SetBlockEntity(x, y, z, entity); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("写入方块实体失败：" + err.Error()))
	}
	if isSign {
		s.markSignUpdated(source.dim, signKey.pos, blockState, blockName, entity, table.get(signKey))
	}
	if name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, y, z)); ok && isCampfireBlockName(name) {
		s.invalidateCampfireRuntime(source.dim, [3]int{x, y, z})
	}
	return true
}

// applyCommandSignFieldPath 拦截 /data 对告示牌 front_text/back_text 的顶层与
// 嵌套字段修改；返回 handled=false 时交给普通方块实体路径。
func applyCommandSignFieldPath(s *Server, table *signEditTable, key signEditKey,
	entity *world.BlockEntity, path, value, action string, insertIndex int) (bool, error) {
	lower := r1101LowerTrimASCII(path)
	if !strings.HasPrefix(lower, "front_text") && !strings.HasPrefix(lower, "back_text") {
		return false, nil
	}
	state := table.get(key)
	if _, err := applyCommandSignField(&state, entity, path, value, action, insertIndex); err != nil {
		return true, err
	}
	table.mutate(key, func(stored *signState) { *stored = state })
	return true, nil
}

// applyCommandSignField 应用告示牌一侧文本/样式字段：
// front_text|back_text、.messages、.filtered_messages、.color、.glowing/has_glowing_text。
func applyCommandSignField(state *signState, entity *world.BlockEntity, path, value, action string, insertIndex int) (bool, error) {
	lower := r1101LowerTrimASCII(path)
	head, rest, hasDot := strings.Cut(lower, ".")
	var lines, filtered *[4]string
	var meta *signTextMeta
	switch head {
	case "front_text":
		lines, filtered, meta = &entity.FrontText, &state.frontFiltered, &state.front
	case "back_text":
		lines, filtered, meta = &entity.BackText, &state.backFiltered, &state.back
	default:
		return false, nil
	}
	if hasDot {
		rest = r1101TrimSpaceASCII(rest)
	}
	switch rest {
	case "":
		if action == "remove" {
			*lines = [4]string{}
			*filtered = [4]string{}
			*meta = signTextMeta{color: signDefaultColor}
			return true, nil
		}
		if action != "set" && action != "merge" {
			return true, fmt.Errorf("%s 只支持 set/merge/remove 操作", head)
		}
		fields, err := parseSimpleSNBT(r1101TrimSpaceASCII(value))
		if err != nil {
			return true, fmt.Errorf("%s 无效：%w", head, err)
		}
		if _, ok := snbtField(fields, "messages"); ok {
			parsed, err := parseCommandSignText(value)
			if err != nil {
				return true, err
			}
			*lines = parsed
		} else if action == "set" {
			*lines = [4]string{}
		}
		if raw, ok := snbtField(fields, "filtered_messages"); ok {
			parsed, err := parseCommandSignComponentText("{messages:" + raw + "}")
			if err != nil {
				return true, err
			}
			*filtered = parsed
		} else if action == "set" {
			*filtered = [4]string{}
		}
		if raw, ok := snbtField(fields, "color"); ok {
			color, ok := signColorIndex(raw)
			if !ok {
				return true, fmt.Errorf("告示牌颜色无效：%s", raw)
			}
			meta.color = color
		}
		for _, key := range []string{"has_glowing_text", "glowing"} {
			if raw, ok := snbtField(fields, key); ok {
				parsed, err := parseSNBTBool(raw)
				if err != nil {
					return true, fmt.Errorf("%s 无效：%s", key, raw)
				}
				meta.glowing = parsed
			}
		}
		return true, nil
	case "messages":
		if action == "remove" {
			*lines = [4]string{}
			return true, nil
		}
		if action != "set" && action != "merge" {
			return true, fmt.Errorf("%s.messages 只支持 set/merge/remove 操作", head)
		}
		parsed, err := parseCommandSignText("{messages:" + value + "}")
		if err != nil {
			return true, err
		}
		*lines = parsed
		return true, nil
	case "filtered_messages":
		if action == "remove" {
			*filtered = [4]string{}
			return true, nil
		}
		if action != "set" && action != "merge" {
			return true, fmt.Errorf("%s.filtered_messages 只支持 set/merge/remove 操作", head)
		}
		parsed, err := parseCommandSignComponentText("{messages:" + value + "}")
		if err != nil {
			return true, err
		}
		*filtered = parsed
		return true, nil
	case "color":
		if action == "remove" {
			meta.color = signDefaultColor
			return true, nil
		}
		color, ok := signColorIndex(value)
		if !ok {
			return true, fmt.Errorf("告示牌颜色无效：%s", value)
		}
		meta.color = color
		return true, nil
	case "glowing", "has_glowing_text":
		if action == "remove" {
			meta.glowing = false
			return true, nil
		}
		parsed, err := parseSNBTBool(value)
		if err != nil {
			return true, fmt.Errorf("%s 无效：%s", rest, value)
		}
		meta.glowing = parsed
		return true, nil
	default:
		return true, nil
	}
}

// commandDataModifySource 解析 /data modify ... <操作> from entity|block ...
// 的来源值，返回与内联值等价的 SNBT 文本。原版 DataCommands.modify 的
// from 形式要求来源路径：
//
//	from entity <目标> <路径> | from block <x> <y> <z> <路径>
//
// gmcs 把来源值重新送入现有的内联赋值路径，因此支持的操作与内联形式
// 保持一致（set/append/prepend/merge/insert）；目前 insert/prepend 仅对
// 实体 Tags 列表提供完整顺序语义，其余路径明确报错。
func (s *Server) commandDataModifySource(player *session, source commandSource, fields []string) (string, error) {
	if len(fields) < 3 || !strings.EqualFold(fields[0], "from") {
		return "", fmt.Errorf("用法：from entity <来源> <路径> | from block <x> <y> <z> <路径> | from storage <id> [路径]")
	}
	switch r1101LowerASCII(fields[1]) {
	case "storage":
		if len(fields) < 3 || len(fields) > 4 {
			return "", fmt.Errorf("用法：from storage <id> [路径]")
		}
		path := ""
		if len(fields) == 4 {
			path = fields[3]
		}
		return s.storageValueSNBTForModify(fields[2], path)
	case "entity":
		if len(fields) != 4 || r1101TrimSpaceASCII(fields[3]) == "" {
			return "", fmt.Errorf("用法：from entity <来源> <路径>")
		}
		entities, err := s.resolveCommandEntitiesFrom(player, source, fields[2])
		if err != nil {
			return "", err
		}
		if len(entities) != 1 {
			return "", fmt.Errorf("来源选择器必须匹配单个实体。")
		}
		value, _, err := selectCommandData(commandEntityData(entities[0]), fields[3])
		if err != nil {
			return "", err
		}
		return value, nil
	case "block":
		if len(fields) != 6 || r1101TrimSpaceASCII(fields[5]) == "" {
			return "", fmt.Errorf("用法：from block <x> <y> <z> <路径>")
		}
		x, y, z, err := commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
		if err != nil {
			return "", fmt.Errorf("坐标无效：%w", err)
		}
		w := s.worldFor(source.dim)
		if w == nil {
			return "", fmt.Errorf("目标维度不可用。")
		}
		if !w.ChunkLoaded(x>>4, z>>4) {
			return "", fmt.Errorf("目标区块未加载。")
		}
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil {
			return "", fmt.Errorf("读取来源方块实体失败：%w", err)
		}
		value, _, err := selectCommandData(blockEntityData(entity), fields[5])
		if err != nil {
			return "", err
		}
		return value, nil
	default:
		return "", fmt.Errorf("来源必须是 entity 或 block：%s", fields[1])
	}
}

func applyBlockEntityField(entity *world.BlockEntity, path, value, action string) error {
	return applyBlockEntityFieldAt(entity, path, value, action, -1)
}

func applyBlockEntityFieldAt(entity *world.BlockEntity, path, value, action string, insertIndex int) error {
	if action == "prepend" || action == "insert" {
		key, _, _, err := parseDataPathSegment(path)
		if err != nil {
			return err
		}
		if !strings.EqualFold(key, "tags") && !strings.EqualFold(key, "items") {
			return fmt.Errorf("方块实体路径 %s 暂不支持 %s 操作", path, action)
		}
	}
	key, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return err
	}
	switch r1101LowerASCII(key) {
	case "items":
		if rest != "" {
			if index < 0 {
				return fmt.Errorf("Items 字段路径必须包含列表下标：%s", path)
			}
			return applyBlockEntityItemField(entity, index, rest, value, action)
		}
		if index >= 0 && action != "prepend" && action != "insert" {
			return applyBlockEntityItemEntry(entity, index, value, action)
		}
		items, err := parseCommandContainerItems(value)
		if err != nil {
			return err
		}
		capacity := blockEntityItemCapacity(entity)
		next, err := applyContainerListAction(entity.Items, items, action, insertIndex, capacity)
		if err != nil {
			return err
		}
		entity.Items = next
	case "loottable":
		if index >= 0 || rest != "" {
			return fmt.Errorf("LootTable 不支持嵌套路径：%s", path)
		}
		value = r1101TrimQuotesASCII(value)
		if action == "append" || action == "merge" {
			return fmt.Errorf("LootTable 不支持 %s 操作", action)
		}
		entity.LootTable = value
	case "command":
		if index >= 0 || rest != "" {
			return fmt.Errorf("Command 不支持嵌套路径：%s", path)
		}
		if action != "set" {
			return fmt.Errorf("Command 只支持 set 操作")
		}
		if unquoted, ok := parseSNBTQuotedString(value); ok {
			value = unquoted
		}
		entity.Command = value
	case "successcount":
		if index >= 0 || rest != "" {
			return fmt.Errorf("SuccessCount 不支持嵌套路径：%s", path)
		}
		if action != "set" {
			return fmt.Errorf("SuccessCount 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil {
			return fmt.Errorf("SuccessCount 无效：%s", value)
		}
		entity.SuccessCount = parsed
	case "trackoutput", "powered", "auto":
		if index >= 0 || rest != "" {
			return fmt.Errorf("%s 不支持嵌套路径：%s", key, path)
		}
		if action != "set" {
			return fmt.Errorf("%s 只支持 set 操作", key)
		}
		parsed, err := parseSNBTBool(value)
		if err != nil {
			return fmt.Errorf("%s 无效：%s", key, value)
		}
		switch r1101LowerASCII(key) {
		case "trackoutput":
			entity.TrackOutput = parsed
		case "powered":
			entity.CommandBlockPowered = parsed
		case "auto":
			entity.CommandBlockAuto = parsed
		}
	case "profile":
		if action != "set" && action != "merge" {
			return fmt.Errorf("profile 不支持 %s 操作", action)
		}
		if index >= 0 || rest != "" {
			data := blockEntityData(*entity)
			current, ok := lookupCommandDataField(data, "profile")
			if !ok {
				current = commandDataField{key: "profile", value: "{}"}
			}
			updated, err := mutateSNBTValue(current.value, index, rest, value, action, insertIndex)
			if err != nil {
				return err
			}
			value = updated
		}
		name, uuid, properties, err := parseMannequinProfileWithProperties(value)
		if err != nil {
			return err
		}
		entity.ProfileName = name
		entity.ProfileUUID = uuid
		entity.ProfileProperties = make([]world.BlockEntityProfileProperty, 0, len(properties))
		for _, property := range properties {
			entity.ProfileProperties = append(entity.ProfileProperties, world.BlockEntityProfileProperty{
				Name: property.Name, Value: property.Value, Signature: property.Signature,
			})
		}
	case "page":
		if index >= 0 || rest != "" || action != "set" {
			return fmt.Errorf("Page 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("Page 无效：%s", value)
		}
		entity.LecternPage = parsed
	case "book", "recorditem":
		if action != "set" {
			return fmt.Errorf("%s 只支持 set 操作", key)
		}
		if rest != "" {
			return fmt.Errorf("%s 不支持嵌套路径：%s", key, path)
		}
		if r1101TrimSpaceASCII(value) == "{}" || r1101TrimSpaceASCII(value) == "" {
			if len(entity.Items) > 0 {
				entity.Items[0] = world.ContainerItem{}
			}
			return nil
		}
		entries, err := parseCommandContainerItems(value)
		if err != nil || len(entries) != 1 {
			return fmt.Errorf("%s 必须是单个物品复合值", key)
		}
		if len(entity.Items) == 0 {
			entity.Items = make([]world.ContainerItem, 1)
		}
		entity.Items[0] = entries[0].Item
	case "cookingtimes", "cookingtotaltimes":
		if index >= 0 || rest != "" || action != "set" {
			return fmt.Errorf("%s 只支持 set 操作", key)
		}
		values, err := parseCommandIntArray(value)
		if err != nil {
			return err
		}
		if len(values) > 4 {
			return fmt.Errorf("%s 最多 4 项", key)
		}
		var target [4]int32
		copy(target[:], values)
		if strings.EqualFold(key, "cookingtimes") {
			entity.CampfireCookProgress = target
		} else {
			entity.CampfireCookTotal = target
		}
	case "last_interacted_slot":
		if index >= 0 || rest != "" || action != "set" {
			return fmt.Errorf("last_interacted_slot 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 || parsed > 6 {
			return fmt.Errorf("last_interacted_slot 无效：%s", value)
		}
		entity.ChiseledBookshelfLastSlot = parsed
	case "bees":
		if rest != "" {
			if index < 0 || index >= len(entity.Bees) {
				return fmt.Errorf("bees 下标超出范围：%d", index)
			}
			if action != "set" {
				return fmt.Errorf("bees 子字段只支持 set 操作")
			}
			switch r1101LowerTrimASCII(rest) {
			case "ticks_in_hive":
				parsed, err := parseCommandInt32(value)
				if err != nil || parsed < 0 {
					return fmt.Errorf("ticks_in_hive 无效：%s", value)
				}
				entity.Bees[index].TicksInHive = parsed
			case "min_ticks_in_hive":
				parsed, err := parseCommandInt32(value)
				if err != nil || parsed < 0 {
					return fmt.Errorf("min_ticks_in_hive 无效：%s", value)
				}
				entity.Bees[index].MinTicksInHive = parsed
			default:
				return nil
			}
			return nil
		}
		if action == "set" && index >= 0 {
			if index < 0 || index >= len(entity.Bees) {
				return fmt.Errorf("bees 下标超出范围：%d", index)
			}
			entries, err := parseCommandBeeEntries(value)
			if err != nil || len(entries) != 1 {
				return fmt.Errorf("bees[%d] 必须是单个蜜蜂复合值", index)
			}
			entity.Bees[index] = entries[0]
			return nil
		}
		entries, err := parseCommandBeeEntries(value)
		if err != nil {
			return err
		}
		if len(entity.Bees)+len(entries) > 64 {
			return fmt.Errorf("bees 列表最多 64 项")
		}
		switch action {
		case "set":
			entity.Bees = entries
		case "append", "merge":
			entity.Bees = append(append([]world.BeeEntry(nil), entity.Bees...), entries...)
		case "prepend":
			entity.Bees = append(append([]world.BeeEntry(nil), entries...), entity.Bees...)
		case "insert":
			if insertIndex < 0 || insertIndex > len(entity.Bees) {
				return fmt.Errorf("插入下标超出范围：%d（有效范围 0–%d）", insertIndex, len(entity.Bees))
			}
			combined := make([]world.BeeEntry, 0, len(entity.Bees)+len(entries))
			combined = append(combined, entity.Bees[:insertIndex]...)
			combined = append(combined, entries...)
			combined = append(combined, entity.Bees[insertIndex:]...)
			entity.Bees = combined
		default:
			return fmt.Errorf("不支持的 bees 操作：%s", action)
		}
	case "pot_decorations":
		if index >= 0 || rest != "" || action != "set" {
			return fmt.Errorf("pot_decorations 只支持 set 操作")
		}
		decorations, err := parseCommandItemList(value, 4)
		if err != nil {
			return err
		}
		var target [4]int32
		copy(target[:], decorations)
		entity.PotDecorations = target
	case "front_text", "back_text":
		if action != "set" {
			return fmt.Errorf("%s 只支持 set 操作", key)
		}
		lines, err := parseCommandSignText(value)
		if err != nil {
			return err
		}
		if strings.EqualFold(key, "front_text") {
			entity.FrontText = lines
		} else {
			entity.BackText = lines
		}
	case "burntime":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("BurnTime 无效：%s", value)
		}
		entity.BurnRemaining = parsed
	case "cooktime":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("CookTime 无效：%s", value)
		}
		entity.CookProgress = parsed
	case "cooktimetotal":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("CookTimeTotal 无效：%s", value)
		}
		entity.CookTotal = parsed
	case "brewtime":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("BrewTime 无效：%s", value)
		}
		entity.BrewTime = parsed
	case "fuel":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("Fuel 无效：%s", value)
		}
		entity.BrewFuel = parsed
	case "transfercooldown":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("TransferCooldown 无效：%s", value)
		}
		entity.TransferCooldown = parsed
	case "delay":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("Delay 无效：%s", value)
		}
		entity.SpawnerDelay = parsed
	case "minspawndelay":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("MinSpawnDelay 无效：%s", value)
		}
		entity.SpawnerMinDelay = parsed
	case "maxspawndelay":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("MaxSpawnDelay 无效：%s", value)
		}
		entity.SpawnerMaxDelay = parsed
	case "spawndata":
		if index >= 0 {
			return fmt.Errorf("SpawnData 不支持列表下标：%s", path)
		}
		switch r1101LowerTrimASCII(rest) {
		case "":
			fields, err := parseSimpleSNBT(value)
			if err != nil {
				return fmt.Errorf("SpawnData 无效：%w", err)
			}
			entityRaw, ok := lookupSNBTFieldFold(fields, "entity")
			if !ok {
				return fmt.Errorf("SpawnData 缺少 entity 字段")
			}
			entityFields, err := parseSimpleSNBT(entityRaw)
			if err != nil {
				return fmt.Errorf("SpawnData.entity 无效：%w", err)
			}
			idRaw, ok := lookupSNBTFieldFold(entityFields, "id")
			if !ok {
				return fmt.Errorf("SpawnData.entity 缺少 id 字段")
			}
			id := r1101TrimQuotesASCII(idRaw)
			if id == "" {
				return fmt.Errorf("SpawnData.entity.id 不能为空")
			}
			if !strings.Contains(id, ":") {
				id = "minecraft:" + id
			}
			entity.SpawnerEntity = id
		case "entity":
			entityFields, err := parseSimpleSNBT(value)
			if err != nil {
				return fmt.Errorf("SpawnData.entity 无效：%w", err)
			}
			idRaw, ok := lookupSNBTFieldFold(entityFields, "id")
			if !ok {
				return fmt.Errorf("SpawnData.entity 缺少 id 字段")
			}
			id := r1101TrimQuotesASCII(idRaw)
			if id == "" {
				return fmt.Errorf("SpawnData.entity.id 不能为空")
			}
			if !strings.Contains(id, ":") {
				id = "minecraft:" + id
			}
			entity.SpawnerEntity = id
		case "entity.id":
			id := r1101TrimQuotesASCII(value)
			if id == "" {
				return fmt.Errorf("SpawnData.entity.id 不能为空")
			}
			if !strings.Contains(id, ":") {
				id = "minecraft:" + id
			}
			entity.SpawnerEntity = id
		default:
			return nil
		}
	case "exactteleport":
		parsed, err := parseSNBTBool(value)
		if err != nil {
			return fmt.Errorf("ExactTeleport 无效：%s", value)
		}
		entity.GatewayExact = parsed
	case "exit_portal":
		pos, err := parseCommandBlockPos(value)
		if err != nil {
			return fmt.Errorf("exit_portal 无效：%w", err)
		}
		entity.GatewayExit = pos
	default:
		return nil
	}
	return nil
}

func lookupSNBTFieldFold(fields map[string]string, name string) (string, bool) {
	if v, ok := fields[name]; ok {
		return v, true
	}
	for k, v := range fields {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return "", false
}

func parseCommandBlockPos(value string) ([3]int, error) {
	trimmed := r1101TrimSpaceASCII(value)
	if strings.HasPrefix(trimmed, "[") {
		nums, err := parseCommandIntArray(trimmed)
		if err != nil || len(nums) != 3 {
			return [3]int{}, fmt.Errorf("需要 3 个整数坐标：%s", value)
		}
		return [3]int{int(nums[0]), int(nums[1]), int(nums[2])}, nil
	}
	fields, err := parseSimpleSNBT(trimmed)
	if err != nil {
		return [3]int{}, err
	}
	parseAxis := func(axis string) (int, error) {
		raw, ok := lookupSNBTFieldFold(fields, axis)
		if !ok {
			return 0, fmt.Errorf("缺少 %s 坐标", axis)
		}
		n, err := parseCommandInt32(raw)
		if err != nil {
			return 0, fmt.Errorf("%s 坐标无效：%s", axis, raw)
		}
		return int(n), nil
	}
	x, err := parseAxis("X")
	if err != nil {
		return [3]int{}, err
	}
	y, err := parseAxis("Y")
	if err != nil {
		return [3]int{}, err
	}
	z, err := parseAxis("Z")
	if err != nil {
		return [3]int{}, err
	}
	return [3]int{x, y, z}, nil
}

func parseCommandIntArray(value string) ([]int32, error) {
	value = r1101TrimSpaceASCII(value)
	if strings.HasPrefix(value, "[I;") {
		value = "[" + value[3:]
	}
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil, fmt.Errorf("数值列表无效：%s", value)
	}
	body := r1101TrimSpaceASCII(value[1 : len(value)-1])
	if body == "" {
		return nil, nil
	}
	parts := splitTopLevel(body, ',')
	out := make([]int32, 0, len(parts))
	for _, part := range parts {
		parsed, err := parseCommandInt32(r1101TrimSpaceASCII(part))
		if err != nil {
			return nil, fmt.Errorf("数值列表元素无效：%s", part)
		}
		out = append(out, parsed)
	}
	return out, nil
}

func parseCommandItemList(value string, limit int) ([]int32, error) {
	value = r1101TrimSpaceASCII(value)
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil, fmt.Errorf("物品列表无效：%s", value)
	}
	body := r1101TrimSpaceASCII(value[1 : len(value)-1])
	if body == "" {
		return nil, nil
	}
	parts := splitTopLevel(body, ',')
	if limit > 0 && len(parts) > limit {
		return nil, fmt.Errorf("列表最多 %d 项", limit)
	}
	out := make([]int32, 0, len(parts))
	for _, part := range parts {
		name := r1101TrimQuotesASCII(part)
		if name == "" || name == "minecraft:air" {
			out = append(out, 0)
			continue
		}
		id, err := registry.ItemID(name)
		if err != nil {
			return nil, fmt.Errorf("物品无效：%s", name)
		}
		out = append(out, id)
	}
	return out, nil
}

// parseCommandBeeEntries 解析 bees 列表（每项为 compound）：
// entity_data.id 可选且必须为 minecraft:bee，ticks_in_hive/min_ticks_in_hive 默认 0。
func parseCommandBeeEntries(value string) ([]world.BeeEntry, error) {
	value = r1101TrimSpaceASCII(value)
	if len(value) >= 2 && value[0] == '[' && value[len(value)-1] == ']' {
		body := r1101TrimSpaceASCII(value[1 : len(value)-1])
		if body == "" {
			return nil, nil
		}
		parts := splitTopLevel(body, ',')
		entries := make([]world.BeeEntry, 0, len(parts))
		for _, part := range parts {
			fields, err := parseSimpleSNBT(r1101TrimSpaceASCII(part))
			if err != nil {
				return nil, fmt.Errorf("bees 条目无效：%w", err)
			}
			var entry world.BeeEntry
			if raw, ok := snbtField(fields, "entity_data"); ok {
				data, err := parseSimpleSNBT(raw)
				if err != nil {
					return nil, fmt.Errorf("entity_data 无效：%w", err)
				}
				if rawID, ok := snbtField(data, "id"); ok {
					id := r1101TrimQuotesASCII(rawID)
					if id != "" && id != "minecraft:bee" {
						return nil, fmt.Errorf("bees 仅支持 minecraft:bee：%s", id)
					}
				}
			} else if rawID, ok := snbtField(fields, "id"); ok {
				id := r1101TrimQuotesASCII(rawID)
				if id != "" && id != "minecraft:bee" {
					return nil, fmt.Errorf("bees 仅支持 minecraft:bee：%s", id)
				}
			}
			if raw, ok := snbtField(fields, "ticks_in_hive"); ok {
				parsed, err := parseCommandInt32(raw)
				if err != nil || parsed < 0 {
					return nil, fmt.Errorf("ticks_in_hive 无效：%s", raw)
				}
				entry.TicksInHive = parsed
			}
			if raw, ok := snbtField(fields, "min_ticks_in_hive"); ok {
				parsed, err := parseCommandInt32(raw)
				if err != nil || parsed < 0 {
					return nil, fmt.Errorf("min_ticks_in_hive 无效：%s", raw)
				}
				entry.MinTicksInHive = parsed
			}
			entries = append(entries, entry)
		}
		return entries, nil
	}
	fields, err := parseSimpleSNBT(value)
	if err != nil {
		return nil, fmt.Errorf("bees 必须是列表：%w", err)
	}
	_ = fields
	return nil, fmt.Errorf("bees 必须是列表")
}

func parseCommandSignText(value string) ([4]string, error) {
	var lines [4]string
	fields, err := parseSimpleSNBT(r1101TrimSpaceASCII(value))
	if err != nil {
		return lines, fmt.Errorf("告示牌文本无效：%w", err)
	}
	rawMessages, ok := snbtField(fields, "messages")
	if !ok {
		return lines, nil
	}
	rawMessages = r1101TrimSpaceASCII(rawMessages)
	if len(rawMessages) < 2 || rawMessages[0] != '[' || rawMessages[len(rawMessages)-1] != ']' {
		return lines, fmt.Errorf("messages 必须是列表")
	}
	body := r1101TrimSpaceASCII(rawMessages[1 : len(rawMessages)-1])
	if body == "" {
		return lines, nil
	}
	parts := splitTopLevel(body, ',')
	for i := 0; i < len(parts) && i < len(lines); i++ {
		lines[i] = parseSNBTItemText(parts[i])
	}
	return lines, nil
}

// parseCommandSignComponentText 解析告示牌 filtered_messages，保留完整的 JSON 组件样式
// （例如 {"text":"safe","color":"red","bold":true}），纯文本仍按字符串解包。
func parseCommandSignComponentText(value string) ([4]string, error) {
	var lines [4]string
	fields, err := parseSimpleSNBT(r1101TrimSpaceASCII(value))
	if err != nil {
		return lines, fmt.Errorf("告示牌文本无效：%w", err)
	}
	rawMessages, ok := snbtField(fields, "messages")
	if !ok {
		return lines, nil
	}
	rawMessages = r1101TrimSpaceASCII(rawMessages)
	if len(rawMessages) < 2 || rawMessages[0] != '[' || rawMessages[len(rawMessages)-1] != ']' {
		return lines, fmt.Errorf("messages 必须是列表")
	}
	body := r1101TrimSpaceASCII(rawMessages[1 : len(rawMessages)-1])
	if body == "" {
		return lines, nil
	}
	parts := splitTopLevel(body, ',')
	for i := 0; i < len(parts) && i < len(lines); i++ {
		item := r1101TrimSpaceASCII(parts[i])
		if strings.HasPrefix(item, "{") && strings.HasSuffix(item, "}") {
			lines[i] = item
			continue
		}
		if unquoted, err := strconv.Unquote(item); err == nil && strings.HasPrefix(r1101TrimSpaceASCII(unquoted), "{") {
			lines[i] = r1101TrimSpaceASCII(unquoted)
			continue
		}
		if len(item) >= 2 && item[0] == '\'' && item[len(item)-1] == '\'' {
			inner := r1101TrimSpaceASCII(item[1 : len(item)-1])
			if strings.HasPrefix(inner, "{") && strings.HasSuffix(inner, "}") {
				lines[i] = inner
				continue
			}
		}
		lines[i] = parseSNBTItemText(item)
	}
	return lines, nil
}

// blockEntityItemCapacity 返回方块实体容器的槽位上限；未知类型返回 0
// （允许按最高 Slot 扩展，与原实现一致）。
func blockEntityItemCapacity(entity *world.BlockEntity) int {
	return containerSlotsForBlockEntityType(entity.TypeID)
}

// containerSlotsForBlockEntityType 根据静态注册表 ID 查询容器槽位数。
// 只覆盖常见容器；未知类型返回 0（不限制）。
func containerSlotsForBlockEntityType(typeID int32) int {
	name, ok := registry.StaticEntryName("minecraft:block_entity_type", typeID)
	if !ok {
		return 0
	}
	switch name {
	case "minecraft:chest", "minecraft:trapped_chest", "minecraft:barrel":
		return 27
	case "minecraft:dispenser", "minecraft:dropper":
		return 9
	case "minecraft:hopper":
		return 5
	case "minecraft:furnace", "minecraft:blast_furnace", "minecraft:smoker":
		return 3
	case "minecraft:brewing_stand":
		return 5
	case "minecraft:shulker_box":
		return 27
	case "minecraft:crafter":
		return 9
	case "minecraft:chiseled_bookshelf":
		return 6
	case "minecraft:shelf":
		return 3
	}
	return 0
}

// containerListEntry 是容器 NBT 列表的一个条目（Slot 字段决定最终槽位；
// 原版缺失 Slot 时按 0 处理）。
type containerListEntry struct {
	slot int
	item world.ContainerItem
}

// existingContainerList 返回容器当前非空槽位按槽位升序排列的列表。
func existingContainerList(existing []world.ContainerItem) []containerListEntry {
	list := make([]containerListEntry, 0, len(existing))
	for slot, stack := range existing {
		if stack.IsEmpty() {
			continue
		}
		list = append(list, containerListEntry{slot: slot, item: stack})
	}
	return list
}

const maxCommandContainerSlots = 256

// applyContainerListAction 按原版 ContainerHelper.loadAllItems 语义应用
// /data 的 Items/Inventory 列表操作：整个列表按顺序重新加载到容器，条目
// 写入自己的 Slot（缺失 Slot=0）；重复槽位由列表中靠后的条目覆盖；超出
// 容器容量的 Slot 被忽略。这样 insert/prepend 只影响列表中的重复槽位
// 优先级，不会移动其它物品的 Slot（与原版 NBT 列表语义一致）。
func applyContainerListAction(existing []world.ContainerItem, entries []commandContainerItem, action string, insertIndex, capacity int) ([]world.ContainerItem, error) {
	if capacity <= 0 || capacity > maxCommandContainerSlots {
		capacity = maxCommandContainerSlots
	}
	current := existingContainerList(existing)
	newEntries := make([]containerListEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Item.IsEmpty() || entry.Item.Count <= 0 {
			return nil, fmt.Errorf("items 条目不能为空")
		}
		slot := entry.Slot
		if slot < 0 {
			slot = 0 // 原版 loadAllItems 对缺失 Slot 使用 0
		}
		newEntries = append(newEntries, containerListEntry{slot: slot, item: entry.Item})
	}
	var list []containerListEntry
	switch action {
	case "set":
		list = newEntries
	case "append", "merge":
		list = append(append([]containerListEntry(nil), current...), newEntries...)
	case "prepend":
		list = append(append([]containerListEntry(nil), newEntries...), current...)
	case "insert":
		if insertIndex < 0 || insertIndex > len(current) {
			return nil, fmt.Errorf("插入下标超出范围：%d（有效范围 0–%d）", insertIndex, len(current))
		}
		list = make([]containerListEntry, 0, len(current)+len(newEntries))
		list = append(list, current[:insertIndex]...)
		list = append(list, newEntries...)
		list = append(list, current[insertIndex:]...)
	default:
		return nil, fmt.Errorf("不支持的 Items 操作：%s", action)
	}
	maxSlot := -1
	for _, entry := range list {
		if entry.slot < 0 || entry.slot >= capacity {
			continue
		}
		if entry.slot > maxSlot {
			maxSlot = entry.slot
		}
	}
	size := len(existing)
	if maxSlot >= 0 && maxSlot < capacity && maxSlot+1 > size {
		size = maxSlot + 1
	}
	if size > capacity {
		size = capacity
	}
	if size < 0 {
		size = 0
	}
	next := make([]world.ContainerItem, size)
	for _, entry := range list {
		if entry.slot < 0 || entry.slot >= size {
			continue
		}
		next[entry.slot] = entry.item
	}
	return next, nil
}

// applyBlockEntityItemEntry 处理 Items[<下标>] 的 set/merge。
func applyBlockEntityItemEntry(entity *world.BlockEntity, index int, value, action string) error {
	if index < 0 || index >= len(entity.Items) {
		return fmt.Errorf("Items 下标超出范围：%d（有效范围 0–%d）", index, len(entity.Items)-1)
	}
	switch action {
	case "set":
		entries, err := parseCommandContainerItems(value)
		if err != nil {
			return err
		}
		if len(entries) != 1 {
			return fmt.Errorf("Items[%d] 必须是单个物品复合值", index)
		}
		entity.Items[index] = entries[0].Item
		return nil
	case "merge":
		fields, err := parseSimpleSNBT(value)
		if err != nil {
			return err
		}
		keys := make([]string, 0, len(fields))
		for key := range fields {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			if strings.EqualFold(key, "Slot") {
				continue
			}
			if err := setBlockEntityItemField(entity, index, key, fields[key], "set"); err != nil {
				return err
			}
		}
		if raw, ok := snbtField(fields, "Slot"); ok {
			if err := setBlockEntityItemField(entity, index, "Slot", raw, "set"); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("Items[%d] 不支持 %s 操作", index, action)
	}
}

// applyBlockEntityItemField 处理 Items[<下标>].<字段> 的修改。
func applyBlockEntityItemField(entity *world.BlockEntity, index int, field, value, action string) error {
	return setBlockEntityItemField(entity, index, field, value, action)
}

func setBlockEntityItemField(entity *world.BlockEntity, index int, field, value, action string) error {
	if action != "set" {
		return fmt.Errorf("Items[%d].%s 只支持 set 操作", index, field)
	}
	if index < 0 || index >= len(entity.Items) {
		return fmt.Errorf("Items 下标超出范围：%d（有效范围 0–%d）", index, len(entity.Items)-1)
	}
	switch r1101LowerTrimASCII(field) {
	case "count":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("items 数量无效：%s", value)
		}
		if limit := registry.MaxStackSize(entity.Items[index].ItemID); limit > 0 && parsed > limit {
			parsed = limit
		} else if limit <= 0 && parsed > 64 {
			parsed = 64
		}
		entity.Items[index].Count = parsed
	case "id":
		_, name, ok := resolveItemName(r1101TrimQuotesASCII(value))
		if !ok {
			return fmt.Errorf("items 物品无效：%s", value)
		}
		id, err := registry.ItemID(name)
		if err != nil {
			return fmt.Errorf("items 物品无效：%s", value)
		}
		entity.Items[index].ItemID = id
		if limit := registry.MaxStackSize(id); limit > 0 && entity.Items[index].Count > limit {
			entity.Items[index].Count = limit
		} else if limit <= 0 && entity.Items[index].Count > 64 {
			entity.Items[index].Count = 64
		}
	case "damage":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("items 耐久无效：%s", value)
		}
		entity.Items[index].Damage = parsed
	case "custom_name", "customname":
		text := r1101TrimQuotesASCII(value)
		if len(text) > 256 {
			return fmt.Errorf("items 自定义名称过长")
		}
		entity.Items[index].CustomName = text
	case "components":
		stack := stackFromContainer(entity.Items[index])
		applySNBTItemComponents(&stack, value)
		entity.Items[index] = containerItemFromStack(stack)
	case "enchantments", "stored_enchantments":
		stack := stackFromContainer(entity.Items[index])
		applySNBTItemEnchantments(&stack, value)
		entity.Items[index] = containerItemFromStack(stack)
	case "repair_cost":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("items 修复惩罚无效：%s", value)
		}
		entity.Items[index].RepairCost = parsed
	case "trim":
		stack := stackFromContainer(entity.Items[index])
		applySNBTItemTrim(&stack, value)
		entity.Items[index] = containerItemFromStack(stack)
	case "potion_contents":
		stack := stackFromContainer(entity.Items[index])
		applySNBTItemComponents(&stack, "{minecraft:potion_contents:"+r1101TrimSpaceASCII(value)+"}")
		entity.Items[index] = containerItemFromStack(stack)
	case "slot":
		parsed, err := parseCommandInt32(value)
		capacity := blockEntityItemCapacity(entity)
		if capacity <= 0 || capacity > maxCommandContainerSlots {
			capacity = maxCommandContainerSlots
		}
		if err != nil || parsed < 0 || int(parsed) >= capacity {
			return fmt.Errorf("items 槽位无效：%s", value)
		}
		moveBlockEntityItem(entity, index, int(parsed))
	default:
		stack := stackFromContainer(entity.Items[index])
		setStackExtraNBTField(&stack, field, value)
		entity.Items[index] = containerItemFromStack(stack)
	}
	return nil
}

// moveBlockEntityItem 把 Items[index] 移动到指定槽位（用于 Items[i].Slot）。
func moveBlockEntityItem(entity *world.BlockEntity, index, target int) {
	if index == target {
		return
	}
	if index < 0 || index >= len(entity.Items) {
		return
	}
	item := entity.Items[index]
	entity.Items = append(entity.Items[:index], entity.Items[index+1:]...)
	for len(entity.Items) <= target {
		entity.Items = append(entity.Items, world.ContainerItem{})
	}
	entity.Items[target] = item
}

func removeBlockEntityField(entity *world.BlockEntity, path string) error {
	key, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return err
	}
	switch r1101LowerASCII(key) {
	case "items":
		if rest != "" {
			if index < 0 || index >= len(entity.Items) {
				return fmt.Errorf("Items 下标超出范围：%d（有效范围 0–%d）", index, len(entity.Items)-1)
			}
			switch r1101LowerTrimASCII(rest) {
			case "count":
				entity.Items[index].Count = 0
			case "damage":
				entity.Items[index].Damage = 0
			case "repair_cost":
				entity.Items[index].RepairCost = 0
			case "custom_name", "customname":
				entity.Items[index].CustomName = ""
			case "enchantments", "stored_enchantments":
				entity.Items[index].Enchantments = nil
			case "trim":
				entity.Items[index].TrimPattern, entity.Items[index].TrimMaterial = "", ""
			case "components":
				entity.Items[index].Enchantments = nil
				entity.Items[index].TrimPattern, entity.Items[index].TrimMaterial = "", ""
				entity.Items[index].Components = nil
				entity.Items[index].Damage, entity.Items[index].RepairCost = 0, 0
				entity.Items[index].PotionID = 0
				entity.Items[index].CustomName = ""
			default:
				return fmt.Errorf("不能移除物品字段：%s", path)
			}
			return nil
		}
		if index >= 0 {
			if index < 0 || index >= len(entity.Items) {
				return fmt.Errorf("Items 下标超出范围：%d（有效范围 0–%d）", index, len(entity.Items)-1)
			}
			entity.Items = append(entity.Items[:index], entity.Items[index+1:]...)
			return nil
		}
		entity.Items = nil
		return nil
	case "loottable":
		if index >= 0 || rest != "" {
			return fmt.Errorf("LootTable 不支持嵌套路径：%s", path)
		}
		entity.LootTable = ""
		return nil
	case "command":
		entity.Command = ""
		entity.SuccessCount = 0
		return nil
	case "profile":
		if index >= 0 || rest != "" {
			data := blockEntityData(*entity)
			current, ok := lookupCommandDataField(data, "profile")
			if !ok {
				return fmt.Errorf("路径不存在：%s", path)
			}
			updated, _, err := removeSNBTValue(current.value, index, rest)
			if err != nil {
				return err
			}
			name, uuid, properties, err := parseMannequinProfileWithProperties(updated)
			if err != nil {
				return err
			}
			entity.ProfileName = name
			entity.ProfileUUID = uuid
			entity.ProfileProperties = make([]world.BlockEntityProfileProperty, 0, len(properties))
			for _, property := range properties {
				entity.ProfileProperties = append(entity.ProfileProperties, world.BlockEntityProfileProperty{
					Name: property.Name, Value: property.Value, Signature: property.Signature,
				})
			}
			return nil
		}
		entity.ProfileName = ""
		entity.ProfileUUID = [16]byte{}
		entity.ProfileProperties = nil
		return nil
	case "page":
		entity.LecternPage = 0
		return nil
	case "book", "recorditem":
		if len(entity.Items) > 0 {
			entity.Items[0] = world.ContainerItem{}
		}
		return nil
	case "cookingtimes":
		entity.CampfireCookProgress = [4]int32{}
		return nil
	case "cookingtotaltimes":
		entity.CampfireCookTotal = [4]int32{}
		return nil
	case "last_interacted_slot":
		entity.ChiseledBookshelfLastSlot = 0
		return nil
	case "bees":
		if rest != "" {
			if index < 0 || index >= len(entity.Bees) {
				return fmt.Errorf("bees 下标超出范围：%d", index)
			}
			switch r1101LowerTrimASCII(rest) {
			case "ticks_in_hive":
				entity.Bees[index].TicksInHive = 0
			case "min_ticks_in_hive":
				entity.Bees[index].MinTicksInHive = 0
			default:
				return fmt.Errorf("不能移除 bees 字段：%s", rest)
			}
			return nil
		}
		if index >= 0 {
			if index >= len(entity.Bees) {
				return fmt.Errorf("bees 下标超出范围：%d", index)
			}
			entity.Bees = append(entity.Bees[:index], entity.Bees[index+1:]...)
			return nil
		}
		entity.Bees = nil
		return nil
	case "pot_decorations":
		entity.PotDecorations = [4]int32{}
		return nil
	case "front_text":
		entity.FrontText = [4]string{}
		return nil
	case "back_text":
		entity.BackText = [4]string{}
		return nil
	case "burntime":
		entity.BurnRemaining = 0
		return nil
	case "cooktime":
		entity.CookProgress = 0
		return nil
	case "cooktimetotal":
		entity.CookTotal = 0
		return nil
	case "brewtime":
		entity.BrewTime = 0
		return nil
	case "fuel":
		entity.BrewFuel = 0
		return nil
	case "transfercooldown":
		entity.TransferCooldown = 0
		return nil
	case "delay":
		entity.SpawnerDelay = 0
		return nil
	case "minspawndelay":
		entity.SpawnerMinDelay = 0
		return nil
	case "maxspawndelay":
		entity.SpawnerMaxDelay = 0
		return nil
	case "spawndata", "spawndata.entity.id":
		entity.SpawnerEntity = ""
		return nil
	case "exactteleport":
		entity.GatewayExact = false
		return nil
	case "exit_portal":
		entity.GatewayExit = [3]int{}
		return nil
	case "trackoutput", "powered", "auto":
		switch r1101LowerASCII(key) {
		case "trackoutput":
			entity.TrackOutput = false
		case "powered":
			entity.CommandBlockPowered = false
		case "auto":
			entity.CommandBlockAuto = false
		}
		return nil
	default:
		return nil
	}
}

// commandContainerItem 是 /data 解析 Items 时的中间表示。
type commandContainerItem struct {
	Slot int
	Item world.ContainerItem
}

func parseCommandContainerItems(value string) ([]commandContainerItem, error) {
	value = r1101TrimSpaceASCII(value)
	// /data modify ... append/merge 的值可以是单个 Compound，也可以是 List。
	if len(value) >= 2 && value[0] == '{' && value[len(value)-1] == '}' {
		value = "[" + value + "]"
	}
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil, fmt.Errorf("items 必须是列表")
	}
	body := r1101TrimSpaceASCII(value[1 : len(value)-1])
	if body == "" {
		return nil, nil
	}
	parts := splitTopLevel(body, ',')
	if len(parts) > maxCommandContainerSlots {
		return nil, fmt.Errorf("items 条目数超出上限（%d）", maxCommandContainerSlots)
	}
	items := make([]commandContainerItem, 0, len(parts))
	for _, entry := range parts {
		fields, err := parseSimpleSNBT(entry)
		if err != nil {
			return nil, err
		}
		slot := -1
		if raw, ok := snbtField(fields, "Slot"); ok {
			number, err := parseCommandInt(raw)
			if err != nil || number < 0 || number > 255 {
				return nil, fmt.Errorf("items 槽位无效：%s", raw)
			}
			slot = number
		}
		idText := strings.Trim(r1101TrimSpaceASCII(snbtFieldValue(fields, "id")), `"'`)
		if _, err := registry.ItemID(idText); err != nil {
			return nil, fmt.Errorf("items 物品无效：%s", idText)
		}
		count := int32(1)
		if raw, ok := snbtField(fields, "count"); ok {
			parsed, parseErr := parseCommandInt32(raw)
			if parseErr != nil || parsed < 0 {
				return nil, fmt.Errorf("items 数量无效：%s", raw)
			}
			count = parsed
		}
		stack, err := item.FromName(idText, count)
		if err != nil {
			return nil, fmt.Errorf("items 物品无效：%s", idText)
		}
		limit := stack.MaxStack()
		if limit <= 0 {
			limit = 64
		}
		if stack.Count > limit {
			stack.Count = limit
		}
		if rawComponents, ok := snbtField(fields, "components"); ok {
			applySNBTItemComponents(&stack, rawComponents)
		}
		if rawTag, ok := snbtField(fields, "tag"); ok {
			applySNBTItemLegacyTag(&stack, rawTag)
		}
		if rawDamage, ok := snbtField(fields, "damage"); ok {
			if parsed, parseErr := parseCommandInt32(rawDamage); parseErr == nil && parsed >= 0 {
				stack.Damage = parsed
			}
		}
		items = append(items, commandContainerItem{
			Slot: slot,
			Item: containerItemFromStack(stack),
		})
	}
	return items, nil
}

func parseCommandInt(value string) (int, error) {
	value = r1101TrimSpaceASCII(value)
	value = strings.TrimSuffix(strings.TrimSuffix(value, "b"), "s")
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, err
	}
	return int(parsed), nil
}

// parseSimpleSNBT 解析无空格/无嵌套对象的简化 SNBT 复合值。
func parseSimpleSNBT(raw string) (map[string]string, error) {
	raw = r1101TrimSpaceASCII(raw)
	if len(raw) < 2 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		return nil, fmt.Errorf("NBT 必须是复合值")
	}
	body := r1101TrimSpaceASCII(raw[1 : len(raw)-1])
	if body == "" {
		return make(map[string]string), nil
	}
	capHint := 1
	if strings.IndexByte(body, ',') >= 0 {
		capHint = 4
	}
	result := make(map[string]string, capHint)
	for pos := 0; pos <= len(body); {
		field, next := r1410NextTopLevel(body, ',', pos)
		colon := snbtKeyValueColon(field)
		if colon < 0 {
			return nil, fmt.Errorf("NBT 字段无效：%s", field)
		}
		key := r1101TrimQuotesASCII(field[:colon])
		value := r1101TrimSpaceASCII(field[colon+1:])
		result[key] = value
		if next < 0 {
			break
		}
		pos = next
	}
	return result, nil
}

// snbtKeyValueColon 返回顶层字段中不在引号/嵌套结构内的第一个冒号位置，
// 支持带命名空间冒号的带引号键名（"minecraft:custom_name":"Crown"）。
func snbtKeyValueColon(field string) int {
	depth := 0
	var quote byte
	escaped := false
	for i := 0; i < len(field); i++ {
		ch := field[i]
		if escaped {
			escaped = false
			continue
		}
		if quote != 0 {
			if ch == '\\' {
				escaped = true
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			quote = ch
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case ':':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// snbtField 按大小写不敏感查找复合值字段（Count 与 count 等价）。
func snbtField(fields map[string]string, key string) (string, bool) {
	if value, ok := fields[key]; ok {
		return value, true
	}
	for name, value := range fields {
		if strings.EqualFold(name, key) {
			return value, true
		}
	}
	return "", false
}

func snbtFieldValue(fields map[string]string, key string) string {
	value, _ := snbtField(fields, key)
	return value
}

// r1410NextTopLevel iterates top-level separator-delimited segments without allocating a slice.
// It returns the trimmed segment and the next start offset, or next == -1 after the final segment.
func r1410NextTopLevel(body string, separator byte, start int) (string, int) {
	depth := 0
	var quote byte
	escaped := false
	for i := start; i < len(body); i++ {
		if escaped {
			escaped = false
			continue
		}
		if quote != 0 {
			if body[i] == '\\' {
				escaped = true
			} else if body[i] == quote {
				quote = 0
			}
			continue
		}
		switch body[i] {
		case '\'', '"':
			quote = body[i]
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case separator:
			if depth == 0 {
				return r1101TrimSpaceASCII(body[start:i]), i + 1
			}
		}
	}
	return r1101TrimSpaceASCII(body[start:]), -1
}

func splitTopLevel(body string, separator byte) []string {
	if strings.IndexByte(body, separator) < 0 {
		return []string{r1101TrimSpaceASCII(body)}
	}
	parts := make([]string, 0, 4)
	for pos := 0; pos <= len(body); {
		part, next := r1410NextTopLevel(body, separator, pos)
		parts = append(parts, part)
		if next < 0 {
			break
		}
		pos = next
	}
	return parts
}

func parseTagValue(value string) []string {
	value = r1101TrimSpaceASCII(value)
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil
	}
	body := r1101TrimSpaceASCII(value[1 : len(value)-1])
	if body == "" {
		return []string{}
	}
	parts := splitTopLevel(body, ',')
	tags := make([]string, 0, len(parts))
	for _, part := range parts {
		tag := r1101TrimQuotesASCII(part)
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

// setCommandEntityIndexedField 处理实体数据的列表下标路径（Pos[0]、
// Rotation[1]、Inventory[0].Count 等）。不支持的路径明确报错。
func (s *Server) setCommandEntityIndexedField(entity commandEntity, path, value, action string, insertIndex int) error {
	key, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return err
	}
	switch r1101LowerASCII(key) {
	case "pos":
		if rest != "" || index < 0 || index > 2 {
			return fmt.Errorf("Pos 路径下标无效：%s", path)
		}
		if action != "set" {
			return fmt.Errorf("Pos 分量只支持 set 操作")
		}
		number, err := parseCommandFloatComponent(value)
		if err != nil {
			return err
		}
		x, y, z := entity.x, entity.y, entity.z
		switch index {
		case 0:
			x = number
		case 1:
			y = number
		case 2:
			z = number
		}
		return s.teleportCommandEntity(entity, entity.dim, x, y, z, entity.yaw, entity.pitch)
	case "rotation":
		if rest != "" || index < 0 || index > 1 {
			return fmt.Errorf("Rotation 路径下标无效：%s", path)
		}
		if action != "set" {
			return fmt.Errorf("Rotation 分量只支持 set 操作")
		}
		number, err := parseCommandFloatComponent(value)
		if err != nil {
			return err
		}
		f32 := float32(number)
		if math.IsNaN(float64(f32)) || math.IsInf(float64(f32), 0) {
			return fmt.Errorf("Rotation 数值超出范围：%s", value)
		}
		yaw, pitch := entity.yaw, entity.pitch
		if index == 0 {
			yaw = f32
		} else {
			pitch = f32
		}
		return s.teleportCommandEntity(entity, entity.dim, entity.x, entity.y, entity.z, yaw, pitch)
	case "inventory":
		if entity.kind != commandEntityPlayer || entity.player == nil {
			return fmt.Errorf("该实体没有 Inventory 字段")
		}
		return s.setCommandPlayerInventoryPath(entity.player, index, rest, value, action)
	default:
		return s.setCommandEntityNestedPath(entity, path, value, action, insertIndex)
	}
}

// parseCommandFloatComponent 解析单个浮点分量（Pos[i]/Rotation[i]）。
func parseCommandFloatComponent(value string) (float64, error) {
	value = r1101TrimSpaceASCII(value)
	if len(value) > 0 {
		switch value[len(value)-1] {
		case 'd', 'D', 'f', 'F':
			value = value[:len(value)-1]
		}
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, fmt.Errorf("数值无效：%s", value)
	}
	return number, nil
}

// commandInventoryListSlots 返回 Inventory 列表下标到物品栏槽位的映射。
// 列表只包含非空槽位，顺序与原版 NBT 列表（按槽位升序）一致。
func commandInventoryListSlots(player *session) []int {
	slots := make([]int, 0, item.InventorySlots)
	for slot := 0; slot < item.InventorySlots; slot++ {
		if !player.inventory.Get(slot).IsEmpty() {
			slots = append(slots, slot)
		}
	}
	return slots
}

// setCommandPlayerInventory 处理 /data merge|modify entity ... Inventory <列表>。
// 与原版 Inventory.load 一致：按 NBT 列表顺序写入槽位（缺失 Slot=0，重复
// 槽位后者覆盖，超出 0..40 的 Slot 忽略）；prepend/insert 只改变列表顺序，
// 不移动其它物品槽位。
func (s *Server) setCommandPlayerInventory(entity commandEntity, value, action string, insertIndex int) error {
	if entity.kind != commandEntityPlayer || entity.player == nil {
		return fmt.Errorf("该实体没有 Inventory 字段")
	}
	entries, err := parseCommandContainerItems(value)
	if err != nil {
		return err
	}
	player := entity.player
	existing := make([]world.ContainerItem, item.InventorySlots)
	old := make([]item.Stack, item.InventorySlots)
	for slot := 0; slot < item.InventorySlots; slot++ {
		old[slot] = player.inventory.Get(slot)
		existing[slot] = stackToContainer(old[slot])
	}
	next, err := applyContainerListAction(existing, entries, action, insertIndex, item.InventorySlots)
	if err != nil {
		return err
	}
	for slot := 0; slot < item.InventorySlots; slot++ {
		var updated item.Stack
		if slot < len(next) {
			if next[slot].ItemID == existing[slot].ItemID && next[slot].Count == existing[slot].Count {
				updated = old[slot]
			} else {
				updated = stackFromContainer(next[slot])
			}
		}
		if !sameStoredStack(old[slot], updated) {
			s.setCommandInventorySlot(player, slot, updated)
		}
	}
	return nil
}

// stackToContainer 把物品堆栈转为容器的存储表示（只保留 ItemID/Count）。
func stackToContainer(stack item.Stack) world.ContainerItem {
	if stack.IsEmpty() {
		return world.ContainerItem{}
	}
	return world.ContainerItem{ItemID: stack.ItemID, Count: stack.Count}
}

// sameStoredStack 比较两个物品堆栈的基础字段，用于避免无变化的槽位同步。
func sameStoredStack(a, b item.Stack) bool {
	if a.IsEmpty() || b.IsEmpty() {
		return a.IsEmpty() == b.IsEmpty()
	}
	return a.ItemID == b.ItemID && a.Count == b.Count && a.Damage == b.Damage &&
		a.CustomName == b.CustomName && a.RepairCost == b.RepairCost && a.PotionID == b.PotionID
}

// setCommandPlayerInventoryPath 处理 Inventory[<下标>] 及其子字段。
func (s *Server) setCommandPlayerInventoryPath(player *session, index int, rest, value, action string) error {
	slots := commandInventoryListSlots(player)
	if index < 0 || index >= len(slots) {
		return fmt.Errorf("Inventory 下标超出范围：%d（有效范围 0–%d）", index, len(slots)-1)
	}
	slot := slots[index]
	if rest == "" {
		switch action {
		case "set":
			entries, err := parseCommandContainerItems(value)
			if err != nil {
				return err
			}
			if len(entries) != 1 {
				return fmt.Errorf("Inventory[%d] 必须是单个物品复合值", index)
			}
			target := slot
			if entries[0].Slot >= 0 && entries[0].Slot != slot {
				target = entries[0].Slot
				if target < 0 || target >= item.InventorySlots {
					return fmt.Errorf("Inventory 槽位超出范围：%d", entries[0].Slot)
				}
				s.setCommandInventorySlot(player, slot, item.Empty())
			}
			s.setCommandInventorySlot(player, target, stackFromContainer(entries[0].Item))
			return nil
		case "merge":
			fields, err := parseSimpleSNBT(value)
			if err != nil {
				return err
			}
			keys := make([]string, 0, len(fields))
			for key := range fields {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			for _, key := range keys {
				if strings.EqualFold(key, "Slot") {
					continue
				}
				if err := s.setCommandPlayerInventoryField(player, slot, key, fields[key], "set"); err != nil {
					return err
				}
			}
			if raw, ok := snbtField(fields, "Slot"); ok {
				return s.setCommandPlayerInventoryField(player, slot, "Slot", raw, "set")
			}
			return nil
		default:
			return fmt.Errorf("Inventory[%d] 不支持 %s 操作", index, action)
		}
	}
	return s.setCommandPlayerInventoryField(player, slot, rest, value, action)
}

func (s *Server) setCommandPlayerInventoryField(player *session, slot int, field, value, action string) error {
	if action != "set" {
		return fmt.Errorf("Inventory 字段 %s 只支持 set 操作", field)
	}
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		return fmt.Errorf("Inventory 槽位 %d 没有物品", slot)
	}
	switch r1101LowerTrimASCII(field) {
	case "count":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("Inventory 数量无效：%s", value)
		}
		if parsed == 0 {
			s.setCommandInventorySlot(player, slot, item.Empty())
			return nil
		}
		stack.Count = parsed
		if limit := stack.MaxStack(); limit > 0 && stack.Count > limit {
			stack.Count = limit
		}
		s.setCommandInventorySlot(player, slot, stack)
	case "id":
		_, name, ok := resolveItemName(r1101TrimQuotesASCII(value))
		if !ok {
			return fmt.Errorf("Inventory 物品无效：%s", value)
		}
		id, err := registry.ItemID(name)
		if err != nil {
			return fmt.Errorf("Inventory 物品无效：%s", value)
		}
		stack.ItemID = id
		if limit := stack.MaxStack(); limit > 0 && stack.Count > limit {
			stack.Count = limit
		} else if limit <= 0 && stack.Count > 64 {
			stack.Count = 64
		}
		s.setCommandInventorySlot(player, slot, stack)
	case "slot":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 || parsed >= item.InventorySlots {
			return fmt.Errorf("Inventory 槽位无效：%s", value)
		}
		target := int(parsed)
		if target == slot {
			return nil
		}
		s.setCommandInventorySlot(player, slot, item.Empty())
		s.setCommandInventorySlot(player, target, stack)
	case "damage":
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("Inventory 耐久无效：%s", value)
		}
		stack.Damage = parsed
		s.setCommandInventorySlot(player, slot, stack)
	case "custom_name", "customname":
		text := r1101TrimQuotesASCII(value)
		if len(text) > 256 {
			return fmt.Errorf("Inventory 自定义名称过长")
		}
		stack.CustomName = text
		s.setCommandInventorySlot(player, slot, stack)
	default:
		setStackExtraNBTField(&stack, field, value)
		s.setCommandInventorySlot(player, slot, stack)
	}
	return nil
}

// setCommandInventorySlot 写入玩家物品栏槽位并同步客户端。
func (s *Server) setCommandInventorySlot(player *session, slot int, stack item.Stack) {
	player.inventory.Set(slot, stack)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
}

func (s *Server) removeCommandEntityIndexedField(entity commandEntity, path string) error {
	key, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return err
	}
	switch r1101LowerASCII(key) {
	case "inventory":
		if entity.kind != commandEntityPlayer || entity.player == nil {
			return fmt.Errorf("该实体没有 Inventory 字段")
		}
		slots := commandInventoryListSlots(entity.player)
		if index < 0 || index >= len(slots) {
			return fmt.Errorf("Inventory 下标超出范围：%d（有效范围 0–%d）", index, len(slots)-1)
		}
		if rest == "" {
			s.setCommandInventorySlot(entity.player, slots[index], item.Empty())
			return nil
		}
		switch r1101LowerTrimASCII(rest) {
		case "count":
			s.setCommandInventorySlot(entity.player, slots[index], item.Empty())
		case "damage":
			stack := entity.player.inventory.Get(slots[index])
			stack.Damage = 0
			s.setCommandInventorySlot(entity.player, slots[index], stack)
		case "custom_name", "customname":
			stack := entity.player.inventory.Get(slots[index])
			stack.CustomName = ""
			s.setCommandInventorySlot(entity.player, slots[index], stack)
		default:
			return fmt.Errorf("不能移除 Inventory 字段：%s", path)
		}
		return nil
	case "pos", "rotation":
		return fmt.Errorf("不能移除实体坐标分量：%s", path)
	default:
		if handled, removeErr := s.removeCustomEntityPath(entity, path); handled {
			if removeErr != nil {
				return removeErr
			}
			root, _, _, parseErr := parseDataPathSegment(path)
			if parseErr == nil {
				if _, still := s.getCustomEntityField(entity.uuid, root); !still {
					s.deleteCustomEntityField(entity, root)
				}
			}
			return nil
		}
		return nil
	}
}

func (s *Server) setCommandEntityField(entity commandEntity, key, value, action string) error {
	return s.setCommandEntityFieldAt(entity, key, value, action, -1)
}

func (s *Server) setCommandEntityFieldAt(entity commandEntity, key, value, action string, insertIndex int) error {
	normalizedKey := r1101LowerASCII(key)
	if handled, err := s.setCommandExtraEntityField(entity, normalizedKey, value, action); handled {
		return err
	}
	if normalizedKey == "inventory" {
		position := -1
		if action == "prepend" {
			position = 0
		} else if action == "insert" {
			position = insertIndex
		}
		return s.setCommandPlayerInventory(entity, value, action, position)
	}
	if strings.Contains(key, "[") {
		return s.setCommandEntityIndexedField(entity, key, value, action, insertIndex)
	}
	if normalizedKey == "persistencerequired" {
		if entity.kind != commandEntityMob || entity.mob == nil {
			return fmt.Errorf("该实体没有 PersistenceRequired 字段")
		}
		parsed, err := parseSNBTBool(value)
		if err != nil {
			return fmt.Errorf("PersistenceRequired 无效：%s", value)
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		m.PersistenceRequired = parsed
		s.entityMu.Unlock()
		return nil
	}
	if normalizedKey == "noai" {
		if entity.kind != commandEntityMob || entity.mob == nil {
			return fmt.Errorf("该实体没有 NoAI 字段")
		}
		parsed, err := parseSNBTBool(value)
		if err != nil {
			return fmt.Errorf("NoAI 无效：%s", value)
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		m.NoAI = parsed
		s.entityMu.Unlock()
		return nil
	}
	if normalizedKey == "invulnerable" {
		if entity.kind != commandEntityMob || entity.mob == nil {
			return fmt.Errorf("该实体没有 Invulnerable 字段")
		}
		parsed, err := parseSNBTBool(value)
		if err != nil {
			return fmt.Errorf("Invulnerable 无效：%s", value)
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		m.Invulnerable = parsed
		s.entityMu.Unlock()
		return nil
	}
	if normalizedKey == "glowing" {
		if entity.kind != commandEntityMob || entity.mob == nil {
			return fmt.Errorf("该实体没有 Glowing 字段")
		}
		parsed, err := parseSNBTBool(value)
		if err != nil {
			return fmt.Errorf("Glowing 无效：%s", value)
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		m.Glowing = parsed
		flags := mobSharedFlags(m)
		if m.Kind == mobArmorStand && m.ArmorStandInvisible {
			flags |= armorStandSharedInvisibleFlag
		}
		packet := protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, flags)
		dim, x, z := m.Dim, m.X, m.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return nil
	}
	if entity.kind == commandEntityMob && entity.mob != nil && entity.mob.Kind == mobArmorStand {
		if suffix := strings.TrimPrefix(normalizedKey, "equipment."); suffix != normalizedKey &&
			!strings.ContainsAny(suffix, ".[") {
			if slot, ok := mobEquipmentSlot(suffix); ok {
				return s.setMobEquipmentField(entity,
					"{"+mobEquipmentSlotNames[slot]+":"+value+"}", "merge")
			}
		}
		switch normalizedKey {
		case "invisible", "small", "showarms", "nobaseplate", "marker",
			"disabledslots", "pose", "equipment":
			return s.setArmorStandCommandField(entity, key, value, action)
		}
		if strings.HasPrefix(normalizedKey, "pose.") {
			return s.setArmorStandCommandField(entity, key, value, action)
		}
	}
	if entity.kind == commandEntityMob && entity.isMannequin() {
		if suffix := strings.TrimPrefix(normalizedKey, "equipment."); suffix != normalizedKey &&
			!strings.ContainsAny(suffix, ".[") {
			if slot, ok := mobEquipmentSlot(suffix); ok {
				return s.setMobEquipmentField(entity,
					"{"+mobEquipmentSlotNames[slot]+":"+value+"}", "merge")
			}
		}
		switch normalizedKey {
		case "hidden_layers", "main_hand", "pose", "immovable",
			"description", "hide_description", "profile", "equipment":
			return s.setMannequinCommandField(entity, normalizedKey, value, action)
		}
	}
	if entity.kind == commandEntityMob && entity.mob != nil &&
		(normalizedKey == "equipment" || strings.HasPrefix(normalizedKey, "equipment.")) {
		if normalizedKey == "equipment" {
			return s.setMobEquipmentField(entity, value, action)
		}
		if suffix := strings.TrimPrefix(normalizedKey, "equipment."); !strings.ContainsAny(suffix, ".[") {
			if slot, ok := mobEquipmentSlot(suffix); ok {
				return s.setMobEquipmentField(entity, "{"+mobEquipmentSlotNames[slot]+":"+value+"}", "merge")
			}
		}
	}
	if entity.kind == commandEntityPainting && (normalizedKey == "variant" || normalizedKey == "facing") {
		return s.setPaintingCommandField(entity, normalizedKey, value, action)
	}
	if entity.kind == commandEntityDisplay {
		switch normalizedKey {
		case "teleport_duration", "interpolation_duration", "start_interpolation",
			"translation", "scale", "left_rotation", "right_rotation", "billboard",
			"brightness", "view_range", "shadow_radius", "shadow_strength", "width",
			"height", "glow_color_override", "text", "line_width", "background",
			"text_opacity", "see_through", "item", "item_display", "block_state",
			"block_state_properties", "response", "attack", "interaction",
			"attack.player", "attack.timestamp", "interaction.player", "interaction.timestamp":
			return s.setDisplayCommandField(entity, key, value, action)
		}
	}
	switch normalizedKey {
	case "tags":
		current := append([]string(nil), entity.tags...)
		next := parseTagValue(value)
		if next == nil {
			scalar := r1101TrimQuotesASCII(value)
			if scalar != "" {
				next = []string{scalar}
			}
		}
		switch action {
		case "append", "merge":
			next = append(current, next...)
		case "prepend":
			next = append(next, current...)
		case "insert":
			if insertIndex < 0 || insertIndex > len(current) {
				return fmt.Errorf("Tags 插入下标超出范围：%d（有效范围 0–%d）", insertIndex, len(current))
			}
			combined := make([]string, 0, len(current)+len(next))
			combined = append(combined, current[:insertIndex]...)
			combined = append(combined, next...)
			combined = append(combined, current[insertIndex:]...)
			next = combined
		case "set":
		default:
			return fmt.Errorf("Tags 不支持 %s 操作", action)
		}
		s.setEntityTags(entity.uuid, next)
		return nil
	case "customname":
		if entity.kind != commandEntityMob || entity.mob == nil {
			return fmt.Errorf("该实体没有 CustomName 字段")
		}
		raw := r1101TrimQuotesASCII(value)
		if len(raw) > 256 {
			return fmt.Errorf("CustomName 过长")
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		m.CustomName = raw
		var component []byte
		if m.CustomName != "" {
			component = protocol.AppendNBTString(nil, m.CustomName)
		}
		packet := protocol.EncodeEntityMetadataOptionalText(m.ID, protocol.EntityMetadataCustomNameIndex, component)
		dim, x, z := m.Dim, m.X, m.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return nil
	case "customnamevisible":
		if entity.kind != commandEntityMob || entity.mob == nil {
			return fmt.Errorf("该实体没有 CustomNameVisible 字段")
		}
		visible, err := parseSNBTBool(value)
		if err != nil {
			return fmt.Errorf("CustomNameVisible 无效：%s", value)
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		m.CustomNameVisible = visible
		packet := protocol.EncodeEntityMetadataBool(m.ID, protocol.EntityMetadataCustomNameVisibleIndex, visible)
		dim, x, z := m.Dim, m.X, m.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return nil
	case "health":
		if action != "set" {
			return fmt.Errorf("Health 只支持 set 操作")
		}
		health, err := parseCommandFloatComponent(value)
		if err != nil || health < 0 {
			return fmt.Errorf("生命值无效：%s", value)
		}
		switch entity.kind {
		case commandEntityPlayer:
			if entity.player == nil {
				return fmt.Errorf("玩家不可用")
			}
			entity.player.stateMu.Lock()
			entity.player.health = min(float32(health), maxPlayerHealth)
			h := entity.player.health
			entity.player.stateMu.Unlock()
			entity.player.tryWrite(protocol.EncodeUpdateHealth(h, entity.player.foodStatusForCommand(), 0))
		case commandEntityMob:
			s.entityMu.Lock()
			m := s.mobs[entity.id]
			if m == nil || m.Dead {
				s.entityMu.Unlock()
				return fmt.Errorf("实体不可用")
			}
			m.Health = min(float32(health), mobMaxHealth(m))
			s.entityMu.Unlock()
		case commandEntityDragon:
			s.entityMu.Lock()
			if s.dragon == nil {
				s.entityMu.Unlock()
				return fmt.Errorf("实体不可用")
			}
			s.dragon.Health = min(float32(health), dragonMaxHealth)
			s.entityMu.Unlock()
		default:
			return fmt.Errorf("该实体没有 Health 字段")
		}
		return nil
	case "foodlevel", "saturation":
		if action != "set" {
			return fmt.Errorf("%s 只支持 set 操作", key)
		}
		if entity.kind != commandEntityPlayer || entity.player == nil {
			return fmt.Errorf("该实体没有 %s 字段", key)
		}
		number, err := parseCommandFloatComponent(value)
		if err != nil {
			return fmt.Errorf("%s 无效：%s", key, value)
		}
		entity.player.stateMu.Lock()
		if strings.EqualFold(key, "foodlevel") {
			clamped := min(max(number, 0), float64(maxPlayerFood))
			entity.player.food = int32(clamped)
		} else {
			sat := float32(number)
			if math.IsNaN(float64(sat)) || math.IsInf(float64(sat), 0) {
				entity.player.stateMu.Unlock()
				return fmt.Errorf("%s 数值超出范围：%s", key, value)
			}
			entity.player.saturation = max(0, sat)
		}
		h, f, sat := entity.player.health, entity.player.food, entity.player.saturation
		entity.player.stateMu.Unlock()
		entity.player.tryWrite(protocol.EncodeUpdateHealth(h, f, sat))
		return nil
	case "pos":
		values, err := parseCommandFloatList(value, 3)
		if err != nil {
			return err
		}
		return s.teleportCommandEntity(entity, entity.dim, values[0], values[1], values[2], entity.yaw, entity.pitch)
	case "rotation":
		values, err := parseCommandFloatList(value, 2)
		if err != nil {
			return err
		}
		yaw, pitch := float32(values[0]), float32(values[1])
		if math.IsNaN(float64(yaw)) || math.IsInf(float64(yaw), 0) ||
			math.IsNaN(float64(pitch)) || math.IsInf(float64(pitch), 0) {
			return fmt.Errorf("Rotation 数值超出范围：%s", value)
		}
		return s.teleportCommandEntity(entity, entity.dim, entity.x, entity.y, entity.z, yaw, pitch)
	}
	if strings.Contains(key, ".") || strings.Contains(key, "[") {
		return s.setCommandEntityNestedPath(entity, key, value, action, insertIndex)
	}
	// 未知顶层字段按原版自定义实体 NBT 处理。
	return s.setCommandEntityNestedPathCustom(entity, key, value, action, insertIndex)
}

// setPaintingCommandField 处理 /data modify entity painting Variant/Facing。
func (s *Server) setPaintingCommandField(entity commandEntity, key, value, action string) error {
	if action != "set" {
		return fmt.Errorf("painting %s 只支持 set 操作", key)
	}
	s.entityMu.Lock()
	p := s.paintings[entity.id]
	if p == nil || p != entity.painting {
		s.entityMu.Unlock()
		return fmt.Errorf("实体已不存在")
	}
	switch key {
	case "variant":
		name := qualifyEntityName(r1101TrimQuotesASCII(value))
		variant, ok := registry.SyncEntryID("minecraft:painting_variant", name)
		if !ok {
			s.entityMu.Unlock()
			return fmt.Errorf("Variant 无效：%s", name)
		}
		if _, _, ok := paintingVariantDimensions(variant); !ok {
			s.entityMu.Unlock()
			return fmt.Errorf("Variant 尺寸不可用：%s", name)
		}
		if w := s.worldFor(p.Dim); w != nil {
			probe := *p
			probe.Variant = variant
			if !paintingSpaceValid(w, &probe, true) {
				s.entityMu.Unlock()
				return fmt.Errorf("该位置没有足够空间或墙面支撑")
			}
		}
		p.Variant = variant
	case "facing":
		direction := p.Direction
		raw := r1101TrimQuotesASCII(value)
		if parsed, err := strconv.Atoi(strings.TrimRight(raw, "bBsSlL")); err == nil {
			if parsed < 2 || parsed > 5 {
				s.entityMu.Unlock()
				return fmt.Errorf("Facing 无效（painting 仅支持 2–5）")
			}
			direction = byte(parsed)
		} else {
			switch r1101LowerASCII(raw) {
			case "north":
				direction = 2
			case "south":
				direction = 3
			case "west":
				direction = 4
			case "east":
				direction = 5
			default:
				s.entityMu.Unlock()
				return fmt.Errorf("Facing 无效：%s", raw)
			}
		}
		if w := s.worldFor(p.Dim); w != nil {
			probe := *p
			probe.Direction = direction
			if !paintingSpaceValid(w, &probe, true) {
				s.entityMu.Unlock()
				return fmt.Errorf("该位置没有足够空间或墙面支撑")
			}
		}
		p.Direction = direction
	}
	s.entityMu.Unlock()
	return nil
}

func (s *Server) setMannequinCommandField(entity commandEntity, key, value, action string) error {
	if key == "equipment" {
		return s.setMobEquipmentField(entity, value, action)
	}
	if action != "set" {
		return fmt.Errorf("Mannequin 字段只支持 set")
	}
	s.entityMu.Lock()
	m := s.mobs[entity.id]
	if m == nil || m != entity.mob || m.Kind != mobMannequin {
		s.entityMu.Unlock()
		return fmt.Errorf("实体已不存在")
	}
	var err error
	switch key {
	case "hidden_layers":
		var parsed byte
		parsed, err = parseMannequinHiddenLayers(value)
		if err == nil {
			m.MannequinLayers = parsed
		}
	case "main_hand":
		switch r1101LowerTrimQuotesASCII(value) {
		case "left", "0", "0b":
			m.MannequinMainHand = 0
		case "right", "1", "1b":
			m.MannequinMainHand = 1
		default:
			err = fmt.Errorf("main_hand 必须是 left/right 或 0/1")
		}
	case "pose":
		parsed, parseErr := parseCommandUint8(value)
		if parseErr != nil {
			err = parseErr
			break
		}
		switch parsed {
		case 0, 1, 2, 3, 5:
			m.MannequinPose = parsed
		default:
			err = fmt.Errorf("pose 只支持 0(standing)、1(fall_flying)、2(sleeping)、3(swimming)、5(crouching)")
		}
	case "immovable":
		var parsed bool
		parsed, err = parseSNBTBool(value)
		if err == nil {
			m.MannequinImmovable = parsed
		}
	case "hide_description":
		var parsed bool
		parsed, err = parseSNBTBool(value)
		if err == nil {
			m.MannequinHideDesc = parsed
		}
	case "description":
		raw := r1101TrimQuotesASCII(value)
		if len(raw) > maxDisplayTextJSONSize {
			err = fmt.Errorf("description 组件过大")
			break
		}
		if trimmed := r1101TrimSpaceASCII(raw); strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			if _, componentErr := encodeTellrawComponent(raw); componentErr != nil {
				err = fmt.Errorf("description 组件无效：%w", componentErr)
				break
			}
		}
		m.MannequinDescription = raw
	case "profile":
		name, uuid, properties, profileErr := parseMannequinProfileWithProperties(value)
		if profileErr != nil {
			err = profileErr
			break
		}
		m.MannequinProfileName = name
		m.MannequinProfileUUID = uuid
		m.setMannequinProfileProperties(properties)
	default:
		s.entityMu.Unlock()
		return s.setCustomEntityField(entity, key, value)
	}
	if err != nil {
		s.entityMu.Unlock()
		return err
	}
	packets := mobMetadataPackets(m)
	dim, x, z := m.Dim, m.X, m.Z
	s.entityMu.Unlock()
	for _, packet := range packets {
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	}
	return nil
}

// parseMannequinHiddenLayers 解析原版 hidden_layers 列表，并返回同步元数据
// 使用的可见层掩码。列表项是隐藏的 PlayerModelPart；数字形式沿用旧的
// hidden 位掩码（bit=1 隐藏），两者都会取反成 DATA_PLAYER_MODE_CUSTOMISATION。
func parseMannequinHiddenLayers(value string) (byte, error) {
	value = r1101TrimSpaceASCII(value)
	if strings.HasPrefix(value, "[") {
		layers := parseTagValue(value)
		if layers == nil {
			return 0, fmt.Errorf("hidden_layers 列表无效")
		}
		hidden := byte(0)
		for _, layer := range layers {
			switch r1101LowerTrimASCII(layer) {
			case "cape":
				hidden |= 1
			case "jacket":
				hidden |= 1 << 1
			case "left_sleeve":
				hidden |= 1 << 2
			case "right_sleeve":
				hidden |= 1 << 3
			case "left_pants_leg":
				hidden |= 1 << 4
			case "right_pants_leg":
				hidden |= 1 << 5
			case "hat":
				hidden |= 1 << 6
			default:
				return 0, fmt.Errorf("未知 hidden_layers 层：%s", layer)
			}
		}
		return mannequinVisibleLayersFromHidden(hidden), nil
	}
	parsed, err := parseCommandUint8(value)
	if err != nil || parsed > 0x7F {
		return 0, fmt.Errorf("hidden_layers 必须是 0–127 或层名列表")
	}
	return mannequinVisibleLayersFromHidden(parsed), nil
}

// mobEquipmentSlot 把 LivingEntity equipment compound 的槽位名映射为
// 协议装备槽。
func mobEquipmentSlot(key string) (int, bool) {
	key = r1101LowerTrimQuotesASCII(key)
	for slot, name := range mobEquipmentSlotNames {
		if name == key {
			return slot, true
		}
	}
	return 0, false
}

// parseMobEquipmentStack 解析 equipment 单个槽位的物品 compound。
// 空复合值或 minecraft:air 表示清空该槽。
func parseMobEquipmentStack(value string) (item.Stack, error) {
	raw := r1101TrimQuotesASCII(value)
	if raw == "" || raw == "{}" {
		return item.Empty(), nil
	}
	fields, err := parseSimpleSNBT(raw)
	if err != nil {
		return item.Empty(), fmt.Errorf("equipment 物品无效：%w", err)
	}
	id := strings.Trim(r1101TrimSpaceASCII(snbtFieldValue(fields, "id")), `"'`)
	if id == "" || id == "minecraft:air" {
		return item.Empty(), nil
	}
	count := int32(1)
	if rawCount, ok := snbtField(fields, "count"); ok {
		parsed, parseErr := parseCommandInt(rawCount)
		if parseErr != nil || parsed < 0 {
			return item.Empty(), fmt.Errorf("equipment count 无效：%s", rawCount)
		}
		if parsed == 0 {
			return item.Empty(), nil
		}
		count = int32(parsed)
	}
	stack, err := item.FromName(id, count)
	if err != nil {
		return item.Empty(), fmt.Errorf("equipment 物品无效：%w", err)
	}
	if limit := registry.MaxStackSize(stack.ItemID); limit > 0 && stack.Count > limit {
		stack.Count = limit
	}
	if rawComponents, ok := snbtField(fields, "components"); ok {
		applySNBTItemComponents(&stack, rawComponents)
	}
	if rawTag, ok := snbtField(fields, "tag"); ok {
		applySNBTItemLegacyTag(&stack, rawTag)
	}
	if rawDamage, ok := snbtField(fields, "damage"); ok {
		if parsed, err := parseCommandInt32(rawDamage); err == nil && parsed >= 0 {
			stack.Damage = parsed
		}
	}
	if limit := registry.MaxStackSize(stack.ItemID); limit > 0 && stack.Count > limit {
		stack.Count = limit
	} else if limit <= 0 && stack.Count > 64 {
		stack.Count = 64
	}
	return stack, nil
}

// applySNBTItemComponents 把模板/命令 NBT 中的 item components compound 映射到
// 内部 Stack 可持久化字段（custom_name/damage/repair_cost/enchantments/trim/
// potion_contents）并保留其余原始组件文本到组件表无法表达时尽力忽略。
func applySNBTItemComponents(stack *item.Stack, raw string) {
	fields, err := parseSimpleSNBT(raw)
	if err != nil {
		return
	}
	for key, value := range fields {
		name := r1101LowerTrimQuotesASCII(key)
		switch name {
		case "minecraft:custom_name", "custom_name":
			stack.CustomName = parseSNBTItemText(value)
		case "minecraft:damage", "damage":
			if parsed, err := parseCommandInt32(value); err == nil && parsed >= 0 {
				stack.Damage = parsed
			}
		case "minecraft:repair_cost", "repair_cost":
			if parsed, err := parseCommandInt32(value); err == nil && parsed >= 0 {
				stack.RepairCost = parsed
			}
		case "minecraft:enchantments", "enchantments", "minecraft:stored_enchantments", "stored_enchantments":
			applySNBTItemEnchantments(stack, value)
		case "minecraft:trim", "trim":
			applySNBTItemTrim(stack, value)
		case "minecraft:potion_contents", "potion_contents":
			if f, err := parseSimpleSNBT(value); err == nil {
				if potion := strings.Trim(r1101TrimSpaceASCII(snbtFieldValue(f, "potion")), `"'`); potion != "" {
					if id, ok := registry.PotionIDByName(potion); ok {
						stack.PotionID = id
					}
				}
			}
		case "minecraft:fireworks", "fireworks":
			applySNBTItemFireworks(stack, value)
		}
	}
}

// applySNBTItemFireworks 解析 SNBT 的 fireworks 组件/旧 Fireworks 字段：
// flight_duration/Flight 与 explosions/Explosions 列表（shape/colors/fade_colors/
// has_trail/has_twinkle 或旧 Trail/Twinkle）。非法项跳过，不静默清空原组件。
func applySNBTItemFireworks(stack *item.Stack, value string) {
	fields, err := parseSimpleSNBT(value)
	if err != nil {
		return
	}
	rocket := item.FireworkRocket{Flight: 1}
	if raw, ok := snbtField(fields, "flight_duration"); ok {
		if parsed, err := parseCommandInt32(raw); err == nil && parsed >= 0 && parsed <= 255 {
			rocket.Flight = parsed
		}
	} else if raw, ok := snbtField(fields, "Flight"); ok {
		if parsed, err := parseCommandInt32(raw); err == nil && parsed >= 0 && parsed <= 255 {
			rocket.Flight = parsed
		}
	}
	rawExplosions, ok := snbtField(fields, "explosions")
	if !ok {
		rawExplosions, ok = snbtField(fields, "Explosions")
	}
	if ok {
		raw := r1101TrimSpaceASCII(rawExplosions)
		if len(raw) >= 2 && raw[0] == '[' && raw[len(raw)-1] == ']' {
			body := r1101TrimSpaceASCII(raw[1 : len(raw)-1])
			if body != "" {
				for _, part := range splitTopLevel(body, ',') {
					if explosion, ok := parseSNBTFireworkExplosion(part); ok {
						rocket.Explosions = append(rocket.Explosions, explosion)
					}
				}
			}
		}
	}
	// WithFireworks 返回副本，写回调用方指针。
	*stack = stack.WithFireworks(rocket)
}

func parseSNBTFireworkExplosion(raw string) (item.FireworkExplosion, bool) {
	fields, err := parseSimpleSNBT(r1101TrimSpaceASCII(raw))
	if err != nil {
		return item.FireworkExplosion{}, false
	}
	explosion := item.FireworkExplosion{}
	if value, ok := snbtField(fields, "shape"); ok {
		trimmed := r1101TrimQuotesASCII(value)
		switch strings.TrimPrefix(r1101LowerASCII(trimmed), "minecraft:") {
		case "small_ball":
			explosion.Shape = 0
		case "large_ball":
			explosion.Shape = 1
		case "star":
			explosion.Shape = 2
		case "creeper":
			explosion.Shape = 3
		case "burst":
			explosion.Shape = 4
		default:
			if parsed, err := parseCommandInt32(trimmed); err == nil && parsed >= 0 && parsed <= 4 {
				explosion.Shape = parsed
			} else {
				return item.FireworkExplosion{}, false
			}
		}
	}
	explosion.Colors = parseSNBTInt32List(snbtFieldValue(fields, "colors"))
	if _, ok := snbtField(fields, "fade_colors"); ok {
		explosion.FadeColors = parseSNBTInt32List(snbtFieldValue(fields, "fade_colors"))
	} else if _, ok := snbtField(fields, "FadeColors"); ok {
		explosion.FadeColors = parseSNBTInt32List(snbtFieldValue(fields, "FadeColors"))
	}
	parseFlag := func(keys ...string) bool {
		for _, key := range keys {
			raw, ok := snbtField(fields, key)
			if !ok {
				continue
			}
			if parsed, err := parseSNBTBool(raw); err == nil {
				return parsed
			}
		}
		return false
	}
	explosion.Trail = parseFlag("has_trail", "Trail")
	explosion.Twinkle = parseFlag("has_twinkle", "Twinkle")
	return explosion, true
}

func parseSNBTInt32List(raw string) []int32 {
	raw = r1101TrimSpaceASCII(raw)
	if len(raw) < 2 || raw[0] != '[' || raw[len(raw)-1] != ']' {
		return nil
	}
	body := r1101TrimSpaceASCII(raw[1 : len(raw)-1])
	if body == "" {
		return nil
	}
	parts := splitTopLevel(body, ',')
	out := make([]int32, 0, len(parts))
	for _, part := range parts {
		parsed, err := parseCommandInt32(r1101TrimSpaceASCII(part))
		if err != nil || parsed < 0 || parsed > 0xFFFFFF {
			continue
		}
		out = append(out, parsed)
	}
	return out
}

func parseSNBTItemText(value string) string {
	value = r1101TrimSpaceASCII(value)
	if strings.HasPrefix(value, "{") {
		if fields, err := parseSimpleSNBT(value); err == nil {
			if text, ok := snbtField(fields, "text"); ok {
				return r1101TrimQuotesASCII(text)
			}
		}
	}
	value = strings.Trim(value, `"'`)
	// 兼容旧 JSON 文本组件 {"text":"Name"} 或纯字符串。
	if strings.HasPrefix(value, "{\"text\":") {
		if trimmed := strings.TrimSuffix(strings.TrimPrefix(value, "{\"text\":"), "}"); trimmed != "" {
			return r1101TrimQuotesASCII(trimmed)
		}
	}
	return value
}

func applySNBTItemEnchantments(stack *item.Stack, value string) {
	value = r1101TrimSpaceASCII(value)
	if !strings.HasPrefix(value, "{") {
		return
	}
	outer, err := parseSimpleSNBT(value)
	if err != nil {
		return
	}
	levelsRaw, ok := snbtField(outer, "levels")
	if !ok {
		levelsRaw = value
	}
	levels, err := parseSimpleSNBT(levelsRaw)
	if err != nil {
		return
	}
	entries := make([]item.EnchantmentEntry, 0, len(levels))
	for name, rawLevel := range levels {
		id, ok := registry.EnchantmentID(r1101TrimQuotesASCII(name))
		if !ok {
			continue
		}
		level, err := parseCommandInt32(rawLevel)
		if err != nil || level <= 0 {
			continue
		}
		entries = append(entries, item.EnchantmentEntry{ID: id, Level: level})
	}
	if len(entries) > 0 {
		slices.SortFunc(entries, func(a, b item.EnchantmentEntry) int {
			if a.ID < b.ID {
				return -1
			}
			if a.ID > b.ID {
				return 1
			}
			return 0
		})
		stack.Enchantments = entries
	}
}

func applySNBTItemTrim(stack *item.Stack, value string) {
	fields, err := parseSimpleSNBT(r1101TrimSpaceASCII(value))
	if err != nil {
		return
	}
	pattern := strings.Trim(r1101TrimSpaceASCII(snbtFieldValue(fields, "pattern")), `"'`)
	material := strings.Trim(r1101TrimSpaceASCII(snbtFieldValue(fields, "material")), `"'`)
	// 组件 Holder 也可能是 compound {asset_id/...}，取其中 asset_id/pattern 字段。
	if strings.HasPrefix(pattern, "{") {
		if f, err := parseSimpleSNBT(pattern); err == nil {
			pattern = strings.Trim(r1101TrimSpaceASCII(snbtFieldValue(f, "asset_id")), `"'`)
		}
	}
	if strings.HasPrefix(material, "{") {
		if f, err := parseSimpleSNBT(material); err == nil {
			material = strings.Trim(r1101TrimSpaceASCII(snbtFieldValue(f, "asset_id")), `"'`)
		}
	}
	if item.IsValidTrim(pattern, material) {
		stack.TrimPattern, stack.TrimMaterial = pattern, material
	}
}

func applySNBTItemLegacyTag(stack *item.Stack, raw string) {
	fields, err := parseSimpleSNBT(r1101TrimSpaceASCII(raw))
	if err != nil {
		return
	}
	if displayRaw, ok := snbtField(fields, "display"); ok {
		if display, err := parseSimpleSNBT(displayRaw); err == nil {
			if name, ok := snbtField(display, "Name"); ok {
				stack.CustomName = parseSNBTItemText(name)
			}
		}
	}
	if v, ok := snbtField(fields, "Damage"); ok {
		if parsed, err := parseCommandInt32(v); err == nil && parsed >= 0 {
			stack.Damage = parsed
		}
	}
	if v, ok := snbtField(fields, "RepairCost"); ok {
		if parsed, err := parseCommandInt32(v); err == nil && parsed >= 0 {
			stack.RepairCost = parsed
		}
	}
	parseLegacyEnchList := func(rawEnch string) {
		rawEnch = r1101TrimSpaceASCII(rawEnch)
		if len(rawEnch) < 2 || rawEnch[0] != '[' || rawEnch[len(rawEnch)-1] != ']' {
			return
		}
		for _, entry := range splitTopLevel(rawEnch[1:len(rawEnch)-1], ',') {
			entry = r1101TrimSpaceASCII(entry)
			if !strings.HasPrefix(entry, "{") {
				continue
			}
			ef, err := parseSimpleSNBT(entry)
			if err != nil {
				continue
			}
			id, ok := registry.EnchantmentID(strings.Trim(r1101TrimSpaceASCII(snbtFieldValue(ef, "id")), `"'`))
			if !ok {
				continue
			}
			level, err := parseCommandInt32(snbtFieldValue(ef, "lvl"))
			if err != nil || level <= 0 {
				continue
			}
			stack.Enchantments = append(stack.Enchantments, item.EnchantmentEntry{ID: id, Level: level})
		}
		if len(stack.Enchantments) > 1 {
			slices.SortFunc(stack.Enchantments, func(a, b item.EnchantmentEntry) int {
				return int(a.ID - b.ID)
			})
		}
	}
	if rawEnch, ok := snbtField(fields, "Enchantments"); ok {
		parseLegacyEnchList(rawEnch)
	}
	if rawStored, ok := snbtField(fields, "StoredEnchantments"); ok {
		parseLegacyEnchList(rawStored)
	}
	if rawPotion, ok := snbtField(fields, "Potion"); ok {
		potionName := r1101TrimQuotesASCII(rawPotion)
		if pid, ok := registry.PotionIDByName(potionName); ok {
			stack.PotionID = pid + 1
		}
	}
	if rawTrim, ok := snbtField(fields, "Trim"); ok {
		applySNBTItemTrim(stack, rawTrim)
	}
	if rawFireworks, ok := snbtField(fields, "Fireworks"); ok {
		applySNBTItemFireworks(stack, rawFireworks)
	}
	// 其余旧式 tag 字段（如 Unbreakable、CustomModelData 或自定义键）统一映射到 minecraft:custom_data，
	// 保证槽位与展示框往返不丢数据。
	for key, val := range fields {
		switch r1101LowerTrimQuotesASCII(key) {
		case "display", "damage", "repaircost", "enchantments", "storedenchantments", "potion", "trim", "fireworks":
			continue
		default:
			setStackExtraNBTField(stack, key, val)
		}
	}
}

// parseMobEquipment 解析 equipment 复合值；返回的 map 只包含显式出现的
// 槽位，供 merge 语义使用。
func parseMobEquipment(value string) (map[int]item.Stack, error) {
	raw := r1101TrimSpaceASCII(value)
	if raw == "" || raw == "{}" {
		return map[int]item.Stack{}, nil
	}
	fields, err := parseSimpleSNBT(raw)
	if err != nil {
		return nil, fmt.Errorf("equipment 无效：%w", err)
	}
	updates := make(map[int]item.Stack, len(fields))
	for key, stackValue := range fields {
		slot, ok := mobEquipmentSlot(key)
		if !ok {
			return nil, fmt.Errorf("未知 equipment 槽位：%s", key)
		}
		stack, stackErr := parseMobEquipmentStack(stackValue)
		if stackErr != nil {
			return nil, stackErr
		}
		updates[slot] = stack
	}
	return updates, nil
}

// mobEquipmentSyncPacket 总是编码全部 7 个装备槽，因此把最后一个槽位
// 清空时客户端也能收到更新（mobEquipmentPacket 在全部为空时返回 nil）。
func mobEquipmentSyncPacket(m *mob) []byte {
	entries := make([]protocol.EquipmentSlotEntry, 0, protocol.EquipmentSlotCount)
	for slot := byte(0); slot < protocol.EquipmentSlotCount; slot++ {
		entries = append(entries, protocol.EquipmentSlotEntry{
			Slot: slot,
			Data: m.Equipment[slot].AppendSlot(nil),
		})
	}
	return protocol.EncodeSetEquipment(m.ID, entries)
}

// setMobEquipmentField 实现 /data merge|modify 的 equipment 路径。
// set 先清空全部槽位；merge 只覆盖显式出现的槽位。
func (s *Server) setMobEquipmentField(entity commandEntity, value, action string) error {
	if action != "set" && action != "merge" {
		return fmt.Errorf("equipment 只支持 set/merge")
	}
	updates, err := parseMobEquipment(value)
	if err != nil {
		return err
	}
	s.entityMu.Lock()
	m := s.mobs[entity.id]
	if m == nil || m != entity.mob {
		s.entityMu.Unlock()
		return fmt.Errorf("实体已不存在")
	}
	if action == "set" {
		for slot := range m.Equipment {
			m.Equipment[slot] = item.Empty()
		}
	}
	for slot, stack := range updates {
		m.Equipment[slot] = stack
	}
	packet := mobEquipmentSyncPacket(m)
	dim, x, z := m.Dim, m.X, m.Z
	s.entityMu.Unlock()
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	return nil
}

// armorStandPoseIndex 返回 Pose 复合值键对应的姿态下标；大小写不敏感。
func armorStandPoseIndex(name string) (int, bool) {
	trimmed := r1101TrimSpaceASCII(name)
	for index, candidate := range armorStandPoseNBTNames {
		if strings.EqualFold(trimmed, candidate) {
			return index, true
		}
	}
	return 0, false
}

// parseArmorStandPoseRotation 解析 Pose 的单个 [x,y,z] 旋转。
func parseArmorStandPoseRotation(value string) ([3]float32, error) {
	values, err := parseCommandFloatList(value, 3)
	if err != nil {
		return [3]float32{}, err
	}
	rot := [3]float32{float32(values[0]), float32(values[1]), float32(values[2])}
	for _, v := range rot {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return [3]float32{}, fmt.Errorf("Pose 数值超出范围：%s", value)
		}
	}
	return rot, nil
}

// parseArmorStandPoseUpdates 解析 Pose 复合值；只返回显式出现的分量。
func parseArmorStandPoseUpdates(value string) (map[int][3]float32, error) {
	raw := r1101TrimSpaceASCII(value)
	if raw == "" || raw == "{}" {
		return map[int][3]float32{}, nil
	}
	fields, err := parseSimpleSNBT(raw)
	if err != nil {
		return nil, fmt.Errorf("Pose 无效：%w", err)
	}
	updates := make(map[int][3]float32, len(fields))
	for key, rotationValue := range fields {
		index, ok := armorStandPoseIndex(key)
		if !ok {
			return nil, fmt.Errorf("未知 Pose 分量：%s", key)
		}
		rotation, rotationErr := parseArmorStandPoseRotation(rotationValue)
		if rotationErr != nil {
			return nil, fmt.Errorf("Pose.%s 无效：%w", key, rotationErr)
		}
		updates[index] = rotation
	}
	return updates, nil
}

// setArmorStandCommandField 实现 /data merge|modify 的 ArmorStand 字段。
// 字段名沿用原版 NBT：Invisible/Small/ShowArms/NoBasePlate/Marker/
// DisabledSlots/Pose，以及 LivingEntity 的 Equipment。
func (s *Server) setArmorStandCommandField(entity commandEntity, key, value, action string) error {
	if entity.kind != commandEntityMob || entity.mob == nil {
		return fmt.Errorf("该实体没有 ArmorStand 字段")
	}
	normalized := r1101LowerTrimASCII(key)
	if normalized == "equipment" {
		return s.setMobEquipmentField(entity, value, action)
	}
	if strings.HasPrefix(normalized, "equipment.") {
		slot, ok := mobEquipmentSlot(strings.TrimPrefix(normalized, "equipment."))
		if !ok {
			return fmt.Errorf("未知 equipment 槽位：%s", key)
		}
		return s.setMobEquipmentField(entity,
			"{"+mobEquipmentSlotNames[slot]+":"+value+"}", "merge")
	}
	if normalized == "disabledslots" {
		parsed, err := parseCommandInt32(value)
		if err != nil {
			return fmt.Errorf("DisabledSlots 无效：%s", value)
		}
		return s.applyArmorStandCommand(entity, func(m *mob) [][]byte {
			m.ArmorStandDisabledSlots = parsed
			return armorStandStateMetadataPackets(m)
		})
	}
	if normalized == "invisible" || normalized == "small" || normalized == "showarms" ||
		normalized == "nobaseplate" || normalized == "marker" {
		parsed, err := parseSNBTBool(value)
		if err != nil {
			return fmt.Errorf("%s 无效：%s", key, value)
		}
		var flag byte
		switch normalized {
		case "small":
			flag = armorStandFlagSmall
		case "showarms":
			flag = armorStandFlagShowArms
		case "nobaseplate":
			flag = armorStandFlagNoBasePlate
		case "marker":
			flag = armorStandFlagMarker
		}
		return s.applyArmorStandCommand(entity, func(m *mob) [][]byte {
			if normalized == "invisible" {
				m.ArmorStandInvisible = parsed
				return [][]byte{protocol.EncodeEntityMetadataByte(m.ID, 0, armorStandSharedFlags(m))}
			}
			if parsed {
				m.ArmorStandFlags |= flag
			} else {
				m.ArmorStandFlags &^= flag
			}
			return armorStandStateMetadataPackets(m)
		})
	}
	if normalized == "pose" || strings.HasPrefix(normalized, "pose.") {
		var updates map[int][3]float32
		if normalized == "pose" {
			parsed, err := parseArmorStandPoseUpdates(value)
			if err != nil {
				return err
			}
			updates = parsed
		} else {
			index, ok := armorStandPoseIndex(r1101TrimSpaceASCII(key)[len("pose."):])
			if !ok {
				return fmt.Errorf("未知 Pose 分量：%s", key)
			}
			rotation, err := parseArmorStandPoseRotation(value)
			if err != nil {
				return fmt.Errorf("Pose.%s 无效：%w", r1101TrimSpaceASCII(key)[len("pose."):], err)
			}
			updates = map[int][3]float32{index: rotation}
		}
		fullPose := normalized == "pose"
		return s.applyArmorStandCommand(entity, func(m *mob) [][]byte {
			if fullPose && action == "set" {
				m.ArmorStandPose = armorStandDefaultPose()
			}
			for index, rotation := range updates {
				m.ArmorStandPose[index] = rotation
			}
			return armorStandStateMetadataPackets(m)
		})
	}
	return s.setCustomEntityField(entity, key, value)
}

// applyArmorStandCommand 在实体锁内确认目标仍是 ArmorStand，执行修改并
// 在锁外广播返回的元数据包。
func (s *Server) applyArmorStandCommand(entity commandEntity, apply func(*mob) [][]byte) error {
	s.entityMu.Lock()
	m := s.mobs[entity.id]
	if m == nil || m != entity.mob || m.Kind != mobArmorStand || m.Dead {
		s.entityMu.Unlock()
		return fmt.Errorf("实体已不存在")
	}
	packets := apply(m)
	dim, x, z := m.Dim, m.X, m.Z
	s.entityMu.Unlock()
	for _, packet := range packets {
		if packet != nil {
			s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		}
	}
	return nil
}

func parseMannequinProfileWithProperties(value string) (string, [16]byte, []profileProperty, error) {
	var uuid [16]byte
	raw := r1101TrimSpaceASCII(value)
	if strings.HasPrefix(raw, "{") {
		fields, err := parseSimpleSNBT(raw)
		if err != nil {
			return "", uuid, nil, fmt.Errorf("profile 无效：%w", err)
		}
		name := r1101TrimQuotesASCII(fields["name"])
		if name != "" && len(name) > 16 {
			return "", uuid, nil, fmt.Errorf("profile name 长度不能超过 16")
		}
		if rawUUID, ok := fields["id"]; ok {
			parsed, err := parseSNBTUUID(rawUUID)
			if err != nil {
				return "", uuid, nil, fmt.Errorf("profile UUID 无效：%w", err)
			}
			uuid = parsed
		}
		properties, err := parseProfileProperties(fields["properties"])
		if err != nil {
			return "", uuid, nil, err
		}
		return name, uuid, properties, nil
	}
	raw = strings.Trim(raw, `"'`)
	if raw == "" {
		return "", uuid, nil, nil
	}
	if parsed, err := parseSNBTUUID(raw); err == nil {
		return "", parsed, nil, nil
	}
	if len(raw) > 16 {
		return "", uuid, nil, fmt.Errorf("profile name 长度不能超过 16")
	}
	return raw, uuid, nil, nil
}

func parseProfileProperties(value string) ([]profileProperty, error) {
	value = r1101TrimSpaceASCII(value)
	if value == "" || value == "[]" {
		return nil, nil
	}
	if strings.HasPrefix(value, "{") {
		if !strings.HasSuffix(value, "}") {
			return nil, fmt.Errorf("profile properties 复合值无效")
		}
		fields, err := parseSimpleSNBT(value)
		if err != nil {
			return nil, fmt.Errorf("profile properties 无效：%w", err)
		}
		if len(fields) > 16 {
			return nil, fmt.Errorf("profile properties 不能超过 16 项")
		}
		names := make([]string, 0, len(fields))
		for name := range fields {
			names = append(names, name)
		}
		slices.Sort(names)
		var properties []profileProperty
		for _, name := range names {
			if name == "" || len(name) > 64 {
				return nil, fmt.Errorf("profile property 名称无效")
			}
			values := parseTagValue(fields[name])
			if values == nil {
				return nil, fmt.Errorf("profile property %s 必须是字符串列表", name)
			}
			for _, propertyValue := range values {
				if propertyValue == "" || len(propertyValue) > 32767 {
					return nil, fmt.Errorf("profile property 值无效")
				}
				properties = append(properties, profileProperty{Name: name, Value: propertyValue})
				if len(properties) > 16 {
					return nil, fmt.Errorf("profile properties 不能超过 16 项")
				}
			}
		}
		return properties, nil
	}
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil, fmt.Errorf("profile properties 必须是列表")
	}
	body := r1101TrimSpaceASCII(value[1 : len(value)-1])
	if body == "" {
		return nil, nil
	}
	parts := splitTopLevel(body, ',')
	if len(parts) > 16 {
		return nil, fmt.Errorf("profile properties 不能超过 16 项")
	}
	properties := make([]profileProperty, 0, len(parts))
	for _, part := range parts {
		fields, err := parseSimpleSNBT(part)
		if err != nil {
			return nil, fmt.Errorf("profile property 无效：%w", err)
		}
		for key := range fields {
			switch r1101LowerTrimASCII(key) {
			case "name", "value", "signature":
			default:
				continue
			}
		}
		name := r1101TrimQuotesASCII(fields["name"])
		propertyValue := r1101TrimQuotesASCII(fields["value"])
		signature := r1101TrimQuotesASCII(fields["signature"])
		if name == "" || propertyValue == "" {
			return nil, fmt.Errorf("profile property 必须包含 name 和 value")
		}
		if len(name) > 64 || len(propertyValue) > 32767 || len(signature) > 1024 {
			return nil, fmt.Errorf("profile property 字段过长")
		}
		properties = append(properties, profileProperty{
			Name: name, Value: propertyValue, Signature: signature,
		})
	}
	return properties, nil
}

// parseCommandFloatList 解析 /data 使用的 [a,b,...] 数值列表。
func parseCommandFloatList(value string, want int) ([]float64, error) {
	value = r1101TrimSpaceASCII(value)
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil, fmt.Errorf("需要 [%d 个数值]", want)
	}
	body := value[1 : len(value)-1]
	out := make([]float64, want)
	start := 0
	for i := 0; i < want; i++ {
		if start > len(body) {
			return nil, fmt.Errorf("需要 %d 个数值", want)
		}
		part, next := r1410NextTopLevel(body, ',', start)
		if i < want-1 && next < 0 {
			return nil, fmt.Errorf("需要 %d 个数值", want)
		}
		if i == want-1 && next >= 0 {
			return nil, fmt.Errorf("需要 %d 个数值", want)
		}
		part = r1101TrimSpaceASCII(strings.TrimSuffix(strings.TrimSuffix(part, "d"), "f"))
		number, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, fmt.Errorf("数值无效：%s", part)
		}
		out[i] = number
		if next < 0 {
			start = len(body) + 1
		} else {
			start = next
		}
	}
	return out, nil
}

func (s *Server) removeCommandEntityField(entity commandEntity, path string) error {
	if strings.EqualFold(path, "Inventory") {
		if entity.kind != commandEntityPlayer || entity.player == nil {
			return fmt.Errorf("该实体没有 Inventory 字段")
		}
		for slot := 0; slot < item.InventorySlots; slot++ {
			if !entity.player.inventory.Get(slot).IsEmpty() {
				s.setCommandInventorySlot(entity.player, slot, item.Empty())
			}
		}
		return nil
	}
	if strings.Contains(path, "[") {
		return s.removeCommandEntityIndexedField(entity, path)
	}
	if strings.EqualFold(path, "Tags") {
		s.setEntityTags(entity.uuid, nil)
		return nil
	}
	if strings.EqualFold(path, "Health") {
		return s.setCommandEntityField(entity, "Health", "0", "set")
	}
	if entity.kind == commandEntityMob && entity.isMannequin() {
		lower := r1101LowerTrimASCII(path)
		if lower == "equipment" {
			return s.setMobEquipmentField(entity, "{}", "set")
		}
		if strings.HasPrefix(lower, "equipment.") {
			slot, ok := mobEquipmentSlot(strings.TrimPrefix(lower, "equipment."))
			if !ok {
				return fmt.Errorf("未知 equipment 槽位：%s", path)
			}
			return s.setMobEquipmentField(entity,
				"{"+mobEquipmentSlotNames[slot]+":{}}", "merge")
		}
	}
	if entity.kind == commandEntityMob && entity.mob != nil {
		switch {
		case strings.EqualFold(path, "CustomName"):
			return s.setCommandEntityField(entity, "CustomName", "\"\"", "set")
		case strings.EqualFold(path, "CustomNameVisible"):
			return s.setCommandEntityField(entity, "CustomNameVisible", "false", "set")
		case strings.EqualFold(path, "PersistenceRequired"):
			return s.setCommandEntityField(entity, "PersistenceRequired", "false", "set")
		case strings.EqualFold(path, "NoAI"):
			return s.setCommandEntityField(entity, "NoAI", "false", "set")
		case strings.EqualFold(path, "Invulnerable"):
			return s.setCommandEntityField(entity, "Invulnerable", "false", "set")
		case strings.EqualFold(path, "Glowing"):
			return s.setCommandEntityField(entity, "Glowing", "false", "set")
		}
	}
	if entity.kind == commandEntityMob && entity.isMannequin() {
		defaults := map[string]string{
			"hidden_layers":    "[]",
			"main_hand":        "right",
			"pose":             "0",
			"immovable":        "false",
			"description":      "\"entity.minecraft.mannequin.label\"",
			"hide_description": "false",
			"profile":          "{}",
		}
		if value, ok := defaults[r1101LowerASCII(path)]; ok {
			return s.setCommandEntityField(entity, path, value, "set")
		}
	}
	if entity.kind == commandEntityMob && entity.mob != nil && entity.mob.Kind == mobArmorStand {
		lower := r1101LowerTrimASCII(path)
		if lower == "equipment" {
			return s.setMobEquipmentField(entity, "{}", "set")
		}
		if strings.HasPrefix(lower, "equipment.") {
			slot, ok := mobEquipmentSlot(strings.TrimPrefix(lower, "equipment."))
			if !ok {
				return fmt.Errorf("未知 equipment 槽位：%s", path)
			}
			return s.setMobEquipmentField(entity,
				"{"+mobEquipmentSlotNames[slot]+":{}}", "merge")
		}
		defaults := map[string]string{
			"invisible":     "0b",
			"small":         "0b",
			"showarms":      "0b",
			"nobaseplate":   "0b",
			"marker":        "0b",
			"disabledslots": "0",
			"pose":          formatArmorStandPose(armorStandDefaultPose()),
		}
		if value, ok := defaults[lower]; ok {
			return s.setCommandEntityField(entity, path, value, "set")
		}
	}
	if entity.kind == commandEntityDisplay {
		if strings.EqualFold(path, "block_state_properties") {
			return s.setCommandEntityField(entity, "block_state", "\"minecraft:stone\"", "set")
		}
		lowerPath := r1101LowerASCII(path)
		s.entityMu.Lock()
		d := s.displays[entity.id]
		if d == nil || d != entity.display {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		isInteraction := entity.commandDisplayKind() == displayInteraction
		s.entityMu.Unlock()
		if isInteraction && (lowerPath == "attack" || lowerPath == "interaction") {
			s.entityMu.Lock()
			d := s.displays[entity.id]
			if d == nil || d != entity.display {
				s.entityMu.Unlock()
				return fmt.Errorf("实体不可用")
			}
			if lowerPath == "attack" {
				d.Attack = nil
			} else {
				d.Interaction = nil
			}
			s.entityMu.Unlock()
			return nil
		}
		if isInteraction {
			interactionDefaults := map[string]string{
				"width":    "1f",
				"height":   "1f",
				"response": "0b",
			}
			if value, ok := interactionDefaults[lowerPath]; ok {
				return s.setCommandEntityField(entity, path, value, "set")
			}
		}
		defaults := map[string]string{
			"teleport_duration":      "0",
			"interpolation_duration": "0",
			"start_interpolation":    "0",
			"translation":            "[0f,0f,0f]",
			"scale":                  "[1f,1f,1f]",
			"left_rotation":          "[0f,0f,0f,1f]",
			"right_rotation":         "[0f,0f,0f,1f]",
			"billboard":              "0b",
			"brightness":             "-1",
			"view_range":             "1f",
			"shadow_radius":          "0f",
			"shadow_strength":        "1f",
			"width":                  "0f",
			"height":                 "0f",
			"glow_color_override":    "-1",
			"text":                   "\"\"",
			"line_width":             "200",
			"background":             "1073741824",
			"text_opacity":           "-1b",
			"see_through":            "0b",
			"item":                   "{id:\"minecraft:stone\",count:0b}",
			"item_display":           "0b",
			"block_state":            "\"minecraft:stone\"",
		}
		if value, ok := defaults[r1101LowerASCII(path)]; ok {
			return s.setCommandEntityField(entity, path, value, "set")
		}
	}
	if handled, removeErr := s.removeCustomEntityPath(entity, path); handled {
		if removeErr != nil {
			return removeErr
		}
		root, _, _, parseErr := parseDataPathSegment(path)
		if parseErr == nil {
			if _, still := s.getCustomEntityField(entity.uuid, root); !still {
				s.deleteCustomEntityField(entity, root)
			}
		}
		return nil
	}
	return nil
}

// foodStatusForCommand 返回当前饥饿值，供 Update Health 使用。
func (s *session) foodStatusForCommand() int32 {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.food
}

// setStackExtraNBTField 将未单独建模的物品 NBT 字段存入 minecraft:custom_data 命名空间，
// 保证 /data modify 对扩展物品字段的写入与保留。
func setStackExtraNBTField(stack *item.Stack, field, value string) {
	if stack == nil || stack.IsEmpty() {
		return
	}
	field = r1101TrimSpaceASCII(field)
	if field == "" {
		return
	}
	// minecraft:custom_data 在 1.21.11 data_component_type 注册表中的 ID 为 0。
	const id int32 = 0
	entries := make(map[string]string)
	existingIdx := -1
	for i := range stack.Components {
		if stack.Components[i].ID == id {
			existingIdx = i
			raw := stack.Components[i].Data
			// 解析已有的简单字符串键值，避免多字段写入时互相覆盖。
			if len(raw) >= 2 && raw[0] == nbtTagCompound {
				off := 1
				for off < len(raw) && raw[off] != nbtTagEnd {
					if raw[off] != 8 || off+3 > len(raw) {
						break
					}
					off++
					kLen := int(raw[off])<<8 | int(raw[off+1])
					off += 2
					if off+kLen+2 > len(raw) {
						break
					}
					k := string(raw[off : off+kLen])
					off += kLen
					vLen := int(raw[off])<<8 | int(raw[off+1])
					off += 2
					if off+vLen > len(raw) {
						break
					}
					entries[k] = string(raw[off : off+vLen])
					off += vLen
				}
			}
			break
		}
	}
	entries[field] = r1101TrimSpaceASCII(value)
	keys := make([]string, 0, len(entries))
	nbtCap := 2 // compound tag header + end tag
	for k, v := range entries {
		keys = append(keys, k)
		nbtCap += 5 + len(k) + len(v)
	}
	slices.Sort(keys)
	nbt := make([]byte, 1, nbtCap)
	nbt[0] = nbtTagCompound
	for _, k := range keys {
		nbt = appendNBTFieldString(nbt, k, entries[k])
	}
	nbt = append(nbt, nbtTagEnd)
	if existingIdx >= 0 {
		stack.Components[existingIdx].Data = nbt
		return
	}
	stack.Components = append(stack.Components, item.RawComponent{ID: id, Data: nbt})
}

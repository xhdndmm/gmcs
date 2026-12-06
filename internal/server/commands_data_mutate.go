//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 这里实现 /data merge|modify|remove 的实体常用字段子集。完整 NBT 路径
// （任意 Compound/List、方块实体组件）仍由后续任务扩展；未知路径明确报错，
// 不伪造成功。

func (s *Server) handleDataMutation(player *session, source commandSource, fields []string) bool {
	if len(fields) < 2 {
		return false
	}
	action := strings.ToLower(fields[0])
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
	if !strings.EqualFold(fields[1], "entity") {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data " + action + " entity|block ..."))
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
		for key, value := range values {
			if err := s.setCommandEntityField(entity, key, value, "set"); err != nil {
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
		if len(fields) != 6 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data modify entity <目标> <路径> <set|append|merge> <值>"))
			return true
		}
		if err := s.setCommandEntityField(entity, fields[3], fields[5], strings.ToLower(fields[4])); err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		player.tryWrite(protocol.EncodeSystemChat("已修改实体数据。"))
	}
	return true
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
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("读取方块实体失败：" + err.Error()))
		return true
	}
	if entity.TypeID == 0 {
		player.tryWrite(protocol.EncodeSystemChat("该方块没有可修改的方块实体数据。"))
		return true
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
		if err := removeBlockEntityField(&entity, fields[5]); err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		player.tryWrite(protocol.EncodeSystemChat("已移除方块实体数据。"))
	case "modify":
		if len(fields) != 8 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data modify block <x> <y> <z> <路径> <set|append|merge> <值>"))
			return true
		}
		if err := applyBlockEntityField(&entity, fields[5], fields[7], strings.ToLower(fields[6])); err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		player.tryWrite(protocol.EncodeSystemChat("已修改方块实体数据。"))
	}
	if err := w.SetBlockEntity(x, y, z, entity); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("写入方块实体失败：" + err.Error()))
	}
	return true
}

func applyBlockEntityField(entity *world.BlockEntity, key, value, action string) error {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "items":
		items, err := parseCommandContainerItems(value)
		if err != nil {
			return err
		}
		switch action {
		case "append":
			for _, entry := range items {
				slot := entry.Slot
				if slot < 0 || slot >= len(entity.Items) || !entity.Items[slot].IsEmpty() {
					slot = findFreeContainerSlot(entity.Items)
				}
				if slot < 0 {
					entity.Items = append(entity.Items, entry.Item)
				} else {
					entity.Items[slot] = entry.Item
				}
			}
		case "merge":
			for _, entry := range items {
				if entry.Slot < 0 || entry.Slot >= len(entity.Items) {
					continue
				}
				entity.Items[entry.Slot] = entry.Item
			}
		default:
			next := make([]world.ContainerItem, 0, len(items))
			for _, entry := range items {
				slot := entry.Slot
				if slot < 0 {
					slot = findFreeContainerSlot(next)
					if slot < 0 {
						slot = len(next)
					}
				}
				if slot >= len(next) {
					next = append(next, make([]world.ContainerItem, slot-len(next)+1)...)
				}
				next[slot] = entry.Item
			}
			entity.Items = next
		}
	case "loottable":
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if action == "append" || action == "merge" {
			return fmt.Errorf("LootTable 不支持 %s 操作", action)
		}
		entity.LootTable = value
	default:
		return fmt.Errorf("暂不支持的方块实体数据路径：%s", key)
	}
	return nil
}

func removeBlockEntityField(entity *world.BlockEntity, path string) error {
	switch strings.ToLower(strings.TrimSpace(path)) {
	case "items":
		entity.Items = nil
		return nil
	case "loottable":
		entity.LootTable = ""
		return nil
	default:
		return fmt.Errorf("暂不支持的方块实体数据路径：%s", path)
	}
}

// commandContainerItem 是 /data 解析 Items 时的中间表示。
type commandContainerItem struct {
	Slot int
	Item world.ContainerItem
}

func parseCommandContainerItems(value string) ([]commandContainerItem, error) {
	value = strings.TrimSpace(value)
	// /data modify ... append/merge 的值可以是单个 Compound，也可以是 List。
	if len(value) >= 2 && value[0] == '{' && value[len(value)-1] == '}' {
		value = "[" + value + "]"
	}
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil, fmt.Errorf("Items 必须是列表")
	}
	body := strings.TrimSpace(value[1 : len(value)-1])
	if body == "" {
		return nil, nil
	}
	items := make([]commandContainerItem, 0, len(splitTopLevel(body, ',')))
	for _, entry := range splitTopLevel(body, ',') {
		fields, err := parseSimpleSNBT(entry)
		if err != nil {
			return nil, err
		}
		slot := -1
		if raw, ok := fields["Slot"]; ok {
			number, err := parseCommandInt(raw)
			if err != nil || number < 0 || number > 255 {
				return nil, fmt.Errorf("Items 槽位无效：%s", raw)
			}
			slot = number
		}
		idText := strings.Trim(strings.TrimSpace(fields["id"]), `"'`)
		itemID, err := registry.ItemID(idText)
		if err != nil {
			return nil, fmt.Errorf("Items 物品无效：%s", idText)
		}
		count := 1
		if raw, ok := fields["count"]; ok {
			count, err = parseCommandInt(raw)
			const maxContainerCount = 1<<31 - 1
			if err != nil || count < 0 || count > maxContainerCount {
				return nil, fmt.Errorf("Items 数量无效：%s", raw)
			}
		}
		items = append(items, commandContainerItem{
			Slot: slot,
			Item: world.ContainerItem{ItemID: itemID, Count: int32(count)},
		})
	}
	return items, nil
}

func parseCommandInt(value string) (int, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(strings.TrimSuffix(value, "b"), "s")
	return strconv.Atoi(value)
}

func findFreeContainerSlot(items []world.ContainerItem) int {
	for slot, item := range items {
		if item.IsEmpty() {
			return slot
		}
	}
	return -1
}

// parseSimpleSNBT 解析无空格/无嵌套对象的简化 SNBT 复合值。
func parseSimpleSNBT(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 2 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		return nil, fmt.Errorf("NBT 必须是复合值")
	}
	body := strings.TrimSpace(raw[1 : len(raw)-1])
	result := make(map[string]string)
	if body == "" {
		return result, nil
	}
	for _, field := range splitTopLevel(body, ',') {
		key, value, ok := strings.Cut(field, ":")
		if !ok {
			return nil, fmt.Errorf("NBT 字段无效：%s", field)
		}
		result[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return result, nil
}

func splitTopLevel(body string, separator byte) []string {
	parts := make([]string, 0, 4)
	depth := 0
	start := 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case separator:
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(body[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(body[start:]))
	return parts
}

func parseTagValue(value string) []string {
	value = strings.TrimSpace(value)
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil
	}
	body := strings.TrimSpace(value[1 : len(value)-1])
	if body == "" {
		return []string{}
	}
	parts := splitTopLevel(body, ',')
	tags := make([]string, 0, len(parts))
	for _, part := range parts {
		tag := strings.Trim(strings.TrimSpace(part), `"'`)
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

func (s *Server) setCommandEntityField(entity commandEntity, key, value, action string) error {
	switch strings.ToLower(key) {
	case "tags":
		current := append([]string(nil), entity.tags...)
		next := parseTagValue(value)
		if next == nil {
			scalar := strings.Trim(strings.TrimSpace(value), `"'`)
			if scalar != "" {
				next = []string{scalar}
			}
		}
		if action == "append" {
			next = append(current, next...)
		} else if action == "merge" {
			next = append(current, next...)
		}
		s.setEntityTags(entity.uuid, next)
		return nil
	case "health":
		health, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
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
			m.Health = min(float32(health), mobKinds[m.Kind].health)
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
		if entity.kind != commandEntityPlayer || entity.player == nil {
			return fmt.Errorf("该实体没有 %s 字段", key)
		}
		number, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
		if err != nil {
			return fmt.Errorf("%s 无效：%s", key, value)
		}
		entity.player.stateMu.Lock()
		if strings.EqualFold(key, "foodlevel") {
			entity.player.food = min(max(int32(number), 0), maxPlayerFood)
		} else {
			entity.player.saturation = max(0, float32(number))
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
		return s.teleportCommandEntity(entity, entity.dim, entity.x, entity.y, entity.z, float32(values[0]), float32(values[1]))
	}
	return fmt.Errorf("暂不支持的实体数据路径：%s", key)
}

// parseCommandFloatList 解析 /data 使用的 [a,b,...] 数值列表。
func parseCommandFloatList(value string, want int) ([]float64, error) {
	value = strings.TrimSpace(value)
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil, fmt.Errorf("需要 [%d 个数值]", want)
	}
	parts := splitTopLevel(value[1:len(value)-1], ',')
	if len(parts) != want {
		return nil, fmt.Errorf("需要 %d 个数值", want)
	}
	out := make([]float64, want)
	for i, part := range parts {
		part = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(part, "d"), "f"))
		number, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, fmt.Errorf("数值无效：%s", part)
		}
		out[i] = number
	}
	return out, nil
}

func (s *Server) removeCommandEntityField(entity commandEntity, path string) error {
	if strings.EqualFold(path, "Tags") {
		s.setEntityTags(entity.uuid, nil)
		return nil
	}
	if strings.EqualFold(path, "Health") {
		return s.setCommandEntityField(entity, "Health", "0", "set")
	}
	return fmt.Errorf("暂不支持的实体数据路径：%s", path)
}

// foodStatusForCommand 返回当前饥饿值，供 Update Health 使用。
func (s *session) foodStatusForCommand() int32 {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.food
}

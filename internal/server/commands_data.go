//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// handleDataCommand 实现 /data get 以及 entity/block 的写路径分派：
//
//	/data get entity|block ...
//	/data merge|modify|remove entity|block ...
//
// 输出为简化的 SNBT 文本。支持直接字段名以及 Pos/Items 的数字下标；
// 实体与方块实体的常用字段子集见 commands_data_mutate.go。
func (s *Server) handleDataCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) >= 1 && s.handleDataMutation(player, source, fields) {
		return
	}
	if len(fields) < 2 || !strings.EqualFold(fields[0], "get") {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get|merge|modify|remove entity|block ..."))
		return
	}
	switch strings.ToLower(fields[1]) {
	case "entity":
		if len(fields) < 3 || len(fields) > 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data get entity <目标> [路径]"))
			return
		}
		entities, err := s.resolveCommandEntitiesFrom(player, source, fields[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		if len(entities) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("目标选择器必须匹配单个实体。"))
			return
		}
		data := commandEntityData(entities[0])
		path := ""
		if len(fields) == 4 {
			path = fields[3]
		}
		value, label, err := selectCommandData(data, path)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat(entities[0].name + " has the following entity data: " + formatDataResult(label, value)))
	case "block":
		if len(fields) < 6 || len(fields) > 7 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data get block <x> <y> <z> [路径]"))
			return
		}
		x, y, z, err := commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		w := s.worldFor(source.dim)
		if w == nil {
			player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
			return
		}
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("读取方块实体失败：" + err.Error()))
			return
		}
		data := blockEntityData(entity)
		path := ""
		if len(fields) == 7 {
			path = fields[6]
		}
		value, label, err := selectCommandData(data, path)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Block at (%d, %d, %d) has the following block data: %s", x, y, z, formatDataResult(label, value))))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get|merge|modify|remove entity|block ..."))
	}
}

type commandDataField struct {
	key   string
	value string
}

type commandData struct {
	fields []commandDataField
}

func (d commandData) full() string {
	if len(d.fields) == 0 {
		return "{}"
	}
	parts := make([]string, 0, len(d.fields))
	for _, field := range d.fields {
		parts = append(parts, field.key+":"+field.value)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func (d commandData) get(key string) (string, bool) {
	for _, field := range d.fields {
		if field.key == key {
			return field.value, true
		}
	}
	return "", false
}

// selectCommandData 选择完整数据或简单路径；返回显示标签和值。
func selectCommandData(data commandData, path string) (string, string, error) {
	if strings.TrimSpace(path) == "" {
		return data.full(), "", nil
	}
	key, index, err := parseDataPath(path)
	if err != nil {
		return "", "", err
	}
	value, ok := data.get(key)
	if !ok {
		return "", "", fmt.Errorf("路径不存在：%s", path)
	}
	if index >= 0 {
		part, ok := dataArrayElement(value, index)
		if !ok {
			return "", "", fmt.Errorf("路径下标超出范围：%s", path)
		}
		value = part
	}
	return value, key, nil
}

func parseDataPath(path string) (string, int, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", -1, fmt.Errorf("空路径")
	}
	open := strings.IndexByte(path, '[')
	if open < 0 {
		if strings.Contains(path, "]") {
			return "", -1, fmt.Errorf("路径无效：%s", path)
		}
		return path, -1, nil
	}
	if !strings.HasSuffix(path, "]") {
		return "", -1, fmt.Errorf("路径无效：%s", path)
	}
	key := strings.TrimSpace(path[:open])
	indexText := path[open+1 : len(path)-1]
	index, err := strconv.Atoi(indexText)
	if err != nil || index < 0 {
		return "", -1, fmt.Errorf("路径下标无效：%s", path)
	}
	return key, index, nil
}

// dataArrayElement 从简化的 [a,b] 或 [{...},{...}] 文本中取一个元素。
func dataArrayElement(value string, index int) (string, bool) {
	value = strings.TrimSpace(value)
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return "", false
	}
	body := strings.TrimSpace(value[1 : len(value)-1])
	if body == "" {
		return "", false
	}
	parts := splitDataArray(body)
	if index < 0 || index >= len(parts) {
		return "", false
	}
	return parts[index], true
}

func splitDataArray(body string) []string {
	parts := make([]string, 0, 4)
	depth := 0
	start := 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(body[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(body[start:]))
	return parts
}

func formatDataResult(label, value string) string {
	if label == "" {
		return value
	}
	return label + " = " + value
}

func commandEntityData(entity commandEntity) commandData {
	fields := []commandDataField{
		{"id", strconv.Quote(entity.typeName)},
		{"UUID", uuidSNBT(entity.uuid)},
		{"Pos", fmt.Sprintf("[%.3f,%.3f,%.3f]", entity.x, entity.y, entity.z)},
		{"Dimension", strconv.Quote(dimensionName(entity.dim))},
	}
	if len(entity.tags) > 0 {
		tags := append([]string(nil), entity.tags...)
		sort.Strings(tags)
		quoted := make([]string, 0, len(tags))
		for _, tag := range tags {
			quoted = append(quoted, strconv.Quote(tag))
		}
		fields = append(fields, commandDataField{"Tags", "[" + strings.Join(quoted, ",") + "]"})
	}
	switch entity.kind {
	case commandEntityPlayer:
		if entity.player != nil {
			health, food, saturation := entity.player.healthStatus()
			fields = append(fields,
				commandDataField{"Health", formatDataFloat(health)},
				commandDataField{"FoodLevel", strconv.Itoa(int(food))},
				commandDataField{"Saturation", formatDataFloat(saturation)},
			)
		}
	case commandEntityMob:
		if entity.mob != nil {
			fields = append(fields,
				commandDataField{"Health", formatDataFloat(entity.mob.Health)},
				commandDataField{"Dead", fmt.Sprintf("%db", boolByte(entity.mob.Dead))},
			)
			if entity.mob.CustomName != "" {
				fields = append(fields, commandDataField{"CustomName", strconv.Quote(entity.mob.CustomName)})
			}
			fields = append(fields, commandDataField{"CustomNameVisible", fmt.Sprintf("%db", boolByte(entity.mob.CustomNameVisible))})
		}
	case commandEntityItem:
		if entity.item != nil {
			name, _ := registry.ItemName(entity.item.Stack.ItemID)
			fields = append(fields, commandDataField{"Item", fmt.Sprintf("{id:%s,count:%d}", strconv.Quote(name), entity.item.Stack.Count)})
		}
	case commandEntityArrow:
		if entity.arrow != nil {
			fields = append(fields,
				commandDataField{"Age", strconv.Itoa(entity.arrow.AgeTicks)},
				commandDataField{"Damage", formatDataFloat(entity.arrow.Damage)},
			)
		}
	case commandEntityXPOrb:
		if entity.xpOrb != nil {
			fields = append(fields,
				commandDataField{"Value", strconv.Itoa(int(entity.xpOrb.Value))},
				commandDataField{"Count", strconv.Itoa(int(entity.xpOrb.Count))},
			)
		}
	case commandEntityVehicle:
		if entity.vehicle != nil {
			fields = append(fields, commandDataField{"Item", strconv.Quote(entity.vehicle.ItemName)})
		}
	case commandEntityTNT:
		if entity.tnt != nil {
			fields = append(fields, commandDataField{"Fuse", strconv.Itoa(entity.tnt.Fuse)})
		}
	case commandEntityFrame:
		if entity.frame != nil {
			name, _ := registry.ItemName(entity.frame.ItemID)
			fields = append(fields, commandDataField{"Item", fmt.Sprintf("{id:%s,count:1b}", strconv.Quote(name))})
		}
	case commandEntityDragon:
		if entity.dragon != nil {
			fields = append(fields, commandDataField{"Health", formatDataFloat(entity.dragon.Health)})
		}
	}
	return commandData{fields: fields}
}

func blockEntityData(entity world.BlockEntity) commandData {
	fields := make([]commandDataField, 0, 6)
	if entity.Empty() {
		return commandData{}
	}
	typeName := "minecraft:block_entity"
	if name, ok := registry.StaticEntryName("minecraft:block_entity_type", entity.TypeID); ok {
		typeName = name
	}
	fields = append(fields, commandDataField{"id", strconv.Quote(typeName)})
	if len(entity.Items) > 0 {
		items := make([]string, 0, len(entity.Items))
		for slot, stack := range entity.Items {
			if stack.IsEmpty() {
				continue
			}
			name, _ := registry.ItemName(stack.ItemID)
			items = append(items, fmt.Sprintf("{Slot:%db,id:%s,count:%d}", slot, strconv.Quote(name), stack.Count))
		}
		fields = append(fields, commandDataField{"Items", "[" + strings.Join(items, ",") + "]"})
	}
	if entity.LootTable != "" {
		fields = append(fields, commandDataField{"LootTable", strconv.Quote(entity.LootTable)})
	}
	return commandData{fields: fields}
}

func uuidSNBT(uuid [16]byte) string {
	var b strings.Builder
	b.WriteString("[I;")
	for i := 0; i < 4; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		var value int32
		for j := 0; j < 4; j++ {
			value = value<<8 | int32(uuid[i*4+j])
		}
		b.WriteString(strconv.FormatInt(int64(value), 10))
	}
	b.WriteByte(']')
	return b.String()
}

func dimensionName(dim world.Dimension) string {
	switch dim {
	case world.DimensionNether:
		return "minecraft:the_nether"
	case world.DimensionEnd:
		return "minecraft:the_end"
	default:
		return "minecraft:overworld"
	}
}

func formatDataFloat(value float32) string {
	return strconv.FormatFloat(float64(value), 'f', -1, 32)
}

func boolByte(value bool) int {
	if value {
		return 1
	}
	return 0
}

// sortDataFields 仅用于测试/诊断时稳定输出（正式输出保持字段顺序）。
func sortDataFields(fields []commandDataField) {
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].key < fields[j].key })
}

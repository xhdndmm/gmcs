//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// handleDataCommand 实现 /data get 以及 entity/block 的写路径分派：
//
//	/data get entity|block ...
//	/data merge|modify|remove entity|block ...
//
// 输出为简化的 SNBT 文本。支持直接字段名、Compound 点路径与列表下标
// （Pos/Items/Inventory 等）；实体与方块实体的常用字段子集见
// commands_data_mutate.go。
func (s *Server) handleDataCommand(player *session, source commandSource, argument string) {
	fields, parseErr := splitSummonFields(argument)
	if parseErr != nil {
		player.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + parseErr.Error()))
		return
	}
	if len(fields) >= 1 && s.handleDataMutation(player, source, fields) {
		return
	}
	if len(fields) < 2 || !strings.EqualFold(fields[0], "get") {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get|merge|modify|remove entity|block|storage ..."))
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
		if len(fields) < 5 {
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
		if blockName, ok := s.blockNameOf(w.BlockAtNoLoad(x, y, z)); ok && registry.IsSignName(blockName) {
			state, found := signEditTableFor(s).getExisting(signEditKey{dim: source.dim, pos: [3]int{x, y, z}})
			if !found {
				state = signStateFromBlockEntity(entity)
			}
			data = signCommandData(entity, blockName, state)
		}
		path := ""
		if len(fields) >= 6 {
			path = strings.Join(fields[5:], " ")
		}
		value, label, err := selectCommandData(data, path)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Block at (%d, %d, %d) has the following block data: %s", x, y, z, formatDataResult(label, value))))
	case "storage":
		s.handleDataGetStorage(player, fields)
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get|merge|modify|remove entity|block|storage ..."))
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
	n := 2 + len(d.fields) - 1
	for _, field := range d.fields {
		n += len(field.key) + 1 + len(field.value)
	}
	var b strings.Builder
	b.Grow(n)
	b.WriteByte('{')
	for i, field := range d.fields {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(field.key)
		b.WriteByte(':')
		b.WriteString(field.value)
	}
	b.WriteByte('}')
	return b.String()
}

func (d commandData) get(key string) (string, bool) {
	for _, field := range d.fields {
		if field.key == key {
			return field.value, true
		}
	}
	// SNBT 字段名大小写不敏感（Items[0].Count 与 Items[0].count 等价）；
	// 精确匹配优先，避免只依赖大小写折叠。
	for _, field := range d.fields {
		if strings.EqualFold(field.key, key) {
			return field.value, true
		}
	}
	return "", false
}

const maxCommandDataPathLen = 512

// selectCommandData 选择完整数据或简单路径；返回显示标签和值。
func selectCommandData(data commandData, path string) (string, string, error) {
	if len(path) > maxCommandDataPathLen {
		return "", "", fmt.Errorf("路径过长（最大 %d 字符）", maxCommandDataPathLen)
	}
	if strings.TrimSpace(path) == "" {
		return data.full(), "", nil
	}
	value, ok, err := commandDataLookupPath(data, path)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", fmt.Errorf("路径不存在：%s", path)
	}
	return value, commandDataPathLabel(path), nil
}

func commandDataPathLabel(path string) string {
	// 数组下标也是路径的一部分：Pos[0] 不能显示成 Pos，否则输出无法区分
	// 分量与整个坐标数组。
	return path
}

// commandDataLookup 支持 Compound 路径的逐级点访问；数组下标仍由
// selectCommandData 在最终值上处理。未知/非 Compound 路径返回 false，
// 不把解析失败伪装成空值。
const maxCommandDataLookupDepth = 16

func commandDataLookup(data commandData, path string) (string, bool) {
	return commandDataLookupDepth(data, path, 0)
}

func commandDataLookupDepth(data commandData, path string, depth int) (string, bool) {
	if depth > maxCommandDataLookupDepth {
		return "", false
	}
	if value, ok := data.get(path); ok {
		return value, true
	}
	parent, child, nested := strings.Cut(path, ".")
	if !nested {
		return "", false
	}
	raw, ok := data.get(parent)
	if !ok {
		return "", false
	}
	fields, err := parseSimpleSNBT(raw)
	if err != nil {
		return "", false
	}
	return commandDataMapLookupDepth(fields, child, depth+1)
}

func commandDataMapLookupDepth(fields map[string]string, path string, depth int) (string, bool) {
	if depth > maxCommandDataLookupDepth {
		return "", false
	}
	if value, ok := commandDataMapGet(fields, path); ok {
		return value, true
	}
	parent, child, nested := strings.Cut(path, ".")
	if !nested {
		return "", false
	}
	raw, ok := commandDataMapGet(fields, parent)
	if !ok {
		return "", false
	}
	nextFields, err := parseSimpleSNBT(raw)
	if err != nil {
		return "", false
	}
	return commandDataMapLookupDepth(nextFields, child, depth+1)
}

// commandDataLookupPath 支持复合值逐级点访问和任意层级的数组下标，
// 例如 profile.properties[0].value、Items[0].id、Pos[0]。
func commandDataLookupPath(data commandData, path string) (string, bool, error) {
	return commandDataLookupPathDepth(data, path, 0)
}

func commandDataLookupPathDepth(data commandData, path string, depth int) (string, bool, error) {
	if depth > maxCommandDataLookupDepth {
		return "", false, fmt.Errorf("路径嵌套过深（最大 %d 层）", maxCommandDataLookupDepth)
	}
	if value, ok := data.get(path); ok {
		return value, true, nil
	}
	key, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return "", false, err
	}
	value, ok := data.get(key)
	if !ok {
		return "", false, nil
	}
	if index >= 0 {
		part, ok := dataArrayElement(value, index)
		if !ok {
			return "", false, fmt.Errorf("路径下标超出范围：%s", path)
		}
		value = part
	}
	if rest == "" {
		return value, true, nil
	}
	fields, err := parseSimpleSNBT(value)
	if err != nil {
		return "", false, nil
	}
	return commandDataMapLookupPathDepth(fields, rest, depth+1)
}

func commandDataMapLookupPathDepth(fields map[string]string, path string, depth int) (string, bool, error) {
	if depth > maxCommandDataLookupDepth {
		return "", false, fmt.Errorf("路径嵌套过深（最大 %d 层）", maxCommandDataLookupDepth)
	}
	if value, ok := commandDataMapGet(fields, path); ok {
		return value, true, nil
	}
	key, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return "", false, err
	}
	value, ok := commandDataMapGet(fields, key)
	if !ok {
		return "", false, nil
	}
	if index >= 0 {
		part, ok := dataArrayElement(value, index)
		if !ok {
			return "", false, fmt.Errorf("路径下标超出范围：%s", path)
		}
		value = part
	}
	if rest == "" {
		return value, true, nil
	}
	nextFields, err := parseSimpleSNBT(value)
	if err != nil {
		return "", false, nil
	}
	return commandDataMapLookupPathDepth(nextFields, rest, depth+1)
}

func parseDataPathSegment(path string) (key string, index int, rest string, err error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", -1, "", fmt.Errorf("空路径")
	}
	index = -1
	open := strings.IndexByte(path, '[')
	dot := strings.IndexByte(path, '.')
	switch {
	case open >= 0 && (dot < 0 || open < dot):
		key = strings.TrimSpace(path[:open])
		if key == "" {
			return "", -1, "", fmt.Errorf("路径无效：%s", path)
		}
		close := strings.IndexByte(path[open+1:], ']')
		if close < 0 {
			return "", -1, "", fmt.Errorf("路径下标缺少 ]：%s", path)
		}
		rawIndex := strings.TrimSpace(path[open+1 : open+1+close])
		index, err = strconv.Atoi(rawIndex)
		if err != nil || index < 0 {
			return "", -1, "", fmt.Errorf("路径下标无效：%s", path)
		}
		rest = strings.TrimSpace(path[open+1+close+1:])
		if rest != "" && !strings.HasPrefix(rest, ".") {
			return "", -1, "", fmt.Errorf("路径无效：%s", path)
		}
		rest = strings.TrimPrefix(rest, ".")
	case dot >= 0:
		key = strings.TrimSpace(path[:dot])
		rest = strings.TrimSpace(path[dot+1:])
		if key == "" || rest == "" {
			return "", -1, "", fmt.Errorf("路径无效：%s", path)
		}
	default:
		key = path
	}
	return key, index, rest, nil
}

func commandDataMapFields(fields map[string]string) []commandDataField {
	out := make([]commandDataField, 0, len(fields))
	for key, value := range fields {
		out = append(out, commandDataField{key: key, value: value})
	}
	return out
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
	return splitTopLevel(body, ',')
}

func formatDataResult(label, value string) string {
	if label == "" {
		return value
	}
	return label + " = " + value
}

func commandEntityData(entity commandEntity) commandData {
	if entity.server != nil {
		return entity.server.commandEntityData(entity)
	}
	return appendCommandEntityTags(commandEntityDataBase(entity), entity.tags)
}

// commandEntityData 在真正读取 /data 时重新进入 entityMu，确保命令线程
// 不会与 Tick/AI 并发读取已发布实体。定位阶段不预先格式化 SNBT。
func (s *Server) commandEntityData(entity commandEntity) commandData {
	if entity.kind != commandEntityPlayer {
		s.entityMu.Lock()
		defer s.entityMu.Unlock()
	}
	data := commandEntityDataBase(entity)
	data = appendCommandEntityTags(data, entity.tags)
	return s.appendCustomEntityData(data, entity.uuid)
}

func appendCommandEntityTags(data commandData, entityTags []string) commandData {
	if len(entityTags) == 0 {
		return data
	}
	tags := append([]string(nil), entityTags...)
	sort.Strings(tags)
	buf := make([]byte, 0, len(tags)*12+2)
	buf = append(buf, '[')
	for i, tag := range tags {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = strconv.AppendQuote(buf, tag)
	}
	buf = append(buf, ']')
	data.fields = append(data.fields, commandDataField{"Tags", string(buf)})
	return data
}

func snbtBoolByte(value bool) string {
	if value {
		return "1b"
	}
	return "0b"
}

func formatDataPos3(x, y, z float64) string {
	var stackBuf [96]byte
	buf := stackBuf[:0]
	buf = append(buf, '[')
	buf = strconv.AppendFloat(buf, x, 'f', 3, 64)
	buf = append(buf, ',')
	buf = strconv.AppendFloat(buf, y, 'f', 3, 64)
	buf = append(buf, ',')
	buf = strconv.AppendFloat(buf, z, 'f', 3, 64)
	buf = append(buf, ']')
	return string(buf)
}

func commandEntityDataBase(entity commandEntity) commandData {
	fields := make([]commandDataField, 0, 24)
	fields = append(fields,
		commandDataField{"id", strconv.Quote(entity.typeName)},
		commandDataField{"UUID", uuidSNBT(entity.uuid)},
		commandDataField{"Pos", formatDataPos3(entity.x, entity.y, entity.z)},
		commandDataField{"Dimension", strconv.Quote(dimensionName(entity.dim))},
	)
	switch entity.kind {
	case commandEntityPlayer:
		if entity.player != nil {
			health, food, saturation := entity.player.healthStatus()
			_, _, experienceTotal := entity.player.experienceStatus()
			fields = append(fields,
				commandDataField{"Health", formatDataFloat(health)},
				commandDataField{"FoodLevel", strconv.Itoa(int(food))},
				commandDataField{"Saturation", formatDataFloat(saturation)},
			)
			fields = append(fields,
				commandDataField{"Inventory", formatCommandPlayerInventory(entity.player)},
				commandDataField{"Air", strconv.FormatInt(int64(entity.player.air.Load()), 10) + "s"},
				commandDataField{"Fire", strconv.FormatInt(int64(entity.player.fireTicks.Load()), 10) + "s"},
				commandDataField{"TicksFrozen", strconv.Itoa(int(entity.player.ticksFrozen.Load()))},
				commandDataField{"XpTotal", strconv.Itoa(int(experienceTotal))},
			)
		}
	case commandEntityMob:
		if entity.mob != nil {
			// Mannequin 继承 LivingEntity，和普通生物一样拥有 Health/Dead。
			fields = append(fields,
				commandDataField{"Health", formatDataFloat(entity.mob.Health)},
				commandDataField{"Dead", snbtBoolByte(entity.mob.Dead)},
			)
			fields = append(fields,
				commandDataField{"PersistenceRequired", snbtBoolByte(entity.mob.PersistenceRequired)},
				commandDataField{"NoAI", snbtBoolByte(entity.mob.NoAI)},
				commandDataField{"Invulnerable", snbtBoolByte(entity.mob.Invulnerable)},
				commandDataField{"Glowing", snbtBoolByte(entity.mob.Glowing)},
			)
			if entity.mob.CustomName != "" {
				fields = append(fields, commandDataField{"CustomName", strconv.Quote(entity.mob.CustomName)})
			}
			fields = append(fields,
				commandDataField{"CustomNameVisible", snbtBoolByte(entity.mob.CustomNameVisible)},
				commandDataField{"Fire", strconv.Itoa(entity.mob.FireTicks) + "s"},
				commandDataField{"PortalCooldown", strconv.Itoa(entity.mob.PortalCooldown)},
				commandDataField{"TicksFrozen", strconv.Itoa(entity.mob.TicksFrozen)},
				commandDataField{"Air", strconv.Itoa(entity.mob.AirTicks) + "s"},
				commandDataField{"Motion", formatDataFloat3(entity.mob.MotionX, entity.mob.MotionY, entity.mob.MotionZ)},
				commandDataField{"Rotation", formatDataFloat3(float64(entity.mob.Yaw), float64(entity.mob.Pitch), 0)},
			)
			if entity.mob.Kind == mobArmorStand {
				fields = append(fields,
					commandDataField{"Invisible", snbtBoolByte(entity.mob.ArmorStandInvisible)},
					commandDataField{"Small", snbtBoolByte(entity.mob.ArmorStandFlags&armorStandFlagSmall != 0)},
					commandDataField{"ShowArms", snbtBoolByte(entity.mob.ArmorStandFlags&armorStandFlagShowArms != 0)},
					commandDataField{"NoBasePlate", snbtBoolByte(entity.mob.ArmorStandFlags&armorStandFlagNoBasePlate != 0)},
					commandDataField{"Marker", snbtBoolByte(entity.mob.ArmorStandFlags&armorStandFlagMarker != 0)},
					commandDataField{"DisabledSlots", strconv.Itoa(int(entity.mob.ArmorStandDisabledSlots))},
					commandDataField{"Pose", formatArmorStandPose(entity.mob.ArmorStandPose)},
				)
				if mobHasEquipment(entity.mob) {
					fields = append(fields, commandDataField{"Equipment", formatMobEquipment(entity.mob.Equipment)})
				}
			}
			if entity.mob.Kind != mobArmorStand && entity.mob.Kind != mobMannequin && mobHasEquipment(entity.mob) {
				fields = append(fields, commandDataField{"Equipment", formatMobEquipment(entity.mob.Equipment)})
			}
			if entity.mob.Kind == mobMannequin {
				fields = append(fields,
					commandDataField{"hidden_layers", formatMannequinHiddenLayers(entity.mob.MannequinLayers)},
					commandDataField{"main_hand", strconv.Itoa(int(entity.mob.MannequinMainHand))},
					commandDataField{"pose", strconv.Itoa(int(entity.mob.MannequinPose))},
					commandDataField{"immovable", fmt.Sprintf("%db", boolByte(entity.mob.MannequinImmovable))},
					commandDataField{"description", strconv.Quote(entity.mob.MannequinDescription)},
					commandDataField{"hide_description", fmt.Sprintf("%db", boolByte(entity.mob.MannequinHideDesc))},
					commandDataField{"profile", formatMannequinProfile(entity.mob.MannequinProfileName, entity.mob.MannequinProfileUUID, entity.mob.mannequinProfileProperties())},
				)
				if mobHasEquipment(entity.mob) {
					fields = append(fields, commandDataField{"equipment", formatMobEquipment(entity.mob.Equipment)})
				}
			}
		}
	case commandEntityItem:
		if entity.item != nil {
			name, _ := registry.ItemName(entity.item.Stack.ItemID)
			fields = append(fields,
				commandDataField{"Item", fmt.Sprintf("{id:%s,count:%d}", strconv.Quote(name), entity.item.Stack.Count)},
				commandDataField{"Age", fmt.Sprintf("%ds", entity.item.AgeTicks)},
				commandDataField{"PickupDelay", fmt.Sprintf("%ds", entity.item.PickupDelayTicks)},
				commandDataField{"Motion", formatDataFloat3(entity.item.VelX, entity.item.VelY, entity.item.VelZ)},
			)
		}
	case commandEntityArrow:
		if entity.arrow != nil {
			fields = append(fields,
				commandDataField{"Age", strconv.Itoa(entity.arrow.AgeTicks)},
				commandDataField{"Damage", formatDataFloat(entity.arrow.Damage)},
				commandDataField{"Motion", formatDataFloat3(entity.arrow.VelX, entity.arrow.VelY, entity.arrow.VelZ)},
			)
		}
	case commandEntityXPOrb:
		if entity.xpOrb != nil {
			fields = append(fields,
				commandDataField{"Value", strconv.Itoa(int(entity.xpOrb.Value))},
				commandDataField{"Count", strconv.Itoa(int(entity.xpOrb.Count))},
				commandDataField{"Age", fmt.Sprintf("%ds", entity.xpOrb.AgeTicks)},
				commandDataField{"Motion", formatDataFloat3(entity.xpOrb.VelX, entity.xpOrb.VelY, entity.xpOrb.VelZ)},
			)
		}
	case commandEntityVehicle:
		if entity.vehicle != nil {
			fields = append(fields,
				commandDataField{"Item", strconv.Quote(entity.vehicle.ItemName)},
				commandDataField{"Motion", formatDataFloat3(entity.vehicle.VelX, entity.vehicle.VelY, entity.vehicle.VelZ)},
			)
		}
	case commandEntityTNT:
		if entity.tnt != nil {
			fields = append(fields,
				commandDataField{"Fuse", strconv.Itoa(entity.tnt.Fuse)},
				commandDataField{"Motion", formatDataFloat3(entity.tnt.VelX, entity.tnt.VelY, entity.tnt.VelZ)},
			)
		}
	case commandEntityFrame:
		if entity.frame != nil {
			fields = append(fields,
				commandDataField{"Item", formatCommandItemStack(frameItemStack(entity.frame))},
				commandDataField{"Rotation", fmt.Sprintf("%db", entity.frame.Rotation)},
			)
		}
	case commandEntityPainting:
		if entity.painting != nil {
			variantName := ""
			variantNames := registry.SyncEntryNames("minecraft:painting_variant")
			if entity.painting.Variant >= 0 && int(entity.painting.Variant) < len(variantNames) {
				variantName = variantNames[entity.painting.Variant]
			}
			fields = append(fields,
				commandDataField{"Variant", strconv.Quote(variantName)},
				commandDataField{"Facing", fmt.Sprintf("%db", entity.painting.Direction)},
			)
		}
	case commandEntityDragon:
		if entity.dragon != nil {
			fields = append(fields, commandDataField{"Health", formatDataFloat(entity.dragon.Health)})
		}
	case commandEntityDisplay:
		if entity.display != nil {
			d := entity.display
			if d.Kind == displayMarker {
				break
			}
			if d.Kind == displayInteraction {
				fields = append(fields,
					commandDataField{"width", formatDataFloat(d.Width)},
					commandDataField{"height", formatDataFloat(d.Height)},
					commandDataField{"response", fmt.Sprintf("%db", boolByte(d.InteractionResponse))},
				)
				if d.Attack != nil {
					fields = append(fields, commandDataField{"attack", formatInteractionAction(d.Attack)})
				}
				if d.Interaction != nil {
					fields = append(fields, commandDataField{"interaction", formatInteractionAction(d.Interaction)})
				}
				break
			}
			fields = append(fields,
				commandDataField{"teleport_duration", strconv.Itoa(int(d.TeleportDuration))},
				commandDataField{"interpolation_duration", strconv.Itoa(int(d.InterpolationDuration))},
				commandDataField{"start_interpolation", strconv.Itoa(int(d.StartInterpolation))},
				commandDataField{"translation", formatDisplayFloatArray(d.Translation[:])},
				commandDataField{"scale", formatDisplayFloatArray(d.Scale[:])},
				commandDataField{"left_rotation", formatDisplayFloatArray(d.LeftRotation[:])},
				commandDataField{"right_rotation", formatDisplayFloatArray(d.RightRotation[:])},
				commandDataField{"billboard", fmt.Sprintf("%db", d.Billboard)},
				commandDataField{"brightness", strconv.Itoa(int(d.Brightness))},
				commandDataField{"view_range", formatDataFloat(d.ViewRange)},
				commandDataField{"shadow_radius", formatDataFloat(d.ShadowRadius)},
				commandDataField{"shadow_strength", formatDataFloat(d.ShadowStrength)},
				commandDataField{"width", formatDataFloat(d.Width)},
				commandDataField{"height", formatDataFloat(d.Height)},
				commandDataField{"glow_color_override", strconv.Itoa(int(d.GlowColorOverride))},
			)
			switch d.Kind {
			case displayText:
				fields = append(fields,
					commandDataField{"text", strconv.Quote(d.TextJSON)},
					commandDataField{"line_width", strconv.Itoa(int(d.TextLineWidth))},
					commandDataField{"background", strconv.Itoa(int(d.TextBackground))},
					commandDataField{"text_opacity", fmt.Sprintf("%db", d.TextOpacity)},
					commandDataField{"see_through", fmt.Sprintf("%db", d.TextSeeThrough)},
				)
			case displayItem:
				name, _ := registry.ItemName(d.Item.ItemID)
				count := d.Item.Count
				if d.Item.IsEmpty() {
					name = "minecraft:air"
					count = 0
				}
				fields = append(fields,
					commandDataField{"item", fmt.Sprintf("{id:%s,count:%d}", strconv.Quote(name), count)},
					commandDataField{"item_display", fmt.Sprintf("%db", d.ItemDisplay)},
				)
			case displayBlock:
				name, props, ok := registry.StateProps(d.BlockState)
				if !ok {
					name, ok = registry.BlockNameByState(d.BlockState)
					if !ok {
						name = "minecraft:air"
					}
					props = nil
				}
				fields = append(fields,
					commandDataField{"block_state", strconv.Quote(name)},
					commandDataField{"block_state_properties", formatDataStringMap(props)},
				)
			}
		}
	}
	return commandData{fields: fields}
}

// formatCommandPlayerInventory 把玩家物品栏渲染为原版风格的 Inventory
// 列表（只包含非空槽位，Slot 为物品栏槽位号）。
func formatCommandPlayerInventory(player *session) string {
	buf := make([]byte, 0, 128)
	buf = append(buf, '[')
	first := true
	for slot := 0; slot < item.InventorySlots; slot++ {
		stack := player.inventory.Get(slot)
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		if !first {
			buf = append(buf, ',')
		}
		first = false
		buf = append(buf, "{Slot:"...)
		buf = strconv.AppendInt(buf, int64(slot), 10)
		buf = append(buf, "b,id:"...)
		buf = strconv.AppendQuote(buf, name)
		buf = append(buf, ",count:"...)
		buf = strconv.AppendInt(buf, int64(stack.Count), 10)
		buf = append(buf, '}')
	}
	buf = append(buf, ']')
	return string(buf)
}

func formatDisplayFloatArray(values []float32) string {
	buf := make([]byte, 0, len(values)*10+2)
	buf = append(buf, '[')
	for i, value := range values {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = strconv.AppendFloat(buf, float64(value), 'f', -1, 32)
	}
	buf = append(buf, ']')
	return string(buf)
}

func formatInteractionAction(action *interactionAction) string {
	if action == nil {
		return "{}"
	}
	return "{player:" + uuidSNBT(action.PlayerUUID) +
		",timestamp:" + strconv.FormatInt(action.Timestamp, 10) + "L}"
}

var mannequinLayerNames = [7]string{
	"cape", "jacket", "left_sleeve", "right_sleeve",
	"left_pants_leg", "right_pants_leg", "hat",
}

// formatMannequinHiddenLayers 把可见层掩码转成 hidden_layers 名称列表：
// 原版 LAYERS_CODEC 的列表项是可见掩码中为 0 的 PlayerModelPart，顺序与
// 枚举一致（cape、jacket、left_sleeve、right_sleeve、left_pants_leg、
// right_pants_leg、hat）。
func formatMannequinHiddenLayers(visible byte) string {
	hidden := mannequinHiddenLayersFromVisible(visible)
	if hidden == 0 {
		return "[]"
	}
	var stackBuf [128]byte
	buf := stackBuf[:0]
	buf = append(buf, '[')
	first := true
	for bit, name := range mannequinLayerNames {
		if hidden&(1<<uint(bit)) != 0 {
			if !first {
				buf = append(buf, ',')
			}
			first = false
			buf = strconv.AppendQuote(buf, name)
		}
	}
	buf = append(buf, ']')
	return string(buf)
}

// mobEquipmentSlotNames 是 LivingEntity 装备 compound 的槽位键，按
// 协议装备槽 0–6 排列（body 是 1.21.5+ 的槽位）。
var mobEquipmentSlotNames = [protocol.EquipmentSlotCount]string{
	"mainhand", "offhand", "feet", "legs", "chest", "head", "body",
}

// armorStandPoseNBTNames 是 ArmorStand NBT Pose 复合值的键，顺序与
// ArmorStandPose 一致。
var armorStandPoseNBTNames = [6]string{"Head", "Body", "LeftArm", "RightArm", "LeftLeg", "RightLeg"}

// formatArmorStandPose 把六个姿态旋转编码成 ArmorStand NBT 的 Pose 复合值。
func formatArmorStandPose(pose [6][3]float32) string {
	var stackBuf [192]byte
	buf := stackBuf[:0]
	buf = append(buf, '{')
	for index, name := range armorStandPoseNBTNames {
		if index > 0 {
			buf = append(buf, ',')
		}
		rotation := pose[index]
		buf = append(buf, name...)
		buf = append(buf, ":["...)
		buf = strconv.AppendFloat(buf, float64(rotation[0]), 'g', -1, 32)
		buf = append(buf, ',')
		buf = strconv.AppendFloat(buf, float64(rotation[1]), 'g', -1, 32)
		buf = append(buf, ',')
		buf = strconv.AppendFloat(buf, float64(rotation[2]), 'g', -1, 32)
		buf = append(buf, ']')
	}
	buf = append(buf, '}')
	return string(buf)
}

// formatMobEquipment 把生物（Mannequin/ArmorStand）的 7 个装备槽编码成
// LivingEntity NBT 的 Equipment 复合值；空槽省略。
func formatMobEquipment(equipment [protocol.EquipmentSlotCount]item.Stack) string {
	buf := make([]byte, 0, 128)
	buf = append(buf, '{')
	first := true
	for slot, key := range mobEquipmentSlotNames {
		stack := equipment[slot]
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		if !first {
			buf = append(buf, ',')
		}
		first = false
		buf = append(buf, key...)
		buf = append(buf, ":{id:"...)
		buf = strconv.AppendQuote(buf, name)
		buf = append(buf, ",count:"...)
		buf = strconv.AppendInt(buf, int64(stack.Count), 10)
		buf = append(buf, '}')
	}
	buf = append(buf, '}')
	return string(buf)
}

func formatMannequinProfile(name string, uuid [16]byte, propertyLists ...[]profileProperty) string {
	var properties []profileProperty
	if len(propertyLists) > 0 {
		properties = propertyLists[0]
	}
	buf := make([]byte, 0, 96+len(properties)*64)
	buf = append(buf, '{')
	wrote := false
	if name != "" {
		buf = append(buf, "name:"...)
		buf = strconv.AppendQuote(buf, name)
		wrote = true
	}
	if uuid != ([16]byte{}) {
		if wrote {
			buf = append(buf, ',')
		}
		buf = append(buf, "id:"...)
		buf = appendUUIDSNBT(buf, uuid)
		wrote = true
	}
	if len(properties) > 0 {
		if wrote {
			buf = append(buf, ',')
		}
		buf = append(buf, "properties:["...)
		for i, property := range properties {
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = append(buf, "{name:"...)
			buf = strconv.AppendQuote(buf, property.Name)
			buf = append(buf, ",value:"...)
			buf = strconv.AppendQuote(buf, property.Value)
			if property.Signature != "" {
				buf = append(buf, ",signature:"...)
				buf = strconv.AppendQuote(buf, property.Signature)
			}
			buf = append(buf, '}')
		}
		buf = append(buf, ']')
	}
	buf = append(buf, '}')
	return string(buf)
}

func formatDataStringMap(values map[string]string) string {
	if len(values) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	buf := make([]byte, 0, len(keys)*24+2)
	buf = append(buf, '{')
	for i, key := range keys {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = append(buf, key...)
		buf = append(buf, ':')
		buf = strconv.AppendQuote(buf, values[key])
	}
	buf = append(buf, '}')
	return string(buf)
}

func formatCommandContainerItem(slot int, itemStack world.ContainerItem) string {
	buf := make([]byte, 0, 96)
	buf = append(buf, "{Slot:"...)
	buf = strconv.AppendInt(buf, int64(slot), 10)
	buf = append(buf, "b,"...)
	buf = appendCommandItemStackBody(buf, stackFromContainer(itemStack))
	buf = append(buf, '}')
	return string(buf)
}

// formatCommandItemStack 把完整物品堆栈格式化为 /data 可读的 SNBT 复合值，
// 包含 id/count 与 Stack 可表达的组件（伤害/修复成本/名称/附魔/纹饰/药水）。
func formatCommandItemStack(stack item.Stack) string {
	if stack.IsEmpty() {
		return "{id:\"minecraft:air\",count:0}"
	}
	buf := make([]byte, 0, 96)
	buf = append(buf, '{')
	buf = appendCommandItemStackBody(buf, stack)
	buf = append(buf, '}')
	return string(buf)
}

func appendCommandItemStackBody(buf []byte, stack item.Stack) []byte {
	if stack.IsEmpty() {
		return append(buf, `id:"minecraft:air",count:0`...)
	}
	name, _ := registry.ItemName(stack.ItemID)
	buf = append(buf, "id:"...)
	buf = strconv.AppendQuote(buf, name)
	buf = append(buf, ",count:"...)
	buf = strconv.AppendInt(buf, int64(stack.Count), 10)

	hasComponents := false
	openComponent := func() {
		if !hasComponents {
			buf = append(buf, ",components:{"...)
			hasComponents = true
		} else {
			buf = append(buf, ',')
		}
	}
	if stack.Damage > 0 {
		openComponent()
		buf = append(buf, "minecraft:damage:"...)
		buf = strconv.AppendInt(buf, int64(stack.Damage), 10)
	}
	if stack.RepairCost > 0 {
		openComponent()
		buf = append(buf, "minecraft:repair_cost:"...)
		buf = strconv.AppendInt(buf, int64(stack.RepairCost), 10)
	}
	if stack.CustomName != "" {
		openComponent()
		buf = append(buf, "minecraft:custom_name:{text:"...)
		buf = strconv.AppendQuote(buf, stack.CustomName)
		buf = append(buf, '}')
	}
	if len(stack.Enchantments) > 0 {
		componentName := "minecraft:enchantments"
		if registry.HasStoredEnchantments(stack.ItemID) {
			componentName = "minecraft:stored_enchantments"
		}
		enchStart := len(buf)
		wroteEnch := false
		for _, ench := range stack.Enchantments {
			enchName, ok := registry.EnchantmentName(ench.ID)
			if !ok {
				continue
			}
			if !wroteEnch {
				openComponent()
				buf = append(buf, componentName...)
				buf = append(buf, ":{levels:{"...)
				wroteEnch = true
			} else {
				buf = append(buf, ',')
			}
			buf = strconv.AppendQuote(buf, enchName)
			buf = append(buf, ':')
			buf = strconv.AppendInt(buf, int64(ench.Level), 10)
		}
		if wroteEnch {
			buf = append(buf, "}}"...)
		} else {
			buf = buf[:enchStart]
		}
	}
	if stack.TrimPattern != "" && stack.TrimMaterial != "" {
		openComponent()
		buf = append(buf, "minecraft:trim:{pattern:"...)
		buf = strconv.AppendQuote(buf, stack.TrimPattern)
		buf = append(buf, ",material:"...)
		buf = strconv.AppendQuote(buf, stack.TrimMaterial)
		buf = append(buf, '}')
	}
	if stack.PotionID > 0 {
		potionNames := registry.SyncEntryNames("minecraft:potion")
		potionIndex := int(stack.PotionID - 1)
		if potionIndex >= 0 && potionIndex < len(potionNames) {
			openComponent()
			buf = append(buf, "minecraft:potion_contents:{potion:"...)
			buf = strconv.AppendQuote(buf, potionNames[potionIndex])
			buf = append(buf, '}')
		}
	}
	if hasComponents {
		buf = append(buf, '}')
	}
	return buf
}

func formatDataIntArray(values []int32) string {
	buf := make([]byte, 0, len(values)*8+4)
	buf = append(buf, "[I;"...)
	for i, value := range values {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = strconv.AppendInt(buf, int64(value), 10)
	}
	buf = append(buf, ']')
	return string(buf)
}

// signCommandData 把告示牌文本与运行时样式（color/glowing/waxed）格式化为
// /data get 可见的字段；messages 与 color/has_glowing_text 形状对齐原版
// SignText NBT。
func signCommandData(entity world.BlockEntity, blockName string, state signState) commandData {
	typeName := "minecraft:sign"
	if typeID, ok := signBlockEntityTypeID(blockName); ok {
		if name, ok := registry.StaticEntryName("minecraft:block_entity_type", typeID); ok {
			typeName = name
		}
	} else if entity.TypeID != 0 {
		if name, ok := registry.StaticEntryName("minecraft:block_entity_type", entity.TypeID); ok {
			typeName = name
		}
	}
	formatLines := func(lines [4]string) string {
		parts := make([]string, 0, 4)
		for _, line := range lines {
			parts = append(parts, strconv.Quote(line))
		}
		return "[" + strings.Join(parts, ",") + "]"
	}
	formatSide := func(lines, filtered [4]string, meta signTextMeta) string {
		filteredField := ""
		if filtered != ([4]string{}) {
			filteredField = ",filtered_messages:" + formatLines(filtered)
		}
		return fmt.Sprintf("{messages:%s%s,color:%s,has_glowing_text:%db}",
			formatLines(lines), filteredField, strconv.Quote(signColorName(meta.color)), boolByte(meta.glowing))
	}
	return commandData{fields: []commandDataField{
		{"id", strconv.Quote(typeName)},
		{"front_text", formatSide(entity.FrontText, entity.SignFrontFiltered, state.front)},
		{"back_text", formatSide(entity.BackText, entity.SignBackFiltered, state.back)},
		{"is_waxed", fmt.Sprintf("%db", boolByte(state.waxed))},
	}}
}

func blockEntityData(entity world.BlockEntity) commandData {
	fields := make([]commandDataField, 0, 20)
	if entity.Empty() {
		return commandData{}
	}
	typeName := "minecraft:block_entity"
	if name, ok := registry.StaticEntryName("minecraft:block_entity_type", entity.TypeID); ok {
		typeName = name
	}
	fields = append(fields, commandDataField{"id", strconv.Quote(typeName)})
	if entity.BurnRemaining != 0 || entity.BurnTotal != 0 || entity.CookProgress != 0 || entity.CookTotal != 0 {
		fields = append(fields,
			commandDataField{"BurnTime", strconv.Itoa(int(entity.BurnRemaining))},
			commandDataField{"CookTime", strconv.Itoa(int(entity.CookProgress))},
			commandDataField{"CookTimeTotal", strconv.Itoa(int(entity.CookTotal))},
		)
	}
	if entity.BrewTime != 0 || entity.BrewFuel != 0 {
		fields = append(fields,
			commandDataField{"BrewTime", strconv.Itoa(int(entity.BrewTime))},
			commandDataField{"Fuel", strconv.Itoa(int(entity.BrewFuel))},
		)
	}
	if entity.TransferCooldown != 0 {
		fields = append(fields, commandDataField{"TransferCooldown", strconv.Itoa(int(entity.TransferCooldown))})
	}
	if entity.LecternPage != 0 || typeName == "minecraft:lectern" {
		fields = append(fields, commandDataField{"Page", strconv.Itoa(int(entity.LecternPage))})
	}
	if entity.CampfireCookProgress != [4]int32{} || entity.CampfireCookTotal != [4]int32{} || typeName == "minecraft:campfire" || typeName == "minecraft:soul_campfire" {
		fields = append(fields,
			commandDataField{"CookingTimes", formatDataIntArray(entity.CampfireCookProgress[:])},
			commandDataField{"CookingTotalTimes", formatDataIntArray(entity.CampfireCookTotal[:])},
		)
	}
	if entity.ChiseledBookshelfLastSlot != 0 || typeName == "minecraft:chiseled_bookshelf" {
		fields = append(fields, commandDataField{"last_interacted_slot", strconv.Itoa(int(entity.ChiseledBookshelfLastSlot))})
	}
	if len(entity.Bees) > 0 {
		entries := make([]string, 0, len(entity.Bees))
		for _, bee := range entity.Bees {
			entries = append(entries, fmt.Sprintf("{entity_data:{id:\"minecraft:bee\"},ticks_in_hive:%d,min_ticks_in_hive:%d}",
				bee.TicksInHive, bee.MinTicksInHive))
		}
		fields = append(fields, commandDataField{"bees", "[" + strings.Join(entries, ",") + "]"})
	}
	if entity.PotDecorations != [4]int32{} {
		parts := make([]string, 0, 4)
		for _, id := range entity.PotDecorations {
			name, _ := registry.ItemName(id)
			parts = append(parts, strconv.Quote(name))
		}
		fields = append(fields, commandDataField{"pot_decorations", "[" + strings.Join(parts, ",") + "]"})
	}
	if entity.FrontText != [4]string{} {
		lines := make([]string, 0, 4)
		for _, line := range entity.FrontText {
			lines = append(lines, strconv.Quote(line))
		}
		fields = append(fields, commandDataField{"front_text", "{messages:[" + strings.Join(lines, ",") + "]}"})
	}
	if entity.BackText != [4]string{} {
		lines := make([]string, 0, 4)
		for _, line := range entity.BackText {
			lines = append(lines, strconv.Quote(line))
		}
		fields = append(fields, commandDataField{"back_text", "{messages:[" + strings.Join(lines, ",") + "]}"})
	}
	if len(entity.Items) > 0 {
		items := make([]string, 0, len(entity.Items))
		for slot, stack := range entity.Items {
			if stack.IsEmpty() {
				continue
			}
			items = append(items, formatCommandContainerItem(slot, stack))
		}
		if len(items) > 0 {
			fields = append(fields, commandDataField{"Items", "[" + strings.Join(items, ",") + "]"})
		}
		if typeName == "minecraft:lectern" && len(entity.Items) > 0 && !entity.Items[0].IsEmpty() {
			fields = append(fields, commandDataField{"Book", formatCommandContainerItem(0, entity.Items[0])})
		}
		if typeName == "minecraft:jukebox" && len(entity.Items) > 0 && !entity.Items[0].IsEmpty() {
			fields = append(fields, commandDataField{"RecordItem", formatCommandContainerItem(0, entity.Items[0])})
		}
	}
	if entity.ProfileName != "" || entity.ProfileUUID != ([16]byte{}) || len(entity.ProfileProperties) > 0 {
		parts := make([]string, 0, 3)
		if entity.ProfileName != "" {
			parts = append(parts, "name:"+strconv.Quote(entity.ProfileName))
		}
		if entity.ProfileUUID != ([16]byte{}) {
			parts = append(parts, "id:"+uuidSNBT(entity.ProfileUUID))
		}
		if len(entity.ProfileProperties) > 0 {
			props := make([]string, 0, len(entity.ProfileProperties))
			for _, property := range entity.ProfileProperties {
				entry := "name:" + strconv.Quote(property.Name) + ",value:" + strconv.Quote(property.Value)
				if property.Signature != "" {
					entry += ",signature:" + strconv.Quote(property.Signature)
				}
				props = append(props, "{"+entry+"}")
			}
			parts = append(parts, "properties:["+strings.Join(props, ",")+"]")
		}
		fields = append(fields, commandDataField{"profile", "{" + strings.Join(parts, ",") + "}"})
	}
	if entity.SpawnerEntity != "" || entity.SpawnerDelay != 0 || entity.SpawnerMinDelay != 0 || entity.SpawnerMaxDelay != 0 || typeName == "minecraft:mob_spawner" {
		fields = append(fields,
			commandDataField{"Delay", strconv.Itoa(int(entity.SpawnerDelay))},
			commandDataField{"MinSpawnDelay", strconv.Itoa(int(entity.SpawnerMinDelay))},
			commandDataField{"MaxSpawnDelay", strconv.Itoa(int(entity.SpawnerMaxDelay))},
		)
		if entity.SpawnerEntity != "" {
			fields = append(fields, commandDataField{"SpawnData", "{entity:{id:" + strconv.Quote(entity.SpawnerEntity) + "}}"})
		}
	}
	if entity.GatewayExit != ([3]int{}) || entity.GatewayExact || typeName == "minecraft:end_gateway" {
		exact := "0b"
		if entity.GatewayExact {
			exact = "1b"
		}
		fields = append(fields,
			commandDataField{"ExactTeleport", exact},
			commandDataField{"exit_portal", fmt.Sprintf("[I;%d,%d,%d]", entity.GatewayExit[0], entity.GatewayExit[1], entity.GatewayExit[2])},
		)
	}
	if entity.LootTable != "" {
		fields = append(fields, commandDataField{"LootTable", strconv.Quote(entity.LootTable)})
	}
	if entity.Command != "" {
		fields = append(fields, commandDataField{"Command", strconv.Quote(entity.Command)})
	}
	if entity.SuccessCount != 0 {
		fields = append(fields, commandDataField{"SuccessCount", strconv.Itoa(int(entity.SuccessCount))})
	}
	if entity.TrackOutput {
		fields = append(fields, commandDataField{"TrackOutput", "1b"})
	}
	if entity.CommandBlockPowered {
		fields = append(fields, commandDataField{"powered", "1b"})
	}
	if entity.CommandBlockAuto {
		fields = append(fields, commandDataField{"auto", "1b"})
	}
	return commandData{fields: fields}
}

func appendUUIDSNBT(buf []byte, uuid [16]byte) []byte {
	buf = append(buf, "[I;"...)
	for i := 0; i < 4; i++ {
		if i > 0 {
			buf = append(buf, ',')
		}
		var value int32
		for j := 0; j < 4; j++ {
			value = value<<8 | int32(uuid[i*4+j])
		}
		buf = strconv.AppendInt(buf, int64(value), 10)
	}
	return append(buf, ']')
}

func uuidSNBT(uuid [16]byte) string {
	var stackBuf [64]byte
	return string(appendUUIDSNBT(stackBuf[:0], uuid))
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

func formatDataFloat3(x, y, z float64) string {
	var stackBuf [96]byte
	buf := stackBuf[:0]
	buf = append(buf, '[')
	buf = strconv.AppendFloat(buf, x, 'f', -1, 64)
	buf = append(buf, ',')
	buf = strconv.AppendFloat(buf, y, 'f', -1, 64)
	buf = append(buf, ',')
	buf = strconv.AppendFloat(buf, z, 'f', -1, 64)
	buf = append(buf, ']')
	return string(buf)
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
